#!/bin/sh
# Puts the signed base packages that come with a program into DEST (a libs folder beside it,
# waypointmu/pkg shipped.go): scripts/shipped.sh DEST [name ...]
# With names, only those packages (tf-lib, cairn-tf, help, ...); without, every one.
# They come from $WPMU_PACKAGES, a packages checkout beside this one, or else are downloaded from
# the public repository (checked against its index). The program checks each against the built-in root when it installs it, so a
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
# cairn-gtf holds the standard library from 0.2: a program that ships none, or an older one, has no commands
need_std() {
  want cairn-gtf-0.mudcpk "$@" || return 0 # not asked for
  ls "$dest"/cairn-gtf-0.[2-9]*.mudcpk "$dest"/cairn-gtf-[1-9]*.mudcpk 2>/dev/null | grep -q . && return 0
  echo "shipped.sh: no cairn-gtf 0.2 or newer in $dest: publish it before building" >&2; exit 1
}
for d in "${WPMU_PACKAGES:-}" "$here/../packages/packages"; do
  [ -n "$d" ] && ls "$d"/*.mudcpk >/dev/null 2>&1 || continue
  for f in "$d"/*.mudcpk; do want "$(basename "$f")" "$@" && cp "$f" "$dest/"; done
  need_std "$@"
  exit 0
done
# downloaded: the repository's own index (raw.githubusercontent.com has no API rate limit, unlike api.github.com on a shared CI runner)
base=${WPMU_PACKAGES_URL:-https://raw.githubusercontent.com/waypointmu/packages/main}
curl -fsSL --retry 3 "$base/index.json" | python3 -c 'import json,sys
for i in json.load(sys.stdin)["items"]: print(i["id"].split("/")[-1], i["latest"], i["path"])' > "$dest/.list"
while read -r name ver path; do
  want "$name-$ver.mudcpk" "$@" || continue
  rel=$(curl -fsSL --retry 3 "$base/$path/releases.json" | python3 -c 'import json,sys
v=sys.argv[1]
for r in json.load(sys.stdin)["releases"]:
    if r["version"]==v: print(r["archive"]["path"], r["archive"]["sha256"]); break' "$ver")
  [ -n "$rel" ] || { echo "shipped.sh: no release $name $ver in the index" >&2; exit 1; }
  file=${rel% *}; sum=${rel#* }
  curl -fsSL --retry 3 -o "$dest/$name-$ver.mudcpk" "$base/$file"
  got=$( (sha256sum "$dest/$name-$ver.mudcpk" 2>/dev/null || shasum -a 256 "$dest/$name-$ver.mudcpk") | cut -d' ' -f1)
  [ "$got" = "$sum" ] || { echo "shipped.sh: $name $ver: checksum mismatch" >&2; rm -f "$dest/$name-$ver.mudcpk"; exit 1; }
done < "$dest/.list"
rm -f "$dest/.list"
ls "$dest"/*.mudcpk >/dev/null 2>&1 || { echo "shipped.sh: no packages found for $*" >&2; exit 1; }
need_std "$@"
