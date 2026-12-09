#!/bin/sh
# Puts the signed base packages that come with a program into DEST (a libs folder beside it,
# waypointmu/pkg shipped.go): scripts/shipped.sh DEST [name ...]
# With names, only those packages (tf-lib, cairn-tf, help, ...); without, every one.
# They come from $WPMU_PACKAGES, a waypointmu-packages checkout beside this one, or else are downloaded from
# the public repository. The program checks each against the built-in root when it installs it, so a
# wrong file here is refused, not trusted.
set -eu
[ $# -ge 1 ] || { echo "usage: $0 DEST [name ...]" >&2; exit 2; }
dest=$1; shift
mkdir -p "$dest"
want() { # is this file one of the names asked for?
  [ $# -gt 1 ] || return 0
  w_file=$1; shift
  for w_name in "$@"; do case "$w_file" in "$w_name"-[0-9]*) return 0 ;; esac; done
  return 1
}
here=$(cd "$(dirname "$0")/.." && pwd)
for d in "${WPMU_PACKAGES:-}" "$here/../waypointmu-packages/packages"; do
  [ -n "$d" ] && ls "$d"/*.mudcpk >/dev/null 2>&1 || continue
  for f in "$d"/*.mudcpk; do want "$(basename "$f")" "$@" && cp "$f" "$dest/"; done
  exit 0
done
api=https://api.github.com/repos/waypointmu/waypointmu-packages/contents/packages
curl -fsSL "$api" | python3 -c 'import json,sys
for f in json.load(sys.stdin):
    if f["name"].endswith(".mudcpk"): print(f["name"], f["download_url"])' > "$dest/.list"
while read -r name url; do
  want "$name" "$@" && curl -fsSL -o "$dest/$name" "$url"
done < "$dest/.list"
rm -f "$dest/.list"
ls "$dest"/*.mudcpk >/dev/null 2>&1 || { echo "shipped.sh: no packages found for $*" >&2; exit 1; }
