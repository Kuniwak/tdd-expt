"""Convert blog/REPORT.md into an ipsj.cls LaTeX document.

Usage: python3 convert.py <REPORT.md> <out.tex>

Pandoc (run through Docker by build.sh) converts the prose; this script
takes the title, the abstract and the pipe tables out first, so the
tables become floating tabulars that work in two columns.
"""
import re
import subprocess
import sys

PANDOC = ["docker", "run", "--rm", "-i", "pandoc/core:3.5",
          "-f", "markdown", "-t", "latex", "--wrap=preserve"]

# Captions for the tables, in the order they appear in REPORT.md.
CAPTIONS = [
    "主要仮説の検定結果（モデルごと）",
    "段階 43 までの累積コストの比（T/C，探索的指標）",
    "性能順位に対する効果量の傾き",
    "最終段階の本体コードの過剰適合の分類（試行数）",
]
HEADER = "自然言語によるエージェント開発においてテスト駆動開発の指示が及ぼす効果"


def pandoc(md, *extra):
    r = subprocess.run(PANDOC + list(extra), input=md.encode(), capture_output=True, check=True)
    return r.stdout.decode()


def split_report(md):
    lines = md.split("\n")
    assert lines[0].startswith("# ")
    title = lines[0][2:].strip()
    i = lines.index("## 概要")
    j = next(k for k in range(i + 1, len(lines)) if lines[k].startswith("## "))
    abstract = "\n".join(lines[i + 1:j]).strip()
    body = lines[j:]
    return title, abstract, body


def take_tables(body):
    out, tables, k = [], [], 0
    while k < len(body):
        if body[k].startswith("|"):
            rows = []
            while k < len(body) and body[k].startswith("|"):
                rows.append(body[k])
                k += 1
            cells = [[c.strip() for c in r.strip().strip("|").split("|")] for r in rows]
            cells = [r for r in cells if not all(re.fullmatch(r":?-{3,}:?", c) for c in r)]
            tables.append(cells)
            out += ["", f"TABLEPLACEHOLDER{len(tables)}", ""]
        else:
            out.append(body[k])
            k += 1
    return out, tables


# Figures that fit in one column; the others span both columns.
NARROW = {"fig-structure"}


def take_figures(body):
    """Replace each image line `![図 N：caption](figures/x.png)` with a placeholder."""
    out, figs = [], []
    for line in body:
        m = re.fullmatch(r"!\[(?:図 \d+：)?(.*)\]\(figures/([\w-]+)\.png\)", line.strip())
        if m:
            figs.append((m.group(1), m.group(2)))
            out.append(f"FIGUREPLACEHOLDER{len(figs)}")
        else:
            out.append(line)
    return out, figs


def figure_latex(caption, name):
    env, width = ("figure", "\\columnwidth") if name in NARROW else ("figure*", "\\textwidth")
    return (f"\\begin{{{env}}}[tb]\n\\centering\n\\includegraphics[width={width}]{{figures/{name}.pdf}}\n"
            f"\\caption{{{caption}}}\n\\label{{fig:{name}}}\n\\end{{{env}}}")


def headings(body):
    out = []
    for line in body:
        m = re.match(r"(#{2,4}) (?:\d+(?:\.\d+)*\.? )?(.*)$", line)
        if m:
            numbered = re.match(r"#{2,4} \d", line) is not None
            text = m.group(2) + ("" if numbered else " {-}")
            line = m.group(1) + " " + text
        out.append(line)
    return out


def cells_to_latex(tables):
    sep = "CELLSEPARATOR"
    flat = [c for t in tables for r in t for c in r]
    md = f"\n\n{sep}\n\n".join(c if c else "~" for c in flat)
    parts = [p.strip() for p in pandoc(md).split(sep)]
    assert len(parts) == len(flat), (len(parts), len(flat))
    it = iter(parts)
    return [[[("" if p == "\\textasciitilde{}" or p == "~" else p) for p in (next(it) for _ in r)] for r in t] for t in tables]


def table_latex(n, rows):
    ncol = len(rows[0])
    env = "table*"  # full width: the tables do not fit in one column
    spec = "l" * ncol
    head = " & ".join(rows[0]) + " \\\\"
    body = "\n".join(" & ".join(r) + " \\\\" for r in rows[1:])
    return (f"\\begin{{{env}}}[tb]\n\\caption{{{CAPTIONS[n - 1]}}}\n\\label{{tab:{n}}}\n\\centering\\footnotesize\n"
            f"\\begin{{tabular}}{{{spec}}}\n\\hline\n{head}\n\\hline\n{body}\n\\hline\n\\end{{tabular}}\n\\end{{{env}}}")


def break_displays(tex):
    """Break a long display equation at the top-level '+' nearest its middle."""
    def one(m):
        eq = m.group(1).strip()
        if len(eq) < 90:
            return m.group(0)
        depth, cands = 0, []
        for i, ch in enumerate(eq):
            depth += ch == "{"
            depth -= ch == "}"
            if ch == "+" and depth == 0:
                cands.append(i)
        if not cands:
            return m.group(0)
        i = min(cands, key=lambda k: abs(k - len(eq) / 2))
        return "\\begin{multline*}\n" + eq[:i] + "\\\\\n" + eq[i:] + "\n\\end{multline*}"
    return re.sub(r"\\\[(.*?)\\\]", one, tex, flags=re.S)


def fix_chars(tex):
    rep = {
        "−": "\\ensuremath{-}", "–": "--", "⁺": "\\ensuremath{^{+}}", "⁻": "\\ensuremath{^{-}}",
        "≥": "\\ensuremath{\\geq}", "≤": "\\ensuremath{\\leq}", "č": "\\v{c}",
    }
    for a, b in rep.items():
        tex = tex.replace(a, b)
    return tex


def main(src, dst):
    md = open(src, encoding="utf-8").read()
    title, abstract, body = split_report(md)
    body, tables = take_tables(body)
    body, figs = take_figures(body)
    body = headings(body)
    body = [re.sub(r"(?<!<)(https?://[^\s）)]+)", r"<\1>", l) for l in body]
    body_tex = pandoc("\n".join(body), "--shift-heading-level-by=-1")
    cells = cells_to_latex(tables)
    for n, rows in enumerate(cells, 1):
        body_tex = body_tex.replace(f"TABLEPLACEHOLDER{n}", table_latex(n, rows))
    for n, (caption, name) in enumerate(figs, 1):
        cap = pandoc(caption).strip()
        body_tex = body_tex.replace(f"FIGUREPLACEHOLDER{n}", figure_latex(cap, name))
    abstract_tex = pandoc(abstract).strip()
    title_tex = pandoc(title).strip()
    tex = PREAMBLE.replace("@HEADER@", HEADER) + f"""
\\begin{{document}}
\\title{{{title_tex}}}
\\begin{{abstract}}
{abstract_tex}
\\end{{abstract}}
\\maketitle

{body_tex}
\\end{{document}}
"""
    open(dst, "w", encoding="utf-8").write(fix_chars(break_displays(tex)))


PREAMBLE = r"""\documentclass[submit]{ipsj}
\usepackage{amsmath,amssymb}
\usepackage[dvipdfmx]{graphicx}
\usepackage{url}
\providecommand{\tightlist}{\setlength{\itemsep}{0pt}\setlength{\parskip}{0pt}}
% The class prints the society's name in the running heads and feet.
% This report is not published by the society, so the heads carry the
% title and the feet only the page number.
\makeatletter
\def\ps@IPSJTITLEheadings{\let\@mkboth\@gobbletwo
  \def\@oddhead{\hfil}\let\@evenhead\@oddhead
  \def\@oddfoot{\reset@font\hfil\thepage\hfil}\let\@evenfoot\@oddfoot}
\def\ps@headings{\let\@mkboth\@gobbletwo
  \def\@oddhead{\reset@font\small @HEADER@\hfil}\let\@evenhead\@oddhead
  \def\@oddfoot{\reset@font\hfil\thepage\hfil}\let\@evenfoot\@oddfoot}
% No received or accepted dates (this report was not refereed) and no
% English title block: the title block is the title and the abstract.
\def\authortitle{%
  {\jtitlefont{\@title}\par}%
  \vskip\Jreceivejabstsep
  \mbox{\box\@abstractbox}\par
  \vskip\JEhonbunsep}
\makeatother
\pagestyle{headings}
"""

if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
