#!/bin/bash
# Runs pairs for the shakedown, the pilot or the main phase (formal-plan.md 1.7, 1.8, 3.1, 3.6).
# Both trials of a pair start at the same time. The request type of a pair is
# drawn with probabilities a 0.50, b 0.26, c 0.24. A pair with a harness-side
# fault in either trial is redone (attempt directories keep every record), at
# most 3 times; a pair failing a fourth time is recorded as missing. The
# decision is mechanical and made before any outcome is computed.
# A turn that Claude Code ends with an error is sent again until it recovers
# or a cap truncates the trial; such a truncation is not a fault and the
# pair is not redone (DR-114). A container that stopped is still a fault.
# No process the script starts has a group on its command line or in its
# environment (DR-109, decision 2): the two records of an attempt have
# random names, and groups.tsv in the attempt directory, readable by the
# owner only, maps the names to the groups. runtrial reads its group from
# it; the tools after the trials read it only for the analysis and the gate
# (harness/layout).
# Usage: pairs.sh <phase> <first pair> <last pair> <runs dir> <token file> [samples dir] [caps file]
# The main phase needs the caps file of cmd/caps and <runs dir>/stage-plan.txt,
# the plan of stages cmd/paircount -write-stage-plan decided (formal-plan.md
# 3.4, assumptions-goal2.md G79); the other phases run every stage unless
# the runs directory has one. Every trial gets it as -stage-plan.
# The main phase starts no pair, and no attempt of a pair, after the last
# day to start one, six days before the deadline 2026-12-21 (DR-116,
# decision 2); a pair already running goes on to its caps or completion.
# Before each attempt, cmd/hostversions compares the versions of the host's
# Node, JDK and Ruby, on which the oracles run, with the freeze record
# docs/freeze.md; when they differ, the script stops as on a harness-side
# fault without starting the attempt (G41, G136). After each attempt it
# compares them again; when they differ, the log gets a line naming the
# tools, without the groups, and the pair goes on as the faults decide
# (ITT; cmd/hostversions -count counts these lines). Before the fixing
# before the pilot b writes the record, nothing is compared (G137).
# PAIRS_BIN, a directory with runtrial, classify, health and hostversions,
# PAIRS_TODAY, the day (YYYY-MM-DD) in place of today's, PAIRS_FREEZE, the
# freeze record in place of ../docs/freeze.md, and PAIRS_KEEP_PATH, which
# keeps Docker's directory off the front of the PATH so that the tests'
# docker on the PATH is used, exist for the tests.
set -u
cd "$(dirname "$0")/.."
phase=$1 first=$2 last=$3 runs=$4 token=$5 samples=${6:-} caps=${7:-}
if [ "$phase" = main ] && [ -z "$caps" ]; then echo "pairs.sh: the main phase needs a caps file" >&2; exit 2; fi
plan=
if [ -f "$runs/stage-plan.txt" ]; then plan="$runs/stage-plan.txt"
elif [ "$phase" = main ]; then echo "pairs.sh: the main phase needs $runs/stage-plan.txt from cmd/paircount -write-stage-plan" >&2; exit 2; fi
# The runs directory of an extra model names it in model.txt (formal-plan.md
# 2.7, G48); without it, the trials run runtrial's default, Opus 5.5.
model=
if [ -f "$runs/model.txt" ]; then model=$(tr -d '[:space:]' < "$runs/model.txt"); fi
if [ -z "${PAIRS_KEEP_PATH:-}" ]; then export PATH="$HOME/.docker/bin:$PATH"; fi
bin=${PAIRS_BIN:-}
if [ -z "$bin" ]; then
  bin=$(mktemp -d)
  for c in runtrial classify health hostversions; do go build -o "$bin/$c" "./cmd/$c" || exit 1; done
fi
mkdir -p "$runs"
# The host monitor (assumptions-goal2.md G45) runs while the pairs run and
# ends with the script. A failure of the monitor does not stop the trials.
mkdir -p "$runs/hostmon"
HOSTMON_PARENT=$$ bash scripts/hostmon.sh "$runs/hostmon" > /dev/null 2>> "$runs/hostmon/hostmon.err" &
hostmon=$!
# The script waits for the monitor to end, so that nothing writes to the runs
# directory after it.
trap 'kill "$hostmon" 2> /dev/null; wait "$hostmon" 2> /dev/null' EXIT
log() { echo "$(date -u +%FT%TZ) $*" | tee -a "$runs/pairs.log"; }
# record_name prints a random record name: 12 hexadecimal digits.
record_name() { od -An -N6 -tx1 /dev/urandom | tr -d ' \n'; }
last_start=2026-12-15
# too_late tells whether the main phase may start no more pair or attempt.
too_late() { [ "$phase" = main ] && [[ "${PAIRS_TODAY:-$(date +%F)}" > "$last_start" ]]; }
stop_late() { log "pair $pair: not started: the main phase starts no pair or attempt after $last_start (DR-116)"; }
freeze=${PAIRS_FREEZE:-../docs/freeze.md}
# check_host stops the script when the host's versions differ from the
# freeze record (G136); a note that nothing was compared goes to the log.
check_host() {
  local msg
  if ! msg=$("$bin/hostversions" -check "$freeze" 2>&1); then
    log "pair $pair: not started: $msg (G41, G136)"
    exit 1
  fi
  if [ -n "$msg" ]; then log "pair $pair: $msg"; fi
}
# check_host_after logs whether the host's versions differ from the freeze
# record after the attempt, without stopping (G136).
check_host_after() {
  local msg code
  msg=$("$bin/hostversions" -check "$freeze" 2>&1)
  code=$?
  if [ "$code" -eq 1 ]; then log "pair $pair attempt $attempt: host versions differ after the attempt: ${msg##*: }"
  elif [ "$code" -ne 0 ]; then log "pair $pair attempt $attempt: host versions not compared after the attempt: $msg"; fi
}
touch "$runs/types.txt" "$runs/done.txt" "$runs/missing.txt"
for pair in $(seq "$first" "$last"); do
  # A pair already accepted or recorded as missing is skipped, so that the
  # script can be started again after it stopped (a power loss of the host).
  if grep -q "^$pair " "$runs/done.txt" "$runs/missing.txt"; then continue; fi
  if too_late; then stop_late; break; fi
  # The request type is drawn once per pair and kept in types.txt before the
  # pair runs, so that a restart does not draw it again.
  type=$(awk -v p="$pair" '$1 == p { print $2 }' "$runs/types.txt")
  if [ -z "$type" ]; then
    u=$(od -An -N2 -tu2 /dev/urandom | tr -d ' ')
    if [ "$u" -lt 32768 ]; then type=a; elif [ "$u" -lt 49807 ]; then type=b; else type=c; fi
    echo "$pair $type" >> "$runs/types.txt"
  fi
  # An attempt directory left by a stopped run counts as an attempt with a
  # harness-side fault (formal-plan.md 3.6: power loss); a pair stopped in its
  # fourth attempt runs no more and is recorded as missing.
  used=$(ls -d "$runs/pair$pair"/attempt* 2>/dev/null | wc -l | tr -d ' ')
  for ((attempt = used + 1; attempt <= 4; attempt++)); do
    if too_late; then stop_late; break 2; fi
    check_host
    dir="$runs/pair$pair/attempt$attempt"
    mkdir -p "$dir"
    # T goes to the first name drawn; the trials start in the order of the
    # names, which does not tell the groups either.
    t=$(record_name); c=$(record_name)
    while [ "$c" = "$t" ]; do c=$(record_name); done
    (umask 077 && printf '%s\tT\n%s\tC\n' "$t" "$c" | sort > "$dir/groups.tsv")
    names=($(printf '%s\n%s\n' "$t" "$c" | sort))
    trials=
    for n in "${names[@]}"; do
      "$bin/runtrial" -groups "$dir/groups.tsv" -type "$type" -pair "$pair" -phase "$phase" -record "$dir/$n" -token-file "$token" -harness . ${samples:+-samples "$samples"} ${caps:+-caps "$caps"} ${plan:+-stage-plan "$plan"} ${model:+-model "$model"} > "$dir/$n.out" 2>&1 &
      trials="$trials $!"
    done
    # Wait for the two trials only, not for other background jobs of the script.
    wait $trials
    check_host_after
    # Remove containers a crashed run may have left behind.
    for n in "${names[@]}"; do
      [ -f "$dir/$n/containers.json" ] && docker rm -f $(python3 -I -c "import json,sys;print(' '.join(json.load(open(sys.argv[1])).values()))" "$dir/$n/containers.json") >/dev/null 2>&1
    done
    classes=
    for n in "${names[@]}"; do classes="$classes$("$bin/classify" "$dir/$n" | cut -d' ' -f1)"$'\n'; done
    # A failed health check is a harness component anomaly, which redoes the
    # pair like any harness-side fault (formal-plan.md 3.6).
    health=ok
    "$bin/health" "$dir/${names[0]}" "$dir/${names[1]}" > "$dir/health.txt" 2>&1 || health=fail
    # The log shows only the fault classes, unordered and without the group
    # labels or outcomes, so that the pilot stays blinded (formal-plan.md 3.1).
    log "pair $pair attempt $attempt: faults=[$(printf '%s' "$classes" | sort | tr '\n' ' ')] health=$health"
    if ! printf '%s' "$classes" | grep -qx harness && [ "$health" = ok ]; then
      echo "$pair $type attempt$attempt" >> "$runs/done.txt"
      continue 2
    fi
  done
  log "pair $pair: harness-side faults in 4 attempts; recorded as missing"
  echo "$pair $type" >> "$runs/missing.txt"
done
