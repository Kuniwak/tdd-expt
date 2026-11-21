#!/bin/sh
# Runs shakedown pairs (formal-plan.md 3.1, 3.2): both trials of a pair start
# at the same time; the request type of a pair is drawn with probabilities
# a 0.50, b 0.26, c 0.24 (1.8). Usage: shakedown.sh <first pair> <last pair> <runs dir> <token file>
set -eu
cd "$(dirname "$0")/.."
first=$1 last=$2 runs=$3 token=$4
bin=$(mktemp -d)/runtrial
go build -o "$bin" ./cmd/runtrial
for pair in $(seq "$first" "$last"); do
  u=$(od -An -N2 -tu2 /dev/urandom | tr -d ' ')
  if [ "$u" -lt 32768 ]; then type=a; elif [ "$u" -lt 49807 ]; then type=b; else type=c; fi
  for g in T C; do
    "$bin" -group "$g" -type "$type" -pair "$pair" -phase shakedown -record "$runs/pair$pair-$g" -token-file "$token" -harness . > "$runs/pair$pair-$g.out" 2>&1 &
  done
  wait
  go run ./cmd/health "$runs/pair$pair-T" "$runs/pair$pair-C" || true
done
