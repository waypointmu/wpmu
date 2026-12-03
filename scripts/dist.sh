#!/bin/sh
# Builds the release tarball for one platform:
#
#   scripts/dist.sh VERSION GOOS GOARCH [GOARM]     -> dist/wpmu-VERSION-<os>-<arch>.tar.gz
#
# The tarball unpacks to wpmu-VERSION-<label>/ with
#   bin/wpmu             the static client binary
#   lib/wpmu/{tf,wpmu,gtf,docs}   (the demos are in wpmu/examples)   the library directory (what install.sh puts in <prefix>/lib/wpmu)
#                                 gtf/ is a copy of wpmu/ for scripts that /load %{GTFLIBDIR}/gtf/... from before the rename
# Transition: it also writes dist/gtf-VERSION-<label>.tar.gz in the old layout (bin/gtf, lib/gtf), so gtf
# binaries from before the rename can still update themselves; drop it once no gtf release is in use.
#   install.sh README.md LICENSE
# and `scripts/dist.sh --sums` writes dist/SHA256SUMS for everything in dist/.
set -eu
cd "$(dirname "$0")/.."

if [ "${1:-}" = "--sums" ]; then
  cd dist
  files=$(ls wpmu-*.tar.gz gtf-*.tar.gz wpmu_*.deb wpmu-*.rpm 2>/dev/null || true)
  # shellcheck disable=SC2086
  if command -v sha256sum >/dev/null 2>&1; then sha256sum $files > SHA256SUMS
  else shasum -a 256 $files > SHA256SUMS; fi
  cat SHA256SUMS
  exit 0
fi

[ $# -ge 3 ] || { echo "usage: $0 VERSION GOOS GOARCH [GOARM]   |   $0 --sums" >&2; exit 2; }
ver="${1#v}"; ver="${ver%-rel}"
os="$2"; arch="$3"; arm="${4:-}"
[ -n "$ver" ] && [ -n "$os" ] && [ -n "$arch" ] || { echo "version, GOOS and GOARCH must not be empty" >&2; exit 2; }
# the version is the VERSION file (embedded at compile time); a release must be built from a tree whose
# VERSION matches the tag. WPMU_VERSION_OVERRIDE=1 builds the tree as another version (packaging tests only).
vflag=""
if [ "$ver" != "$(tr -d '[:space:]' < VERSION)" ]; then
  [ -n "${WPMU_VERSION_OVERRIDE:-}" ] || { echo "version $ver does not match the VERSION file ($(tr -d '[:space:]' < VERSION)); bump VERSION first" >&2; exit 2; }
  vflag="-X github.com/itsnotyoutoday/wpmu/internal/client.versionOverride=$ver"
fi

label="$os-$arch"; [ "$arch" = arm ] && label="$os-armv7"
d="wpmu-$ver-$label"
stage="dist/.stage-$d"
[ -d "$stage" ] && rm -r "$stage"
mkdir -p "$stage/$d/bin" "$stage/$d/lib/wpmu"

CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" GOARM="$arm" go build -trimpath \
  -ldflags "-s -w $vflag" \
  -o "$stage/$d/bin/wpmu" ./cmd/wpmu

# Libraries are never compiled into the binary (waypointmu ruling R6); the archive bundles them so an
# offline install works: tf-lib is the pinned copy of the signed tf-lib release (testdata/libs, checked
# by TestPinnedLibsMatchReleases), wpmu-lib is wpmu's own scripts.
cp -R testdata/libs/tf-lib "$stage/$d/lib/wpmu/tf"
cp -R gtflib/wpmu "$stage/$d/lib/wpmu/wpmu"
cp -R gtflib/wpmu "$stage/$d/lib/wpmu/gtf"
cp testdata/libs/tf-lib/TF-NOTICE.md "$stage/$d/lib/wpmu/TF-NOTICE.md"
# The other libraries (cmcp-0.2, wpmu-ui, mudlet-lua): pinned copies of their signed waypointmu-libs
# releases (testdata/libs/<id>-<version>.manifest.json, checked by TestPinnedLibsMatchReleases).
for x in wpmu-ui cmcp-0.2 mudlet-lua; do cp -R "testdata/libs/$x" "$stage/$d/lib/wpmu/$x"; done
: > "$stage/$d/lib/wpmu/tf/local.tf"  # the site file stdlib.tf loads; install.sh keeps an existing one
chmod -R u+w "$stage/$d/lib/wpmu"
mkdir -p "$stage/$d/lib/wpmu/docs"
cp docs/*.md "$stage/$d/lib/wpmu/docs/"
cp README.md LICENSE install.sh "$stage/$d/"
chmod 755 "$stage/$d/bin/wpmu" "$stage/$d/install.sh"

tar -C "$stage" -czf "dist/$d.tar.gz" "$d"
echo "dist/$d.tar.gz"

# the same release in the layout gtf binaries from before the rename expect
old="gtf-$ver-$label"
mv "$stage/$d" "$stage/$old"
mv "$stage/$old/bin/wpmu" "$stage/$old/bin/gtf"
mv "$stage/$old/lib/wpmu" "$stage/$old/lib/gtf"
tar -C "$stage" -czf "dist/$old.tar.gz" "$old"
rm -r "$stage"
echo "dist/$old.tar.gz"
