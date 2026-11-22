#!/bin/bash
# Moves an accepted pair whose records cannot be judged from done.txt to
# missing.txt, so that every post-trial tool leaves it out and the next pair
# number replaces it (assumptions-goal2.md G33, G42). Run it before cmd/delta.
# Usage: drop-pair.sh <runs dir> <pair> <reason>
set -eu
runs=$1 pair=$2 reason=$3
line=$(grep "^$pair " "$runs/done.txt") || { echo "pair $pair is not in done.txt" >&2; exit 2; }
type=$(echo "$line" | cut -d' ' -f2)
grep -v "^$pair " "$runs/done.txt" > "$runs/done.txt.new" || true
mv "$runs/done.txt.new" "$runs/done.txt"
echo "$pair $type dropped: $reason" >> "$runs/missing.txt"
