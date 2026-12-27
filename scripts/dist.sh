#!/bin/sh
# Builds the release tarball for one platform:
#
#   scripts/dist.sh VERSION GOOS GOARCH [GOARM]     -> dist/wpmu-VERSION-<os>-<arch>.tar.gz
#                                                      (Windows: dist/wpmu-VERSION-windows-<arch>.zip)
#
# The tarball unpacks to wpmu-VERSION-<label>/ with
#   bin/wpmu             the static client binary
#   bin/gtf              the same program under its name from before the rename (a symlink; gtf.exe on Windows)
#   lib/wpmu/{wpmu,docs}   (the demos are in wpmu/examples)   the library directory (what install.sh puts in <prefix>/lib/wpmu)
#                                 gtf/ is a copy of wpmu/ for scripts that /load %{GTFLIBDIR}/gtf/... from before the rename
# Transition: it also writes dist/gtf-VERSION-<label>.tar.gz in the old layout (bin/gtf, lib/gtf), so gtf
# binaries from before the rename can still update themselves; drop it once no gtf release is in use.
#   share/waypointmu/libs   the signed base libraries (.mudcpk) the program installs at its first start (scripts/shipped.sh)
#   install.sh README.md LICENSE
# The Windows zip unpacks to the same layout with bin/wpmu.exe, no install.sh and no gtf archive, and
# with lib/wpmu/install.json, so the unpacked folder uses the libraries it bundles; without them
# (or with the zip's lib/ removed) the first start offers to fetch them into %APPDATA%\WaypointMU\libs.
# and `scripts/dist.sh --sums` writes dist/SHA256SUMS for everything in dist/.
set -eu
cd "$(dirname "$0")/.."

if [ "${1:-}" = "--sums" ]; then
  cd dist
  files=$(ls wpmu-*.tar.gz wpmu-*.zip gtf-*.tar.gz wpmu_*.deb wpmu-*.rpm 2>/dev/null || true)
  # shellcheck disable=SC2086
  if command -v sha256sum >/dev/null 2>&1; then sha256sum $files > SHA256SUMS
  else shasum -a 256 $files > SHA256SUMS; fi
  # GitHub stores a "~" in an uploaded file's name as ".": list the names people download
  sed 's/~/./g' SHA256SUMS > SHA256SUMS.new && mv SHA256SUMS.new SHA256SUMS
  cat SHA256SUMS
  exit 0
fi

[ $# -ge 3 ] || { echo "usage: $0 VERSION GOOS GOARCH [GOARM]   |   $0 --sums" >&2; exit 2; }
ver="${1#v}"; ver="${ver%-rel}"
os="$2"; arch="$3"; arm="${4:-}"
[ -n "$ver" ] && [ -n "$os" ] && [ -n "$arch" ] || { echo "version, GOOS and GOARCH must not be empty" >&2; exit 2; }
# a release must be built from the tree that counts to this version (scripts/version.sh).
# WPMU_VERSION_OVERRIDE=1 builds the tree as another version (packaging tests only).
if [ -z "${WPMU_VERSION_OVERRIDE:-}" ]; then
  here=$(./scripts/version.sh)
  [ "$ver" = "$here" ] || { echo "version $ver does not match this tree ($here); see scripts/version.sh" >&2; exit 2; }
fi
pkg=github.com/waypointmu/wpmu/internal/client
vflag="-X $pkg.versionOverride=$ver -X $pkg.buildSource=$(./scripts/version.sh source)"

label="$os-$arch"; [ "$arch" = arm ] && label="$os-armv7"
d="wpmu-$ver-$label"
stage="dist/.stage-$d"
[ -d "$stage" ] && rm -r "$stage"
mkdir -p "$stage/$d/bin" "$stage/$d/lib/wpmu"
exe=wpmu; [ "$os" = windows ] && exe=wpmu.exe

CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" GOARM="$arm" go build -trimpath \
  -ldflags "-s -w $vflag" \
  -o "$stage/$d/bin/$exe" ./cmd/wpmu

# gtf is the program's name from before the rename: ship it beside wpmu so both work (a symlink
# where the filesystem has them, a copy of the .exe on Windows).
if [ "$os" = windows ]; then
  cp "$stage/$d/bin/$exe" "$stage/$d/bin/gtf.exe"
else
  ln -s wpmu "$stage/$d/bin/gtf"
fi

# Libraries are never compiled into the binary (waypointmu ruling R6). The archive carries wpmu's own
# scripts, and the signed base libraries as files beside the program (below).
cp -R gtflib/wpmu "$stage/$d/lib/wpmu/wpmu"
chmod -R u+w "$stage/$d/lib/wpmu"
mkdir -p "$stage/$d/lib/wpmu/docs"
cp docs/*.md "$stage/$d/lib/wpmu/docs/"
# VERSION says which program these scripts belong to: wpmu uses a scripts folder only when this matches,
# whoever installed it (an installer, a package manager, an unpacked archive)
printf '%s\n' "$ver" > "$stage/$d/lib/wpmu/VERSION"
# the signed base libraries ride beside the program, in share/waypointmu/libs: a first start installs them with
# no download, and what the user downloaded or updated in ~/.wpmu overrides them (waypointmu/pkg shipped.go)
./scripts/shipped.sh "$stage/$d/share/waypointmu/libs" tf-lib cairn-tf help \
  layout-core waypoint-art-kit waypoint-contrib waypoint-chat waypoint-vitals waypoint-mapper waypoint-room
if [ "$os" = windows ]; then
  cp README.md LICENSE "$stage/$d/"
  # the unpacked folder is the install: lib/wpmu next to bin/ is found
  printf '{\n  "scope": "user",\n  "bindir": "",\n  "libdir": "",\n  "version": "%s"\n}\n' "$ver" > "$stage/$d/lib/wpmu/install.json"
  rm -f "dist/$d.zip"
  ( cd "$stage" && python3 -m zipfile -c "../$d.zip" "$d" )
  rm -r "$stage"
  echo "dist/$d.zip"
  exit 0
fi
cp README.md LICENSE install.sh "$stage/$d/"
chmod 755 "$stage/$d/bin/wpmu" "$stage/$d/install.sh"

tar -C "$stage" -czf "dist/$d.tar.gz" "$d"
echo "dist/$d.tar.gz"

# the same release in the layout gtf binaries from before the rename expect
old="gtf-$ver-$label"
mv "$stage/$d" "$stage/$old"
rm -f "$stage/$old/bin/gtf"
mv "$stage/$old/bin/wpmu" "$stage/$old/bin/gtf"
mv "$stage/$old/lib/wpmu" "$stage/$old/lib/gtf"
tar -C "$stage" -czf "dist/$old.tar.gz" "$old"
rm -r "$stage"
echo "dist/$old.tar.gz"
