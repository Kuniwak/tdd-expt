#!/bin/sh
# Fetches the JSDuck corpus of appendix C (formal-plan.md 1.5 requirement 5):
# the type parser spec of JSDuck 5.3.4 and the src directories of Ext JS
# 7.0.0.168 GPL. Both are GPL-3.0, so they are not in this repository; the
# sha256 of what this fetches and of the extracted types is in jsduck.sha256.
#
# Usage: sh fetch-jsduck.sh <dir>
# Then:  python3 -I extract-jsduck.py <dir> > <dir>/jsduck-types.txt
#        (cd <dir> && shasum -a 256 -c <this directory>/jsduck.sha256)
#        node measure.cjs <jsdoctypeparser at 5166cc4> <jsdoctypeparser at 7937864> <dir>/jsduck-types.txt > measure.tsv
#        python3 -I summarize.py measure.tsv > distribution.tsv
set -eu

dest=$1
# senchalabs/jsduck tag v5.3.4, the version of the JSDuck oracle.
jsduck_commit=b6084aa62e881af369950a84940a7410447d64d2
# tremez/extjs-gpl master: "add 7.0.0" (Ext JS 7.0.0.168, the latest GPL release).
extjs_commit=fb01696b3d43ad2a79be6adaac1973b5fb5720bf

mkdir -p "$dest"
curl -fsSL -o "$dest/type_parser_spec.rb" \
  "https://raw.githubusercontent.com/senchalabs/jsduck/$jsduck_commit/spec/type_parser_spec.rb"

git init -q "$dest/extjs"
git -C "$dest/extjs" fetch -q --depth 1 --filter=blob:none https://github.com/tremez/extjs-gpl.git "$extjs_commit"
git -C "$dest/extjs" sparse-checkout set --no-cone '/packages/**/src/**/*.js' '/classic/**/src/**/*.js' '/modern/**/src/**/*.js'
git -C "$dest/extjs" -c advice.detachedHead=false checkout -q "$extjs_commit"
