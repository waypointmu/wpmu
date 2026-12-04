#!/bin/sh
# Builds the .deb and .rpm for one Linux architecture with nfpm:
#
#   scripts/package.sh VERSION GOARCH [GOARM]      -> dist/wpmu_<version>_<arch>.deb and dist/wpmu-<version>.<arch>.rpm
#
# GOARCH is amd64, arm64, 386 or arm (with GOARM=7). nfpm is run as `nfpm` when it is on PATH, otherwise
# with `go run` (needs network once). The packages install /usr/bin/wpmu and /usr/lib/wpmu, and record in
# /usr/lib/wpmu/install.json that the package manager owns them: /update only reports new versions there.
#
#   scripts/package.sh --windows VERSION GOARCH   -> dist/wpmu-<version>-windows-<arch>.zip
#
# makes the Windows package: the release zip (scripts/dist.sh) with bin/wpmu.exe and the bundled
# libraries. There is no MSI yet (docs/WINDOWS.md).
set -eu
cd "$(dirname "$0")/.."

if [ "${1:-}" = "--windows" ]; then
  [ $# -ge 3 ] || { echo "usage: $0 --windows VERSION GOARCH" >&2; exit 2; }
  exec ./scripts/dist.sh "$2" windows "$3"
fi

[ $# -ge 2 ] || { echo "usage: $0 VERSION GOARCH [GOARM]" >&2; exit 2; }
ver="${1#v}"; ver="${ver%-rel}"
goarch="$2"; arm="${3:-}"
[ -n "$ver" ] && [ -n "$goarch" ] || { echo "version and GOARCH must not be empty" >&2; exit 2; }
# the version is the VERSION file (embedded at compile time); a release must be built from a tree whose
# VERSION matches the tag. WPMU_VERSION_OVERRIDE=1 builds the tree as another version (packaging tests only).
vflag=""
if [ "$ver" != "$(tr -d '[:space:]' < VERSION)" ]; then
  [ -n "${WPMU_VERSION_OVERRIDE:-}" ] || { echo "version $ver does not match the VERSION file ($(tr -d '[:space:]' < VERSION)); bump VERSION first" >&2; exit 2; }
  vflag="-X github.com/itsnotyoutoday/wpmu/internal/client.versionOverride=$ver"
fi

nfarch="$goarch"; [ "$goarch" = arm ] && nfarch="arm${arm:-7}"

stage="dist/.pkg-root"
[ -d "$stage" ] && rm -r "$stage"
mkdir -p "$stage/bin" "$stage/lib/wpmu" "$stage/doc" dist

# -tags pkgbuild: the distribution build contains no GitHub fetch/install code (the package manager owns the files)
CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" GOARM="$arm" go build -trimpath -tags pkgbuild \
  -ldflags "-s -w $vflag" \
  -o "$stage/bin/wpmu" ./cmd/wpmu
chmod 755 "$stage/bin/wpmu"

# the libraries, as in the release archive (scripts/dist.sh): pinned copies of the signed releases
cp -R testdata/libs/tf-lib "$stage/lib/wpmu/tf"
: > "$stage/lib/wpmu/tf/local.tf"
cp -R gtflib/wpmu "$stage/lib/wpmu/wpmu"
cp testdata/libs/tf-lib/TF-NOTICE.md "$stage/lib/wpmu/TF-NOTICE.md"
for x in cairn-tf help wpmu-ui cmcp-0.2 mudlet-lua; do cp -R "testdata/libs/$x" "$stage/lib/wpmu/$x"; done
chmod -R u+w "$stage/lib/wpmu"
mkdir -p "$stage/lib/wpmu/docs"
cp docs/*.md "$stage/lib/wpmu/docs/"
cp README.md LICENSE "$stage/doc/"
printf '{\n  "scope": "package",\n  "managed_by": "package",\n  "bindir": "/usr/bin",\n  "libdir": "/usr/lib/wpmu",\n  "version": "%s"\n}\n' "$ver" > "$stage/lib/wpmu/install.json"

if command -v nfpm >/dev/null 2>&1; then NFPM="nfpm"; else NFPM="go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.41.1"; fi
export WPMU_VERSION="$ver" WPMU_ARCH="$nfarch"
for fmt in deb rpm; do
  $NFPM package --config packaging/nfpm.yaml --packager "$fmt" --target dist/
done
rm -r "$stage"
