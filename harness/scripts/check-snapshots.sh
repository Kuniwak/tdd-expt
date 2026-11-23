#!/bin/bash
# Checks with git fsck the snapshot repository of both trials of every
# accepted pair, and prints one line per pair without group labels: "ok", or
# "corrupt" when either trial's repository fails (assumptions-goal2.md G42).
# The records of both layouts are found by records.sh (DR-109).
# Usage: check-snapshots.sh <runs dir>
set -u
runs=$1
sort -n "$runs/done.txt" | while read -r pair _ attempt; do
  status=ok
  while read -r rec; do
    git --git-dir "$rec/harness/snap.git" fsck --no-progress >/dev/null 2>&1 || status=corrupt
  done < <(bash "$(dirname "$0")/records.sh" "$runs/pair$pair/$attempt")
  echo "pair $pair $attempt $status"
done
