"""Draw the report's figures from the run records.

Usage (from the repository root; runs/ is not in git, so this needs a local
copy of the run records, e.g. from the Google Drive folder):

    bash blog/figures/make_figures.sh

Each figure is written as PNG (for REPORT.md) and PDF (for the typeset paper).
Wide figures are 7.0 in (page width), narrow ones 3.35 in (column width), so
the font sizes below are the printed sizes (6-8 pt).
"""
import csv
import glob
import math
import os
import random
import statistics as st
from collections import defaultdict

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
import matplotlib.transforms
from matplotlib import font_manager
from matplotlib.patches import FancyBboxPatch, Polygon, Rectangle
from matplotlib.ticker import FixedLocator, FuncFormatter, LogLocator, NullLocator

for f in glob.glob("/usr/share/fonts/**/ipaex*.ttf", recursive=True):
    font_manager.fontManager.addfont(f)
plt.rcParams.update({
    "font.family": "IPAexGothic", "font.size": 7, "pdf.fonttype": 42,
    "axes.spines.top": False, "axes.spines.right": False,
    "axes.titlesize": 7.5, "axes.labelsize": 7, "legend.fontsize": 6.5,
    "xtick.labelsize": 6.5, "ytick.labelsize": 6.5, "hatch.linewidth": 0.5,
    "axes.titlelocation": "left",
})

RUNS = os.environ.get("RUNS", "runs")
OUT = os.environ.get("OUT", "blog/figures")
MODELS = [("Opus 5.5", "main"), ("Sonnet 5.5", "sonnet/main"), ("Haiku 5.5", "haiku/main")]
METRICS = [("tok", "トークンコスト（ドル）", "トークン"), ("time", "時間コスト（分）", "時間")]
COL = {1: "#D55E00", 0: "#0072B2"}          # T: vermilion, C: blue (Okabe-Ito)
LS = {1: "-", 0: (0, (3, 1.5))}              # T solid, C dashed: not by colour alone
NAME = {1: "T群（TDD を指示）", 0: "C群（指示なし）"}
CENS = {1: dict(marker="x"), 0: dict(marker="o", mfc="none")}  # censored: × for T, ○ for C
L2 = math.log(2)
LOGK_MEAN = 2.994                            # centring of log k in the primary model
MILESTONES = [19, 28, 32, 41, 42, 43]
STAGE_TICKS = [1, 2, 4, 8, 16, 43]
SESOI_GAMMA = math.log(1.2)
INK = "0.15"
LETTERS = "abcdefghijkl"


def tsv(path):
    with open(path) as f:
        return list(csv.DictReader(f, delimiter="\t"))


def scale(metric, v):
    return v / 60 if metric == "time" else v


def save(fig, name):
    fig.savefig(f"{OUT}/{name}.png", dpi=200, bbox_inches="tight", pad_inches=0.02)
    fig.savefig(f"{OUT}/{name}.pdf", bbox_inches="tight", pad_inches=0.02)
    plt.close(fig)


def decimal(v, _=None):
    """Tick label in plain decimals (0.1, 1, 10), never 10^{-1}."""
    s = f"{v:.4f}".rstrip("0").rstrip(".")
    return s


def log_axis(ax, which, ticks=None):
    axis = ax.xaxis if which == "x" else ax.yaxis
    (ax.set_xscale if which == "x" else ax.set_yscale)("log")
    axis.set_major_locator(FixedLocator(ticks) if ticks else LogLocator(base=10))
    axis.set_major_formatter(FuncFormatter(decimal))
    axis.set_minor_locator(NullLocator())


def direction_note(ax, left, right, y):
    """'<- left | right ->' under a ratio axis, with the bar at ratio 1."""
    tr = matplotlib.transforms.blended_transform_factory(ax.transData, ax.transAxes)
    kw = dict(transform=tr, va="top", fontsize=6.5, color="0.3")
    ax.text(1, y, "｜", ha="center", **kw)
    ax.text(1, y, f"{left}　 ", ha="right", **kw)
    ax.text(1, y, f" 　{right}", ha="left", **kw)


def load_costs():
    data = {}
    for model, d in MODELS:
        for r in tsv(f"{RUNS}/{d}/cost.tsv"):
            if r["metric"] not in ("tok", "time") or r["cost"] in ("", "NA"):
                continue
            data.setdefault((model, r["metric"]), []).append(r)
    return data


def censored(data, model):
    """(trial, stage) censored on either metric: a session stopped by one cap
    leaves both metrics as lower bounds."""
    return {(r["trial"], int(r["stage"])) for met, _, _ in METRICS
            for r in data[(model, met)] if r["cens"] == "1"}


def per_trial(rows):
    trials = defaultdict(list)
    for r in rows:
        trials[(r["trial"], int(r["group"]))].append(r)
    for v in trials.values():
        v.sort(key=lambda r: int(r["stage"]))
    return trials


def panel_title(ax, i, text, **kw):
    ax.set_title(f"({LETTERS[i]}) {text}", loc="left", **kw)


def group_handles(marker=None):
    if marker:
        return [plt.Line2D([], [], color=COL[g], marker=marker[g], ls="", ms=4, label=NAME[g]) for g in (1, 0)]
    return [plt.Line2D([], [], color=COL[g], lw=1.6, ls=LS[g], label=NAME[g]) for g in (1, 0)]


def stage_axis(ax, lo=0.85, hi=50):
    log_axis(ax, "x", STAGE_TICKS)
    ax.set_xlim(lo, hi)
    ax.axvspan(lo, 3.5, color="0.9", zorder=0, lw=0)
    for k in MILESTONES:
        ax.axvline(k, color="0.55", lw=0.5, ls=(0, (1, 1.5)), zorder=0.5)


# --------------------------------------------------------------------------
# Figure: the experiment flow and the stage layout


class Boxes:
    """Boxes sized to their text: draw the text first, measure it, then draw
    the frame, so that nothing spills out at any font size."""

    def __init__(self, fig, ax):
        self.fig, self.ax, self.ext = fig, ax, {}

    def _data_bbox(self, artists):
        r = self.fig.canvas.get_renderer()
        inv = self.ax.transData.inverted()
        bbs = [inv.transform(a.get_window_extent(r)) for a in artists]
        return (min(b[0][0] for b in bbs), min(b[0][1] for b in bbs),
                max(b[1][0] for b in bbs), max(b[1][1] for b in bbs))

    def add(self, key, x, y, title, body="", ls="-", padx=1.6, pady=1.8, left=None, right=None):
        """Centre the box on (x, y), or put its left edge at `left`."""
        ax = self.ax
        arts = [ax.text(x, y, title, ha="center", va="bottom" if body else "center", fontsize=7,
                        weight="bold", color=INK)]
        if body:
            arts.append(ax.text(x, y - 0.6, body, ha="center", va="top", fontsize=6.5, color=INK,
                                linespacing=1.35))
        x0, y0, x1, y1 = self._data_bbox(arts)
        dy = y - (y0 + y1) / 2                      # centre the block on y
        dx = 0 if left is None else left + padx - x0
        if right is not None:
            dx = right - padx - x1
        for t in arts:
            px, py = t.get_position()
            t.set_position((px + dx, py + dy))
        x0, x1, y0, y1 = x0 + dx, x1 + dx, y0 + dy, y1 + dy
        x0, y0, x1, y1 = x0 - padx, y0 - pady, x1 + padx, y1 + pady
        ax.add_patch(FancyBboxPatch((x0, y0), x1 - x0, y1 - y0, boxstyle="round,pad=0,rounding_size=1.0",
                                    fc="white", ec=INK, lw=0.7, ls=ls, zorder=1))
        for t in arts:
            t.set_zorder(2)
        self.ext[key] = (x0, y0, x1, y1)

    def l(self, k, f=0.5):
        x0, y0, x1, y1 = self.ext[k]
        return (x0, y0 + f * (y1 - y0))

    def r(self, k, f=0.5):
        x0, y0, x1, y1 = self.ext[k]
        return (x1, y0 + f * (y1 - y0))

    def t(self, k, f=0.5):
        x0, y0, x1, y1 = self.ext[k]
        return (x0 + f * (x1 - x0), y1)

    def b(self, k, f=0.5):
        x0, y0, x1, y1 = self.ext[k]
        return (x0 + f * (x1 - x0), y0)


def arrow(ax, pts, ls="-", label=None, lpos=None, lha="center"):
    xs, ys = zip(*pts)
    if len(pts) > 2:
        ax.plot(xs[:-1], ys[:-1], color=INK, lw=0.8, ls=ls, solid_capstyle="butt", dash_capstyle="butt")
    ax.annotate("", xy=pts[-1], xytext=pts[-2],
                arrowprops=dict(arrowstyle="-|>", color=INK, lw=0.8, ls=ls, mutation_scale=7,
                                shrinkA=0, shrinkB=0))
    if label:
        ax.text(*lpos, label, ha=lha, va="center", fontsize=6.5, color=INK)


def fig_design():
    fig = plt.figure(figsize=(7.0, 4.0))
    gs = fig.add_gridspec(2, 1, height_ratios=[2.9, 1], hspace=0.25, left=0.01, right=0.99, top=0.97, bottom=0.03)
    ax = fig.add_subplot(gs[0])
    ax.set_xlim(0, 100)
    ax.set_ylim(0, 60)
    ax.axis("off")
    panel_title(ax, 0, "1 段階の流れ（段階 k = 1, …, 43 について繰り返す）")
    fig.canvas.draw()
    B = Boxes(fig, ax)
    Y = 33
    B.add("send", 0, Y, "依頼文を送る", "段階 k の依頼文を送信\nT群のみ作業ディレクトリに\nCLAUDE.md を置く", left=0.3)
    B.add("turn", 0, Y, "被験エージェントの\nターン", left=B.ext["send"][2] + 4)
    B.add("grade", 0, Y, "ハーネスの採点", "標本を抽出して parse を呼び、\nオラクルから決めた要求と比べる\n（通常 100 件、節目 400 件）",
          left=B.ext["turn"][2] + 4)
    gx1 = B.ext["grade"][2]
    dw, dh = 11, 15
    dx = gx1 + 3 + dw / 2
    B.add("next", dx, 53, "合格", "段階 k+1 へ\n（k = 43 なら完走）")
    B.add("back", B.t("grade")[0], 9, "反例を差し戻す",
          "不一致の入力から無作為に 1 件を選び、縮小して返す\n（段階 42 のみ最大 20 件をまとめて返す）")
    B.add("ask", B.t("turn")[0], 53, "介入", "ツール実行が 60 秒を超えたらターンを中断し、\n「今何を待っていますか？」と送る")
    B.add("cap", B.t("send")[0], 9, "打ち切り", "トークンか時間が\n段階のコスト上限に達したら\nセッションを終える",
          ls=(0, (3, 1.5)))
    # decision diamond between the grading and the next stage
    ax.add_patch(Polygon([(dx - dw / 2, Y), (dx, Y + dh / 2), (dx + dw / 2, Y), (dx, Y - dh / 2)],
                         closed=True, fc="white", ec=INK, lw=0.7))
    ax.text(dx, Y, "全件が\n要求と\n一致？", ha="center", va="center", fontsize=6.5, color=INK, linespacing=1.2)
    arrow(ax, [B.r("send"), B.l("turn")])
    arrow(ax, [B.r("turn"), B.l("grade")])
    arrow(ax, [B.r("grade"), (dx - dw / 2, Y)])
    arrow(ax, [(dx, Y + dh / 2), (dx, B.b("next")[1])], label="はい", lpos=(dx + 1.2, (Y + dh / 2 + B.b("next")[1]) / 2),
          lha="left")
    by = B.l("back")[1]
    arrow(ax, [(dx, Y - dh / 2), (dx, by), B.r("back")], label="いいえ", lpos=(dx + 1.2, (Y - dh / 2 + by) / 2),
          lha="left")
    tx = B.b("turn")[0]
    arrow(ax, [B.l("back"), (tx, by), B.b("turn")], label="再びターン", lpos=(tx + 1.2, (B.b("turn")[1] + by) / 2),
          lha="left")
    arrow(ax, [B.t("turn", 0.3), (B.t("turn", 0.3)[0], B.ext["ask"][1])])
    arrow(ax, [(B.t("turn", 0.7)[0], B.ext["ask"][1]), B.t("turn", 0.7)])
    sx = B.b("send")[0]
    arrow(ax, [B.b("send"), B.t("cap")], ls=(0, (3, 1.5)))
    ax.text(sx + 1.2, (B.b("send")[1] + B.t("cap")[1]) / 2, "段階のどこでも", ha="left", va="center",
            fontsize=6.5, color=INK)

    bx = fig.add_subplot(gs[1])
    eras = [("JSDoc", 1, 19, "0.93"), ("Closure Compiler", 20, 28, "0.80"), ("JSDuck", 29, 32, "0.66"),
            ("TypeScript", 33, 41, "0.52"), ("仕様変更", 42, 43, "0.30")]
    for name, a, b, c in eras:
        bx.add_patch(Rectangle((a - 0.5, 0), b - a + 1, 1.3, fc=c, ec="white", lw=1.0))
        if name != "仕様変更":
            bx.text((a + b) / 2, 0.65, f"{name}\n{a}–{b}", ha="center", va="center", fontsize=6.5, color=INK,
                    linespacing=1.25)
    bx.text(42.5, 0.65, "仕様\n変更", ha="center", va="center", fontsize=5.5, color="white", linespacing=1.1)
    bx.add_patch(Rectangle((0.5, 0), 3, 1.3, fc="none", ec=INK, lw=0, hatch="/////"))
    bx.plot(MILESTONES, [1.58] * len(MILESTONES), "v", color=INK, ms=4, ls="", clip_on=False)
    bx.text(43.5, -1.05, "段階 42：モードの導入（parse の第 2 引数）\n段階 43：段階 31 で加えた / による和型の削除",
            ha="right", va="top", fontsize=6.5, color=INK, linespacing=1.35)
    bx.set_xlim(0.5, 43.5)
    bx.set_ylim(-2.3, 1.8)
    bx.set_xticks([1, 4, 10, 19, 28, 32, 41, 43])
    bx.set_xticks(range(1, 44), minor=True)
    bx.set_yticks([])
    bx.spines["left"].set_visible(False)
    bx.spines["bottom"].set_position(("data", 0))
    bx.spines["bottom"].set_color("0.5")
    bx.tick_params(axis="x", which="major", length=3, pad=1.5)
    bx.tick_params(axis="x", which="minor", length=1.5)
    bx.set_xlabel("段階の番号", labelpad=1)
    bx.xaxis.set_label_coords(0.5, 0.17)
    panel_title(bx, 1, "段階の構成", pad=12)
    handles = [plt.Line2D([], [], marker="v", ls="", color=INK, ms=4, label="節目（全範囲から 400 件で採点）"),
               Rectangle((0, 0), 1, 1, fc="white", ec=INK, lw=0.4, hatch="/////", label="解析から除いた段階 1–3")]
    bx.legend(handles=handles, loc="lower right", bbox_to_anchor=(1.0, 1.0), ncol=2, frameon=False,
              handlelength=1.4, borderaxespad=0.2, columnspacing=1.5)
    save(fig, "fig-design")


# --------------------------------------------------------------------------
# Figure 1: stage costs


def cost_legend(fig, extra, y=1.0, ncol=4):
    thin = plt.Line2D([], [], color="0.4", lw=0.5, label="細線：1 試行")
    thick = plt.Line2D([], [], color="0.4", lw=1.6, label="太線：群の中央値")
    handles = group_handles() + [thin, thick] + extra
    fig.legend(handles=handles, loc="lower center", ncol=ncol, frameon=False, bbox_to_anchor=(0.5, y),
               handlelength=2.2, columnspacing=1.4)


def fig_stage_cost(data):
    fig, axes = plt.subplots(2, 3, figsize=(7.0, 4.4), sharex=True)
    for j, (model, _) in enumerate(MODELS):
        cens = censored(data, model)
        for i, (metric, label, short) in enumerate(METRICS):
            ax = axes[i][j]
            stage_axis(ax)
            trials = per_trial(data[(model, metric)])
            for (trial, g), rs in trials.items():
                xs = [int(r["stage"]) for r in rs]
                ys = [scale(metric, float(r["cost"])) for r in rs]
                ax.plot(xs, ys, color=COL[g], lw=0.45, alpha=0.3, ls=LS[g])
            for g in (0, 1):
                by = defaultdict(list)
                for (trial, gg), rs in trials.items():
                    if gg == g:
                        for r in rs:
                            by[int(r["stage"])].append(scale(metric, float(r["cost"])))
                ks = sorted(by)
                ax.plot(ks, [st.median(by[k]) for k in ks], color=COL[g], lw=1.6, ls=LS[g])
            # censored stages, T slightly left and C slightly right so that the
            # crosses at the same cap do not hide each other
            for (trial, g), rs in trials.items():
                for r in rs:
                    if (trial, int(r["stage"])) in cens:
                        k = int(r["stage"]) * (0.955 if g == 1 else 1.045)
                        ax.plot(k, scale(metric, float(r["cost"])), ls="", color=COL[g], ms=4.5, mew=1.1, zorder=5, **CENS[g])
            log_axis(ax, "y")
            panel_title(ax, i * 3 + j, f"{model}・{short}")
            if j == 0:
                ax.set_ylabel(f"段階内の{label}")
            if i == 1:
                ax.set_xlabel("段階の番号")
    extra = [Rectangle((0, 0), 1, 1, color="0.9", label="灰色の帯：解析から除いた段階 1–3"),
             plt.Line2D([], [], color="0.55", lw=0.6, ls=(0, (1, 1.5)), label="点線：節目の段階"),
             plt.Line2D([], [], color="0.3", ls="", ms=4.5, mew=1.1, **CENS[1], label="×／○：打ち切られた T群／C群の段階（値は下限）")]
    fig.tight_layout(rect=(0, 0, 1, 0.9), h_pad=1.0)
    cost_legend(fig, extra, y=0.9)
    save(fig, "fig-stage-cost")


# --------------------------------------------------------------------------
# Figure 2: cumulative costs


def fig_cumulative(data):
    fig, axes = plt.subplots(2, 3, figsize=(7.0, 4.4), sharex=True)
    for j, (model, _) in enumerate(MODELS):
        cens = censored(data, model)
        for i, (metric, label, short) in enumerate(METRICS):
            ax = axes[i][j]
            ax.axvspan(41.5, 43.5, fc="0.93", ec="0.6", lw=0, hatch="////", zorder=0)
            trials = per_trial(data[(model, metric)])
            by = {0: defaultdict(list), 1: defaultdict(list)}
            for (trial, g), rs in trials.items():
                xs, ys, acc = [], [], 0.0
                for r in rs:
                    acc += scale(metric, float(r["cost"]))
                    xs.append(int(r["stage"]))
                    ys.append(acc)
                    by[g][int(r["stage"])].append(acc)
                ax.plot(xs, ys, color=COL[g], lw=0.45, alpha=0.35, ls=LS[g])
                if (trial, xs[-1]) in cens:
                    ax.plot(xs[-1] + (-0.35 if g == 1 else 0.35), ys[-1], ls="", color=COL[g], ms=4.5, mew=1.1, **CENS[g],
                            zorder=5)
            for g in (0, 1):
                ks = sorted(by[g])
                ax.plot(ks, [st.median(by[g][k]) for k in ks], color=COL[g], lw=1.6, ls=LS[g])
            ax.set_xticks([1, 10, 20, 30, 43])
            ax.set_xlim(0, 44)
            ax.set_ylim(bottom=0)
            panel_title(ax, i * 3 + j, f"{model}・{short}")
            if j == 0:
                ax.set_ylabel(f"累積の{label}")
            if i == 1:
                ax.set_xlabel("段階の番号")
    extra = [Rectangle((0, 0), 1, 1, fc="0.93", ec="0.6", lw=0, hatch="////", label="網掛け：仕様変更の段階 42–43"),
             plt.Line2D([], [], color="0.3", ls="", ms=4.5, mew=1.1, **CENS[1], label="×／○：打ち切られた T群／C群の試行の終点（段階 42）")]
    fig.tight_layout(rect=(0, 0, 1, 0.9), h_pad=1.0)
    cost_legend(fig, extra, y=0.9)
    save(fig, "fig-cumulative")


# --------------------------------------------------------------------------
# Figure 3: forest plot of the primary estimates


def load_primary():
    prim = {}
    for model, d in MODELS:
        for r in tsv(f"{RUNS}/{d}/primary/primary.tsv"):
            prim[(model, r["metric"], r["param"])] = r
    return prim


def fig_forest():
    prim = load_primary()
    panels = [("gamma", "水準の差", "水準の差 $e^{\\gamma}$（T/C の比）", SESOI_GAMMA,
               [0.7, 0.8, 1, 1.2, 1.4, 1.7], ("← T群が低い", "T群が高い →")),
              ("delta", "伸び方の差", "伸び方の差 $2^{\\delta}$（段階数 2 倍あたりの比の変化）", 0.077,
               [0.85, 0.9, 1, 1.1, 1.2, 1.3], ("← T群の伸びが緩い", "T群の伸びが急 →"))]
    fig, axes = plt.subplots(1, 2, figsize=(7.0, 2.6), sharey=True)
    mark = {"tok": "o", "time": "s"}
    off = {"tok": 0.17, "time": -0.17}
    ypos = {model: 2 - k for k, (model, _) in enumerate(MODELS)}
    for n, (ax, (param, short, label, sesoi, ticks, sides)) in enumerate(zip(axes, panels)):
        f = (lambda x: math.exp(x * L2)) if param == "delta" else math.exp
        ax.axvspan(f(-sesoi), f(sesoi), color="0.9", zorder=0, lw=0)
        ax.axvline(1, color="0.4", lw=0.7)
        for model, _ in MODELS:
            for met in ("tok", "time"):
                r = prim[(model, met, param)]
                y = ypos[model] + off[met]
                e, lo, hi = f(float(r["estimate"])), f(float(r["lo"])), f(float(r["hi"]))
                ax.plot([lo, hi], [y, y], color=INK, lw=1.1)
                rej = r["rejected"] == "TRUE"
                ax.plot(e, y, mark[met], ms=5, color=INK, mfc=INK if rej else "white", mew=1.1)
        for y in (0.5, 1.5):
            ax.axhline(y, color="0.8", lw=0.5)
        log_axis(ax, "x", ticks)
        ax.set_xlim(ticks[0] * 0.97, ticks[-1] * 1.03)
        ax.set_xlabel(label)
        direction_note(ax, sides[0], sides[1], -0.38)
        panel_title(ax, n, short)
        ax.set_ylim(-0.5, 2.5)
        ax.set_yticks([ypos[m] for m, _ in MODELS])
        ax.set_yticklabels([m for m, _ in MODELS])
        ax.tick_params(axis="y", length=0)
    handles = [plt.Line2D([], [], marker="o", ls="", color=INK, mfc="white", ms=5, label="トークン"),
               plt.Line2D([], [], marker="s", ls="", color=INK, mfc="white", ms=5, label="時間"),
               plt.Line2D([], [], color=INK, lw=1.1, label="横線：95% 信頼区間"),
               plt.Line2D([], [], marker="o", ls="", color=INK, mfc=INK, ms=5, label="塗りつぶし：Holm 法で棄却"),
               plt.Line2D([], [], marker="o", ls="", color=INK, mfc="white", ms=5, label="白抜き：棄却せず"),
               Rectangle((0, 0), 1, 1, color="0.9", label="灰色の帯：SESOI の範囲")]
    fig.tight_layout(rect=(0, 0, 1, 0.86), w_pad=2)
    fig.legend(handles=handles, loc="lower center", ncol=6, frameon=False, bbox_to_anchor=(0.5, 0.86),
               handlelength=1.4, columnspacing=1.0, handletextpad=0.4)
    save(fig, "fig-forest")


# --------------------------------------------------------------------------
# Figure 4: code structure ratios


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
    fig, ax = plt.subplots(figsize=(3.35, 3.3))
    ax.axvline(1, color="0.4", lw=0.7)
    n = len(metrics)
    for i, (key, label) in enumerate(metrics):
        for k, (model, _) in enumerate(MODELS):
            r = summ[(model, key)]
            y = n - 1 - i + (1 - k) * 0.27
            e, lo, hi = math.exp(float(r["median"])), math.exp(float(r["lo"])), math.exp(float(r["hi"]))
            ax.plot([lo, hi], [y, y], color="0.3", lw=0.9)
            ax.plot(e, y, marks[model], ms=4, color=INK, mfc="white", mew=0.9, label=model if i == 0 else None)
        if i:
            ax.axhline(n - i - 0.5, color="0.8", lw=0.5)
    log_axis(ax, "x", [0.1, 0.2, 0.5, 1, 2, 3])
    ax.set_xlim(0.06, 3.6)
    ax.set_ylim(-0.5, n - 0.5)
    ax.set_yticks(range(n))
    ax.set_yticklabels([m[1] for m in reversed(metrics)])
    ax.tick_params(axis="y", length=0)
    ax.set_xlabel("最終段階の T/C 比（印は組ごとの比の中央値）")
    direction_note(ax, "← T群が小さい", "大きい →", -0.17)
    handles, _ = ax.get_legend_handles_labels()
    handles.append(plt.Line2D([], [], color="0.3", lw=0.9, label="横線：95% 信頼区間"))
    ax.legend(handles=handles, loc="lower center", bbox_to_anchor=(0.5, 1.0), ncol=2, frameon=False,
              handletextpad=0.3, columnspacing=1.2, borderaxespad=0.3)
    fig.tight_layout()
    save(fig, "fig-structure")


# --------------------------------------------------------------------------
# Figure 5: quality against cost


def boot_ci(v, rng, n=2000):
    """Percentile bootstrap 95% interval of the mean."""
    ms = sorted(st.mean(rng.choices(v, k=len(v))) for _ in range(n))
    return ms[int(0.025 * n)], ms[int(0.975 * n) - 1]


def fig_quality_cost(data):
    """Mean mismatch rate at the end of each stage, by group, with 95% intervals.
    About 900 points per panel overlap too much to tell the groups apart in a
    scatter plot, so each stage is summarised; the groups differ by symbol."""
    rng = random.Random(20261206)
    mk = {1: "x", 0: "o"}
    fig, axes = plt.subplots(1, 3, figsize=(7.0, 2.4), sharey=True)
    for j, (model, _) in enumerate(MODELS):
        ax = axes[j]
        for g, off in ((1, -0.2), (0, 0.2)):
            by = defaultdict(list)
            for r in data[(model, "tok")]:
                if int(r["group"]) == g and r["q"] not in ("", "NA") and int(r["stage"]) >= 4:
                    by[int(r["stage"])].append(100 * float(r["q"]))
            ks = sorted(by)
            ms = [st.mean(by[k]) for k in ks]
            ci = [boot_ci(by[k], rng) for k in ks]
            ax.errorbar([k + off for k in ks], ms, yerr=[[m - lo for m, (lo, _) in zip(ms, ci)],
                                                         [hi - m for m, (_, hi) in zip(ms, ci)]],
                        fmt=mk[g], ms=3.5, mfc="none", color=INK, ecolor="0.45", elinewidth=0.6, mew=0.7)
        panel_title(ax, j, model)
        ax.set_xlabel("段階の番号")
        if j == 0:
            ax.set_ylabel("段階の終わりの不一致率の平均（%）")
    handles = [plt.Line2D([], [], color=INK, marker=mk[g], mfc="none", ls="", ms=4.5, mew=0.8,
                          label=f"{NAME[g]}：{'×' if g else '○'}") for g in (1, 0)]
    handles.append(plt.Line2D([], [], color="0.45", lw=0.6, label="縦線：95% 信頼区間"))
    fig.tight_layout(rect=(0, 0, 1, 0.86))
    fig.legend(handles=handles, loc="lower center", ncol=3, frameon=False, bbox_to_anchor=(0.5, 0.86))
    save(fig, "fig-quality-cost")


# --------------------------------------------------------------------------
# Figure: per-stage T/C ratios against the fitted primary model


def fig_ratio(data):
    prim = load_primary()
    fig, axes = plt.subplots(2, 3, figsize=(7.0, 4.3), sharex=True, sharey=True)
    ks_fit = [4 + 0.25 * t for t in range(157)]
    for j, (model, _) in enumerate(MODELS):
        cens = censored(data, model)
        for i, (metric, label, short) in enumerate(METRICS):
            ax = axes[i][j]
            cost = {}
            for r in data[(model, metric)]:
                k = int(r["stage"])
                if k >= 4 and (r["trial"], k) not in cens:
                    cost[(r["pair"], int(r["group"]), k)] = float(r["cost"])
            by = defaultdict(list)
            for (pair, g, k), v in cost.items():
                if g == 1 and (pair, 0, k) in cost:
                    by[k].append(v / cost[(pair, 0, k)])
            ks = sorted(by)
            med = {k: st.median(by[k]) for k in ks}
            ax.axhspan(1 / 1.2, 1.2, color="0.9", zorder=0, lw=0)
            ax.axhline(1, color="0.4", lw=0.7, ls=(0, (4, 2)))
            reg = [k for k in ks if k not in MILESTONES]
            mil = [k for k in ks if k in MILESTONES]
            ax.plot(reg, [med[k] for k in reg], "o", ms=3, color=INK, mfc=INK, mew=0.6)
            ax.plot(mil, [med[k] for k in mil], "o", ms=3.5, color=INK, mfc="white", mew=0.8)
            g_, d_ = float(prim[(model, metric, "gamma")]["estimate"]), float(prim[(model, metric, "delta")]["estimate"])
            ax.plot(ks_fit, [math.exp(g_ + d_ * (math.log(k) - LOGK_MEAN)) for k in ks_fit], color=INK, lw=1.3)
            rej = [p for p, s in (("gamma", "*"), ("delta", "†"))
                   if prim[(model, metric, p)]["rejected"] == "TRUE"]
            tag = "".join({"gamma": " *", "delta": " †"}[p] for p in rej)
            panel_title(ax, i * 3 + j, f"{model}・{short}{tag}")
            log_axis(ax, "x", [4, 8, 16, 32, 43])
            log_axis(ax, "y", [0.25, 0.5, 1, 2, 4])
            ax.set_xlim(3.7, 47)
            ax.set_ylim(0.15, 5.5)
            if j == 0:
                ax.set_ylabel(f"段階内の{short}コストの T/C 比")
            if i == 1:
                ax.set_xlabel("段階の番号")
    handles = [plt.Line2D([], [], marker="o", ls="", color=INK, mfc=INK, ms=3, label="組ごとの T/C 比の段階別中央値"),
               plt.Line2D([], [], marker="o", ls="", color=INK, mfc="white", ms=3.5, label="同（節目の段階）"),
               plt.Line2D([], [], color=INK, lw=1.3, label="実線：主要モデルの当てはめ $e^{\\hat\\gamma+\\hat\\delta\\ell_k}$"),
               plt.Line2D([], [], color="0.4", lw=0.7, ls=(0, (4, 2)), label="破線：比 1"),
               Rectangle((0, 0), 1, 1, color="0.9", label="灰色の帯：SESOI（0.83–1.20）"),
               plt.Line2D([], [], ls="", label="*：水準の差を棄却　†：伸び方の差を棄却（Holm 法）")]
    fig.tight_layout(rect=(0, 0, 1, 0.9), h_pad=1.0)
    fig.legend(handles=handles, loc="lower center", ncol=3, frameon=False, bbox_to_anchor=(0.5, 0.9),
               handlelength=1.8, columnspacing=1.4)
    save(fig, "fig-ratio")


if __name__ == "__main__":
    data = load_costs()
    fig_design()
    fig_stage_cost(data)
    fig_cumulative(data)
    fig_forest()
    fig_structure()
    fig_quality_cost(data)
    fig_ratio(data)
