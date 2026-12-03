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

// An installed cmcp-0.2 outside wpmu's range (^0.3.0) counts as missing and says why; with the
// newer one installed too, the newer one is used.
func TestScriptLibOutsideRangeIsMissing(t *testing.T) {
	noBundledLibs(t)
	home := t.TempDir()
	installFake(t, home, cmcpExtID, "0.2.0")
	if d, ok := findScriptLib(home, cmcpExtID); ok {
		t.Fatalf("0.2.0 used from %s; wpmu needs %s", d, needFor(cmcpExtID).Range)
	}
	if got, want := libMissingWhy(home, cmcpExtID), "cmcp-0.2 0.2.0 is installed; this wpmu needs ^0.3.0"; got != want {
		t.Fatalf("why %q, want %q", got, want)
	}
	if n := missingNeeds(Config{HomeDir: home, LibDir: t.TempDir()}); !needsHave(n, cmcpExtID) {
		t.Fatalf("missing needs %v: cmcp-0.2 0.2.0 should count as missing", n)
	}
	// both old and new installed: the lock names 0.3.0, the 0.2.0 folder is still there
	want := installFake(t, home, cmcpExtID, "0.3.0")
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

// fakeSource is a library registry that offers 0.3.0 of every library and installs it like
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
		out = append(out, pkg.Missing{Need: n, Release: pkg.Release{Version: "0.3.0", Size: 1234, Licence: "MIT", URL: "https://example.org/" + n.ID}})
	}
	return out, nil
}

func (f *fakeSource) Install(_ context.Context, m pkg.Missing) (pkg.Found, error) {
	dir := installFake(f.t, f.home, m.Need.ID, m.Release.Version)
	f.installed = append(f.installed, m.Need.ID+" "+m.Release.Version)
	return pkg.Found{ID: m.Need.ID, Version: m.Release.Version, Dir: dir}, nil
}

// firstRunHome is a home where every library but cmcp-0.2 is present and cmcp-0.2 0.2.0 is
// installed; cfg points tf-lib at a folder with a stdlib.tf.
func firstRunHome(t *testing.T) (Config, *fakeSource) {
	noBundledLibs(t)
	home := t.TempDir()
	lib := t.TempDir()
	os.WriteFile(filepath.Join(lib, "stdlib.tf"), nil, 0o644)
	for _, n := range libNeeds[1:] {
		if n.ID != cmcpExtID && n.ID != mudletLuaID {
			installFake(t, home, n.ID, "0.1.0")
		}
	}
	installFake(t, home, cmcpExtID, "0.2.0")
	t.Setenv("WPMU_MUDLET_LUA", "") // mudlet-lua stays missing: a fresh library (upgradeQuestion)
	src := &fakeSource{t: t, home: home}
	old := newLibSource
	newLibSource = func(string) libSource { return src }
	t.Cleanup(func() { newLibSource = old })
	return Config{HomeDir: home, LibDir: lib}, src
}

// upgradeQuestion is the [y/N] question in the output (mudlet-lua is missing too in these homes
// and is asked about first, as a fresh library, with [Y/n]).
func upgradeQuestion(out string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "[y/N]") {
			return l
		}
	}
	return ""
}

// An old cmcp-0.2 is not used silently: wpmu asks, defaulting to no, and installs on yes.
func TestFirstRunAsksToUpgradeOld(t *testing.T) {
	cfg, src := firstRunHome(t)
	var out bytes.Buffer
	firstRunLibs(cfg, strings.NewReader("n\ny\n"), &out) // no to the fresh mudlet-lua, yes to the upgrade
	q := upgradeQuestion(out.String())
	if !strings.Contains(q, "cmcp-0.2 0.2.0 is installed; this wpmu needs ^0.3.0. Download 0.3.0? [y/N]") {
		t.Fatalf("question %q in:\n%s", q, out.String())
	}
	if strings.Join(src.installed, ",") != "cmcp-0.2 0.3.0" {
		t.Fatalf("installed %v\n%s", src.installed, out.String())
	}
	if _, ok := findScriptLib(cfg.HomeDir, cmcpExtID); !ok {
		t.Fatal("cmcp-0.2 0.3.0 not found after the upgrade")
	}
}

// Declining keeps the old version unused, says so, and is not asked again for the same range;
// the client then uses the built-in CMCP client (TestCmcpOldLibFallsBackToBuiltin).
func TestFirstRunUpgradeDeclined(t *testing.T) {
	cfg, src := firstRunHome(t)
	var out bytes.Buffer
	firstRunLibs(cfg, strings.NewReader("n\n\n"), &out) // an empty answer is no
	if len(src.installed) != 0 {
		t.Fatalf("installed %v", src.installed)
	}
	if !strings.Contains(out.String(), "Not downloaded; cmcp-0.2 stays unused until `wpmu --fetch-libs` installs 0.3.0.") {
		t.Fatalf("output:\n%s", out.String())
	}
	out.Reset()
	firstRunLibs(cfg, strings.NewReader("y\n"), &out)
	if upgradeQuestion(out.String()) != "" || len(src.installed) != 0 {
		t.Fatalf("asked again after a no:\n%s", out.String())
	}
}

// A failed fetch says why in one line and leaves the old version unused.
func TestFirstRunUpgradeFetchFails(t *testing.T) {
	cfg, src := firstRunHome(t)
	src.err = errors.New("network is unreachable")
	var out bytes.Buffer
	firstRunLibs(cfg, strings.NewReader(""), &out)
	if !strings.Contains(out.String(), "cmcp-0.2 0.2.0 is installed; this wpmu needs ^0.3.0, and a newer one cannot be fetched: network is unreachable") {
		t.Fatalf("output:\n%s", out.String())
	}
}

// With only the old cmcp-0.2 installed (the upgrade declined), a CMCP game still gets CMCP: the
// built-in client, with one line saying why.
func TestCmcpOldLibFallsBackToBuiltin(t *testing.T) {
	noBundledLibs(t)
	c, scr, d := newCmcpTest(t, testServerConfig())
	installFake(t, c.cfg.HomeDir, cmcpExtID, "0.2.0")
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
	const note = "cmcp-0.2 0.2.0 is installed; this wpmu needs ^0.3.0, so (unnamed1) uses"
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
