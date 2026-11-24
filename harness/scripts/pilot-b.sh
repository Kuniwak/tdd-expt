#!/bin/bash
# Runs the trials of the pilot b (docs/pilot-b-plan.md): each start of the
# work directory (an existing parser), <reps> times, from <first stage> to
# <last stage>, in a new session without CLAUDE.md (as the C group, which
# runtrial takes for the pilot b without -groups), with
# the request type <type> for every trial.
# The order of the trials is drawn once and kept in order.txt; two trials run
# at a time, as the two trials of a pair do in the experiment. The starts of
# repetition N use pair 3000+N, so that they are scored on the same samples.
# A trial with a harness-side fault or a failed health check is redone, at
# most 3 times; a trial failing a fourth time is recorded as missing. The
# script can be started again after it stopped: done and missing trials are
# skipped, and a stopped trial goes on from its next attempt; one stopped in
# its fourth is recorded as missing.
# Usage: pilot-b.sh <runs dir> <token file> <first stage> <last stage> <reps> <type> [<name>=<start dir>...] [samples dir via PILOT_B_SAMPLES]
# Without starts, the three starts of the pilot b, pilotb/start/{R,X,A}
# (DR-104), are used.
# A plan of stages in <runs dir>/stage-plan.txt (stage/stageplan.go), if
# there is one, goes to every trial as -stage-plan: the run of a cut plan
# with a real agent before the freeze (docs/freeze-procedure.md 1) uses it;
# without one, the trials run every stage.
# PILOT_B_MERGE=1 runs the stronger subject of docs/pilot-b-plan.md 8.4: every
# trial gets -merge, which merges pairs of stages (11 and 12, 13 and 14, ...).
# Paths are relative to harness/, as for pairs.sh. PILOT_B_BIN, a directory
# with runtrial, classify and health, and PAIRS_KEEP_PATH, which keeps
# Docker's directory off the front of the PATH as for pairs.sh, exist for
# the tests.
set -u
cd "$(dirname "$0")/.."
if [ $# -lt 6 ]; then
  echo "usage: pilot-b.sh <runs dir> <token file> <first stage> <last stage> <reps> <type> [<name>=<start dir>...]" >&2
  exit 2
fi
runs=$1 token=$2 first=$3 last=$4 reps=$5 type=$6
shift 6
starts=("$@")
if [ ${#starts[@]} -eq 0 ]; then
  starts=(R=pilotb/start/R X=pilotb/start/X A=pilotb/start/A)
fi
samples=${PILOT_B_SAMPLES:-}
merge=
[ "${PILOT_B_MERGE:-}" = 1 ] && merge=1
plan=
[ -f "$runs/stage-plan.txt" ] && plan="$runs/stage-plan.txt"
for s in "${starts[@]}"; do
  if [ "${s#*=}" = "$s" ] || [ ! -d "${s#*=}" ]; then echo "pilot-b.sh: $s is not <name>=<start dir>" >&2; exit 2; fi
done
if [ -z "${PAIRS_KEEP_PATH:-}" ]; then export PATH="$HOME/.docker/bin:$PATH"; fi
bin=${PILOT_B_BIN:-}
if [ -z "$bin" ]; then
  bin=$(mktemp -d)
  for c in runtrial classify health; do go build -o "$bin/$c" "./cmd/$c" || exit 1; done
fi
mkdir -p "$runs/hostmon"
# The host monitor (assumptions-goal2.md G45) runs while the trials run.
HOSTMON_PARENT=$$ bash scripts/hostmon.sh "$runs/hostmon" > /dev/null 2>> "$runs/hostmon/hostmon.err" &
hostmon=$!
trap 'kill "$hostmon" 2> /dev/null; wait "$hostmon" 2> /dev/null' EXIT
log() { echo "$(date -u +%FT%TZ) $*" | tee -a "$runs/pilot-b.log"; }
touch "$runs/done.txt" "$runs/missing.txt"
if [ ! -s "$runs/order.txt" ]; then
  for rep in $(seq 1 "$reps"); do
    for s in "${starts[@]}"; do
      echo "$(od -An -N4 -tu4 /dev/urandom | tr -d ' ') $rep ${s%%=*}"
    done
  done | sort -n | cut -d' ' -f2- > "$runs/order.txt"
fi

start_of() {
  for s in "${starts[@]}"; do
    if [ "${s%%=*}" = "$1" ]; then echo "${s#*=}"; return; fi
  done
}

# run_trial runs the attempts of one trial until one is accepted.
run_trial() {
  local rep=$1 name=$2 t="$runs/rep$1/$2" used attempt d class health
  mkdir -p "$t"
  used=$(ls -d "$t"/attempt*/ 2>/dev/null | wc -l | tr -d ' ')
  for ((attempt = used + 1; attempt <= 4; attempt++)); do
    d="$t/attempt$attempt"
    "$bin/runtrial" -type "$type" -pair $((3000 + rep)) -phase pilot-b -start-dir "$(start_of "$name")" \
      -first-stage "$first" -last-stage "$last" -record "$d" -token-file "$token" -harness . ${samples:+-samples "$samples"} ${plan:+-stage-plan "$plan"} ${merge:+-merge} > "$d.out" 2>&1
    # Remove containers a crashed run may have left behind.
    [ -f "$d/containers.json" ] && docker rm -f $(python3 -I -c "import json,sys;print(' '.join(json.load(open(sys.argv[1])).values()))" "$d/containers.json") > /dev/null 2>&1
    class=$("$bin/classify" "$d")
    health=ok
    "$bin/health" "$d" > "$d.health.txt" 2>&1 || health=fail
    # The pilot b has no groups to blind: the log shows the outcome.
    log "rep $rep $name attempt $attempt: $class health=$health"
    if [ "${class%% *}" != harness ] && [ "$health" = ok ]; then
      echo "$rep $name attempt$attempt" >> "$runs/done.txt"
      return
    fi
  done
  log "rep $rep $name: harness-side faults in 4 attempts; recorded as missing"
  echo "$rep $name" >> "$runs/missing.txt"
}

running=
count=0
while read -r rep name; do
  if awk -v r="$rep" -v n="$name" '$1 == r && $2 == n { found = 1 } END { exit !found }' "$runs/done.txt" "$runs/missing.txt"; then continue; fi
  run_trial "$rep" "$name" < /dev/null &
  running="$running $!"
  count=$((count + 1))
  if [ "$count" -ge 2 ]; then
    wait $running
    running= count=0
  fi
done < "$runs/order.txt"
[ -n "$running" ] && wait $running
exit 0
