#!/bin/sh
# End-to-end test of install.sh and `wpmu --update` against a fake GitHub (a local web server):
#
#   scripts/test_install.sh
#
# Builds two release tarballs for this machine (0.0.2-alpha1 and 0.0.3-alpha1), serves them, installs the older
# one into a temporary prefix, checks that `wpmu --update` sees and installs the newer one (binary AND
# library, keeping local.tf), then re-runs the installer and uninstalls. Needs go, python3, curl.
set -eu
cd "$(dirname "$0")/.."
T=$(mktemp -d)
trap 'kill "$SRV" 2>/dev/null || true; rm -r "$T"' EXIT INT TERM
ok() { printf 'ok   %s\n' "$*"; }
fail() { printf 'FAIL %s\n' "$*" >&2; exit 1; }

export WPMU_VERSION_OVERRIDE=1   # build this one tree as two different versions
os=$(go env GOOS); arch=$(go env GOARCH); label="$os-$arch"
mkdir -p dist
for v in 0.0.2-alpha1 0.0.3-alpha1; do ./scripts/dist.sh "$v" "$os" "$arch" >/dev/null; done

# the fake server: /dl/<tag>/<file> and /api/repos/test/wpmu/releases
mkdir -p "$T/srv/api/repos/test/wpmu" "$T/srv/dl"
PORT=$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1])')
BASE="http://127.0.0.1:$PORT"
for v in 0.0.2-alpha1 0.0.3-alpha1; do
  mkdir -p "$T/srv/dl/v$v"
  cp "dist/wpmu-$v-$label.tar.gz" "$T/srv/dl/v$v/"
  ( cd dist && if command -v sha256sum >/dev/null 2>&1; then sha256sum "wpmu-$v-$label.tar.gz"; else shasum -a 256 "wpmu-$v-$label.tar.gz"; fi ) > "$T/srv/dl/v$v/SHA256SUMS"
done
python3 - "$T/srv/api/repos/test/wpmu/releases" "$BASE" "$label" <<'PY'
import json, sys
out, base, label = sys.argv[1:4]
rels = []
for v in ("0.0.3-alpha1", "0.0.2-alpha1"):   # newest first, like GitHub
    tag = "v" + v
    rels.append({"tag_name": tag, "draft": False, "prerelease": True, "assets": [
        {"name": f"wpmu-{v}-{label}.tar.gz", "browser_download_url": f"{base}/dl/{tag}/wpmu-{v}-{label}.tar.gz"},
        {"name": "SHA256SUMS", "browser_download_url": f"{base}/dl/{tag}/SHA256SUMS"}]})
json.dump(rels, open(out, "w"))
PY
( cd "$T/srv" && exec python3 -m http.server "$PORT" --bind 127.0.0.1 >/dev/null 2>&1 ) &
SRV=$!
i=0; until curl -fs "$BASE/api/repos/test/wpmu/releases" >/dev/null 2>&1; do i=$((i+1)); [ $i -lt 50 ] || fail "fake server did not start"; sleep 0.1; done

export WPMU_REPOSITORY="$T/no-repository"   # the installer's library download never reaches the network
export WPMU_REPO=test/wpmu WPMU_API_BASE="$BASE/api" WPMU_RELEASE_BASE="$BASE/dl"
export WPMU_UPDATE_API="$BASE/api" WPMU_UPDATE_REPO=test/wpmu
export HOME="$T/home"; mkdir -p "$HOME"
P="$T/prefix"

# 1. install the older release into a user prefix
sh install.sh --yes --prefix "$P" --version 0.0.2-alpha1 --no-update-check >"$T/out1" 2>&1 || { cat "$T/out1"; fail "install"; }
[ -x "$P/bin/wpmu" ] && [ -f "$P/lib/wpmu/wpmu/startup.tf" ] && [ -f "$P/lib/wpmu/wpmu/examples/lcars.tf" ] || fail "files missing after install"
[ ! -e "$P/lib/wpmu/tf" ] && [ ! -e "$P/lib/wpmu/help" ] || fail "libraries were put in the install folder"
grep -q '"version": "0.0.2-alpha1"' "$P/lib/wpmu/install.json" || fail "install.json version"
"$P/bin/wpmu" --version | grep -q "0.0.2-alpha1" || fail "installed binary version"
[ -L "$P/bin/gtf" ] && [ "$(readlink "$P/bin/gtf")" = wpmu ] || fail "gtf alias not installed"
"$P/bin/gtf" --version | grep -q "0.0.2-alpha1" || fail "gtf alias does not run"
grep -q '"update_check": false' "$HOME/.wpmu/config.json" || fail "update_check setting not written"
ok "install (binary, library, examples, record, setting)"

# 1b. tf only when asked for, kept on a rerun, an existing one never replaced, removed with wpmu
[ ! -e "$P/bin/tf" ] || fail "tf installed without being asked for"
A="$T/alias"
sh install.sh --yes --prefix "$A" --version 0.0.2-alpha1 --tf >"$T/outa" 2>&1 || { cat "$T/outa"; fail "install with --tf"; }
if command -v tf >/dev/null 2>&1; then [ ! -e "$A/bin/tf" ] || fail "tf added beside another tf"
else [ "$(readlink "$A/bin/tf")" = wpmu ] || fail "tf alias not installed"; fi
rm -f "$A/bin/tf"
sh install.sh --yes --prefix "$A" --version 0.0.3-alpha1 >"$T/outa" 2>&1 || { cat "$T/outa"; fail "rerun"; }
command -v tf >/dev/null 2>&1 || [ "$(readlink "$A/bin/tf")" = wpmu ] || fail "a rerun forgot --tf"
sh install.sh --yes --prefix "$A" --uninstall >"$T/outa" 2>&1 || { cat "$T/outa"; fail "uninstall aliases"; }
[ ! -L "$A/bin/tf" ] && [ ! -L "$A/bin/gtf" ] || fail "uninstall left an alias"
mkdir -p "$A/bin"; echo "TinyFugue" > "$A/bin/tf"
sh install.sh --yes --prefix "$A" --version 0.0.2-alpha1 --tf >"$T/outa" 2>&1 || { cat "$T/outa"; fail "install beside tf"; }
[ "$(cat "$A/bin/tf")" = TinyFugue ] || fail "an existing tf was replaced"
ok "tf alias"

# 1c. an install from before the rename: its program and library go, the user's own files stay
O="$T/oldgtf"
mkdir -p "$O/bin" "$O/lib/gtf/tf" "$HOME/.gtf"
echo old > "$O/bin/gtf"; chmod 755 "$O/bin/gtf"
printf '{\n  "bindir": "%s"\n}\n' "$O/bin" > "$O/lib/gtf/install.json"
echo '/echo mine' > "$O/lib/gtf/local.tf"
echo '/echo rc' > "$HOME/.gtfrc"; echo world > "$HOME/tiny.world"
sh install.sh --yes --prefix "$O" --version 0.0.2-alpha1 >"$T/outg" 2>&1 || { cat "$T/outg"; fail "install over gtf"; }
[ "$(readlink "$O/bin/gtf")" = wpmu ] && [ ! -e "$O/bin/gtf.old" ] || fail "old gtf program left behind"
[ ! -d "$O/lib/gtf" ] || fail "old gtf library left behind"
grep -q mine "$O/lib/wpmu/local.tf" || fail "local.tf not carried over"
[ -f "$HOME/.gtfrc" ] && [ -f "$HOME/tiny.world" ] && [ -d "$HOME/.gtf" ] || fail "a user file was removed"
rm -r "$HOME/.gtf" "$HOME/.gtfrc" "$HOME/tiny.world"
ok "upgrade from gtf"

# 2. the user's own local.tf survives an update
echo '/echo mine' > "$P/lib/wpmu/local.tf"

# 3. wpmu --update says what is new, without installing
"$P/bin/wpmu" --update >"$T/out2" 2>&1 || { cat "$T/out2"; fail "--update check"; }
grep -q "Update available: wpmu 0.0.2-alpha1 -> 0.0.3-alpha1" "$T/out2" || { cat "$T/out2"; fail "--update did not report the new version"; }
"$P/bin/wpmu" --version | grep -q "0.0.2-alpha1" || fail "check installed something"
ok "wpmu --update reports 0.0.3-alpha1"

# 4. wpmu --update -y installs it (binary and library), started through the gtf alias
"$P/bin/gtf" --update -y >"$T/out3" 2>&1 || { cat "$T/out3"; fail "--update -y"; }
"$P/bin/wpmu" --version | grep -q "0.0.3-alpha1" || { cat "$T/out3"; fail "binary not updated"; }
[ -L "$P/bin/gtf" ] && [ "$(readlink "$P/bin/gtf")" = wpmu ] || fail "gtf alias broken by update"
"$P/bin/gtf" --version | grep -q "0.0.3-alpha1" || fail "gtf alias not updated"
grep -q '"version": "0.0.3-alpha1"' "$P/lib/wpmu/install.json" || fail "record not updated"
[ -f "$P/bin/wpmu.old" ] && [ -d "$P/lib/wpmu.old" ] || fail "previous version not kept"
grep -q "mine" "$P/lib/wpmu/local.tf" || fail "local.tf lost"
ok "wpmu --update -y (binary + library swapped, old kept, local.tf kept)"

# 5. up to date now
"$P/bin/wpmu" --update 2>&1 | grep -q "up to date" || fail "should be up to date"
ok "up to date after update"

# 6. the installer leaves an up-to-date install alone, and a downgrade by --version installs it
sh install.sh --yes --prefix "$P" --version 0.0.3-alpha1 2>&1 | grep -q "already installed" || fail "installer should skip the current version"
ok "re-running the installer is a no-op"

# 7. tampered download is refused
echo tamper >> "$T/srv/dl/v0.0.2-alpha1/wpmu-0.0.2-alpha1-$label.tar.gz"
if sh install.sh --yes --prefix "$T/p2" --version 0.0.2-alpha1 >"$T/out4" 2>&1; then fail "installed a tampered archive"; fi
grep -q "checksum mismatch" "$T/out4" || { cat "$T/out4"; fail "no checksum error"; }
[ ! -e "$T/p2/bin/wpmu" ] || fail "binary present after checksum failure"
ok "checksum mismatch refused"

# 8. libraries fetched into the data folder by an earlier wpmu: a version outside this wpmu's range
#    (wpmu-ui 0.0.9 where ^0.1.0 is needed) is never used, and `wpmu --libs` says why; with the newer
#    one fetched too (the old folder stays), the newer one is used.
H2="$T/home2"; L="$H2/.wpmu/lib/wpmu-ui"
mkdir -p "$L/0.0.9" "$L/0.1.0"
echo '// 0.0.9' > "$L/0.0.9/wpmu-ui.js"; echo '// 0.1.0' > "$L/0.1.0/wpmu-ui.js"
lock() { printf '{"schema":1,"libs":{"wpmu-ui":{"version":"%s","dir":"%s"}}}\n' "$1" "$L/$1" > "$H2/.wpmu/libs.lock"; }
lock 0.0.9
if HOME="$H2" "$P/bin/wpmu" --libs >"$T/out5" 2>&1; then cat "$T/out5"; fail "--libs: an outdated library counted as present"; fi
grep -qF 'wpmu-ui ^0.1.0: missing (wpmu-ui 0.0.9 is installed; this wpmu needs ^0.1.0' "$T/out5" || { cat "$T/out5"; fail "--libs did not say the installed wpmu-ui is too old"; }
lock 0.1.0
HOME="$H2" "$P/bin/wpmu" --libs >"$T/out6" 2>&1 || true
grep -qF "wpmu-ui ^0.1.0: $L/0.1.0" "$T/out6" || { cat "$T/out6"; fail "--libs: wpmu-ui 0.1.0 not used"; }
ok "an outdated library in the data folder is not used; the newer one is"

# your own install (no --prefix): files go to ~/.wpmu/lib/wpmu, and an older ~/lib/wpmu moves there
H3="$T/home3"; mkdir -p "$H3"
HOME="$H3" sh install.sh --yes --prefix "$H3" --libdir "$H3/lib/wpmu" --version 0.0.3-alpha1 --no-update-check >"$T/out7" 2>&1 || { cat "$T/out7"; fail "install into ~/lib"; }
mkdir -p "$H3/lib/wpmu/tf" "$H3/lib/wpmu/help"; echo '/echo mine' > "$H3/lib/wpmu/tf/local.tf"
HOME="$H3" sh install.sh --yes --version 0.0.3-alpha1 --no-update-check >"$T/out8" 2>&1 || { cat "$T/out8"; fail "upgrade of a ~/lib install"; }
[ -f "$H3/.wpmu/lib/wpmu/wpmu/startup.tf" ] || { cat "$T/out8"; fail "files not in ~/.wpmu/lib/wpmu"; }
[ ! -e "$H3/lib" ] || fail "~/lib left behind"
[ ! -e "$H3/.wpmu/lib/wpmu/help" ] || fail "old library copies kept"
grep -q mine "$H3/.wpmu/lib/wpmu/local.tf" "$H3/.wpmu/lib/wpmu/tf/local.tf" 2>/dev/null || fail "local.tf lost in the move"
grep -q "\"libdir\": *\"$H3/.wpmu/lib/wpmu\"" "$H3/.wpmu/lib/wpmu/install.json" || fail "record names the wrong folder"
ok "a ~/lib install moves to ~/.wpmu/lib/wpmu"

# 9. uninstall
sh install.sh --yes --prefix "$P" --uninstall >/dev/null 2>&1 || fail "uninstall"
[ ! -e "$P/bin/wpmu" ] && [ ! -e "$P/lib/wpmu" ] || fail "files left after uninstall"
[ ! -e "$P/bin/gtf" ] && [ ! -L "$P/bin/gtf" ] || fail "gtf alias left after uninstall"
ok "uninstall"
echo "all installer tests passed"
