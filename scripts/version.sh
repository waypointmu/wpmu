#!/bin/sh
# The version of this tree, from the files in version/ (ALPHA, BETA, RELEASE: a number, then the
# commit it was declared at) and git. The highest number wins; for one number RELEASE, BETA, ALPHA.
# The release counter is the tags that were pushed, not commits: after v0.3.0-beta.1 the next release is
# beta.2, however many commits came between.
#
#   version.sh                               on a tagged commit, that tag's version (0.3.0-beta.2); after
#                                            the last tag, 0.3.0-beta.2.17 (the 17th commit after beta.2:
#                                            it sorts after beta.2 and before beta.3); with no tag yet,
#                                            0.3.0-beta.0.17. Also written to version/VERSION, which git ignores
#   version.sh next                          the version the next release gets: 0.3.0-beta.3
#                                            (v=$(./scripts/version.sh next) && git tag v$v && git push origin v$v)
#   version.sh declare alpha|beta|release X.Y.Z   write that file, declared at HEAD (a new X.Y.Z starts at .1)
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
  echo "${b:+$b:}$(git -C "$d" rev-parse --short=7 HEAD)$m"
  ;;
""|next)
  mode="${1:-}"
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
  base="$n-$stage"
  v="$base"
  if ingit .; then
    git merge-base --is-ancestor "$h" HEAD 2>/dev/null ||
      die "$f counts from commit $h, which is not in this history (rebased, squashed or a shallow clone). Fetch it, or declare again."
    # the releases made so far: the numbered tags of this stage (v0.3.0-beta.1, v0.3.0-beta.2, ...)
    last=$(git tag --list "v$base.*" | sed -n "s/^v$base\.\([0-9][0-9]*\)\$/\1/p" | sort -n | tail -1)
    at=$(git tag --points-at HEAD --list "v$base.*" | sed -n "s/^v$base\.\([0-9][0-9]*\)\$/\1/p" | sort -n | tail -1)
    if [ "$mode" = next ]; then
      v="$base.$(( ${last:-0} + 1 ))"
    elif [ -n "$at" ]; then
      v="$base.$at"     # this very commit is a release
    elif [ -n "$last" ] && git merge-base --is-ancestor "v$base.$last" HEAD 2>/dev/null; then
      v="$base.$last.$(git rev-list --count "v$base.$last..HEAD")"
    else
      v="$base.0.$(git rev-list --count "$h..HEAD")"
    fi
  elif [ "$mode" = next ]; then
    die "next needs a git checkout"
  fi
  [ "$mode" = next ] || echo "$v" > version/VERSION
  echo "$v"
  ;;
*) die "usage: version.sh [next | declare alpha|beta|release X.Y.Z | source [dir]]" ;;
esac
