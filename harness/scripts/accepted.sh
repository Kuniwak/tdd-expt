#!/bin/bash
# Prints the record directories of the accepted attempts of a runs directory
# (done.txt), both trials, in pair order: the inputs of the post-trial tools,
# without the attempts that were redone. The records are T and C before
# DR-109; after it they have random names, listed from the first column of
# the attempt's groups.tsv in sorted order, so that nothing printed tells
# the group (harness/layout).
# Usage: accepted.sh <runs dir>
set -u
runs=$1
sort -n "$runs/done.txt" | while read -r pair _ attempt; do
  bash "$(dirname "$0")/records.sh" "$runs/pair$pair/$attempt"
done
