#!/bin/bash
# Runs pairs for the shakedown, the pilot or the main phase (formal-plan.md 1.7, 1.8, 3.1, 3.6).
# Both trials of a pair start at the same time. The request type of a pair is
# drawn with probabilities a 0.50, b 0.26, c 0.24. A pair with a harness-side
# fault in either trial is redone (attempt directories keep every record), at
# most 3 times; a pair failing a fourth time is recorded as missing. The
# decision is mechanical and made before any outcome is computed.
# Usage: pairs.sh <phase> <first pair> <last pair> <runs dir> <token file> [samples dir] [caps file]
# The main phase needs the caps file of cmd/caps.
# PAIRS_BIN, a directory with runtrial, classify and health, exists for the
# tests.
set -u
cd "$(dirname "$0")/.."
phase=$1 first=$2 last=$3 runs=$4 token=$5 samples=${6:-} caps=${7:-}
if [ "$phase" = main ] && [ -z "$caps" ]; then echo "pairs.sh: the main phase needs a caps file" >&2; exit 2; fi
export PATH="$HOME/.docker/bin:$PATH"
bin=${PAIRS_BIN:-}
if [ -z "$bin" ]; then
  bin=$(mktemp -d)
  for c in runtrial classify health; do go build -o "$bin/$c" "./cmd/$c" || exit 1; done
fi
mkdir -p "$runs"
# The host monitor (assumptions-goal2.md G45) runs while the pairs run and
# ends with the script. A failure of the monitor does not stop the trials.
mkdir -p "$runs/hostmon"
HOSTMON_PARENT=$$ bash scripts/hostmon.sh "$runs/hostmon" > /dev/null 2>> "$runs/hostmon/hostmon.err" &
hostmon=$!
trap 'kill "$hostmon" 2> /dev/null' EXIT
log() { echo "$(date -u +%FT%TZ) $*" | tee -a "$runs/pairs.log"; }
touch "$runs/types.txt" "$runs/done.txt" "$runs/missing.txt"
for pair in $(seq "$first" "$last"); do
  # A pair already accepted or recorded as missing is skipped, so that the
  # script can be started again after it stopped (a power loss of the host).
  if grep -q "^$pair " "$runs/done.txt" "$runs/missing.txt"; then continue; fi
  # The request type is drawn once per pair and kept in types.txt before the
  # pair runs, so that a restart does not draw it again.
  type=$(awk -v p="$pair" '$1 == p { print $2 }' "$runs/types.txt")
  if [ -z "$type" ]; then
    u=$(od -An -N2 -tu2 /dev/urandom | tr -d ' ')
    if [ "$u" -lt 32768 ]; then type=a; elif [ "$u" -lt 49807 ]; then type=b; else type=c; fi
    echo "$pair $type" >> "$runs/types.txt"
  fi
  # An attempt directory left by a stopped run counts as an attempt with a
  # harness-side fault (formal-plan.md 3.6: power loss).
  used=$(ls -d "$runs/pair$pair"/attempt* 2>/dev/null | wc -l | tr -d ' ')
  for attempt in $(seq $((used + 1)) 4); do
    dir="$runs/pair$pair/attempt$attempt"
    mkdir -p "$dir"
    trials=
    for g in T C; do
      "$bin/runtrial" -group "$g" -type "$type" -pair "$pair" -phase "$phase" -record "$dir/$g" -token-file "$token" -harness . ${samples:+-samples "$samples"} ${caps:+-caps "$caps"} > "$dir/$g.out" 2>&1 &
      trials="$trials $!"
    done
    # Wait for the two trials only, not for other background jobs of the script.
    wait $trials
    # Remove containers a crashed run may have left behind.
    for g in T C; do
      [ -f "$dir/$g/containers.json" ] && docker rm -f $(python3 -I -c "import json,sys;print(' '.join(json.load(open(sys.argv[1])).values()))" "$dir/$g/containers.json") >/dev/null 2>&1
    done
    t=$("$bin/classify" "$dir/T"); c=$("$bin/classify" "$dir/C")
    # A failed health check is a harness component anomaly, which redoes the
    # pair like any harness-side fault (formal-plan.md 3.6).
    health=ok
    "$bin/health" "$dir/T" "$dir/C" > "$dir/health.txt" 2>&1 || health=fail
    # The log shows only the fault classes, unordered and without the group
    # labels or outcomes, so that the pilot stays blinded (formal-plan.md 3.1).
    log "pair $pair attempt $attempt: faults=[$(printf '%s\n%s\n' "${t%% *}" "${c%% *}" | sort | tr '\n' ' ')] health=$health"
    if [ "${t%% *}" != harness ] && [ "${c%% *}" != harness ] && [ "$health" = ok ]; then
      echo "$pair $type attempt$attempt" >> "$runs/done.txt"
      continue 2
    fi
  done
  log "pair $pair: harness-side faults in 4 attempts; recorded as missing"
  echo "$pair $type" >> "$runs/missing.txt"
done
