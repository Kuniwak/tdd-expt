#!/bin/bash
# Prints the two record directories of an attempt directory without their
# groups (harness/layout.Records): T and C before DR-109; the names in the
# first column of groups.tsv, sorted, after it.
# Usage: records.sh <attempt dir>
set -u
dir=$1
if [ -f "$dir/groups.tsv" ]; then
  cut -f1 "$dir/groups.tsv" | sort | while read -r n; do echo "$dir/$n"; done
else
  echo "$dir/T"
  echo "$dir/C"
fi
