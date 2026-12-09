#!/bin/sh
# Installs WaypointMU (wpmu), a TinyFugue-compatible terminal MU* client.
#
#   curl -fsSL https://raw.githubusercontent.com/waypointmu/wpmu/main/install.sh | sh
#   curl -fsSL https://raw.githubusercontent.com/waypointmu/wpmu/main/install.sh | sh -s -- --global
#
# By default it installs for the CURRENT USER ONLY: the program goes into ~/bin and its library into
# ~/lib/wpmu. No root, no Go. With --global it installs for every user of the machine: /usr/local/bin and
# /usr/local/lib/wpmu (it asks for sudo when it needs it).
#
# It asks a few questions (answers are read from your terminal even when piped from curl). Every question
# has a switch, so it also runs unattended:
#
#   --user | --global          who it is for                                    (default: user)
#   --prefix DIR               install under DIR/bin and DIR/lib/wpmu            (default: ~ or /usr/local)
#   --bindir DIR               where the wpmu program goes                        (default: PREFIX/bin)
#   --libdir DIR               where the library goes                            (default: PREFIX/lib/wpmu)
#   --update-check | --no-update-check   once-a-day look for a newer wpmu       (default: yes)
#   --channel stable|prerelease   which releases to follow                       (default: newest, pre-releases included)
#   --version 0.0.2            install this release instead of the newest
#   --tf  | --no-tf            also install it as tf; an existing tf is never replaced   (default: no)
#   --no-fetch-libs            do not download the standard libraries now        (default: download them)
#   --yes                      do not ask, use the defaults for anything not given as a switch
#   --uninstall                remove what this installer put there (your ~/.wpmu is never touched)
#
# After installing, wpmu updates itself: /update says what is available, /update -y installs it, and
# /restart (or /update -y -r) swaps to the new version without dropping your connections.
# Re-running this script also upgrades (an up-to-date install is left alone).
#
# The libraries (the TinyFugue library, the help, wpmu's TF library) come from the signed WaypointMU
# package repository into ~/.wpmu/libs: this script offers to fetch them, and wpmu offers at first start.
#
# Upgrading from gtf, the name before wpmu: its program and its library (PREFIX/lib/gtf) are removed once
# wpmu is installed, and gtf stays as a name for wpmu. Your own files are never touched: ~/.gtfrc, ~/.gtf,
# ~/.tfrc, ~/tiny.world and other TinyFugue files.
#
# Testing: WPMU_REPO, WPMU_API_BASE (releases API base), WPMU_WEB_BASE (release feed base) and WPMU_RELEASE_BASE
# (download base URL) override GitHub.
set -eu

REPO="${WPMU_REPO:-${GTF_REPO:-waypointmu/wpmu}}"
API_BASE="${WPMU_API_BASE:-${GTF_API_BASE:-https://api.github.com}}"
DL_BASE="${WPMU_RELEASE_BASE:-${GTF_RELEASE_BASE:-https://github.com/$REPO/releases/download}}"
WEB_BASE="${WPMU_WEB_BASE:-${GTF_WEB_BASE:-https://github.com}}"

scope="" prefix="" bindir="" libdir="" version="" channel="" want_check="" want_tf="" want_libs="" yes=n uninstall=n

say() { printf '%s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }
usage() { sed -n '2,/^set -eu/p' "$0" 2>/dev/null | sed '$d; s/^# \{0,1\}//'; }

while [ $# -gt 0 ]; do
  case "$1" in
    --user) scope=user ;;
    --global) scope=global ;;
    --prefix) [ $# -ge 2 ] || die "--prefix needs a value"; prefix="$2"; shift ;;
    --bindir) [ $# -ge 2 ] || die "--bindir needs a value"; bindir="$2"; shift ;;
    --libdir) [ $# -ge 2 ] || die "--libdir needs a value"; libdir="$2"; shift ;;
    --update-check) want_check=y ;;
    --no-update-check) want_check=n ;;
    --channel) [ $# -ge 2 ] || die "--channel needs a value"; channel="$2"; shift ;;
    --version) [ $# -ge 2 ] || die "--version needs a value"; version="$2"; shift ;;
    --tf) want_tf=y ;;
    --no-tf) want_tf=n ;;
    --no-fetch-libs) want_libs=n ;;
    --yes|-y) yes=y ;;
    --uninstall) uninstall=y ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown option: $1 (try --help)" ;;
  esac
  shift
done
case "$channel" in ""|stable|prerelease) ;; *) die "--channel must be stable or prerelease" ;; esac

# --- questions ---------------------------------------------------------------------------------------
have_tty=n
if [ "$yes" = n ] && (: </dev/tty) 2>/dev/null; then have_tty=y; fi

# prompt "question" default -> answer in $ANS
prompt() {
  if [ "$have_tty" = y ]; then
    printf '%s (default %s): ' "$1" "$2" >/dev/tty
    ANS=""; read -r ANS </dev/tty || ANS=""
    [ -n "$ANS" ] || ANS="$2"
  else
    ANS="$2"
  fi
}
yesno() { # yesno "question" default -> y/n in $ANS
  while :; do
    prompt "$1 [y/n]" "$2"
    case "$ANS" in y|Y|yes|YES|Yes) ANS=y ;; n|N|no|NO|No) ANS=n ;; *) [ "$have_tty" = y ] && { printf 'please answer y or n\n' >/dev/tty; continue; }; ANS="$2" ;; esac
    break
  done
}
expand() { case "$1" in "~") echo "$HOME" ;; "~/"*) echo "$HOME/${1#\~/}" ;; *) echo "$1" ;; esac; }

if [ -z "$scope" ]; then
  if [ "$have_tty" = y ]; then
    prompt "Install for just you (user), or for everyone on this machine (global)?" "user"
    case "$ANS" in g*|G*) scope=global ;; *) scope=user ;; esac
  else
    scope=user
  fi
fi
if [ "$scope" = global ]; then def_prefix="/usr/local"; else def_prefix="$HOME"; fi
[ -n "$prefix" ] || prefix="$def_prefix"
prefix=$(expand "$prefix")
if [ -z "$bindir" ]; then
  [ "$have_tty" = y ] && [ "$yes" = n ] && [ "$uninstall" = n ] && { prompt "Install the wpmu program into which folder?" "$prefix/bin"; bindir="$ANS"; } || bindir="$prefix/bin"
fi
# your own install keeps wpmu's files with the rest of its things, in ~/.wpmu/lib/wpmu
def_libdir="$prefix/lib/wpmu"
if [ "$scope" != global ] && [ "$prefix" = "$HOME" ]; then def_libdir="$HOME/.wpmu/lib/wpmu"; fi
if [ -z "$libdir" ]; then
  [ "$have_tty" = y ] && [ "$yes" = n ] && [ "$uninstall" = n ] && { prompt "Install the wpmu library into which folder?" "$def_libdir"; libdir="$ANS"; } || libdir="$def_libdir"
fi
bindir=$(expand "$bindir"); libdir=$(expand "$libdir")
case "$bindir" in /*) ;; *) bindir="$PWD/$bindir" ;; esac
case "$libdir" in /*) ;; *) libdir="$PWD/$libdir" ;; esac
[ "$libdir" != "/" ] && [ "$bindir" != "/" ] || die "refusing to use / as an install folder"

# --- privileges: global installs may need sudo --------------------------------------------------------
SUDO=""
need_root() { # need_root DIR: does installing into DIR (or its nearest existing parent) need root?
  d="$1"; while [ ! -d "$d" ]; do d=$(dirname "$d"); done
  [ ! -w "$d" ]
}
if need_root "$bindir" || need_root "$libdir"; then
  if [ "$(id -u)" = 0 ]; then SUDO=""
  elif command -v sudo >/dev/null 2>&1; then
    SUDO="sudo"
    say "Installing into $bindir and $libdir needs administrator rights; sudo will ask for your password."
  else
    die "cannot write to $bindir / $libdir and sudo is not available; run this as root, or install for yourself with --user"
  fi
fi
run() { if [ -n "$SUDO" ]; then $SUDO "$@"; else "$@"; fi; }

# gtf is the program's name from before the rename: it is always installed. A real gtf found there
# (an install from before the rename) is kept as gtf.old first.
link_gtf() {
  g="$bindir/gtf"
  if [ -e "$g" ] && [ ! -L "$g" ]; then
    run rm -f "$g.old"
    run mv "$g" "$g.old"
  fi
  run rm -f "$g"
  run ln -s wpmu "$g"
}
ours() { [ -L "$1" ] && [ "$(readlink "$1")" = wpmu ]; }
# other_tf: a tf that is not ours, in the install folder or on the PATH (TinyFugue, or anything else)
other_tf() {
  t="$bindir/tf"
  if { [ -e "$t" ] || [ -L "$t" ]; } && ! ours "$t"; then echo "$t"; return 0; fi
  t=$(command -v tf 2>/dev/null) || return 1
  case "$t" in /*) ;; *) return 1 ;; esac
  ! ours "$t" && echo "$t"
}
link_tf() {
  [ "$want_tf" = y ] || return 0
  ours "$bindir/tf" || run ln -s wpmu "$bindir/tf"
}
# choose_tf: what the switch said, else what this install chose before, else ask (no is the default)
choose_tf() {
  if [ -z "$want_tf" ]; then
    case "$(sed -n 's/.*"tf": *\([a-z]*\).*/\1/p' "$record" 2>/dev/null | head -n1)" in true) want_tf=y ;; false) want_tf=n ;; esac
  fi
  if [ "$want_tf" != n ] && found=$(other_tf); then
    [ "$want_tf" != y ] || say "There is already a tf at $found; leaving it alone."
    want_tf=n
  fi
  if [ -z "$want_tf" ]; then yesno "Also install it as tf, so typing tf starts wpmu?" n; want_tf="$ANS"; fi
}

record="$libdir/install.json"

# an install from before has its files in ~/lib/wpmu: move them here, once
homelib="$HOME/lib/wpmu"
if [ "$libdir" = "$HOME/.wpmu/lib/wpmu" ] && [ ! -d "$libdir" ] && [ -f "$homelib/install.json" ]; then
  mkdir -p "$(dirname "$libdir")"
  run mv "$homelib" "$libdir"
  sed "s#\"libdir\": *\"[^\"]*\"#\"libdir\": \"$libdir\"#" "$libdir/install.json" > "$libdir/install.json.new" && run mv "$libdir/install.json.new" "$libdir/install.json"
  [ ! -s "$libdir/tf/local.tf" ] || [ -f "$libdir/local.tf" ] || run cp "$libdir/tf/local.tf" "$libdir/local.tf"
  # (wpmu-ui is gone, replaced by cairn; an old install's copy is cleaned away with the rest)
  # (wpmu-ui is gone, replaced by cairn; an old install's copy is cleaned away with the rest)
  for d in tf cairn-tf help wpmu-ui mudlet-lua gtf TF-NOTICE.md; do run rm -rf "$libdir/$d"; done
  [ ! -d "$homelib.old" ] || run rm -r "$homelib.old"
  rmdir "$HOME/lib" 2>/dev/null || true
  say "Moved wpmu's files from $homelib to $libdir."
fi

# --- an install from before the rename (gtf) ------------------------------------------------------------
oldlib="$(dirname "$libdir")/gtf"
# old_gtf: the old library is there, written by the old installer, and is not the folder in use
old_gtf() { [ "$oldlib" != "$libdir" ] && [ -f "$oldlib/install.json" ]; }
# drop_old_gtf: remove what the old installer put there; the new library keeps its local.tf
drop_old_gtf() {
  old_gtf || return 0
  for f in local.tf tf/local.tf; do
    if [ -s "$oldlib/$f" ] && [ ! -f "$libdir/$f" ]; then run mkdir -p "$libdir/$(dirname "$f")"; run cp "$oldlib/$f" "$libdir/$f"; fi
  done
  # the program, only when the record says it was installed into this folder
  if grep -q "\"bindir\": *\"$bindir\"" "$oldlib/install.json"; then
    [ ! -f "$bindir/gtf" ] || [ -L "$bindir/gtf" ] || run rm -f "$bindir/gtf"
    run rm -f "$bindir/gtf.old" "$bindir/gtf.new"
  fi
  for d in "$oldlib" "$oldlib.old" "$oldlib.new"; do [ ! -d "$d" ] || run rm -r "$d"; done
  say "Removed the old gtf program and library ($oldlib). Your ~/.gtfrc, ~/.gtf and TinyFugue files are as they were."
}

# --- uninstall ----------------------------------------------------------------------------------------
if [ "$uninstall" = y ]; then
  [ -f "$record" ] || die "no wpmu installation found (missing $record); pass --global/--prefix/--libdir as when installing"
  if [ "$yes" = n ] && [ "$have_tty" = y ]; then
    yesno "Remove wpmu from $bindir and $libdir? (your ~/.wpmu settings stay)" n
    [ "$ANS" = y ] || { say "Nothing removed."; exit 0; }
  fi
  run rm -f "$bindir/wpmu" "$bindir/wpmu.old" "$bindir/wpmu.new"
  run rm -rf "$(dirname "$bindir")/share/waypointmu/libs"
  ! ours "$bindir/gtf" || run rm -f "$bindir/gtf"
  ! ours "$bindir/tf" || run rm -f "$bindir/tf"
  run rm -f "$bindir/gtf.old"
  drop_old_gtf
  run rm -r "$libdir" 2>/dev/null || true
  [ ! -d "$libdir.old" ] || run rm -r "$libdir.old"
  say "wpmu removed."
  exit 0
fi

# --- environment --------------------------------------------------------------------------------------
if command -v curl >/dev/null 2>&1; then
  get() { curl -fsSL "$1"; }
  getfile() { curl -fsSL -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then
  get() { wget -qO- "$1"; }
  getfile() { wget -qO "$2" "$1"; }
else
  die "need curl or wget"
fi
case "$(uname -s)" in
  Linux) os=linux ;;
  FreeBSD) os=freebsd ;;
  Darwin) os=darwin ;;
  *) die "this installer supports Linux, FreeBSD and macOS (got $(uname -s))" ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  i386|i686|armv7*|armv8l) die "there is no 32-bit build of wpmu (this machine says $(uname -m)); build it from source with Go" ;;
  *) die "unsupported CPU: $(uname -m)" ;;
esac
label="$os-$arch"

# --- which release ------------------------------------------------------------------------------------
tag=""
case "$version" in
  "") ;;
  v*) tag="$version" ;;
  *-*) tag="v$version" ;;
  *) tag="v${version}-rel" ;;   # --version 0.0.2 means the final release tag v0.0.2-rel
esac
if [ -z "$tag" ]; then
  want_pre=y; [ "$channel" = stable ] && want_pre=n
  tag=$(get "$API_BASE/repos/$REPO/releases?per_page=30" | tr ',{}' '\n\n\n' | awk -v pre="$want_pre" '
    /"tag_name"/ { t=$0; sub(/.*"tag_name"[ ]*:[ ]*"/, "", t); sub(/".*/, "", t); draft=""; next }
    /"draft"/ { draft=($0 ~ /true/) ? "t" : "f"; next }
    /"prerelease"/ { p=($0 ~ /true/) ? "t" : "f"; if (draft != "t" && (pre == "y" || p == "f")) { print t; exit } }') || true
  if [ -z "$tag" ]; then
    # the API allows only 60 calls an hour per IP address; the release feed is not rate limited
    tags=$(get "$WEB_BASE/$REPO/releases.atom" 2>/dev/null | sed -n 's#.*<id>tag:github.com,2008:Repository/[0-9]*/\(v[^<]*\)</id>.*#\1#p') || tags=""
    if [ "$want_pre" = y ]; then tag=$(printf '%s\n' "$tags" | head -n1)
    else tag=$(printf '%s\n' "$tags" | grep -E -e '-(rel|r\.[0-9]+)$' | head -n1) || tag=""; fi
  fi
  [ -n "$tag" ] || die "could not find a release; see https://github.com/$REPO/releases"
fi
num="${tag#v}"; num="${num%-rel}"
file="wpmu-$num-$label.tar.gz"

choose_tf
if [ "$want_tf" = y ]; then tf_json=true; else tf_json=false; fi

# --- already current? ---------------------------------------------------------------------------------
if [ -x "$bindir/wpmu" ] && [ -f "$record" ]; then
  have=$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' "$record" | head -n1) || have=""
  if [ "$have" = "$num" ]; then
    drop_old_gtf
    link_gtf
    link_tf
    say "wpmu $num is already installed in $bindir (up to date)."
    exit 0
  fi
fi

if [ -z "$want_check" ]; then
  yesno "Check for a newer wpmu once a day (it only tells you; /update -y installs)?" y
  want_check="$ANS"
fi

# --- download and verify ------------------------------------------------------------------------------
tmp=$(mktemp -d)
trap 'rm -r "$tmp" 2>/dev/null || true' EXIT INT TERM
say "Downloading $file ..."
getfile "$DL_BASE/$tag/$file" "$tmp/$file" || die "download failed: $DL_BASE/$tag/$file"
getfile "$DL_BASE/$tag/SHA256SUMS" "$tmp/SHA256SUMS" || die "could not download SHA256SUMS; refusing to install an unverified file"
want=$(grep " \*\{0,1\}$file\$" "$tmp/SHA256SUMS" | cut -d' ' -f1)
[ -n "$want" ] || die "SHA256SUMS has no entry for $file"
if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$tmp/$file" | cut -d' ' -f1)
elif command -v sha256 >/dev/null 2>&1; then got=$(sha256 -q "$tmp/$file")
elif command -v shasum >/dev/null 2>&1; then got=$(shasum -a 256 "$tmp/$file" | cut -d' ' -f1)
else die "no sha256sum/sha256/shasum found to verify the download"; fi
[ "$got" = "$want" ] || die "checksum mismatch, not installing"
say "Checksum OK."
tar -xzf "$tmp/$file" -C "$tmp"
src="$tmp/wpmu-$num-$label"
[ -x "$src/bin/wpmu" ] && [ -d "$src/lib/wpmu" ] || die "the release archive does not look right"

# --- install ------------------------------------------------------------------------------------------
run mkdir -p "$bindir" "$(dirname "$libdir")"

# library: stage next to the destination, keep the user's local.tf, swap in, keep the old one as .old
[ ! -d "$libdir.new" ] || run rm -r "$libdir.new"
run cp -R "$src/lib/wpmu" "$libdir.new"
# the client loads local.tf from the tf/ library folder; one at the library root is kept as well
[ ! -f "$libdir/local.tf" ] || run cp "$libdir/local.tf" "$libdir.new/local.tf"
if [ -s "$libdir/tf/local.tf" ]; then run mkdir -p "$libdir.new/tf"; run cp "$libdir/tf/local.tf" "$libdir.new/tf/local.tf"; fi
printf '{\n  "scope": "%s",\n  "bindir": "%s",\n  "libdir": "%s",\n  "version": "%s",\n  "repo": "%s",\n  "tf": %s\n}\n' \
  "$scope" "$bindir" "$libdir" "$num" "$REPO" "$tf_json" > "$tmp/install.json"
run cp "$tmp/install.json" "$libdir.new/install.json"
if [ -d "$libdir" ]; then
  [ ! -d "$libdir.old" ] || run rm -r "$libdir.old"
  run mv "$libdir" "$libdir.old"
fi
run mv "$libdir.new" "$libdir"

# program: replace atomically (safe even while an old wpmu is running), keep the old one as wpmu.old
run cp "$src/bin/wpmu" "$bindir/wpmu.new"
run chmod 755 "$bindir/wpmu.new"
[ ! -f "$bindir/wpmu" ] || run cp -p "$bindir/wpmu" "$bindir/wpmu.old"
run mv "$bindir/wpmu.new" "$bindir/wpmu"
# the signed base libraries that ride beside the program (the program installs them at its first start)
shipped="$(dirname "$bindir")/share/waypointmu/libs"
if [ -d "$src/share/waypointmu/libs" ]; then
  run mkdir -p "$shipped"
  run cp "$src"/share/waypointmu/libs/*.mudcpk "$shipped/"
fi
drop_old_gtf
link_gtf
link_tf

# the update-check setting belongs to the user, not to the machine
if [ "$want_check" = n ]; then
  mkdir -p "$HOME/.wpmu"
  if [ ! -f "$HOME/.wpmu/config.json" ]; then
    printf '{\n  "update_check": false\n}\n' > "$HOME/.wpmu/config.json"
  fi
fi

say ""
say "Installed wpmu $num:"
also="$bindir/gtf"
[ "$want_tf" != y ] || also="$also, $bindir/tf"
say "  program  $bindir/wpmu (also $also)"
say "  library  $libdir"
case ":$PATH:" in
  *":$bindir:"*) say ""; say "Start it with:  wpmu" ;;
  *) say ""; say "$bindir is not in your PATH. Add it (for example to ~/.profile):"; say "  export PATH=\"$bindir:\$PATH\""; say "or start it with:  $bindir/wpmu" ;;
esac
# --- the standard libraries (for the user installing; others are offered them at their first start) ---------
if [ "$scope" = user ] && "$bindir/wpmu" --help 2>&1 | grep -q -- '--fetch-libs'; then
  if [ -z "$want_libs" ]; then yesno "Download the standard libraries now (TinyFugue library, help, wpmu's TF library)?" y; want_libs="$ANS"; fi
  if [ "$want_libs" = y ]; then
    "$bindir/wpmu" --fetch-libs --yes || say "The libraries could not be downloaded now; wpmu offers them again when it starts."
  fi
fi
for g in /usr/local/lib/gtf "$HOME/lib/gtf"; do
  if [ "$g" != "$oldlib" ] && [ -f "$g/install.json" ]; then
    say "An older gtf install is still in $g; to remove it, run this script again for that location (--user or --global)."
  fi
done
say "Keep it current with /update (says what is new) and /update -y (installs). Your own files live in ~/.wpmu."
