// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"context"
	"encoding/json"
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
	var cp *Client
	d := &tapDialer{fakeDialer: fakeDialer{t: t, srv: make(chan *nettest.Server, 4)}, c: &cp}
	c, scr, _ := newTestClientWith(t, d)
	cp = c
	kb, _ := filepath.Abs("testdata/cairn-kbbind.tf") // waypointmu-libs cairn-tf's key bindings
	c.Do(func(in *gtfparser.Interp) {
		if err := in.LoadFile(kb); err != nil {
			t.Fatal(err)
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

	c.Do(func(in *gtfparser.Interp) { in.Exec("/devtools net") })
	waitScreen(t, c, scr, "WILL GMCP")
	waitScreen(t, c, scr, `SB GMCP Char.Vitals {"hp":92}`)
	waitScreen(t, c, scr, "DO GMCP")

	// a filter typed on the input line
	c.Do(func(*gtfparser.Interp) { c.onKeys("vitals\r") })
	waitScreen(t, c, scr, "Filter vitals")

	// Console (Shift-Tab from Network): Lua by default, an expression and a table
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b[Z"); c.onKeys("{hp = 1, name = 'x'}\r") })
	waitScreen(t, c, scr, "table {2}")
	waitScreen(t, c, scr, "[DevTools › Console]")
	waitScreen(t, c, scr, "lua@w›")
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
	waitScreen(t, c, scr, "[World w]")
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
