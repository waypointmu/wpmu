// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	gnet "github.com/waypointmu/waypointmu/net"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/proto/ttype"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

// rdTee records the bytes written to the terminal, and shows them on a vt screen as well.
type rdTee struct {
	*vt.Screen
	mu  sync.Mutex
	raw bytes.Buffer
}

func (t *rdTee) Write(p []byte) (int, error) {
	t.mu.Lock()
	t.raw.Write(p)
	t.mu.Unlock()
	return t.Screen.Write(p)
}

func (t *rdTee) bytes() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.raw.String()
}

func (t *rdTee) reset() {
	t.mu.Lock()
	t.raw.Reset()
	t.mu.Unlock()
}

// readerDialer hands every connection to a test server, and advertises TTYPE and NEW-ENVIRON by hand.
type readerDialer struct {
	t   *testing.T
	srv chan *nettest.Server
}

func (d *readerDialer) Dial(ctx context.Context, w World, tr *DialTrace) (*gnet.Conn, error) {
	rw, srv := nettest.Pair(d.t)
	d.srv <- srv
	return gnet.NewConn(rw, gnet.Options{Env: telnet.NewEnv()}), nil
}

func newReaderClient(t *testing.T, reader string) (*Client, *rdTee, *readerDialer) {
	t.Helper()
	tt := &rdTee{Screen: vt.New(100, 30)}
	d := &readerDialer{t: t, srv: make(chan *nettest.Server, 4)}
	c, err := New(Config{Term: tt, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Dialer: d, Interactive: true, NoUpdateCheck: true, HTTP: offlineHTTP(), Reader: reader})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, tt, d
}

var cursorAddress = regexp.MustCompile(`\x1b\[[0-9]*;[0-9]*[Hf]|\x1b\[[0-9]*J|\x1b\[[0-9]*[HABEFGd]|\x1b\[\?(1049|47|1047)`)

func waitRaw(t *testing.T, c *Client, tt *rdTee, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		c.Flush()
		if strings.Contains(tt.bytes(), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the terminal never got %q; bytes %q", want, tt.bytes())
}

func TestReaderSettingResolution(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	t.Setenv("SCREENREADER", "")
	t.Setenv("SCREEN_READER", "")
	t.Setenv("EMACSPEAK_DIR", "")
	c, _, _ := newReaderClient(t, "")
	var got [6]bool
	c.Do(func(in *gtfparser.Interp) {
		got[0] = c.readerOn() // nothing says: off
		in.Exec("/set screenreader=on")
		got[1] = c.readerOn()
		in.Exec("/set screenreader=off")
		got[2] = c.readerOn()
		in.Exec("/set screenreader=auto")
		t.Setenv("SCREENREADER", "1")
		got[3] = c.readerOn() // a known hint
		t.Setenv("SCREENREADER", "")
		got[4] = c.readerOn()
		t.Setenv("WPMU_SCREENREADER", "on")
		got[5] = c.readerOn()
	})
	want := [6]bool{false, true, false, true, false, true}
	if got != want {
		t.Fatalf("got %v want %v", got, want)
	}
	// the command line beats a startup file, not a /set typed later
	c2, _, _ := newReaderClient(t, "on")
	c2.Do(func(in *gtfparser.Interp) {
		in.Exec("/set screenreader=off") // the startup file
		c2.readerStarted()
		if !c2.readerOn() {
			t.Error("the command line lost to the startup file")
		}
		in.Exec("/set screenreader=auto")
		c2.readerOn()
		in.Exec("/set screenreader=off")
		if c2.readerOn() {
			t.Error("a /set typed later lost to the command line")
		}
	})
}

// The MTTS answer carries bit 64 when reader mode is on at connect, and not otherwise.
func TestReaderMTTSBit(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	for _, on := range []bool{false, true} {
		c, _, d := newReaderClient(t, map[bool]string{true: "on", false: "off"}[on])
		c.Do(func(in *gtfparser.Interp) {
			in.Exec("/addworld w god pw localhost 4000")
			in.Exec("/connect w")
		})
		srv := <-d.srv
		srv.Send(nettest.IAC(telnet.DO, telnet.OptTType))
		srv.Expect(nettest.IAC(telnet.WILL, telnet.OptTType))
		var mtts string
		for i := 0; i < 4 && mtts == ""; i++ {
			srv.Send(nettest.SB(telnet.OptTType, 1))
			// the answer is IAC SB TTYPE IS <text> IAC SE: read until IAC SE
			var buf []byte
			for len(buf) < 4 || !bytes.HasSuffix(buf, []byte{255, 240}) {
				buf = append(buf, srv.Read(1)...)
			}
			if s := string(buf); strings.Contains(s, "MTTS ") {
				mtts = s[strings.Index(s, "MTTS "):strings.LastIndex(s, "\xff")]
			}
		}
		if mtts == "" {
			t.Fatalf("reader=%v: no MTTS answer", on)
		}
		var n int
		for _, ch := range strings.TrimPrefix(mtts, "MTTS ") {
			n = n*10 + int(ch-'0')
		}
		if (n&ttype.Screen != 0) != on {
			t.Fatalf("reader=%v: MTTS %d (screen reader bit %v)", on, n, n&ttype.Screen != 0)
		}
	}
}

// Turning the setting on mid-session changes the live connection's environment (NEW-ENVIRON INFO).
func TestReaderMidSessionPush(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	c, _, d := newReaderClient(t, "off")
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w god pw localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Send(nettest.IAC(telnet.DO, telnet.OptNewEnv))
	srv.Expect(nettest.IAC(telnet.WILL, telnet.OptNewEnv))
	c.Do(func(in *gtfparser.Interp) { in.Exec("/set screenreader=on") })
	c.Flush()
	// an INFO subnegotiation naming MTTS comes (IAC SB NEW-ENVIRON INFO ... MTTS ... 64+ ... IAC SE)
	deadline := time.Now().Add(3 * time.Second)
	var got []byte
	for time.Now().Before(deadline) && !bytes.Contains(got, []byte("MTTS")) {
		c.Flush()
		got = append(got, srv.Read(1)...)
	}
	if !bytes.Contains(got, []byte("MTTS")) {
		t.Fatalf("no INFO about MTTS: %q", got)
	}
}

// In reader mode what reaches the terminal is plain lines in order, and nothing addresses the cursor.
func TestReaderScreenBytes(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	c, tt, d := newReaderClient(t, "on")
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w god pw localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Expect([]byte("connect god pw\r\n"))
	c.Flush()
	tt.reset() // after the first paint
	srv.Send([]byte("\x1b[31mred one\x1b[0m\r\n=====================\r\nsecond line\r\n"))
	waitRaw(t, c, tt, "second line")
	c.Do(func(*gtfparser.Interp) { c.onKeys("look") })
	c.Flush()
	srv.Send([]byte("third line\r\n"))
	waitRaw(t, c, tt, "third line")
	out := tt.bytes()
	if cursorAddress.MatchString(out) {
		t.Fatalf("cursor addressing or a clear in reader mode: %q", out)
	}
	if strings.Contains(out, "\x1b[3") || strings.Contains(out, "\x1b[1m") {
		t.Fatalf("colour or attributes written: %q", out)
	}
	i1, i2, i3 := strings.Index(out, "red one"), strings.Index(out, "second line"), strings.Index(out, "third line")
	if !(0 <= i1 && i1 < i2 && i2 < i3) {
		t.Fatalf("lines out of order: %q", out)
	}
	if strings.Contains(out, "=====") {
		t.Fatalf("a decoration line was written: %q", out)
	}
	if strings.Contains(out, "STATUS") || strings.Contains(out, "____") {
		t.Fatalf("the status line was drawn: %q", out)
	}
	// a resize writes nothing and the next line is still plain
	tt.reset()
	tt.Screen.Resize(90, 28)
	c.Do(func(*gtfparser.Interp) { c.onResize() })
	c.Flush()
	if out := tt.bytes(); cursorAddress.MatchString(out) {
		t.Fatalf("a resize repainted the screen: %q", out)
	}
}

// With the setting off nothing about the screen is the reader's: the default look is unchanged.
func TestReaderOffKeepsTheVisualScreen(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	c, tt, _ := newReaderClient(t, "")
	c.Do(func(*gtfparser.Interp) { c.Render() })
	if !c.ui.Visual || c.ui.Reader {
		t.Fatalf("visual=%v reader=%v", c.ui.Visual, c.ui.Reader)
	}
	if !cursorAddress.MatchString(tt.bytes()) {
		t.Fatalf("the visual screen did not paint: %q", tt.bytes())
	}
}

func TestReaderCommands(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	c, tt, d := newReaderClient(t, "on")
	var out []string
	run := func(cmd string) []string {
		out = nil
		c.Do(func(in *gtfparser.Interp) {
			c.capture = &out
			in.Exec(cmd)
			c.capture = nil
		})
		return out
	}
	_ = tt
	if got := strings.Join(run("/status"), "|"); !strings.Contains(got, "no world is in the foreground") || !strings.Contains(got, "Screen reader mode: on.") {
		t.Fatalf("status without a world: %q", got)
	}
	if got := strings.Join(run("/room"), "|"); got != "Room: not provided by this game." {
		t.Fatalf("room: %q", got)
	}
	if got := strings.Join(run("/vitals"), "|"); got != "Vitals: not provided by this game." {
		t.Fatalf("vitals: %q", got)
	}
	if got := strings.Join(run("/bar"), "|"); got != readerBarText {
		t.Fatalf("bar: %q", got)
	}
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w god pw localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Expect([]byte("connect god pw\r\n"))
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptGMCP))
	srv.Expect(nettest.IAC(telnet.DO, telnet.OptGMCP))
	srv.Read(len(nettest.SB(telnet.OptGMCP, []byte(`Core.Hello {"client":"wpmu","version":"`+Version+`"}`)...)))
	srv.Read(len(nettest.SB(telnet.OptGMCP, []byte(`Core.Supports.Set ["Char 1","Room 1","Comm 1","Core 1","Group 1","Client.Media 1","GNext 1"]`)...)))
	srv.Send([]byte("one\r\ntwo\r\nthree\r\n"))
	srv.Send(nettest.SB(telnet.OptGMCP, []byte(`Room.Info {"name":"The Bridge","area":"Deck 1","exits":{"s":1,"aft":2}}`)...))
	srv.Send(nettest.SB(telnet.OptGMCP, []byte(`Char.Vitals {"hp":40,"maxhp":80}`)...))
	waitRaw(t, c, tt, "three")
	var room, vit string
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(room, "The Bridge") {
		c.Flush()
		room = strings.Join(run("/room"), "|")
		time.Sleep(20 * time.Millisecond)
	}
	if room != "Room: The Bridge.|Area: Deck 1.|Exits: aft, s." {
		t.Fatalf("room: %q", room)
	}
	for time.Now().Before(deadline) && !strings.Contains(vit, "hp") {
		vit = strings.Join(run("/vitals"), "|")
		time.Sleep(20 * time.Millisecond)
	}
	if vit != "Vitals: hp 40, maxhp 80." {
		t.Fatalf("vitals: %q", vit)
	}
	// /last needs the player's typed line to count; from a script it is tf-lib's /last (the last word)
	if got := run("/eval /echo [$(/last 1 2 3)] [$(/last)]"); strings.Join(got, "|") != "[3] []" {
		t.Fatalf("a script's /last: %q", got)
	}
	out = nil
	c.Do(func(*gtfparser.Interp) { c.capture = &out; c.keyboardKeys("/last 2"); c.afterTask() })
	c.Do(func(*gtfparser.Interp) { c.keyboardKeys("\r"); c.afterTask(); c.capture = nil })
	if got := strings.Join(out, "|"); got != "two|three" {
		t.Fatalf("last 2: %q (screen %s)", got, tt.bytes())
	}
	if got := strings.Join(run("/status"), "|"); !strings.Contains(got, "World: w, connected") || !strings.Contains(got, "Relay: off.") || !strings.Contains(got, "Unread in other worlds: none.") {
		t.Fatalf("status: %q", got)
	}
}

// The dialogs of the common path become plain words, and answer 1 (so /addworld alone does not also run).
func TestReaderDialogsArePlain(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	c, _, _ := newReaderClient(t, "on")
	var out []string
	var v1, v2 int64
	c.Do(func(in *gtfparser.Interp) {
		c.capture = &out
		v1 = int64(c.openNamedDialog("worlds-add", "").Int())
		in.Exec("/addworld Cave cave.example.org 4201")
		v2 = int64(c.openNamedDialog("worlds", "").Int())
		c.capture = nil
	})
	got := strings.Join(out, "\n")
	if v1 != 1 || v2 != 1 || !strings.Contains(got, "Adding a world is a command") || !strings.Contains(got, "/connect NAME connects") || !strings.Contains(got, "Cave") {
		t.Fatalf("%d %d\n%s", v1, v2, got)
	}
}

// mttsDialer is a game that asks TTYPE the moment the connection is open, as real games do: the
// answer is read inside Dial, from the environment the connection was opened with.
type mttsDialer struct {
	t    *testing.T
	mtts chan int
}

func (d *mttsDialer) Dial(ctx context.Context, w World, tr *DialTrace) (*gnet.Conn, error) {
	rw, srv := nettest.Pair(d.t)
	env := telnet.NewEnv()
	if tr != nil && tr.Env != nil {
		env = tr.Env
	}
	conn := gnet.NewConn(rw, gnet.Options{Env: env})
	srv.Send(nettest.IAC(telnet.DO, telnet.OptTType))
	srv.Expect(nettest.IAC(telnet.WILL, telnet.OptTType))
	for i := 0; i < 4; i++ {
		srv.Send(nettest.SB(telnet.OptTType, 1))
		var buf []byte
		for len(buf) < 4 || !bytes.HasSuffix(buf, []byte{255, 240}) {
			buf = append(buf, srv.Read(1)...)
		}
		if s := string(buf); strings.Contains(s, "MTTS ") {
			n := 0
			for _, ch := range s[strings.Index(s, "MTTS ")+5 : strings.LastIndex(s, "\xff")] {
				n = n*10 + int(ch-'0')
			}
			d.mtts <- n
			return conn, nil
		}
	}
	d.mtts <- -1
	return conn, nil
}

// A world connected at start-up (-c) is told MTTS with bit 64 when the reader flag is on: the setting
// is resolved before the connection answers its first TTYPE, not after.
func TestReaderStartupConnectMTTS(t *testing.T) {
	t.Setenv("WPMU_SCREENREADER", "")
	tt := &rdTee{Screen: vt.New(100, 30)}
	d := &mttsDialer{t: t, mtts: make(chan int, 1)}
	c, err := New(Config{Term: tt, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Dialer: d, Interactive: true, NoUpdateCheck: true, HTTP: offlineHTTP(), Reader: "on",
		Commands: []string{"/addworld w god pw localhost 4000", "/connect w"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	c.Start()
	select {
	case n := <-d.mtts:
		if n&ttype.Screen == 0 {
			t.Fatalf("a start-up connect was told MTTS %d: no screen-reader bit", n)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the start-up connect never answered TTYPE")
	}
}
