import csv, math, os, html

R = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "runs")
OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "index.html")
MODELS = [("Opus 5.5", "main"), ("Sonnet 5.5", "sonnet/main"), ("Haiku 5.5", "haiku/main")]
L2 = math.log(2)


def tsv(path):
    with open(path) as f:
        return list(csv.DictReader(f, delimiter="\t"))


prim = {}
for name, d in MODELS:
    for r in tsv(f"{R}/{d}/primary/primary.tsv"):
        prim[(name, r["metric"], r["param"])] = r


def ratio(param, x):
    x = float(x)
    return math.exp(x * L2) if param == "delta" else math.exp(x)


def fmt(x, n=2):
    return f"{x:.{n}f}"


# ---------- forest chart ----------
def forest(param, lo_ax, hi_ax, band, ticks, title_id):
    W, rowh, top, left, right = 640, 34, 28, 150, 24
    rows = [(n, m) for n, _ in MODELS for m in ("tok", "time")]
    H = top + rowh * len(rows) + 52
    def X(v):
        return left + (math.log(v) - math.log(lo_ax)) / (math.log(hi_ax) - math.log(lo_ax)) * (W - left - right)
    s = [f'<svg viewBox="0 0 {W} {H}" role="img" aria-labelledby="{title_id}" class="chart">']
    s.append(f'<rect x="{X(band[0]):.1f}" y="{top-8}" width="{X(band[1])-X(band[0]):.1f}" height="{rowh*len(rows)+4}" class="band"/>')
    for t in ticks:
        s.append(f'<line x1="{X(t):.1f}" x2="{X(t):.1f}" y1="{top-8}" y2="{top+rowh*len(rows)-4}" class="{"one" if t==1 else "grid"}"/>')
        s.append(f'<text x="{X(t):.1f}" y="{top+rowh*len(rows)+12}" class="tick" text-anchor="middle">{t:g}</text>')
    for i, (n, m) in enumerate(rows):
        r = prim[(n, m, param)]
        y = top + rowh * i + rowh / 2 - 4
        if i % 2 == 0:
            s.append(f'<text x="8" y="{y+4:.1f}" class="model">{n}</text>')
        s.append(f'<text x="{left-10}" y="{y+4:.1f}" class="lab" text-anchor="end">{"トークン" if m=="tok" else "時間"}</text>')
        e, lo, hi = ratio(param, r["estimate"]), ratio(param, r["lo"]), ratio(param, r["hi"])
        rej = r["rejected"] == "TRUE"
        cls = "tok" if m == "tok" else "time"
        s.append(f'<line x1="{X(lo):.1f}" x2="{X(hi):.1f}" y1="{y:.1f}" y2="{y:.1f}" class="ci {cls}"/>')
        s.append(f'<circle cx="{X(e):.1f}" cy="{y:.1f}" r="6" class="pt {cls} {"rej" if rej else "norej"}"><title>{n} {m}: {fmt(e)} [{fmt(lo)}, {fmt(hi)}]</title></circle>')
        s.append(f'<text x="{W-right+2}" y="{y+4:.1f}" class="val" text-anchor="end">{fmt(e)}</text>' if False else "")
        if i % 2 == 1 and i < len(rows) - 1:
            yy = top + rowh * (i + 1) - 4
            s.append(f'<line x1="0" x2="{W}" y1="{yy}" y2="{yy}" class="sep"/>')
    axis = "TDD を指示した側 ÷ 指示しない側（比）" if param == "gamma" else "段階の番号が 2 倍になるごとに、比が何倍になるか"
    s.append(f'<text x="{(left+W-right)/2:.1f}" y="{H-8}" class="axis" text-anchor="middle">横軸：{axis}（目盛りは対数）</text>')
    s.append("</svg>")
    return "".join(s)


# ---------- primary table ----------
def primary_rows():
    out = []
    for n, _ in MODELS:
        for m in ("tok", "time"):
            for p in ("gamma", "delta"):
                r = prim[(n, m, p)]
                e, lo, hi = ratio(p, r["estimate"]), ratio(p, r["lo"]), ratio(p, r["hi"])
                rej = r["rejected"] == "TRUE"
                verdict = '<span class="chip yes">はっきり言える</span>' if rej else '<span class="chip no">差があるとは言えない</span>'
                out.append(
                    f"<tr><td>{n}</td><td>{'トークン' if m=='tok' else '時間'}</td><td>{'水準の差' if p=='gamma' else '伸び方の差'}</td>"
                    f"<td class='num'>{fmt(e)} 倍</td><td class='num'>{fmt(lo)}〜{fmt(hi)}</td><td class='num'>{float(r['p']):.3f}</td><td>{verdict}</td></tr>")
    return "\n".join(out)


chart_g = forest("gamma", 0.65, 1.8, (math.exp(-0.182), math.exp(0.182)), [0.7, 0.8, 0.9, 1, 1.2, 1.4, 1.6], "cg")
chart_d = forest("delta", 0.85, 1.3, (math.exp(-0.077 * L2), math.exp(0.077 * L2)), [0.85, 0.9, 0.95, 1, 1.05, 1.1, 1.2, 1.3], "cd")

tpl = open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "page.html")).read()
page = tpl.replace("{{PRIMARY_ROWS}}", primary_rows()).replace("{{CHART_G}}", chart_g).replace("{{CHART_D}}", chart_d)
open(OUT, "w").write(page)
print("wrote", OUT, len(page))
