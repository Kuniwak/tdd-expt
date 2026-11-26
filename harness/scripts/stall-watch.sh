#!/bin/bash
# Watches a long run (pairs, testability) for a stall: exits with a line
# when no file under <dir> has been written for <minutes> while process
# <pid> runs, or when the process ends. Run it in the background so that
# the exit notifies; it prints no path, name or group (blinding, G42).
# Usage: stall-watch.sh <dir> <minutes> <pid>
set -u
dir=$1 minutes=$2 pid=$3
while kill -0 "$pid" 2> /dev/null; do
  if [ -z "$(find "$dir" -type f -mmin "-$minutes" -print -quit 2> /dev/null)" ]; then
    echo "stalled: no write under the watched directory for $minutes minutes while the process runs"
    exit 1
  fi
  sleep 60
done
echo "ended: the watched process exited"
