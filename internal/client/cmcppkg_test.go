// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/cmcp/sdks/go/session"
	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

// newPlainCmcpClient is a client talking to the fake CMCP game with cmcp-0.2 installed (a stub,
// drawn with the built-in screens) or not, and not activated: the migration has already run.
func newPlainCmcpClient(t *testing.T, installed bool, setup ...func(home string)) (*Client, *vt.Screen, *cmcpDialer) {
	t.Helper()
	if installed {
		cmcpTestPackage(t)
	} else {
		t.Setenv("WPMU_SCRIPTLIBS", t.TempDir())
	}
	home := t.TempDir()
	mark := filepath.Join(dataDirFor(home), "packages", "cmcp-0.2.migrated")
	if err := os.MkdirAll(filepath.Dir(mark), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mark, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range setup {
		f(home)
	}
	scr := vt.New(120, 32)
	d := &cmcpDialer{t: t, cfg: testServerConfig()}
	var c *Client
	d.c = &c
	var err error
	c, err = New(Config{Term: scr, HomeDir: home, NoRC: true, Quiet: true, Dialer: d, Interactive: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	exec(c, "/set enable_builtin_cmcp2=on")
	return c, scr, d
}

// cobraDeclared reports whether the game was told the client speaks CMCP.
func cobraDeclared(g *cmcpGame) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, f := range g.got {
		if strings.HasPrefix(f.Package, "Core.Supports.") && f.Package != "Core.Supports.Remove" {
			var l []string
			if json.Unmarshal(f.Payload, &l) == nil {
				for _, e := range l {
					if strings.HasPrefix(e, "Cobra") {
						return true
					}
				}
			}
		}
	}
	return false
}

// Without cmcp-0.2 the game sees a plain client: no "Cobra 2", no core, no question; a world whose
// game is CobraMUSH gets the hint once, across connections.
func TestCmcpNotInstalledIsPlainText(t *testing.T) {
	c, scr, d := newPlainCmcpClient(t, false)
	exec(c, "/addworld Typhon localhost 4101", "/worldset Typhon game_type=cobramush", "/connect Typhon")
	cmEventually(t, "GMCP on", func() bool { return d.gm() != nil && d.gm().received("Core.Supports.Set") == 1 })
	const hint = "Typhon may support CMCP (graphical screens). /package install cmcp-0.2 enables it"
	waitScreen(t, c, scr, hint)
	if cobraDeclared(d.gm()) {
		t.Fatal("CMCP declared without the package")
	}
	var core bool
	c.Do(func(*gtfparser.Interp) { core = c.fg.cm != nil })
	if core {
		t.Error("a CMCP core was made")
	}
	if strings.Contains(scr.Text(), "Download cmcp-0.2") {
		t.Error("cmcp-0.2 was offered")
	}
	exec(c, "/dc Typhon", "/connect Typhon")
	cmEventually(t, "GMCP on again", func() bool { return d.gm() != nil && d.gm().received("Core.Supports.Set") == 1 })
	c.Flush()
	if n := strings.Count(scr.Text(), hint); n != 1 {
		t.Errorf("hint shown %d times", n)
	}
	b, _ := os.ReadFile(filepath.Join(dataDirFor(c.cfg.HomeDir), "packages", "hints.json"))
	if !strings.Contains(string(b), "typhon") {
		t.Errorf("hints.json: %s", b)
	}
}

// A connected world that gets cmcp-0.2 activated declares CMCP at once (Core.Supports.Add) and
// CMCP comes up; deactivated, it withdraws (Core.Supports.Remove) and the core is gone.
func TestCmcpActivateWhileConnected(t *testing.T) {
	c, scr, d := newPlainCmcpClient(t, true)
	exec(c, "/connect localhost 4101")
	cmEventually(t, "GMCP on", func() bool { return d.gm() != nil && d.gm().received("Core.Supports.Set") == 1 })
	if cobraDeclared(d.gm()) {
		t.Fatal("declared before activation")
	}
	c.Do(func(in *gtfparser.Interp) { asTyped(c, in, "/package -e cmcp-0.2") })
	waitScreen(t, c, scr, "cmcp-0.2 is active in (unnamed1)")
	cmEventually(t, "server ready", func() bool { return d.gm().srv.State() == session.SrvReady })
	if d.gm().received("Core.Supports.Add") != 1 {
		t.Errorf("Core.Supports.Add %d", d.gm().received("Core.Supports.Add"))
	}
	exec(c, "/package -d cmcp-0.2")
	waitScreen(t, c, scr, "cmcp-0.2 is off in (unnamed1)")
	cmEventually(t, "withdrawn", func() bool { return d.gm().received("Core.Supports.Remove") == 1 })
	var core bool
	c.Do(func(*gtfparser.Interp) { core = c.fg.cm != nil })
	if core {
		t.Error("the core outlived the deactivation")
	}
}

// A user who had cmcp-0.2 installed keeps CMCP: the first start makes its "all worlds"
// activation (newCmcpTest's fresh home with the library installed).
func TestCmcpMigrationKeepsInstalled(t *testing.T) {
	c, _, d := newCmcpTest(t, testServerConfig())
	exec(c, "/connect localhost 4101")
	cmEventually(t, "server ready", func() bool { return d.gm() != nil && d.gm().srv.State() == session.SrvReady })
	b, err := os.ReadFile(filepath.Join(dataDirFor(c.cfg.HomeDir), "packages", "activations.json"))
	if err != nil || !strings.Contains(string(b), `"cmcp-0.2"`) || !strings.Contains(string(b), `"active"`) {
		t.Fatalf("activations.json: %s %v", b, err)
	}
}

// JavaScript is not offered wpmu-ui any more: a script that uses its classes without it is told
// how to install it.
func TestJSWithoutWpmuUISaysInstall(t *testing.T) {
	t.Setenv("WPMU_SCRIPTLIBS", t.TempDir())
	c, scr, _ := newTestClient(t)
	exec(c, `/js new wpmu.ui.Window({})`)
	waitScreen(t, c, scr, "wpmu.ui.Window: the wpmu-ui library is not installed")
	if strings.Contains(scr.Text(), "Download wpmu-ui") {
		t.Error("wpmu-ui was offered")
	}
}

// /package install cmcp-0.2 asks, downloads it from the registry, activates it in the world it was
// typed in, and that connected world declares CMCP at once.
func TestPackageInstallCmcp(t *testing.T) {
	var src *fakeSource
	c, scr, d := newPlainCmcpClient(t, false, func(home string) { src = fakeBootRegistry(t, home) })
	exec(c, "/connect localhost 4101")
	cmEventually(t, "GMCP on", func() bool { return d.gm() != nil && d.gm().received("Core.Supports.Set") == 1 })
	c.Do(func(in *gtfparser.Interp) { asTyped(c, in, "/package install cmcp-0.2") })
	waitScreen(t, c, scr, "Install cmcp-0.2?")
	waitScreen(t, c, scr, "It is activated in (unnamed1) once installed.")
	c.Do(func(in *gtfparser.Interp) { asTyped(c, in, "/package yes") })
	waitScreen(t, c, scr, "cmcp-0.2 is installed. cmcp-0.2 is active in (unnamed1)")
	if strings.Join(src.installed, ",") != "cmcp-0.2 0.4.0" {
		t.Fatalf("installed %v", src.installed)
	}
	cmEventually(t, "server ready", func() bool { return d.gm().srv.State() == session.SrvReady })
	if d.gm().received("Core.Supports.Add") != 1 {
		t.Errorf("Core.Supports.Add %d", d.gm().received("Core.Supports.Add"))
	}
}
