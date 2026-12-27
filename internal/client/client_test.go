// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"cmp"
	"context"
	"github.com/waypointmu/wpmu"
	"github.com/waypointmu/wpmu/internal/update"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	gnet "github.com/waypointmu/waypointmu/net"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

type fakeDialer struct {
	t   *testing.T
	srv chan *nettest.Server
}

func (d *fakeDialer) Dial(ctx context.Context, w World, tr *DialTrace) (*gnet.Conn, error) {
	rw, srv := nettest.Pair(d.t)
	d.srv <- srv
	return gnet.NewConn(rw, gnet.Options{}), nil
}

func newTestClient(t *testing.T) (*Client, *vt.Screen, *fakeDialer) {
	t.Helper()
	d := &fakeDialer{t: t, srv: make(chan *nettest.Server, 4)}
	c, scr, _ := newTestClientWith(t, d)
	return c, scr, d
}

func newTestClientWith(t *testing.T, d Dialer) (*Client, *vt.Screen, Dialer) {
	t.Helper()
	scr := vt.New(100, 30)
	c, err := New(Config{Term: scr, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Dialer: d, Interactive: true, NoUpdateCheck: true, HTTP: offlineHTTP()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	askInText(c)
	return c, scr, d
}

// askInText makes questions be asked in the output and the bar, as where no dialog can be drawn
// (consentdlg_test.go covers the dialogs).
func askInText(c *Client) { c.Do(func(*gtfparser.Interp) { c.consent.off = true }) }

func waitScreen(t *testing.T, c *Client, scr *vt.Screen, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		c.Flush()
		if strings.Contains(scr.Text(), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("screen never showed %q:\n%s", want, scr.Dump())
}

func TestConnectGmcpPanelAndInput(t *testing.T) {
	c, scr, d := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w god pw localhost 4000")
		in.Exec("/def -t'secret *' -ag hush")
		in.Exec("/panel -dock left -w 24 -border single -title Vitals vit = HP {bar \"gmcp:Char.Vitals.hp\" \"gmcp:Char.Vitals.maxhp\" width=10 chars=ascii color=red} {gmcp:Char.Vitals.hp}")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	// auto-login in the tiny format
	srv.Expect([]byte("connect god pw\r\n"))
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptGMCP))
	srv.Expect(nettest.IAC(telnet.DO, telnet.OptGMCP))
	srv.Read(len(nettest.SB(telnet.OptGMCP, []byte(`Core.Hello {"client":"wpmu","version":"`+Version+`"}`)...)))
	srv.Read(len(nettest.SB(telnet.OptGMCP, []byte(`Core.Supports.Set ["Char 1","Room 1","Comm 1","Core 1","Group 1","Client.Media 1","GNext 1","Client.Package 1"]`)...)))
	srv.Send([]byte("Welcome to the test game\r\nsecret plans\r\n"))
	srv.Send(nettest.SB(telnet.OptGMCP, []byte(`Char.Vitals {"hp":40,"maxhp":80}`)...))
	waitScreen(t, c, scr, "Welcome to the test game")
	waitScreen(t, c, scr, "HP #####-----")
	if strings.Contains(scr.Text(), "secret plans") {
		t.Fatalf("gagged line shown:\n%s", scr.Dump())
	}
	// data is readable from scripts
	var got string
	c.Do(func(in *gtfparser.Interp) {
		got = in.Run("/echo hp=$[gmcp_get(\"Char.Vitals.hp\")] j=$[gmcp_json(\"Char.Vitals\")]").String()
		in.Run("/test echo(strcat(\"hp=\", gmcp_get(\"Char.Vitals.hp\"), \" \", gmcp_json(\"Char.Vitals\")))")
	})
	_ = got
	waitScreen(t, c, scr, `hp=40 {"hp":40,"maxhp":80}`)
	// typing goes through the engine's key dispatch to the world
	c.Do(func(*gtfparser.Interp) { c.onKeys("look\r") })
	srv.Expect([]byte("look\r\n"))
	waitScreen(t, c, scr, "look") // scrolled up in the input window
	// the status line shows the world
	waitScreen(t, c, scr, "w___")
	// panels degrade on a narrow terminal and come back
	scr.Resize(60, 30)
	c.Do(func(*gtfparser.Interp) { c.onResize() })
	c.Flush()
	// read the screen on the client's goroutine, between frames: a render scheduled meanwhile
	// writes it there, and a frame read half drawn can show the title without its border
	var text, dump string
	c.Do(func(*gtfparser.Interp) { text, dump = scr.Text(), scr.Dump() })
	if strings.Contains(text, "Vitals") && !strings.Contains(text, "│") {
		t.Fatalf("unexpected:\n%s", dump)
	}
}

func TestStartupLookAndTfKeys(t *testing.T) {
	scr := vt.New(80, 24)
	c, err := New(Config{Term: scr, HomeDir: t.TempDir(), NoRC: true, Interactive: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Do(func(*gtfparser.Interp) { c.onKeys("abc def") })
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x01X") }) // ^A then X
	c.Flush()
	// The screen is read on the client's goroutine: a render scheduled by the keys may still be
	// queued after Flush, and it writes the screen there (reading it from the test races under -race).
	var l []string
	var y, x int
	var dump string
	snap := func() {
		c.Do(func(*gtfparser.Interp) { l, y, x, dump = scr.Lines(), scr.Y, scr.X, scr.Dump() })
	}
	snap()
	if !strings.HasPrefix(l[20], "_________(no world)") || l[21] != "Xabc def" {
		t.Fatalf("\n%s", dump)
	}
	if y != 21 || x != 1 {
		t.Fatalf("cursor %d,%d", y, x)
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b[3~") }) // delete key via kbbind.tf macros
	c.Flush()
	snap()
	if got := l[21]; got != "Xbc def" && got != "Xabc def" {
		t.Fatalf("%q", got)
	}
}

func TestPagerAndRecall(t *testing.T) {
	scr := vt.New(80, 24)
	c, err := New(Config{Term: scr, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Interactive: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/set more=on")
		in.Exec("/for i 1 40 /echo m%i")
	})
	c.Flush()
	var paused bool
	var size int64
	c.Do(func(in *gtfparser.Interp) {
		paused = in.Run("/test morepaused()").Truth()
		size = in.Run("/test moresize()").Int()
	})
	if !paused || size == 0 {
		t.Fatalf("paused=%v size=%d\n%s", paused, size, scr.Dump())
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("\t\t") }) // tab = page
	c.Flush()
	if !strings.Contains(scr.Text(), "m40") {
		t.Fatalf("page key did not show the rest:\n%s", scr.Dump())
	}
	// /recall shows history through the engine
	c.Do(func(in *gtfparser.Interp) { in.Exec("/recall -2") })
	c.Flush()
}

func TestIdentityBannerVersionAndCopyright(t *testing.T) {
	scr := vt.New(130, 150)
	c, err := New(Config{Term: scr, HomeDir: t.TempDir(), NoRC: true, Interactive: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	c.Flush()
	txt := scr.Text()
	for _, w := range []string{
		"WaypointMU version " + Version + " (wpmu), a TinyFugue-compatible client",
		"Copyright (C) 2026 Rick Bird. Compatible with TinyFugue 5.0 beta 8.",
		"Type `/quit' to quit wpmu.",
	} {
		if !strings.Contains(txt, w) {
			t.Errorf("banner lacks %q:\n%s", w, scr.Dump())
		}
	}
	c.Do(func(in *gtfparser.Interp) {
		if v := in.Var("version"); v != VersionLine() || in.Var("app_version") != Version || in.Var("TFVERSION") != cmp.Or(coreVersion(), Version) {
			t.Errorf("version = %q, app_version = %q, TFVERSION = %q", v, in.Var("app_version"), in.Var("TFVERSION"))
		}
		in.Exec("/version")
		in.Exec("/ver")
		in.Exec("/help copyright")
	})
	c.Flush()
	txt = scr.Text()
	for _, w := range []string{"% " + wantIdentityLine() + "\n", "% Engine: "} {
		if !strings.Contains(txt, w) {
			t.Errorf("missing %q:\n%s", w, scr.Dump())
		}
	}
	// own notice first, then the original TinyFugue text
	own := strings.Index(txt, "Copyright (C) 2026 Rick Bird\n")
	orig := strings.Index(txt, "TinyFugue - programmable mud client")
	if own < 0 || orig < 0 || own > orig {
		t.Errorf("copyright order wrong (own=%d orig=%d):\n%s", own, orig, scr.Dump())
	}
	for _, w := range []string{"WITHOUT ANY WARRANTY", "gtfparser", "Ken Keys"} {
		if !strings.Contains(txt, w) {
			t.Errorf("copyright lacks %q", w)
		}
	}
}

// A panel bound to a variable that a timer-driven /repeat changes must repaint
// on its own, without any keyboard or network activity.
func TestPanelRepaintsOnTimerWork(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Start()
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/set tickv=0")
		in.Exec("/def -i bump = /set tickv=$[tickv + 1]%; /repeat -1 1 /bump")
		in.Exec("/panel -dock top -h 1 t = TICK {tickv}")
		in.Exec("/bump")
	})
	waitScreen(t, c, scr, "TICK 1")
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		seen := false
		c.Do(func(*gtfparser.Interp) { seen = strings.Contains(scr.Text(), "TICK 3") }) // no Flush: the client must repaint by itself
		if seen {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("panel never advanced to TICK 3")
}

func TestParseUpdateArgs(t *testing.T) {
	a := parseUpdateArgs([]string{"-y"})
	if !a.install || a.restart {
		t.Errorf("-y: %+v", a)
	}
	a = parseUpdateArgs([]string{"-y", "-r"})
	if !a.install || !a.restart {
		t.Errorf("-y -r: %+v", a)
	}
	a = parseUpdateArgs([]string{"-channel=stable", "-check=off"})
	if a.channel != "stable" || a.check != "off" || a.install {
		t.Errorf("settings: %+v", a)
	}
	if a = parseUpdateArgs([]string{"--bogus"}); a.bad != "bogus" {
		t.Errorf("bad option not reported: %+v", a)
	}
}

// A development build (no release version) must never check or install anything.
func TestUpdateCheckSkippedForDevBuild(t *testing.T) {
	old := Version
	Version = "dev"
	defer func() { Version = old }()
	c, _, _ := newTestClient(t)
	c.startUpdateCheck() // must neither panic nor contact anything
}

// wantIdentityLine is the first line of /version: "WaypointMU version 0.4.5-beta.4 [main:abc1234] (wpmu).",
// wpmu's own version and commit, never TinyFugue's. The variable is the same without source and period.
func wantIdentityLine() string {
	if src := cmp.Or(buildSource, stampedSource()); src != "" {
		return Name + " version " + Version + " [" + src + "] (" + ShortName + ")."
	}
	return Name + " version " + Version + " (" + ShortName + ")."
}

// /version names us, not TinyFugue's author or release.
func TestVersionCommandHasNoKenKeys(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/version") })
	waitScreen(t, c, scr, "Copyright (C) "+Year+" "+Holder)
	var text string
	c.Do(func(*gtfparser.Interp) { text = scr.Text() })
	if strings.Contains(text, "script compatibility") {
		t.Fatalf("/version shows the tf compatibility text:\n%s", text)
	}
	i := strings.Index(text, "% "+wantIdentityLine()+"\n")
	if i < 0 {
		t.Fatalf("version line missing:\n%s", text)
	}
	// the output of /version itself (after the banner): no mention of Ken Keys
	if strings.Contains(text[i:], "Ken Keys") {
		t.Fatalf("/version output names Ken Keys:\n%s", text[i:])
	}
}

// A build without the scripts says what version/ declares.
func TestVersionComesFromVersionDir(t *testing.T) {
	if versionOverride == "" && Version != wpmu.Version() {
		t.Fatalf("Version = %q, declared = %q", Version, wpmu.Version())
	}
	if _, err := update.ParseVersion(Version); err != nil {
		t.Fatalf("version/ must declare a version: %v", err)
	}
	if !strings.Contains(VersionLine(), Version) {
		t.Fatalf("VersionLine %q lacks %q", VersionLine(), Version)
	}
}

// A prompt (the server's @prompt text, ANSI coloured, ended by IAC GA) goes in the input bar WITH its colours.
func TestColouredPromptKeepsItsColourInTheInputBar(t *testing.T) {
	c, scr, d := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Send([]byte("hello\r\n\x1b[1;36m[N/P] Page \x1b[0m->"))
	srv.Send(nettest.IAC(telnet.GA))
	waitScreen(t, c, scr, "[N/P] Page ->")
	var attr string
	c.Do(func(*gtfparser.Interp) {
		for y := 0; y < scr.H; y++ {
			if strings.Contains(scr.Row(y), "[N/P] Page ->") && scr.Row(y) != "" {
				attr = scr.CellAt(strings.Index(scr.Row(y), "["), y).Attr
			}
		}
	})
	if attr == "" || !strings.Contains(attr, "1") || !(strings.Contains(attr, "36") || strings.Contains(attr, "fg=")) {
		t.Fatalf("the prompt in the input bar lost its colour: attr %q\n%s", attr, scr.Dump())
	}
}

// A prompt stays in the input bar when the game prints text after it (a bulletin board arriving while a
// program waits), and goes when the player sends a line.
func TestPromptStaysWhenTextArrivesAfterIt(t *testing.T) {
	c, scr, d := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Send([]byte("hello\r\nCobraNet>"))
	srv.Send(nettest.IAC(telnet.GA))
	waitScreen(t, c, scr, "CobraNet>")
	srv.Send([]byte("bulletin board news\r\n"))
	waitScreen(t, c, scr, "bulletin board news")
	var prompt string
	c.Do(func(*gtfparser.Interp) { prompt = c.fg().prompt })
	if prompt != "CobraNet>" {
		t.Fatalf("the prompt went when text arrived after it: %q\n%s", prompt, scr.Dump())
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec("/send answer") })
	c.Do(func(*gtfparser.Interp) { prompt = c.fg().prompt })
	if prompt != "" {
		t.Fatalf("the prompt stayed after the player answered: %q", prompt)
	}
}

// A repaint must not schedule another: feedMoreState runs on every repaint and the engine's
// "status" notification schedules one, so re-sending an unchanged paging state each frame kept an
// idle client with a world open repainting ~150 times a second.
func TestIdleRepaintDoesNotReschedule(t *testing.T) {
	c, scr, d := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Send([]byte("Welcome to the test game\r\n"))
	waitScreen(t, c, scr, "Welcome to the test game")
	time.Sleep(50 * time.Millisecond) // let any repaints already scheduled run
	for i := range 3 {
		var pending bool
		c.Do(func(*gtfparser.Interp) {
			c.Render()
			c.renderMu.Lock()
			pending = c.renderPending
			c.renderMu.Unlock()
		})
		if pending {
			t.Fatalf("repaint %d scheduled another repaint with nothing changed", i)
		}
	}
}
