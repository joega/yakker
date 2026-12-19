#!/usr/bin/env bash
# Read a single JSON line from the legacy radio service. Never replace Desktop data.
set -euo pipefail
umask 077
base=${XDG_DATA_HOME:-}
[[ $base = /* ]] || base=$HOME/.local/share
dir=$base/yakker-go
[[ $dir = /* && ! -L $dir ]] || exit 1
mkdir -p -- "$dir"
[[ -O $dir ]] || exit 1
target=$dir/desktop.json
[[ ! -e $target && ! -L $target ]] || exit 3
tmp=$(mktemp "$dir/.listening.XXXXXX")
trap 'rm -f -- "$tmp"' EXIT
IFS= read -r -t 5 -n 32769 prefs
(( ${#prefs} <= 32768 )) || exit 1
jq -es --slurpfile stations "$(dirname "$0")/stations.json" '
  if length != 1 then error("expected one snapshot") else .[0] end |
  ($stations[0] | map(.id)) as $ids |
  select((.volume | type == "number" and . >= 0 and . <= 100 and floor == .)
    and (.station | type == "string") and (.muted | type == "boolean") and (.favorites | type == "array")
    and (.notifications | type == "boolean") and (.starts | type == "boolean")
    and (.buffer | IN(0,5,15,30))) |
  {Listening: {Station: (.station | select(. as $s | $ids | index($s)) // $ids[0]),
               Volume: .volume, Muted: .muted},
   Favorites: [.favorites[] | strings | select(. as $s | $ids | index($s)) | {key: ., value: true}] | from_entries,
   Quiet: (.notifications | not), AnnounceStarts: .starts,
   Buffer: (if .buffer == 0 then -1 else .buffer end), Minutes: 60}
' <<<"$prefs" >"$tmp"
# Same-filesystem link publishes a complete 0600 file and loses safely to another writer.
ln -T -- "$tmp" "$target"
