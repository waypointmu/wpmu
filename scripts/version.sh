#!/bin/sh
# The version of this tree, from the files in version/ (ALPHA, BETA, RELEASE: a number, then the
# commit it was declared at) and git. The highest number wins; for one number RELEASE, BETA, ALPHA.
#
#   version.sh                               0.2.0-alpha.12 (commits since the declaring one); also
#                                            written to version/VERSION, which git ignores
#   version.sh declare alpha|beta|release X.Y.Z   write that file, declared at HEAD
#   version.sh source [dir]                  main:758bb3d, with * when there are uncommitted changes
set -eu
cd "$(dirname "$0")/.."
die() { echo "version.sh: $*" >&2; exit 1; }
ingit() { [ "$(git -C "$1" rev-parse --show-toplevel 2>/dev/null)" = "$(cd "$1" && pwd -P)" ]; }
number() { echo "$1" | grep -qE '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'; }

case "${1:-}" in
declare)
  [ $# -eq 3 ] || die "usage: version.sh declare alpha|beta|release X.Y.Z"
  case "$2" in alpha) f=ALPHA ;; beta) f=BETA ;; release) f=RELEASE ;; *) die "alpha, beta or release, not $2" ;; esac
  number "$3" || die "$3 is not a version number like 0.2.0"
  mkdir -p version
  printf '%s\n%s\n' "$3" "$(git rev-parse HEAD)" > "version/$f"
  echo "version/$f: $3, counting from $(git rev-parse --short HEAD). Commit it."
  ;;
source)
  d="${2:-.}"
  ingit "$d" || exit 0
  b=$(git -C "$d" branch --show-current)
  m=""
  [ -z "$(git -C "$d" status --porcelain)" ] || m="*"
  echo "${b:-detached}:$(git -C "$d" rev-parse --short=7 HEAD)$m"
  ;;
"")
  best=""
  for s in 3:RELEASE:r 2:BETA:beta 1:ALPHA:alpha; do
    rank=${s%%:*}; rest=${s#*:}; f="version/${rest%%:*}"; stage=${rest#*:}
    [ -f "$f" ] || continue
    n=$(sed -n 1p "$f" | tr -d '[:space:]'); h=$(sed -n 2p "$f" | tr -d '[:space:]')
    number "$n" || die "$f: the first line must be a number like 0.2.0"
    line="$(echo "$n" | tr . ' ') $rank $n $stage $h $f"
    best=$(printf '%s\n%s\n' "$best" "$line" | sed '/^$/d' | sort -k1,1n -k2,2n -k3,3n -k4,4n | tail -1)
  done
  [ -n "$best" ] || die "nothing declared: version.sh declare alpha 0.2.0"
  # shellcheck disable=SC2086
  set -- $best
  n=$5; stage=$6; h=${7:-}; f=${8:-}
  v="$n-$stage"
  if ingit .; then
    git merge-base --is-ancestor "$h" HEAD 2>/dev/null ||
      die "$f counts from commit $h, which is not in this history (rebased, squashed or a shallow clone). Fetch it, or declare again."
    v="$v.$(git rev-list --count "$h..HEAD")"
  fi
  echo "$v" > version/VERSION
  echo "$v"
  ;;
*) die "usage: version.sh [declare alpha|beta|release X.Y.Z | source [dir]]" ;;
esac
