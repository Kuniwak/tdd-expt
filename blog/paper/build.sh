#!/bin/bash
# build.sh: typeset blog/REPORT.md in the ipsj.cls layout as blog/paper/build/REPORT.pdf.
#
# TeX and pandoc run in Docker (paperist/texlive-ja:debian, pandoc/core:3.5),
# so nothing is installed on the host. ipsj.cls is the society's file and is
# not kept in this repository: point IPSJ_DIR at the unpacked UTF8 folder of
# the IPSJ style kit (default: ~/Downloads/ipsj_v4-1/UTF8).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
ipsj=${IPSJ_DIR:-$HOME/Downloads/ipsj_v4-1/UTF8}
out="$here/build"
mkdir -p "$out"
cp "$here/ipsjfonts.map" "$out/"
mkdir -p "$out/figures" && cp "$here"/../figures/*.pdf "$out/figures/"
python3 "$here/convert.py" "$here/../REPORT.md" "$out/REPORT.tex"
docker run --rm -v "$out:/w" -v "$ipsj:/ipsj:ro" -w /w -e TEXINPUTS=.:/ipsj//: \
  paperist/texlive-ja:debian sh -c '
    for i in 1 2; do platex -interaction=nonstopmode -halt-on-error REPORT.tex >/dev/null || { tail -40 REPORT.log; exit 1; }; done
    kanji-config-updmap-sys haranoaji >/dev/null 2>&1
    dvipdfmx -q -f ipsjfonts.map REPORT.dvi'
echo "$out/REPORT.pdf"
