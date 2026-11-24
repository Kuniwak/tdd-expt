#!/bin/bash
# backup-runs.sh <runs dir> <Drive folder ID> <state file>
#
# Backs up the run records to Google Drive with gog, one zstd tar archive per
# unit, uploading only the units whose files changed since the last run. A
# unit is a top-level directory of the runs dir, except that each child of
# the directories in SPLIT is a unit of its own (shakedown batches, pilot and
# main pairs), and the loose files at the top form the unit "_top". The state
# file keeps, per unit, the fingerprint of its file list (path, size, mtime)
# and the Drive file ID, so a changed unit replaces its file in place and
# Drive keeps the earlier versions.
#
# It never prints file contents or the paths below a unit, so the group
# labels in the records stay hidden. The attempt directory of a trial that
# is still running (the last attempt of a trial in neither done.txt nor
# missing.txt of the nearest directory above it that has a done.txt: the
# layouts of pairs.sh, pilot-b.sh and measure42.sh) is left out of its unit,
# since the trial removes files in it while the backup reads it; it goes in
# once the trial is done. The standard error of find, stat and tar, which
# names paths below a unit, goes to a file that is never shown, and only
# its line count is printed; such an error does not stop the backup, and a
# unit that had one is sent again on the next run.
set -euo pipefail

runs=${1:?runs dir}
folder=${2:?Drive folder ID}
state=${3:?state file}
SPLIT=(shakedown survey pilot main pilot-b measure42)
tmp=${BACKUP_TMP:-$(mktemp -d)}
mkdir -p "$tmp" "$(dirname "$state")"
tmp=$(cd "$tmp" && pwd)
touch "$state"
errs="$tmp/stderr" # never shown: it names paths below the units
: > "$errs"

# units prints "<name>\t<path relative to runs>..." one unit per line; the
# _top unit lists the loose files.
units() {
  local d c
  for d in "$runs"/*/; do
    d=${d%/}; d=${d##*/}
    if [[ " ${SPLIT[*]} " == *" $d "* ]]; then
      for c in "$runs/$d"/*; do
        [ -e "$c" ] || continue
        printf '%s__%s\t%s/%s\n' "$d" "${c##*/}" "$d" "${c##*/}"
      done
    else
      printf '%s\t%s\n' "$d" "$d"
    fi
  done
  local top=()
  for c in "$runs"/*; do [ -f "$c" ] && top+=("${c##*/}"); done
  if [ ${#top[@]} -gt 0 ]; then
    local IFS=$'\t'
    printf '_top\t%s\n' "${top[*]}"
  fi
}

# finished <attempt dir relative to runs> succeeds when the attempt's trial
# is not running: a later attempt exists, no directory above it has a
# done.txt, or the trial is in done.txt or missing.txt. The trial is the
# path from that directory down to the attempt, with pair<N> and rep<N> read
# as N, matched against the first fields of the lines ("3 a attempt1",
# "1 X attempt2", "S1 attempt1", "3 a", "1 X", "S1").
finished() {
  local a=$1 parent dir key m lists=() f
  parent=$(dirname "$a")
  m=${a##*/attempt}
  [ -d "$runs/$parent/attempt$((m + 1))" ] && return 0
  dir=$parent
  while [ ! -f "$runs/$dir/done.txt" ]; do
    [ "$dir" = . ] && return 0
    dir=$(dirname "$dir")
  done
  key=${parent#"$dir"/}
  [ "$dir" = . ] && key=$parent
  key=$(printf '%s\n' "$key" | tr / '\n' | sed -E 's/^(pair|rep)([0-9]+)$/\2/' | paste -sd ' ' -)
  # A run of an earlier pairs.sh has no missing.txt, and awk stops at a file
  # it cannot open: read only the lists that exist.
  for f in done.txt missing.txt; do [ -f "$runs/$dir/$f" ] && lists+=("$runs/$dir/$f"); done
  awk -v k="$key" 'BEGIN { n = split(k, f, " ") }
    { m = 1; for (i = 1; i <= n; i++) if ($i != f[i]) m = 0; if (m && NF > 0) found = 1 }
    END { exit !found }' "${lists[@]}" 2> /dev/null
}

# running lists the attempt directories of the trials still running,
# relative to runs. It does not go into any attempt directory.
running=()
while IFS= read -r a; do
  a=${a#./}
  finished "$a" || running+=("$a")
done < <(cd "$runs" && find . -type d -name 'attempt[0-9]*' -prune -print 2>> "$errs")

# files writes the files of the paths (relative to runs), without the
# running attempts, NUL-separated to $tmp/files.
files() {
  local prune=() r
  for r in ${running[@]+"${running[@]}"}; do prune+=(-path "$r" -prune -o); done
  (cd "$runs" && find "$@" ${prune[@]+"${prune[@]}"} -type f -print0 2>> "$errs") > "$tmp/files" || true
}

# fingerprint prints the fingerprint of the files in $tmp/files.
fingerprint() {
  { (cd "$runs" && xargs -0 stat -f '%N %z %m' < "$tmp/files" 2>> "$errs") || true; } | LC_ALL=C sort | shasum | cut -d' ' -f1
}
errcount() { wc -l < "$errs" | tr -d ' '; }

lookup() { awk -F'\t' -v u="$1" '$1 == u { print $'"$2"' }' "$state"; }

uploaded=0
while IFS=$'\t' read -r name rest; do
  IFS=$'\t' read -r -a paths <<< "$rest"
  before=$(errcount)
  files "${paths[@]}"
  [ -s "$tmp/files" ] || continue # only running attempts so far
  fp=$(fingerprint)
  [ "$(lookup "$name" 2)" = "$fp" ] && [ "$(errcount)" = "$before" ] && continue
  archive="$tmp/$name.tar.zst"
  { (cd "$runs" && tar -cf - --null -T "$tmp/files" 2>> "$errs") || true; } | zstd -T0 -6 -q -f -o "$archive"
  # A unit that had an error may lack files: keep no fingerprint, so that
  # the next run sends it again.
  [ "$(errcount)" = "$before" ] || fp=-
  id=$(lookup "$name" 3)
  if [ -n "$id" ]; then
    gog drive upload "$archive" --replace "$id" --plain < /dev/null > "$tmp/out"
  else
    gog drive upload "$archive" --parent "$folder" --name "$name.tar.zst" --plain < /dev/null > "$tmp/out"
    id=$(awk -F'\t' '$1 == "id" { print $2 }' "$tmp/out")
  fi
  [ -n "$id" ] || { echo "backup-runs: no file ID for $name" >&2; exit 1; }
  awk -F'\t' -v u="$name" '$1 != u' "$state" > "$state.new"
  printf '%s\t%s\t%s\n' "$name" "$fp" "$id" >> "$state.new"
  mv "$state.new" "$state"
  [ -n "${BACKUP_KEEP:-}" ] || rm -f "$archive"
  echo "uploaded $name"
  uploaded=$((uploaded + 1))
done < <(units)
echo "backup-runs: $uploaded unit(s) uploaded, ${#running[@]} running attempt(s) left out"
echo "backup-runs: $(errcount) error line(s) from find, stat and tar, kept unshown in $errs"
