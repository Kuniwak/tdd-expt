#!/bin/bash
# Records the memory of the host and of Docker's virtual machine while pairs
# run (assumptions-goal2.md G45). It appends rows to <out dir>/mem.tsv every
# 10 seconds and Docker's oom and die events to <out dir>/oom.tsv. Every row
# has the memory of the running containers and the memory of Docker's virtual
# machine, read once at the start; every sixth row also has the footprint of
# the virtual machine and the free space of /.
# It never records the names, images, labels, IDs or command lines of
# containers. The names are random and carry no group, but a row needs none
# of these, and leaving them out keeps the record free of anything that
# could tie a row to a trial (formal-plan.md 3.1).
# It ends on SIGTERM or SIGINT, or when the process HOSTMON_PARENT ends, and
# stops its docker events with it.
# Usage: hostmon.sh <out dir>
# HOSTMON_INTERVAL (seconds, default 10) and HOSTMON_SLOW_EVERY (rows,
# default 6) exist for the tests.
set -u
out=$1
interval=${HOSTMON_INTERVAL:-10}
slow_every=${HOSTMON_SLOW_EVERY:-6}
parent=${HOSTMON_PARENT:-}
# Docker's directory goes after the PATH, so that a docker earlier on the PATH
# (the tests' stub) is used; pairs.sh puts Docker's first.
export PATH="$PATH:$HOME/.docker/bin"
mkdir -p "$out" || exit 1
mem="$out/mem.tsv" events="$out/oom.tsv"
[ -s "$mem" ] || printf 'epoch\tpressure_level\tmemorystatus_level\tswap_used_mb\tswap_total_mb\tcompressor_pages\tswapins\tswapouts\tpageouts\tvm_pid\tvm_rss_kb\tjava\truby\tnode\tvm_footprint_kb\tdocker_mem_mib\troot_free_kb\tvm_mem_total_mib\n' > "$mem"
[ -s "$events" ] || printf 'epoch\tevent\texit_code\n' > "$events"

events_pid=
start_events() {
  docker events --filter event=oom --filter event=die \
    --format '{{.Time}}	{{.Action}}	{{index .Actor.Attributes "exitCode"}}' >> "$events" 2>/dev/null &
  events_pid=$!
}
stop() {
  [ -n "$events_pid" ] && kill "$events_pid" 2>/dev/null
  [ -n "${sleep_pid:-}" ] && kill "$sleep_pid" 2>/dev/null
  exit 0
}
trap stop TERM INT

# bounded <seconds> <command...> runs the command and ends it with SIGALRM
# after the limit, so that a hung Docker does not stop the record.
bounded() {
  perl -e 'alarm shift; exec @ARGV' "$@"
}

fast_values() {
  local pressure level swap
  pressure=$(sysctl -n kern.memorystatus_vm_pressure_level)
  level=$(sysctl -n kern.memorystatus_level)
  # total = 3072.00M  used = 1640.81M  free = 1431.19M  (encrypted)
  swap=$(sysctl -n vm.swapusage | awk '{ gsub("M", "", $3); gsub("M", "", $6); printf "%s\t%s", $6, $3 }')
  printf '%s\t%s\t%s\t' "$pressure" "$level" "$swap"
  vm_stat | awk -F: '
    { gsub(/[ .]/, "", $2) }
    /^Pages occupied by compressor/ { c = $2 } /^Swapins/ { si = $2 } /^Swapouts/ { so = $2 } /^Pageouts/ { po = $2 }
    END { printf "%s\t%s\t%s\t%s\t", c, si, so, po }'
  # The virtual machine with the largest resident memory, if several run.
  ps -axo pid=,rss=,comm= | awk '
    { n = split($3, p, "/") } p[n] == "com.apple.Virtualization.VirtualMachine" && $2 + 0 >= rss + 0 { pid = $1; rss = $2 }
    END { printf "%s\t%s\t", pid, rss }'
  printf '%s\t%s\t%s' "$(pgrep -x java | wc -l | tr -d ' ')" "$(pgrep -x ruby | wc -l | tr -d ' ')" "$(pgrep -x node | wc -l | tr -d ' ')"
}

# docker_mem prints the memory of the running containers (MiB), or nothing
# when docker stats cannot be read.
docker_mem() {
  local stats
  # MemUsage is "123.4MiB / 7.75GiB"; only the used part is summed.
  if stats=$(bounded 30 docker stats --no-stream --format '{{.MemUsage}}' 2>/dev/null); then
    printf '%s\n' "$stats" | awk '
      NF { v = $1; u = v; sub(/^[0-9.]+/, "", u); sub(/[A-Za-z]+$/, "", v)
        m = (u == "B") ? 1 / 1048576 : (u == "KiB" || u == "kB" || u == "KB") ? 1 / 1024 : (u == "MiB" || u == "MB") ? 1 : (u == "GiB" || u == "GB") ? 1024 : (u == "TiB" || u == "TB") ? 1048576 : 0
        s += v * m }
      END { printf "%.1f", s }'
  fi
}

# footprint_kb <vm pid> prints the footprint of the virtual machine (KB), or
# nothing when it cannot be read.
footprint_kb() {
  [ -n "$1" ] || return 0
  # zsh [61161]: 64-bit    Footprint: 1888 KB (16384 bytes per page)
  bounded 20 footprint -p "$1" 2>/dev/null | awk '
    /Footprint:/ { for (i = 1; i < NF; i++) if ($i == "Footprint:") { v = $(i + 1); u = $(i + 2) }
      m = (u == "B") ? 1 / 1024 : (u == "KB") ? 1 : (u == "MB") ? 1024 : (u == "GB") ? 1048576 : -1
      if (m > 0) printf "%d", v * m; exit }'
}

# The memory of Docker's virtual machine (MiB), read once; empty when it
# cannot be read.
vm_mem_total=$(bounded 30 docker info --format '{{.MemTotal}}' 2>/dev/null | awk '$1 ~ /^[0-9]+$/ { printf "%.1f", $1 / 1048576 }')

row=0
next=$(date +%s)
while :; do
  if [ -n "$parent" ] && ! kill -0 "$parent" 2>/dev/null; then stop; fi
  if [ -z "$events_pid" ] || ! kill -0 "$events_pid" 2>/dev/null; then start_events; fi
  fast=$(fast_values)
  footprint= root_free=
  if [ $((row % slow_every)) -eq 0 ]; then
    footprint=$(footprint_kb "$(printf '%s' "$fast" | cut -f9)")
    root_free=$(df -k / | awk 'NR == 2 { print $4 }')
  fi
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$(date +%s)" "$fast" "$footprint" "$(docker_mem)" "$root_free" "$vm_mem_total" >> "$mem"
  row=$((row + 1))
  next=$((next + interval))
  wait_for=$((next - $(date +%s)))
  # A slow row that took longer than the interval starts the next row a second
  # later, so that no two rows share an epoch.
  if [ "$wait_for" -le 0 ]; then next=$(($(date +%s) + 1)); wait_for=1; fi
  sleep "$wait_for" &
  sleep_pid=$!
  wait "$sleep_pid"
done
