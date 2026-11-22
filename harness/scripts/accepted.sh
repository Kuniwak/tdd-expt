#!/bin/bash
# Prints the record directories of the accepted attempts of a runs directory
# (done.txt), both groups, in pair order: the inputs of the post-trial tools,
# without the attempts that were redone.
# Usage: accepted.sh <runs dir>
set -u
runs=$1
sort -n "$runs/done.txt" | while read -r pair _ attempt; do
  echo "$runs/pair$pair/$attempt/T"
  echo "$runs/pair$pair/$attempt/C"
done
