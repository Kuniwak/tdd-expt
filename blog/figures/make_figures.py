"""Draw the report's figures from the run records.

Usage (from the repository root; runs/ is not in git, so this needs a local
copy of the run records, e.g. from the Google Drive folder):

    bash blog/figures/make_figures.sh

Each figure is written as PNG (for REPORT.md) and PDF (for the typeset paper).
"""
import csv
import glob
import math
import os
import statistics as st
from collections import defaultdict

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib import font_manager

for f in glob.glob("/usr/share/fonts/**/ipaex*.ttf", recursive=True):
    font_manager.fontManager.addfont(f)
plt.rcParams.update({
    "font.family": "IPAexGothic", "font.size": 8, "pdf.fonttype": 42,
    "axes.spines.top": False, "axes.spines.right": False,
    "axes.titlesize": 9, "axes.labelsize": 8, "legend.fontsize": 7.5,
    "xtick.labelsize": 7, "ytick.labelsize": 7,
})

RUNS = os.environ.get("RUNS", "runs")
OUT = os.environ.get("OUT", "blog/figures")
MODELS = [("Opus 5.5", "main"), ("Sonnet 5.5", "sonnet/main"), ("Haiku 5.5", "haiku/main")]
METRICS = [("tok", "トークンコスト（ドル）"), ("time", "時間コスト（分）")]
COL = {1: "#D55E00", 0: "#0072B2"}          # T: vermilion, C: blue (Okabe-Ito)
NAME = {1: "T群（TDD を指示）", 0: "C群（指示なし）"}
L2 = math.log(2)
STAGE_TICKS = [1, 2, 4, 8, 16, 43]


def tsv(path):
    with open(path) as f:
        return list(csv.DictReader(f, delimiter="\t"))


def scale(metric, v):
    return v / 60 if metric == "time" else v


def save(fig, name):
    fig.savefig(f"{OUT}/{name}.png", dpi=200, bbox_inches="tight")
    fig.savefig(f"{OUT}/{name}.pdf", bbox_inches="tight")
    plt.close(fig)


def load_costs():
    data = {}
    for model, d in MODELS:
        rows = tsv(f"{RUNS}/{d}/cost.tsv")
        for r in rows:
            if r["cost"] in ("", "NA"):
                continue
            key = (model, r["metric"])
            data.setdefault(key, []).append(r)
    return data


def per_trial(rows):
    trials = defaultdict(list)
    for r in rows:
        trials[(r["trial"], int(r["group"]))].append(r)
    for v in trials.values():
        v.sort(key=lambda r: int(r["stage"]))
    return trials


def legend_handles():
    return [plt.Line2D([], [], color=COL[g], lw=2, label=NAME[g]) for g in (1, 0)]


def stage_axis(ax):
    ax.set_xscale("log")
    ax.set_xticks(STAGE_TICKS)
    ax.set_xticklabels([str(t) for t in STAGE_TICKS])
    ax.minorticks_off()
    ax.axvspan(0.9, 3.5, color="0.92", zorder=0)


def fig_stage_cost(data):
    fig, axes = plt.subplots(2, 3, figsize=(7.0, 4.4), sharex=True)
    for j, (model, _) in enumerate(MODELS):
        for i, (metric, label) in enumerate(METRICS):
            ax = axes[i][j]
            stage_axis(ax)
            trials = per_trial(data[(model, metric)])
            for (trial, g), rs in trials.items():
                xs = [int(r["stage"]) for r in rs]
                ys = [scale(metric, float(r["cost"])) for r in rs]
                ax.plot(xs, ys, color=COL[g], lw=0.5, alpha=0.25)
                for r in rs:
                    if r["cens"] == "1":
                        ax.plot(int(r["stage"]), scale(metric, float(r["cost"])), "x", color=COL[g], ms=5, mew=1.2)
            for g in (0, 1):
                by = defaultdict(list)
                for (trial, gg), rs in trials.items():
                    if gg == g:
                        for r in rs:
                            by[int(r["stage"])].append(scale(metric, float(r["cost"])))
                ks = sorted(by)
                ax.plot(ks, [st.median(by[k]) for k in ks], color=COL[g], lw=1.8)
            ax.set_yscale("log")
            if i == 0:
                ax.set_title(model)
            if j == 0:
                ax.set_ylabel(f"段階内の{label}\n（対数）")
            if i == 1:
                ax.set_xlabel("段階の番号（対数）")
    fig.legend(handles=legend_handles(), loc="upper center", ncol=2, frameon=False, bbox_to_anchor=(0.5, 1.03))
    fig.tight_layout(rect=(0, 0, 1, 0.96))
    save(fig, "fig-stage-cost")


def fig_cumulative(data):
    fig, axes = plt.subplots(2, 3, figsize=(7.0, 4.4), sharex=True)
    for j, (model, _) in enumerate(MODELS):
        for i, (metric, label) in enumerate(METRICS):
            ax = axes[i][j]
            trials = per_trial(data[(model, metric)])
            by = {0: defaultdict(list), 1: defaultdict(list)}
            for (trial, g), rs in trials.items():
                xs, ys, acc = [], [], 0.0
                for r in rs:
                    acc += scale(metric, float(r["cost"]))
                    xs.append(int(r["stage"]))
                    ys.append(acc)
                    by[g][int(r["stage"])].append(acc)
                ax.plot(xs, ys, color=COL[g], lw=0.5, alpha=0.3)
            for g in (0, 1):
                ks = sorted(by[g])
                ax.plot(ks, [st.median(by[g][k]) for k in ks], color=COL[g], lw=1.8)
            ax.set_xticks([1, 10, 20, 30, 43])
            if i == 0:
                ax.set_title(model)
            if j == 0:
                ax.set_ylabel(f"累積の{label}")
            if i == 1:
                ax.set_xlabel("段階の番号")
    fig.legend(handles=legend_handles(), loc="upper center", ncol=2, frameon=False, bbox_to_anchor=(0.5, 1.03))
    fig.tight_layout(rect=(0, 0, 1, 0.96))
    save(fig, "fig-cumulative")


def fig_forest():
    prim = {}
    for model, d in MODELS:
        for r in tsv(f"{RUNS}/{d}/primary/primary.tsv"):
            prim[(model, r["metric"], r["param"])] = r
    panels = [("gamma", "水準の差 $e^{\\gamma}$（T/C の比）", math.log(1.2), [0.7, 0.8, 1, 1.2, 1.4, 1.7]),
              ("delta", "伸び方の差 $2^{\\delta}$（段階数 2 倍あたりの比の変化）", 0.077, [0.85, 0.9, 1, 1.1, 1.2, 1.3])]
    fig, axes = plt.subplots(1, 2, figsize=(7.0, 2.6), sharey=True)
    rows = [(m, met) for m, _ in MODELS for met in ("tok", "time")]
    for ax, (param, label, sesoi, ticks) in zip(axes, panels):
        f = (lambda x: math.exp(x * L2)) if param == "delta" else math.exp
        ax.axvspan(f(-sesoi), f(sesoi), color="0.9", zorder=0)
        ax.axvline(1, color="0.4", lw=0.8)
        for i, (m, met) in enumerate(rows):
            r = prim[(m, met, param)]
            y = len(rows) - 1 - i
            e, lo, hi = f(float(r["estimate"])), f(float(r["lo"])), f(float(r["hi"]))
            c = "#333333" if met == "tok" else "#777777"
            ax.plot([lo, hi], [y, y], color=c, lw=1.4)
            rej = r["rejected"] == "TRUE"
            ax.plot(e, y, "o", ms=6, color=c, mfc=c if rej else "white", mew=1.4)
        ax.set_xscale("log")
        ax.set_xticks(ticks)
        ax.set_xticklabels([f"{t:g}" for t in ticks])
        ax.minorticks_off()
        ax.set_xlabel(label + "（対数）")
        ax.set_yticks(range(len(rows)))
        ax.set_yticklabels([f"{m}　{'トークン' if met == 'tok' else '時間'}" for m, met in reversed(rows)])
    handles = [plt.Line2D([], [], marker="o", ls="", color="#333333", mfc="#333333", label="Holm 法で帰無仮説を棄却"),
               plt.Line2D([], [], marker="o", ls="", color="#333333", mfc="white", label="棄却せず"),
               plt.Rectangle((0, 0), 1, 1, color="0.9", label="SESOI の範囲")]
    fig.legend(handles=handles, loc="upper center", ncol=3, frameon=False, bbox_to_anchor=(0.55, 1.06))
    fig.tight_layout(rect=(0, 0, 1, 0.94))
    save(fig, "fig-forest")


def fig_structure():
    metrics = [("SLOC", "本体の論理行数"), ("McCabeSum", "McCabe 複雑度の総和"),
               ("TypeEscapes", "型検査を回避する記述の数"), ("TouchedFiles_mean", "1 段階で変更したファイル数"),
               ("NamedFunctions", "名前付き関数の数"), ("TestCases", "テストケース宣言の数")]
    summ = {}
    for model, d in MODELS:
        for r in tsv(f"{RUNS}/{d}/design/design-summary.tsv"):
            if r["point"] == "last":
                summ[(model, r["metric"])] = r
    marks = {"Opus 5.5": "o", "Sonnet 5.5": "s", "Haiku 5.5": "^"}
    fig, ax = plt.subplots(figsize=(3.4, 3.2))
    ax.axvline(1, color="0.4", lw=0.8)
    for i, (key, label) in enumerate(metrics):
        for k, (model, _) in enumerate(MODELS):
            r = summ[(model, key)]
            y = len(metrics) - 1 - i + (1 - k) * 0.22
            e, lo, hi = math.exp(float(r["median"])), math.exp(float(r["lo"])), math.exp(float(r["hi"]))
            ax.plot([lo, hi], [y, y], color="0.3", lw=1)
            ax.plot(e, y, marks[model], ms=4.5, color="0.15", mfc="white", mew=1, label=model if i == 0 else None)
    ax.set_xscale("log")
    ticks = [0.1, 0.2, 0.5, 1, 2, 3]
    ax.set_xticks(ticks)
    ax.set_xticklabels([f"{t:g}" for t in ticks])
    ax.minorticks_off()
    ax.set_yticks(range(len(metrics)))
    ax.set_yticklabels([m[1] for m in reversed(metrics)])
    ax.set_xlabel("最終段階の T/C 比（対数）")
    ax.legend(loc="upper center", bbox_to_anchor=(0.3, 1.12), ncol=3, frameon=False, handletextpad=0.2, columnspacing=0.8)
    fig.tight_layout()
    save(fig, "fig-structure")


def fig_quality_cost(data):
    fig, axes = plt.subplots(2, 3, figsize=(7.0, 4.2), sharey=True)
    for j, (model, _) in enumerate(MODELS):
        for i, (metric, label) in enumerate(METRICS):
            ax = axes[i][j]
            for g in (0, 1):
                xs, ys = [], []
                for r in data[(model, metric)]:
                    if int(r["group"]) == g and r["q"] not in ("", "NA") and int(r["stage"]) >= 4:
                        xs.append(scale(metric, float(r["cost"])))
                        ys.append(100 * float(r["q"]))
                ax.scatter(xs, ys, s=4, color=COL[g], alpha=0.35, lw=0)
            ax.set_xscale("log")
            if i == 0:
                ax.set_title(model)
            if j == 0:
                ax.set_ylabel("段階の終わりの不一致率（%）")
            ax.set_xlabel(f"段階内の{label}（対数）")
    fig.legend(handles=legend_handles(), loc="upper center", ncol=2, frameon=False, bbox_to_anchor=(0.5, 1.03))
    fig.tight_layout(rect=(0, 0, 1, 0.96))
    save(fig, "fig-quality-cost")


if __name__ == "__main__":
    data = load_costs()
    fig_stage_cost(data)
    fig_cumulative(data)
    fig_forest()
    fig_structure()
    fig_quality_cost(data)
