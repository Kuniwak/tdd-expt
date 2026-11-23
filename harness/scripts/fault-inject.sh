#!/bin/bash
# Fault injection tests (formal-plan.md 3.2, condition 3): each scenario runs
# a shakedown trial, injects a fault once the first turn has started, and
# checks that the harness detects, records, and classifies it (3.6).
# Usage: fault-inject.sh <runs dir> <token file>
set -u
cd "$(dirname "$0")/.."
runs=$1 token=$2
mkdir -p "$runs"
export PATH="$HOME/.docker/bin:$PATH"
bin=$(mktemp -d)/runtrial
go build -o "$bin" ./cmd/runtrial || exit 1
classify() { go run ./cmd/classify "$1"; }
# Every scenario runs as the C group, which runtrial reads from a groups
# file, not from its command line (DR-109, decision 2).
groups=$runs/groups.tsv
for d in container-kill oracle-crash network-cut log-write disk-full inode power-loss time-limit; do printf 'fault-%s\tC\n' "$d"; done > "$groups"
pass=0 fail=0

start() { # start <record dir> [extra runtrial flags]
  local d=$1; shift
  "$bin" "$@" -groups "$groups" -type a -pair 99 -phase shakedown -record "$d" -token-file "$token" -harness . > "$d.out" 2>&1 &
  pid=$!
  for _ in $(seq 1 300); do
    [ -s "$d/transcript.jsonl" ] && [ -f "$d/containers.json" ] && return 0
    kill -0 "$pid" 2>/dev/null || return 1
    sleep 1
  done
  return 1
}
name() { python3 -I -c "import json,sys;print(json.load(open(sys.argv[1]))[sys.argv[2]])" "$1/containers.json" "$2"; }
expect() { # expect <scenario> <record dir> <wanted class>
  wait "$pid"; code=$?
  got=$(classify "$2")
  if [ "$code" = 2 ] && [ "${got%% *}" = "$3" ]; then echo "PASS $1: exit $code, $got"; pass=$((pass+1));
  else echo "FAIL $1: exit $code, $got"; fail=$((fail+1)); fi
  docker rm -f "$(name "$2" agent)" "$(name "$2" proxy)" "$(name "$2" net)" >/dev/null 2>&1 || true
}

d=$runs/fault-container-kill; start "$d" && docker kill "$(name "$d" agent)" >/dev/null; expect container-kill "$d" harness
d=$runs/fault-oracle-crash; start "$d" && pkill -KILL -P "$pid" -f "closure-classes"; expect oracle-crash "$d" harness
# Claude Code retries API errors for long; this scenario lowers its retries
# and timeout so that it gives up soon (accelerated test). The harness path
# after it gives up is the same as with the default settings: the turn ended
# with an error, and before sending it again the harness finds the netguard
# stopped, a harness-side fault (DR-114, G89). Without that check the turn
# would be sent again without a limit. A killed agent container takes the
# same path when the turn had started.
d=$runs/fault-network-cut; start "$d" -agent-env CLAUDE_CODE_MAX_RETRIES=1 -agent-env API_TIMEOUT_MS=10000 && docker kill "$(name "$d" net)" >/dev/null; expect network-cut "$d" harness
d=$runs/fault-log-write; start "$d" && { while [ ! -f "$d/turns.jsonl" ]; do sleep 1; done; chmod 444 "$d/turns.jsonl"; }; expect log-write "$d" harness

# Harness-side disk exhaustion: the record lives on a 3 MB volume.
img=$(mktemp -d)/small.dmg
hdiutil create -size 3m -fs HFS+ -volname faultdisk "$img" >/dev/null && mnt=$(hdiutil attach "$img" | awk '/faultdisk/ {print $NF}')
d=$mnt/fault-disk-full; start "$d"; expect disk-full "$d" harness
cp -R "$d" "$runs/fault-disk-full" 2>/dev/null; hdiutil detach "$mnt" >/dev/null

# Inode exhaustion in the workspace: the snapshot repository lives on a tmpfs
# with few inodes, so the snapshot hook runs out of inodes during the trial.
# The trial itself may run to the end; the missing snapshots must fail the
# health check, which pairs.sh treats as a harness-side fault.
d=$runs/fault-inode; TDDEXPT_FAULT_AGENT_TMPFS="/home/dev/.harness:nr_inodes=200,uid=1000,gid=1000,mode=0755" start "$d"
wait "$pid"
if go run ./cmd/health "$d" | grep -q "without a snapshot"; then echo "PASS inode: health reports missing snapshots"; pass=$((pass+1)); else echo "FAIL inode: $(go run ./cmd/health "$d" | tail -3 | tr '\n' ' ')"; fail=$((fail+1)); fi
docker rm -f "$(name "$d" agent)" "$(name "$d" proxy)" "$(name "$d" net)" >/dev/null 2>&1 || true

# A turn stopped at its time limit truncates the trial at its stage, even
# if the time cost stays below the limit by a hook still running at the stop
# (formal-plan.md 1.11, G125, G132). The run-time limit is cut to a minute
# (accelerated test), so that the first turn of stage 1 is stopped; the
# reason names the path without the group.
d=$runs/fault-time-limit; start "$d" -run-limit 1m; wait "$pid"; code=$?
got=$(classify "$d")
if [ "$code" = 0 ] && [ "$got" = "agent truncated at a turn stopped at the time limit" ]; then echo "PASS time-limit: exit $code, $got"; pass=$((pass+1));
else echo "FAIL time-limit: exit $code, $got"; fail=$((fail+1)); fi
docker rm -f "$(name "$d" agent)" "$(name "$d" proxy)" "$(name "$d" net)" >/dev/null 2>&1 || true

# Power loss of the host: the harness itself is killed; no summary remains.
d=$runs/fault-power-loss; start "$d" && kill -KILL "$pid"; wait "$pid"
got=$(classify "$d"); if [ "${got%% *}" = harness ]; then echo "PASS power-loss: $got"; pass=$((pass+1)); else echo "FAIL power-loss: $got"; fail=$((fail+1)); fi
docker rm -f "$(name "$d" agent)" "$(name "$d" proxy)" "$(name "$d" net)" >/dev/null 2>&1 || true
# Servers of the killed harness exit when their input closes; list any left.
sleep 5
left=$(pgrep -f "oracle/servers/.*(catharsis|typescript|jsduck)|closure-classes" | while read -r p; do ps -o ppid= -p "$p" | grep -qw 1 && echo "$p"; done)
if [ -z "$left" ]; then echo "PASS no orphaned oracle servers"; pass=$((pass+1)); else echo "FAIL orphaned oracle servers: $left"; fail=$((fail+1)); fi

echo "fault injection: $pass passed, $fail failed"
[ "$fail" = 0 ]
