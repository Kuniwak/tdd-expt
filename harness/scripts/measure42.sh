#!/bin/bash
# Runs the stage-42 measurement (docs/stage42-measurement-plan.md, DR-105).
# 1. Copies the code at the end of stage 41 of both calibration trials to
#    <runs dir>/starts/S1 and S2, drawn at random so that no group is named
#    (measure42-starts.py).
# 2. Draws the samples of pair 4001 at stage 42 in advance, with the current
#    generator (pregen; a sample stored with another generator fails it).
# 3. Runs the two trials at once: stage 42 alone, in a new session, as the C
#    group (the start keeps its own files), request type c, pair 4001, the
#    pilot's limits scaled by 3 (24 hours, 300 send-backs).
#    A trial with a harness-side fault or a failed health check is redone, at
#    most 3 times; a trial failing a fourth time is recorded as missing.
# 4. Runs the host monitor (hostmon.sh) while the trials run.
# 5. Every MEASURE42_POLL seconds (300), estimates the rise of the seven-day
#    window from the trials' rate-limit events; once it reaches
#    MEASURE42_STOP_AT (1.0, the owner's decision of 2026-11-23), writes
#    <runs dir>/stop, which ends both trials at the end of their turns and
#    stops any redo.
# 6. Prints the pooled report (measure42-records.py report), also kept in
#    <runs dir>/report.txt.
# The log (<runs dir>/measure42.log) and the output never show a trial's
# outcome, cost or files; S1 and S2 are random names, but their starts and
# records tell the groups apart, so they are never shown (blinding).
# The script can be started again after it stopped: the starts and the
# samples are kept, done and missing trials are skipped, and a stopped trial
# goes on from its next attempt; one stopped in its fourth is recorded as
# missing.
# Usage: measure42.sh <calibration attempt dir> <runs dir> <token file>
#   e.g. measure42.sh ../runs/calibration/pair201/attempt1 ../runs/measure42 <token file>
# Paths are relative to harness/. The token file is passed to runtrial only.
# MEASURE42_SAMPLES (default ../runs/samples-m42) is the sample store;
# MEASURE42_BIN, a directory with runtrial, classify, health and pregen,
# and PAIRS_KEEP_PATH, which keeps Docker's directory off the front of the
# PATH as for pairs.sh, exist for the tests.
set -u
cd "$(dirname "$0")/.."
if [ $# -ne 3 ]; then
  echo "usage: measure42.sh <calibration attempt dir> <runs dir> <token file>" >&2
  exit 2
fi
calib=$1 runs=$2 token=$3
pair=4001 type=c stage=42 scale=3
# Up to 300 send-backs and the scoring that passes.
scorings=301
samples=${MEASURE42_SAMPLES:-../runs/samples-m42}
poll=${MEASURE42_POLL:-300}
stop_at=${MEASURE42_STOP_AT:-1.0}
if [ -z "${PAIRS_KEEP_PATH:-}" ]; then export PATH="$HOME/.docker/bin:$PATH"; fi
bin=${MEASURE42_BIN:-}
if [ -z "$bin" ]; then
  bin=$(mktemp -d)
  for c in runtrial classify health pregen; do go build -o "$bin/$c" "./cmd/$c" || exit 1; done
fi
mkdir -p "$runs" || exit 1
runs=$(cd "$runs" && pwd)
stop="$runs/stop"
log() { echo "$(date -u +%FT%TZ) $*" | tee -a "$runs/measure42.log"; }
touch "$runs/done.txt" "$runs/missing.txt"

if [ ! -d "$runs/starts" ]; then
  python3 -I scripts/measure42-starts.py make "$calib" "$runs/starts" > /dev/null || { log "the starts could not be made"; exit 1; }
  log "made the starts S1 and S2"
fi
if ! "$bin/pregen" -dir "$samples" -first-pair $pair -last-pair $pair -first-stage $stage -last-stage $stage \
    -scorings $scorings -phase main -harness . > "$runs/pregen.log" 2>&1; then
  log "pregen failed (see pregen.log; a sample of another generator must be drawn again)"
  exit 1
fi
log "samples of pair $pair at stage $stage ready in $samples"

mkdir -p "$runs/hostmon"
# The host monitor (assumptions-goal2.md G45) runs while the trials run.
HOSTMON_PARENT=$$ bash scripts/hostmon.sh "$runs/hostmon" > /dev/null 2>> "$runs/hostmon/hostmon.err" &
hostmon=$!
watcher=
trap 'kill "$hostmon" $watcher 2> /dev/null; wait "$hostmon" 2> /dev/null' EXIT

# watch writes the stop file once the trials have used the seven-day window.
watch() {
  local u i
  while [ ! -e "$stop" ]; do
    # Sleep a second at a time, so that no long sleep outlives the watcher.
    for ((i = 0; i < poll; i++)); do sleep 1; done
    u=$(python3 -I scripts/measure42-records.py usage "$runs")
    log "seven-day window used so far: $u"
    if [ "$u" != unknown ] && awk -v u="$u" -v s="$stop_at" 'BEGIN { exit !(u >= s) }'; then
      : > "$stop"
      log "stop: seven-day window used $u, at least $stop_at"
    fi
  done
}

# run_trial runs the attempts of one trial until one is accepted.
run_trial() {
  local name=$1 t="$runs/$1" used attempt d class health
  mkdir -p "$t"
  used=$(ls -d "$t"/attempt*/ 2>/dev/null | wc -l | tr -d ' ')
  for ((attempt = used + 1; attempt <= 4; attempt++)); do
    d="$t/attempt$attempt"
    "$bin/runtrial" -type $type -pair $pair -phase pilot-b -start-dir "$runs/starts/$name" \
      -first-stage $stage -last-stage $stage -limit-scale $scale -stop-file "$stop" \
      -record "$d" -token-file "$token" -harness . -samples "$samples" > "$d.out" 2>&1
    # Remove containers a crashed run may have left behind.
    [ -f "$d/containers.json" ] && docker rm -f $(python3 -I -c "import json,sys;print(' '.join(json.load(open(sys.argv[1])).values()))" "$d/containers.json") > /dev/null 2>&1
    class=$("$bin/classify" "$d")
    echo "$class" > "$d.class.txt"
    health=ok
    "$bin/health" "$d" > "$d.health.txt" 2>&1 || health=fail
    if [ "${class%% *}" != harness ] && [ "$health" = ok ]; then
      echo "$name attempt$attempt" >> "$runs/done.txt"
      log "$name attempt $attempt accepted"
      return
    fi
    # Only whether to redo is logged, not the trial's outcome.
    log "$name attempt $attempt: harness-side fault or failed health check"
    if [ -e "$stop" ]; then
      log "$name: not redone after the stop; recorded as missing"
      echo "$name" >> "$runs/missing.txt"
      return
    fi
  done
  log "$name: harness-side faults in 4 attempts; recorded as missing"
  echo "$name" >> "$runs/missing.txt"
}

if [ -e "$stop" ]; then
  log "the stop file exists: no trial is run"
else
  watch < /dev/null &
  watcher=$!
  running=
  for name in S1 S2; do
    if awk -v n="$name" '$1 == n { found = 1 } END { exit !found }' "$runs/done.txt" "$runs/missing.txt"; then continue; fi
    run_trial "$name" < /dev/null &
    running="$running $!"
  done
  [ -n "$running" ] && wait $running
  kill "$watcher" 2> /dev/null
  wait "$watcher" 2> /dev/null
  watcher=
fi
python3 -I scripts/measure42-records.py report "$runs" | tee "$runs/report.txt"
exit 0
