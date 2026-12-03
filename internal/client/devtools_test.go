// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/devtools"
	gnet "github.com/itsnotyoutoday/waypointmu/net"
	"github.com/itsnotyoutoday/waypointmu/net/nettest"
	"github.com/itsnotyoutoday/waypointmu/net/telnet"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

// tapDialer is the test dialer with the client's DevTools tap, as NetDialer gives it.
type tapDialer struct {
	fakeDialer
	c **Client
}

func (d *tapDialer) Dial(ctx context.Context, w World, tr *DialTrace) (*gnet.Conn, error) {
	rw, srv := nettest.Pair(d.t)
	d.srv <- srv
	return gnet.NewConn(rw, gnet.Options{Tap: (*d.c).devtoolsTap(w.Name)}), nil
}

func devtoolsClient(t *testing.T) (*Client, *nettest.Server, *vt.Screen) {
	t.Helper()
	return devtoolsClientWith(t, true)
}

// devtoolsClientWith is devtoolsClient with or without cairn-tf's key bindings.
func devtoolsClientWith(t *testing.T, cairn bool) (*Client, *nettest.Server, *vt.Screen) {
	t.Helper()
	var cp *Client
	d := &tapDialer{fakeDialer: fakeDialer{t: t, srv: make(chan *nettest.Server, 4)}, c: &cp}
	c, scr, _ := newTestClientWith(t, d)
	cp = c
	kb, _ := filepath.Abs("testdata/cairn-kbbind.tf") // waypointmu-libs cairn-tf's key bindings
	c.Do(func(in *gtfparser.Interp) {
		if cairn {
			if err := in.LoadFile(kb); err != nil {
				t.Fatal(err)
			}
		}
		in.Exec("/devtools record on")
		in.Exec("/addworld w localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var up bool
		c.Do(func(*gtfparser.Interp) { s := c.sessionOf("w"); up = s != nil && s.conn != nil })
		if up {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("never connected")
		}
	}
	return c, srv, scr
}

func TestDevtoolsNetworkConsoleEvents(t *testing.T) {
	c, srv, scr := devtoolsClient(t)
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptGMCP))
	srv.Send([]byte{telnet.IAC, telnet.SB, telnet.OptGMCP}, []byte(`Char.Vitals {"hp":92}`), []byte{telnet.IAC, telnet.SE}, []byte("hello there\r\n"))
	waitScreen(t, c, scr, "hello there")

	c.Do(func(in *gtfparser.Interp) { in.Exec("/devtools -f net") })
	waitScreen(t, c, scr, "WILL GMCP")
	waitScreen(t, c, scr, `SB GMCP Char.Vitals {"hp":92}`)
	waitScreen(t, c, scr, "DO GMCP")

	// a filter typed on the input line
	c.Do(func(*gtfparser.Interp) { c.onKeys("/"); c.onKeys("vitals\r") })
	waitScreen(t, c, scr, "Filter vitals")

	// Console (Shift-Tab from Network): Lua by default, an expression and a table
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b[Z"); c.onKeys("{hp = 1, name = 'x'}\r") })
	waitScreen(t, c, scr, "table {2}")
	waitScreen(t, c, scr, "DevTools > Console │") // the hint bar names the focus (19 §8.4)
	waitScreen(t, c, scr, "lua@w>")
	c.Do(func(*gtfparser.Interp) { c.onKeys("\r") }) // empty Enter opens the selected row
	waitScreen(t, c, scr, `name = "x"`)
	c.Do(func(*gtfparser.Interp) { c.onKeys("error('boom')\r") })
	waitScreen(t, c, scr, "boom")

	// TF, then JS, chosen with :tf and :js
	c.Do(func(*gtfparser.Interp) { c.onKeys(":tf\r"); c.onKeys("=1+41\r") })
	waitScreen(t, c, scr, "[tf] =1+41")
	waitScreen(t, c, scr, "42")
	c.Do(func(*gtfparser.Interp) { c.onKeys(":js\r"); c.onKeys("({a: [1, 2]})\r") })
	waitScreen(t, c, scr, "Object {1}")

	// Events (Tab twice): the GMCP message and the TF CONNECT hook were raised
	c.Do(func(*gtfparser.Interp) { c.onKeys("\t"); c.onKeys("\t") })
	waitScreen(t, c, scr, "gmcp.Char.Vitals")
	waitScreen(t, c, scr, "tf CONNECT")

	// placeholders, wrapped to the panel
	c.Do(func(*gtfparser.Interp) { c.onKeys("\t") })
	waitScreen(t, c, scr, "Coming: every window")

	// the world beside the panel; Ctrl-O moves the focus to it and back; typed lines go to the game
	waitScreen(t, c, scr, "hello there")
	focus := func() (f string) { c.Do(func(*gtfparser.Interp) { f = c.focused() }); return }
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x0f") })
	if f := focus(); f != "world" {
		t.Fatalf("after ^O: %s", f)
	}
	waitScreen(t, c, scr, "World w │") // the hint bar names the focus
	c.Do(func(*gtfparser.Interp) { c.onKeys("look\r") })
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var sent bool
		c.Do(func(*gtfparser.Interp) {
			for _, f := range c.dt.Frames("w") {
				sent = sent || (f.Dir == "out" && f.Text == "look\r\n")
			}
		})
		if sent {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the line typed with the world focused did not go to the game")
		}
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x18o") }) // ^X o
	if f := focus(); f != "devtools" {
		t.Fatalf("after ^X o: %s", f)
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x18\x18") }) // ^X ^X
	if f := focus(); f != "world" {
		t.Fatalf("after ^X ^X: %s", f)
	}
	// ^X ? shows the numbers; 2 jumps to the panel
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x18?") })
	waitScreen(t, c, scr, " 2 ")
	c.Do(func(*gtfparser.Interp) { c.onKeys("2") })
	if f := focus(); f != "devtools" {
		t.Fatalf("after ^X ? 2: %s", f)
	}
	// ^X f: focus mode is a setting
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x18f") })
	var mode string
	c.Do(func(in *gtfparser.Interp) { mode = in.Var("focus_mode") })
	if mode != "on" {
		t.Fatalf("focus_mode %q", mode)
	}
	// /winnav and wpmu.ui.focus drive the same ring
	c.Do(func(in *gtfparser.Interp) { in.Exec("/winnav goto world"); in.Exec("/winnav list") })
	waitScreen(t, c, scr, "* 1  world")
	waitScreen(t, c, scr, "2  devtools")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/lua wpmu.echo('now ' .. wpmu.ui.focus('next'))") })
	waitScreen(t, c, scr, "now devtools")

	// ^X 0 closes the focused panel; the game screen is whole again
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x180") })
	waitScreen(t, c, scr, "hello there")
	var open bool
	c.Do(func(*gtfparser.Interp) { open = c.dtv != nil })
	if open {
		t.Fatal("still open")
	}

	// /devtools eval prints the tree in the game window
	c.Do(func(in *gtfparser.Interp) { in.Exec("/devtools eval lua {1, 2, 3}") })
	waitScreen(t, c, scr, "table [3]")
}

func TestDevtoolsSecretsAndExport(t *testing.T) {
	c, srv, _ := devtoolsClient(t)
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptEcho), []byte("Password: "))
	srv.Expect(nettest.IAC(telnet.DO, telnet.OptEcho))
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var on bool
		c.Do(func(*gtfparser.Interp) { on = c.sessionOf("w").conn.Enabled(telnet.OptEcho, telnet.Them) })
		if on {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("echo never on")
		}
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("hunter2\r") })
	srv.Expect([]byte("hunter2\r\n"))
	srv.Send(nettest.IAC(telnet.WONT, telnet.OptEcho))
	srv.Expect(nettest.IAC(telnet.DONT, telnet.OptEcho))
	c.Do(func(*gtfparser.Interp) { c.onKeys("connect Bob sekrit\r") })
	srv.Expect([]byte("connect Bob sekrit\r\n"))

	var path string
	var err error
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var frames []devtools.Frame
		c.Do(func(*gtfparser.Interp) { frames = c.dt.Frames("w") })
		if n := len(frames); n > 0 && strings.Contains(devtools.Summary(frames[n-1]), "connect Bob") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("never recorded the connect line")
		}
	}
	c.Do(func(*gtfparser.Interp) { path, err = c.devtoolsExport("", "w") })
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	capt, err := devtools.ReadCapture(f)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(capt.Frames)
	s := string(b)
	if strings.Contains(s, "hunter2") || strings.Contains(s, "sekrit") || !strings.Contains(s, "connect Bob") || !strings.Contains(s, "typed with echo off") {
		t.Fatalf("capture: %s", s)
	}
	if !strings.HasSuffix(path, ".wpcap.zst") {
		t.Fatal(path)
	}
}

// Without cairn-tf there is always a way back: Esc Esc, the built-in ^X x and ^X ^X, and
// /winnav world typed in the Lua console (a line starting with / is TF's). Unknown ^X chords
// never type a control byte anywhere.
func TestDevtoolsEscapeHatchWithoutCairn(t *testing.T) {
	c, _, scr := devtoolsClientWith(t, false)
	focus := func() (f string) { c.Do(func(*gtfparser.Interp) { f = c.focused() }); return }
	open := func() {
		c.Do(func(in *gtfparser.Interp) { in.Exec("/devtools -f console") })
		if f := focus(); f != "devtools" {
			t.Fatalf("not focused: %s", f)
		}
	}
	open()
	waitScreen(t, c, scr, "cairn-tf")      // the one-time note
	waitScreen(t, c, scr, "Esc Esc world") // the panel's footer
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b"); c.onKeys("\x1b") })
	if f := focus(); f != "world" {
		t.Fatalf("Esc Esc: %s", f)
	}
	for _, k := range []string{"\x18x", "\x18\x18"} {
		open()
		c.Do(func(*gtfparser.Interp) { c.onKeys(k) })
		if f := focus(); f != "world" {
			t.Fatalf("%q: %s", k, f)
		}
	}
	// held ^X then a key, as a terminal sends them one by one
	open()
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x18"); c.onKeys("x") })
	if f := focus(); f != "world" {
		t.Fatalf("^X, x: %s", f)
	}
	// ^X e opens the emoji picker without cairn-tf
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x18e") })
	var picked bool
	c.Do(func(*gtfparser.Interp) { picked = c.ui.Overlay != nil; c.closeEmojiPicker() })
	if !picked {
		t.Fatal("^X e did not open the emoji picker")
	}
	// /winnav world from the Lua console
	open()
	c.Do(func(*gtfparser.Interp) { c.onKeys("/winnav world\r") })
	if f := focus(); f != "world" {
		t.Fatalf("/winnav world: %s", f)
	}
	// a /command in the console reaches TF; an unknown ^X chord is dropped; nothing lands in an input
	open()
	c.Do(func(*gtfparser.Interp) {
		c.onKeys("\x18q")
		c.onKeys("\x18")
		c.onKeys("\x18")
		c.onKeys("/echo from the console\r")
	})
	waitScreen(t, c, scr, "from the console")
	var worldLine, panelLine string
	c.Do(func(*gtfparser.Interp) { worldLine, panelLine = c.in.Input().Text(), c.dtv.ed.String() })
	if strings.ContainsAny(worldLine+panelLine, "\x18\x1b") {
		t.Fatalf("control bytes typed: world %q panel %q", worldLine, panelLine)
	}
	// with the world focused, ^X chords never type either
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x18x"); c.onKeys("ab\x18qcd") })
	c.Do(func(*gtfparser.Interp) { worldLine = c.in.Input().Text() })
	if strings.Contains(worldLine, "\x18") {
		t.Fatalf("world input %q", worldLine)
	}
}

// Window mode: Esc restores the layout exactly, Enter keeps and remembers it, and every key in
// between is swallowed.
func TestDevtoolsWindowMode(t *testing.T) {
	c, _, scr := devtoolsClientWith(t, false)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/devtools -f net") })
	var before dtLayout
	var width int
	c.Do(func(*gtfparser.Interp) { before, width = c.dtLay, c.dtPanelRect().W })
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x18w") }) // the built-in ^X w
	waitScreen(t, c, scr, "-- WINDOW --")
	c.Do(func(*gtfparser.Interp) {
		c.onKeys("\x1b[D") // wider
		c.onKeys("\x1b[D")
		c.onKeys("u") // dock on top
		c.onKeys("hello")
	})
	var during dtLayout
	c.Do(func(*gtfparser.Interp) { during = c.dtLay })
	if during.Dock != "top" {
		t.Fatalf("dock %+v", during)
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b") }) // Esc: cancel
	var after dtLayout
	var input string
	c.Do(func(*gtfparser.Interp) { after, input = c.dtLay, c.in.Input().Text()+c.dtv.ed.String() })
	if after != before || input != "" {
		t.Fatalf("Esc: %+v want %+v, input %q", after, before, input)
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x18w"); c.onKeys("\x1b[D"); c.onKeys("\x1b[D"); c.onKeys("\r") })
	var kept int
	c.Do(func(*gtfparser.Interp) { kept = c.dtPanelRect().W })
	if kept != width+4 {
		t.Fatalf("width %d, want %d", kept, width+4)
	}
	var saved dtLayout
	c.Do(func(*gtfparser.Interp) { saved = loadDevtoolsLayout(c.cfg.HomeDir) })
	if saved.Size != kept {
		t.Fatalf("saved %+v", saved)
	}
	// /winnav resize and dock, for scripts
	c.Do(func(in *gtfparser.Interp) { in.Exec("/winnav resize 50%"); in.Exec("/winnav dock left") })
	c.Do(func(*gtfparser.Interp) { saved = loadDevtoolsLayout(c.cfg.HomeDir) })
	if saved.Dock != "left" {
		t.Fatalf("dock left: %+v", saved)
	}
}

// Opening does not take the focus; ^X n moves in, /devtools -f does both.
func TestDevtoolsOpenKeepsFocus(t *testing.T) {
	c, _, _ := devtoolsClientWith(t, false)
	focus := func() (f string) { c.Do(func(*gtfparser.Interp) { f = c.focused() }); return }
	c.Do(func(in *gtfparser.Interp) { in.Exec("/devtools") })
	if f := focus(); f != "world" {
		t.Fatalf("after /devtools: %s", f)
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x18n") })
	if f := focus(); f != "devtools" {
		t.Fatalf("after ^X n: %s", f)
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x18p") })
	if f := focus(); f != "world" {
		t.Fatalf("after ^X p: %s", f)
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec("/devtools close"); in.Exec("/winnav goto devtools") })
	if f := focus(); f != "devtools" {
		t.Fatalf("after /winnav goto devtools: %s", f)
	}
}

// Mouse: a drag selects the world's text (copied on release, confined to the output), a click on a
// tab switches the panel, and the panel's default size leaves the output its floor.
func TestDevtoolsMouseSelectAndClick(t *testing.T) {
	var copied []string
	copyHook = func(s string) string { copied = append(copied, s); return "test" }
	t.Cleanup(func() { copyHook = nil })
	c, srv, scr := devtoolsClientWith(t, false)
	srv.Send([]byte("alpha beta gamma\r\n"))
	waitScreen(t, c, scr, "alpha beta gamma")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/devtools net") })
	waitScreen(t, c, scr, "DevTools > Network")
	var row int
	c.Do(func(*gtfparser.Interp) {
		for y := 0; y < c.ui.OutRows(); y++ {
			if strings.Contains(c.ui.RowText(y, 0, 40), "alpha beta gamma") {
				row = y
			}
		}
	})
	// drag over "beta" (columns 6 to 9), release
	at := func(b, x, y int, end string) string { return fmt.Sprintf("\x1b[<%d;%d;%d%s", b, x+1, y+1, end) }
	c.Do(func(*gtfparser.Interp) {
		c.onKeys(at(0, 6, row, "M"))
		c.onKeys(at(32, 9, row, "M"))
		c.onKeys(at(0, 9, row, "m"))
	})
	if len(copied) == 0 || copied[len(copied)-1] != "beta" {
		t.Fatalf("copied %q", copied)
	}
	// double-click a word
	c.Do(func(*gtfparser.Interp) {
		c.onKeys(at(0, 12, row, "M"))
		c.onKeys(at(0, 12, row, "m"))
		c.onKeys(at(0, 12, row, "M"))
	})
	if copied[len(copied)-1] != "gamma" {
		t.Fatalf("double click copied %q", copied)
	}
	// a click on the Console tab
	var tabX, panelW, outW int
	c.Do(func(*gtfparser.Interp) {
		r := c.dtPanelRect()
		tabX, panelW, outW = r.X+2, r.W, c.ui.W-r.W-1
	})
	c.Do(func(*gtfparser.Interp) { c.onKeys(at(0, tabX, 1, "M")); c.onKeys(at(0, tabX, 1, "m")) })
	var panel int
	c.Do(func(*gtfparser.Interp) { panel = c.dtv.panel })
	if panel != dtConsole {
		t.Fatalf("panel %d after clicking the Console tab", panel)
	}
	if outW < min(c.ui.W/2, 60) || panelW < 30 {
		t.Fatalf("output %d, panel %d on %d columns", outW, panelW, c.ui.W)
	}
	// the world's text starts in its pane's first column, with the panel on either side
	for _, dock := range []string{"right", "left"} {
		c.Do(func(in *gtfparser.Interp) { in.Exec("/winnav dock " + dock) })
		c.Flush()
		var got string
		c.Do(func(*gtfparser.Interp) {
			_, tr, _, _ := c.dtRects(c.dtv, c.ui.W, c.ui.OutRows())
			for y := 0; y < c.ui.OutRows(); y++ {
				if txt := c.ui.RowText(y, tr.X, tr.X+tr.W-1); strings.Contains(txt, "beta gamma") {
					got = txt
				}
			}
		})
		if !strings.HasPrefix(got, "alpha beta gamma") {
			t.Fatalf("dock %s: the line reads %q", dock, got)
		}
	}
}
