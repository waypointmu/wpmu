// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
	"github.com/itsnotyoutoday/gtfparser"
)

// The cmcp-0.2 extension is the default CMCP client; enable_builtin_cmcp2 picks the built-in one,
// per world over global.
func TestCmcpClientDefaultAndSwitch(t *testing.T) {
	c, _, _ := newTestClient(t)
	var got []string
	c.Do(func(in *gtfparser.Interp) {
		got = append(got, c.cmcpClient("w"))
		in.Exec("/set enable_builtin_cmcp2=true")
		got = append(got, c.cmcpClient("w"))
		in.Exec("/worldset w enable_builtin_cmcp2=false")
		got = append(got, c.cmcpClient("w"), c.cmcpClient("other"))
	})
	if strings.Join(got, " ") != "js native js native" {
		t.Fatalf("clients %v", got)
	}
}

// With the default (js) and no cmcp-0.2 installed, the connection uses the built-in client, says
// why in one line, and CMCP still comes up.
func TestCmcpJSMissingFallsBackToBuiltin(t *testing.T) {
	t.Setenv("WPMU_SCRIPTLIBS", t.TempDir()) // a library folder without cmcp-0.2
	c, scr, d := newCmcpTest(t, testServerConfig())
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
	const note = "cmcp-0.2 is not installed, so (unnamed1) uses"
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

// An old saved /worldset cmcp_client line is mapped to enable_builtin_cmcp2 with a notice, and
// worldsets.tf is written back in the new form.
func TestWorldsetLegacyCmcpClient(t *testing.T) {
	c, scr, _ := newTestClient(t)
	os.MkdirAll(dataDir(c.cfg.HomeDir), 0o700)
	os.WriteFile(c.worldsetsPath(), []byte("/worldset Nexus cmcp_client=native\n/worldset Moo cmcp_client=js\n"), 0o600)
	var nexus, moo string
	c.Do(func(*gtfparser.Interp) {
		c.loadWorldsets()
		nexus, moo = c.cmcpClient("Nexus"), c.cmcpClient("Moo")
	})
	waitScreen(t, c, scr, "Nexus cmcp_client=native is now")
	if nexus != "native" || moo != "js" {
		t.Fatalf("Nexus %s Moo %s", nexus, moo)
	}
	text, _ := os.ReadFile(c.worldsetsPath())
	if strings.Contains(string(text), "cmcp_client") || !strings.Contains(string(text), "/worldset Nexus enable_builtin_cmcp2=true") {
		t.Fatalf("worldsets.tf not rewritten:\n%s", text)
	}
}

// An old /set cmcp_client=native (from a tfrc) is still honoured, with one notice.
func TestSetLegacyCmcpClient(t *testing.T) {
	c, scr, _ := newTestClient(t)
	var a, b string
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/set cmcp_client=native")
		a, b = c.cmcpClient("w"), c.cmcpClient("w")
	})
	if a != "native" || b != "native" {
		t.Fatalf("clients %s %s", a, b)
	}
	waitScreen(t, c, scr, "/set cmcp_client=native is read as")
	if n := strings.Count(scr.Text(), "cmcp_client is replaced"); n != 1 {
		t.Fatalf("the notice appears %d times", n)
	}
}

// With cmcp-0.2 installed, a game that answers the gate at once (Cobra.Server while the extension
// is still loading) still gets the extension's Cobra.Hello: what arrives during the load is held
// and fed when it has loaded. A world opened as localhost also lets the extension fetch from the
// address the connection reached (127.0.0.1), as the built-in client's policy does.
func TestCmcpJSHeldUntilLoadedAndAddressGrant(t *testing.T) {
	libs, _ := filepath.Abs(filepath.Join("..", "..", "testdata", "libs"))
	t.Setenv("WPMU_SCRIPTLIBS", libs)
	c, _, d := newCmcpTest(t, testServerConfig())
	exec(c, "/connect localhost 4101")
	cmEventually(t, "Cobra.Hello from the extension", func() bool { return d.gm() != nil && d.gm().received("Cobra.Hello") == 1 })
	var js bool
	c.Do(func(*gtfparser.Interp) { js = c.fg.cmcpJS })
	if !js {
		t.Fatal("the extension does not run CMCP")
	}
	g := c.CmcpAutoGrants("(unnamed1)")
	if !slices.Contains(g, "net:localhost") || !slices.Contains(g, "net:127.0.0.1") {
		t.Fatalf("grants %v", g)
	}
}
