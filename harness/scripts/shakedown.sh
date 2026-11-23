#!/bin/sh
# Runs shakedown pairs (formal-plan.md 3.1, 3.2) with pairs.sh, which starts
# both trials of a pair at the same time, draws the request type of a pair
# (1.8), redoes a pair with a harness-side fault, and keeps the groups off
# every command line (DR-109, decision 2).
# Usage: shakedown.sh <first pair> <last pair> <runs dir> <token file>
set -eu
exec bash "$(dirname "$0")/pairs.sh" shakedown "$@"
