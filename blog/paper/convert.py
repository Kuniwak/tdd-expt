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

HEADER = "コーディングエージェントを用いた自然言語によるソフトウェア開発においてテスト駆動開発の指示が及ぼす効果"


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
    """Take the pipe tables out. Each table has its caption on the line
    "表 N：..." just above it (with a blank line between)."""
    out, tables, caps, k = [], [], [], 0
    while k < len(body):
        if body[k].startswith("|"):
            j = len(out) - 1
            while j >= 0 and not out[j].strip():
                j -= 1
            m = re.fullmatch(r"表 \d+：(.*)", out[j].strip()) if j >= 0 else None
            assert m, f"table without a caption line: {body[k]}"
            caps.append(m.group(1))
            del out[j:]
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
    return out, tables, caps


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


def visible_len(cell):
    """Rough printed width of a LaTeX cell, in half-width characters."""
    t = re.sub(r"\\ensuremath\{([^}]*)\}", r"\1", cell)
    t = re.sub(r"\\[a-zA-Z]+\*?", "", t)
    t = re.sub(r"[{}\\$^_]", "", t)
    return sum(2 if ord(ch) > 0x2E7F else 1 for ch in t)


def table_latex(n, rows, caption):
    ncol = len(rows[0])
    env = "table*"  # full width: the tables do not fit in one column
    widths = [max(visible_len(r[c]) for r in rows) for c in range(ncol)]
    if sum(widths) <= 150:
        spec = "l" * ncol
        size = "\\footnotesize"
    else:
        # Too wide for one line per row: wrap the cells in paragraph columns
        # whose widths follow each column's (capped) longest cell.
        # Short columns keep their natural width; the others share the rest.
        short = [w <= 16 for w in widths]
        rest = 0.95 - sum(0.0080 * w + 0.016 for w, sh in zip(widths, short) if sh)
        capped = [min(w, 70) for w in widths]
        total = sum(c for c, sh in zip(capped, short) if not sh)
        nlong = short.count(False)
        spec = "".join("l" if sh else
                       f">{{\\raggedright\\arraybackslash}}p{{{(rest - 0.014 * nlong) * c / total:.3f}\\textwidth}}"
                       for c, sh in zip(capped, short))
        size = "\\scriptsize"
    head = " & ".join(rows[0]) + " \\\\"
    # A float cannot break across pages, so a long wrapped table is split
    # into parts that repeat the number, the head and the caption.
    body_rows = rows[1:]
    nparts = 1 if spec.startswith("l") and "p{" not in spec else max(1, -(-len(body_rows) // 12))
    per = -(-len(body_rows) // nparts)
    parts = []
    for i in range(nparts):
        chunk = body_rows[i * per:(i + 1) * per]
        body = "\n".join(" & ".join(r) + " \\\\" for r in chunk)
        cap = caption if i == 0 else f"{caption}（続き）"
        label = f"\\label{{tab:{n}}}\n" if i == 0 else ""
        again = "\\addtocounter{table}{-1}\n" if i > 0 else ""
        parts.append(f"\\begin{{{env}}}[tbp]\n{again}\\caption{{{cap}}}\n{label}\\centering{size}\n"
                     f"\\begin{{tabular}}{{{spec}}}\n\\hline\n{head}\n\\hline\n{body}\n\\hline\n\\end{{tabular}}\n\\end{{{env}}}")
    return "\n\n".join(parts)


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
    body, tables, captions = take_tables(body)
    body, figs = take_figures(body)
    body = headings(body)
    body = [re.sub(r"(?<!<)(https?://[^\s）)]+)", r"<\1>", l) for l in body]
    body_tex = pandoc("\n".join(body), "--shift-heading-level-by=-1")
    cells = cells_to_latex(tables)
    caps_tex = [pandoc(c).strip() for c in captions]
    for n, rows in enumerate(cells, 1):
        body_tex = body_tex.replace(f"TABLEPLACEHOLDER{n}", table_latex(n, rows, caps_tex[n - 1]))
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
\usepackage{array}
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
