// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
)

// typedLine runs a command as the player typing it (a few commands answer differently to a script).
func typedLine(c *Client, cmd string) []string {
	var out []string
	c.Do(func(*gtfparser.Interp) { c.capture = &out; c.keyboardKeys(cmd); c.afterTask() })
	c.Do(func(*gtfparser.Interp) { c.keyboardKeys("\r"); c.afterTask(); c.capture = nil })
	return out
}

// runCmd runs a command and returns what it printed as the client's own lines.
func runCmd(c *Client, cmd string) []string {
	var out []string
	c.Do(func(in *gtfparser.Interp) {
		c.capture = &out
		in.Exec(cmd)
		c.capture = nil
	})
	return out
}

func readerConnect(t *testing.T, c *Client, d *readerDialer, name string) *nettest.Server {
	t.Helper()
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld " + name + " god pw localhost 4000")
		in.Exec("/connect " + name)
	})
	srv := <-d.srv
	srv.Expect([]byte("connect god pw\r\n"))
	return srv
}

// The filter rewrites what the reader screen prints and what /last and /newest read; /raw shows the
// original and the rules; the stored line is untouched.
func TestReaderFilterAndRaw(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	c, tt, d := newReaderClient(t, "on")
	srv := readerConnect(t, c, d, "w")
	c.Flush()
	if strings.Contains(tt.bytes(), "Redefined") {
		t.Fatalf("binding the keys wrote warnings: %q", tt.bytes())
	}
	tt.reset()
	srv.Send([]byte("=====< Deck 1 >=====\r\n|| Sword   | 12 ||\r\n+-------+----+\r\nHP [#####-----]\r\nYou wait...\r\n"))
	waitRaw(t, c, tt, "You wait...")
	out := tt.bytes()
	for _, want := range []string{"Deck 1\r\n", "Sword, 12\r\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %q", want, out)
		}
	}
	if strings.Contains(out, "=====") || strings.Contains(out, "+----") {
		t.Fatalf("decoration written: %q", out)
	}
	if got := strings.Join(runCmd(c, "/newest"), "|"); got != "You wait..." {
		t.Fatalf("newest: %q", got)
	}
	// the plain level drops a bracketed bar (T0-2); /last 3 reads the filtered lines
	if got := strings.Join(typedLine(c, "/last"), "|"); got != "You wait..." {
		t.Fatalf("last: %q", got)
	}
	raw := runCmd(c, "/raw 2")
	if len(raw) != 4 || raw[0] != "Raw: HP [#####-----]" || !strings.Contains(raw[1], "Read as: HP") || !strings.Contains(raw[1], "T0-2") || raw[2] != "Raw: You wait..." || raw[3] != "Read as: the same." {
		t.Fatalf("raw: %q", raw)
	}
	// a decoration-only line is in /raw, left out in /last
	raw = runCmd(c, "/raw 3")
	if len(raw) < 6 || raw[0] != "Raw: +-------+----+" || !strings.Contains(raw[1], "left out") {
		t.Fatalf("raw 3: %q", raw)
	}
	// summary: the bar becomes a percentage
	c.Do(func(in *gtfparser.Interp) { in.Exec("/set reader_filter=summary"); c.Render() })
	if got := runCmd(c, "/raw 2"); !strings.Contains(got[1], "HP 50 percent") {
		t.Fatalf("summary raw: %q", got)
	}
	// off: nothing but control characters
	c.Do(func(in *gtfparser.Interp) { in.Exec("/set reader_filter=off") })
	if got := runCmd(c, "/raw 3"); !strings.Contains(strings.Join(got, "|"), "Read as: the same.") {
		t.Fatalf("off raw: %q", got)
	}
}

// reader_filter=off prints the decoration; summary also collapses repeated lines.
func TestReaderFilterLevelsOnScreen(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	c, tt, d := newReaderClient(t, "on")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/set reader_filter=off") })
	srv := readerConnect(t, c, d, "w")
	c.Flush()
	srv.Send([]byte("=====< Deck 1 >=====\r\n"))
	waitRaw(t, c, tt, "=====< Deck 1 >=====")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/set reader_filter=summary") })
	c.Flush()
	tt.reset()
	srv.Send([]byte("hit\r\nhit\r\nhit\r\nend\r\n"))
	waitRaw(t, c, tt, "end")
	out := tt.bytes()
	if strings.Count(out, "hit\r\n") != 1 || !strings.Contains(out, "(the line above repeated 2 more times)") {
		t.Fatalf("summary did not collapse: %q", out)
	}
}

func TestReaderActivity(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	c, tt, d := newReaderClient(t, "on")
	a := readerConnect(t, c, d, "alpha")
	_ = a
	c.Flush()
	b := readerConnect(t, c, d, "beta")
	c.Flush()
	c.Do(func(in *gtfparser.Interp) { in.Exec("/fg beta") })
	c.Flush()
	a.Send([]byte("one\r\ntwo\r\n"))
	deadline := time.Now().Add(3 * time.Second)
	var got string
	for time.Now().Before(deadline) {
		c.Flush()
		got = strings.Join(runCmd(c, "/activity"), "|")
		if strings.Contains(got, "alpha 2 new lines") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got != "Activity: alpha 2 new lines; beta here." {
		t.Fatalf("activity: %q (%s)", got, tt.bytes())
	}
	_ = b
}

// Echo off: the reader is told in words, "Sent." follows, and the typed line is on no screen and in no history.
func TestReaderEchoOff(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	c, tt, d := newReaderClient(t, "on")
	srv := readerConnect(t, c, d, "w")
	c.Flush()
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptEcho), []byte("Password: "))
	srv.Expect(nettest.IAC(telnet.DO, telnet.OptEcho))
	waitRaw(t, c, tt, "Typing is hidden now.")
	waitRaw(t, c, tt, "Password:")
	tt.reset()
	c.Do(func(*gtfparser.Interp) { c.onKeys("hunter2secret\r") })
	srv.Expect([]byte("hunter2secret\r\n"))
	waitRaw(t, c, tt, "Sent.")
	srv.Send(nettest.IAC(telnet.WONT, telnet.OptEcho), []byte("Welcome\r\n"))
	waitRaw(t, c, tt, "Typing is shown again.")
	if strings.Contains(tt.bytes(), "hunter2secret") {
		t.Fatalf("the password reached the screen: %q", tt.bytes())
	}
	var hist, recall string
	c.Do(func(in *gtfparser.Interp) {
		hist = strings.Join(in.InputHistory(), "|")
		recall = strings.Join(in.HistoryLines(gtfparser.HistInput, ""), "|")
	})
	if strings.Contains(hist, "hunter2") || strings.Contains(recall, "hunter2") {
		t.Fatalf("kept: %q %q", hist, recall)
	}
	// the scrollback of the world has none of it either
	for _, l := range c.readerGameLines(50, true) {
		if strings.Contains(l.raw, "hunter2") {
			t.Fatalf("scrollback kept it: %q", l.raw)
		}
	}
}

// Reader mode off: no notices about hidden typing or "Sent.".
func TestReaderEchoOffQuietWhenOff(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	c, tt, d := newReaderClient(t, "off")
	srv := readerConnect(t, c, d, "w")
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptEcho), []byte("Password: "))
	srv.Expect(nettest.IAC(telnet.DO, telnet.OptEcho))
	waitRaw(t, c, tt, "Password:")
	c.Do(func(*gtfparser.Interp) { c.onKeys("x\r") })
	srv.Expect([]byte("x\r\n"))
	c.Flush()
	if s := tt.bytes(); strings.Contains(s, "Typing is hidden") || strings.Contains(s, "Sent.") {
		t.Fatalf("reader words with the mode off: %q", s)
	}
}

// The drawn windows beyond the world manager say what to type, in reader mode only.
func TestReaderAlternativesToWindows(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	c, _, _ := newReaderClient(t, "on")
	for cmd, want := range map[string]string{
		"/emoji pick":        "/emoji WORDS searches",
		"/devtools":          "/devtools eval LANG CODE",
		"/devtools net":      "/devtools eval LANG CODE",
		"/winnav menu":       "no panel menu",
		"/wpmu_dialog other": "Drawn windows are not used",
	} {
		if got := strings.Join(runCmd(c, cmd), "|"); !strings.Contains(got, want) {
			t.Errorf("%s: %q lacks %q", cmd, got, want)
		}
	}
	c2, _, _ := newReaderClient(t, "off")
	if got := strings.Join(runCmd(c2, "/devtools"), "|"); strings.Contains(got, "/devtools eval LANG CODE runs") {
		t.Errorf("the alternative showed with the mode off: %q", got)
	}
}

// /readwidget reads the status line and a named widget; /announce marks one, and a change is said once.
func TestReaderWidgetsAndAnnounce(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	c, _, _ := newReaderClient(t, "on")
	runCmd(c, "/set hp=40")
	runCmd(c, "/status_add hp:6")
	got := strings.Join(runCmd(c, "/readwidget"), "|")
	if !strings.HasPrefix(got, "status: ") || !strings.Contains(got, "hp 40") {
		t.Fatalf("readwidget: %q", got)
	}
	if got := strings.Join(runCmd(c, "/readwidget list"), "|"); !strings.HasPrefix(got, "Widgets: status, ") || !strings.Contains(got, "hp") {
		t.Fatalf("list: %q", got)
	}
	if got := strings.Join(runCmd(c, "/readwidget hp"), "|"); got != "hp: 40." {
		t.Fatalf("one field: %q", got)
	}
	if got := strings.Join(runCmd(c, "/readwidget nothing"), "|"); !strings.Contains(got, "no widget called nothing") {
		t.Fatalf("missing: %q", got)
	}
	if got := strings.Join(runCmd(c, "/announce"), "|"); !strings.Contains(got, "no widget is marked") {
		t.Fatalf("announce: %q", got)
	}
	if got := strings.Join(runCmd(c, "/announce hp assertive"), "|"); !strings.Contains(got, "Announce: hp assertive.") {
		t.Fatalf("mark: %q", got)
	}
	if got := strings.Join(runCmd(c, "/announce hp loud"), "|"); !strings.Contains(got, "Usage:") {
		t.Fatalf("bad mode: %q", got)
	}
	var said []string
	c.Do(func(in *gtfparser.Interp) {
		c.capture = &said
		c.announceWatch() // the first look only remembers
		in.Exec("/set hp=12")
		c.announceWatch()
		c.announceWatch() // unchanged: silent
		c.capture = nil
	})
	if len(said) != 1 || !strings.HasPrefix(said[0], "Alert. hp:") || !strings.Contains(said[0], "12") {
		t.Fatalf("announced %q", said)
	}
	// polite changes within 2 seconds wait
	runCmd(c, "/announce hp polite")
	said = nil
	now := time.Now().Add(10 * time.Second)
	c.cfg.Now = func() time.Time { return now }
	c.Do(func(in *gtfparser.Interp) {
		c.capture = &said
		c.announceWatch()
		in.Exec("/set hp=11")
		c.announceWatch() // says, and starts the 2 s
		in.Exec("/set hp=10")
		c.announceWatch() // too soon
		now = now.Add(3 * time.Second)
		c.announceWatch()
		c.capture = nil
	})
	if len(said) != 2 || !strings.Contains(said[0], "11") || !strings.Contains(said[1], "10") {
		t.Fatalf("polite: %q", said)
	}
}

// The default keys fill only do-nothing keys, while the mode is on; Ctrl+F6 reads the widgets.
func TestReaderDefaultKeys(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	c, _, _ := newReaderClient(t, "")
	var f2, ctrl, user string
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/def -q key_f5 = /echo mine") // the player's own: never replaced
		in.Exec("/set screenreader=on")
		c.readerSync()
		f2 = in.FindMacro("key_f2").Body
		user = in.FindMacro("key_f5").Body
		if m := in.FindMacro("key_ctrl_f6"); m != nil {
			ctrl = m.Body
		}
		in.Exec("/set screenreader=off")
		c.readerSync()
	})
	if f2 != "/status" || user != "/echo mine" || ctrl != "/readwidget" {
		t.Fatalf("f2=%q f5=%q ctrl=%q", f2, user, ctrl)
	}
	c.Do(func(in *gtfparser.Interp) {
		if b := in.FindMacro("key_f2").Body; b != "/test 1" {
			t.Errorf("f2 not given back: %q", b)
		}
		if in.FindMacro("key_ctrl_f6") != nil {
			t.Error("the widget key stays after the mode is off")
		}
	})
	// pressed
	c2, _, _ := newReaderClient(t, "on")
	runCmd(c2, "/set hp=7")
	runCmd(c2, "/status_add hp:6")
	var out []string
	c2.Do(func(*gtfparser.Interp) {
		c2.readerSync()
		c2.capture = &out
		c2.onKeys("\x1b[17;5~")
		c2.capture = nil
	})
	if len(out) == 0 || !strings.HasPrefix(out[0], "status: ") || !strings.Contains(out[0], "hp 7") {
		t.Fatalf("Ctrl+F6 said %q", out)
	}
}
