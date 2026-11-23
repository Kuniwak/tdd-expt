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
# labels in the records stay hidden.
set -euo pipefail

runs=${1:?runs dir}
folder=${2:?Drive folder ID}
state=${3:?state file}
SPLIT=(shakedown survey pilot main pilot-b measure42)
tmp=${BACKUP_TMP:-$(mktemp -d)}
mkdir -p "$tmp" "$(dirname "$state")"
touch "$state"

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

fingerprint() { # paths relative to runs
  (cd "$runs" && find "$@" -type f -print0 | xargs -0 stat -f '%N %z %m' | LC_ALL=C sort | shasum | cut -d' ' -f1)
}

lookup() { awk -F'\t' -v u="$1" '$1 == u { print $'"$2"' }' "$state"; }

uploaded=0
while IFS=$'\t' read -r name rest; do
  IFS=$'\t' read -r -a paths <<< "$rest"
  fp=$(fingerprint "${paths[@]}")
  [ "$(lookup "$name" 2)" = "$fp" ] && continue
  archive="$tmp/$name.tar.zst"
  (cd "$runs" && tar -cf - "${paths[@]}") | zstd -T0 -6 -q -f -o "$archive"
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
echo "backup-runs: $uploaded unit(s) uploaded"
