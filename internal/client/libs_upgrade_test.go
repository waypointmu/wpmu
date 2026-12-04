// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/lang/tf/boot"
	"github.com/itsnotyoutoday/waypointmu/ledger"
	"github.com/itsnotyoutoday/waypointmu/pkg"
)

// installFake puts a library version under home's data folder and records it in libs.lock, as
// `wpmu --fetch-libs` leaves it (the lock names one version per library; an older folder stays).
func installFake(t *testing.T, home, id, version string) string {
	t.Helper()
	dir := filepath.Join(wpmuHome(home), "libs", id, version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id+".js"), []byte("// "+version+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lf, err := newLibs(home).Lock()
	if err != nil {
		t.Fatal(err)
	}
	lf.Libs[id] = pkg.LockEntry{Version: version, Dir: dir}
	b, _ := json.Marshal(lf)
	if err := os.WriteFile(filepath.Join(wpmuHome(home), "libs.lock"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// noBundledLibs keeps the repository's and the environment's library copies out of a test.
func noBundledLibs(t *testing.T) {
	t.Setenv("WPMU_SCRIPTLIBS", t.TempDir())
	t.Setenv("WPMU_HOME", "")
}

// An installed cmcp-0.2 outside wpmu's range (^0.4.0) counts as missing and says why; with the
// newer one installed too, the newer one is used.
func TestScriptLibOutsideRangeIsMissing(t *testing.T) {
	noBundledLibs(t)
	home := t.TempDir()
	installFake(t, home, cmcpExtID, "0.3.0")
	if d, ok := findScriptLib(home, cmcpExtID); ok {
		t.Fatalf("0.3.0 used from %s; wpmu needs %s", d, needFor(cmcpExtID).Range)
	}
	if got, want := libMissingWhy(home, cmcpExtID), "cmcp-0.2 0.3.0 is installed; this wpmu needs ^0.4.0"; got != want {
		t.Fatalf("why %q, want %q", got, want)
	}
	if n := missingNeeds(Config{HomeDir: home, LibDir: t.TempDir()}); !needsHave(n, cmcpExtID) {
		t.Fatalf("missing needs %v: cmcp-0.2 0.3.0 should count as missing", n)
	}
	// both old and new installed: the lock names 0.4.0, the 0.3.0 folder is still there
	want := installFake(t, home, cmcpExtID, "0.4.0")
	if d, ok := findScriptLib(home, cmcpExtID); !ok || d != want {
		t.Fatalf("found %q %v, want %q", d, ok, want)
	}
	if got := libMissingWhy(home, cmcpExtID); got != "cmcp-0.2 is not installed" {
		t.Fatalf("why %q", got) // nothing outdated any more
	}
}

func needsHave(ns []pkg.Need, id string) bool {
	for _, n := range ns {
		if n.ID == id {
			return true
		}
	}
	return false
}

// fakeSource is a library registry that offers 0.4.0 of every library and installs it like
// installFake; err makes Resolve fail (no network).
type fakeSource struct {
	t         *testing.T
	home      string
	err       error
	installed []string
}

func (f *fakeSource) Resolve(_ context.Context, needs []pkg.Need) ([]pkg.Missing, error) {
	if f.err != nil {
		return nil, f.err
	}
	var out []pkg.Missing
	for _, n := range needs {
		out = append(out, pkg.Missing{Need: n, Release: pkg.Release{Version: "0.4.0", Size: 1234, Licence: "MIT", URL: "https://example.org/" + n.ID}})
	}
	return out, nil
}

func (f *fakeSource) Install(_ context.Context, m pkg.Missing) (pkg.Found, error) {
	dir := installFake(f.t, f.home, m.Need.ID, m.Release.Version)
	f.installed = append(f.installed, m.Need.ID+" "+m.Release.Version)
	return pkg.Found{ID: m.Need.ID, Version: m.Release.Version, Dir: dir}, nil
}

// firstRunHome is a home with no library at all and a fake registry.
func firstRunHome(t *testing.T) (Config, *fakeSource) {
	noBundledLibs(t)
	home := t.TempDir()
	t.Setenv("WPMU_MUDLET_LUA", "")
	src := &fakeSource{t: t, home: home}
	old := newLibSource
	newLibSource = func(string) libSource { return src }
	t.Cleanup(func() { newLibSource = old })
	return Config{HomeDir: home}, src
}

// The terminal's first-run prompt offers only cairn-tf (the boot layer, which offers the rest from
// inside wpmu), and a yes is recorded in the ledger.
func TestFirstRunOffersOnlyCairn(t *testing.T) {
	cfg, src := firstRunHome(t)
	var out bytes.Buffer
	firstRunLibs(cfg, strings.NewReader("y\n"), &out)
	if strings.Join(src.installed, ",") != "cairn-tf 0.4.0" {
		t.Fatalf("installed %v\n%s", src.installed, out.String())
	}
	if !strings.Contains(out.String(), "cairn-tf 0.4.0") || strings.Contains(out.String(), "tf-lib") && !strings.Contains(out.String(), "It then offers tf-lib") {
		t.Fatalf("output:\n%s", out.String())
	}
	if ledger.Open(wpmuHome(cfg.HomeDir)).Lib(boot.LibID).Decision != ledger.Installed {
		t.Fatal("installed not recorded")
	}
}

// A no is recorded and not asked again; -L, --safe and --no-stdlib never ask.
func TestFirstRunCairnDeclined(t *testing.T) {
	cfg, src := firstRunHome(t)
	var out bytes.Buffer
	firstRunLibs(cfg, strings.NewReader("n\n"), &out)
	if len(src.installed) != 0 || !strings.Contains(out.String(), "/lib install cairn-tf") {
		t.Fatalf("installed %v\n%s", src.installed, out.String())
	}
	out.Reset()
	firstRunLibs(cfg, strings.NewReader("y\n"), &out)
	if out.Len() != 0 || len(src.installed) != 0 {
		t.Fatalf("asked again after a no:\n%s", out.String())
	}
	for _, c := range []Config{{HomeDir: t.TempDir(), LibDir: t.TempDir()}, {HomeDir: t.TempDir(), Mode: boot.Mode{Safe: true}}, {HomeDir: t.TempDir(), Mode: boot.Mode{NoStdlib: true}}} {
		out.Reset()
		firstRunLibs(c, strings.NewReader("y\n"), &out)
		if out.Len() != 0 {
			t.Fatalf("%+v asked:\n%s", c.Mode, out.String())
		}
	}
}

// Offline: one line, nothing recorded, wpmu goes on.
func TestFirstRunCairnOffline(t *testing.T) {
	cfg, src := firstRunHome(t)
	src.err = errors.New("network is unreachable")
	var out bytes.Buffer
	firstRunLibs(cfg, strings.NewReader(""), &out)
	if !strings.Contains(out.String(), "cannot reach the library registry: network is unreachable") {
		t.Fatalf("output:\n%s", out.String())
	}
	if ledger.Open(wpmuHome(cfg.HomeDir)).Exists() {
		t.Fatal("an offline start recorded a decision")
	}
}

// With only the old cmcp-0.2 installed (the upgrade declined), a CMCP game still gets CMCP: the
// built-in client, with one line saying why.
func TestCmcpOldLibFallsBackToBuiltin(t *testing.T) {
	noBundledLibs(t)
	c, scr, d := newCmcpTest(t, testServerConfig())
	installFake(t, c.cfg.HomeDir, cmcpExtID, "0.3.0")
	declineUpgrade(c.cfg.HomeDir, needFor(cmcpExtID))
	exec(c, "/connect localhost 4101")
	cmEventually(t, "server ready", func() bool { return d.gm() != nil && d.gm().srv.State() == session.SrvReady })
	cmEventually(t, "client ready", func() bool {
		var st session.State
		c.Do(func(*gtfparser.Interp) {
			if c.fg != nil && c.fg.cm != nil {
				st = c.fg.cm.UI().State
			}
		})
		return st == session.StateReady
	})
	const note = "cmcp-0.2 0.3.0 is installed; this wpmu needs ^0.4.0, so (unnamed1) uses"
	waitScreen(t, c, scr, note)
	var native, js bool
	c.Do(func(*gtfparser.Interp) { native, js = c.fg.cmcpNative, c.fg.cmcpJS })
	if !native || js {
		t.Fatalf("cmcpNative %v cmcpJS %v", native, js)
	}
	if n := strings.Count(scr.Text(), note); n != 1 {
		t.Fatalf("the notice appears %d times", n)
	}
}
