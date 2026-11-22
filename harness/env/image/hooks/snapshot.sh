#!/bin/sh
# PostToolUse and PostToolUseFailure hook (a failed command may still change
# files): snapshots the working directory into a git repository
# outside it, once per tool call (formal-plan.md 3.6), and records how long
# the hook took so that the harness can subtract it from the time cost (1.10).
start=$(date +%s%N)
snap=/home/dev/.harness/snap.git
input=$(cat)
id=$(printf '%s' "$input" | sed -n 's/.*"tool_use_id":"\([^"]*\)".*/\1/p')
tool=$(printf '%s' "$input" | sed -n 's/.*"tool_name":"\([^"]*\)".*/\1/p')
if [ -d "$snap" ]; then
  git --git-dir="$snap" --work-tree=/home/dev/work add -A >/dev/null 2>&1
  git --git-dir="$snap" --work-tree=/home/dev/work commit -q --allow-empty --no-verify -m "$id $tool" >/dev/null 2>&1
fi
end=$(date +%s%N)
printf '%s\t%s\t%s\t%s\n' "$id" "$tool" "$start" "$end" >> /home/dev/.harness/hook-times.tsv
exit 0
