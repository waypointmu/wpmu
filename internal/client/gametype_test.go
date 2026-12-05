// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"strings"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/net/nettest"
	"github.com/itsnotyoutoday/waypointmu/net/telnet"
	wsess "github.com/itsnotyoutoday/waypointmu/session"
)

func gameTypeOf(c *Client, w string) (g wsess.GameType) {
	c.Do(func(*gtfparser.Interp) { g, _ = c.GameType(w) })
	return g
}

func waitGameType(t *testing.T, c *Client, w, want string) wsess.GameType {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		g := gameTypeOf(c, w)
		if g.Type == want {
			return g
		}
		if time.Now().After(deadline) {
			t.Fatalf("game type %q, want %q (%+v)", g.Type, want, g)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// MSSP from the game sets the type; the world's /worldset game_type wins; /gametype and the TF
// functions read it.
func TestGameTypeDetectedAndOverridden(t *testing.T) {
	c, scr, d := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptMSSP))
	srv.Expect(nettest.IAC(telnet.DO, telnet.OptMSSP))
	srv.Send(nettest.SB(telnet.OptMSSP, []byte("\x01NAME\x02Test\x01CODEBASE\x02PennMUSH 1.8.8p0")...))
	g := waitGameType(t, c, "w", "pennmush")
	if g.Source != wsess.GameSourceMSSP || g.Family != "mush" {
		t.Fatalf("%+v", g)
	}
	c.Do(func(in *gtfparser.Interp) {
		in.Run(`/echo t=$[gametype()] f=$[gametype_info("family")]`)
		in.Exec("/gametype")
	})
	waitScreen(t, c, scr, "t=pennmush f=mush")
	waitScreen(t, c, scr, "game type pennmush (PennMUSH, mssp 0.95")
	// the world's setting wins at once over a live connection, and goes back to detection with auto
	c.Do(func(in *gtfparser.Interp) { in.Exec("/worldset w game_type=cobramush") })
	if g := waitGameType(t, c, "w", "cobramush"); g.Source != wsess.GameSourceWorld || g.Detected != "pennmush" {
		t.Fatalf("%+v", g)
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec("/worldset w game_type=klingon") })
	waitScreen(t, c, scr, "unknown game type")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/worldset w game_type=auto") })
	waitGameType(t, c, "w", "pennmush")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/gametype evennia") })
	if g := waitGameType(t, c, "w", "evennia"); g.Source != wsess.GameSourceUser {
		t.Fatalf("%+v", g)
	}
}

// A world connected with game_type set starts with it, and no probe is sent.
func TestGameTypeWorldSettingAtConnect(t *testing.T) {
	c, _, d := cairnClient(t) // /addworld's settings: cairn-tf's /addworld runs wpmu's (/@addworld)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w localhost 4000 game_type=cobramush")
		in.Exec("/connect w")
	})
	<-d.srv
	if g := waitGameType(t, c, "w", "cobramush"); g.Source != wsess.GameSourceWorld {
		t.Fatalf("%+v", g)
	}
}

// After the login, a game nothing is known of is asked think [version()]; the answer is hidden.
func TestGameTypeProbeAfterLogin(t *testing.T) {
	old := gameTypeProbeDelay
	gameTypeProbeDelay = 10 * time.Millisecond
	t.Cleanup(func() { gameTypeProbeDelay = old })
	c, scr, d := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w god pw localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Expect([]byte("connect god pw\r\n"))
	srv.Expect([]byte("think WPMU-GT1:[version()]\r\n"))
	srv.Send([]byte("Welcome back.\r\nWPMU-GT1:CobraMUSH v1.0.0 [2026]\r\n"))
	if g := waitGameType(t, c, "w", "cobramush"); g.Source != wsess.GameSourceProbe {
		t.Fatalf("%+v", g)
	}
	waitScreen(t, c, scr, "Welcome back.")
	if strings.Contains(scr.Text(), "WPMU-GT1") {
		t.Fatalf("probe answer shown:\n%s", scr.Dump())
	}
}

// /addworld takes per-world settings after the address; other words are TF's as before.
func TestAddworldSettings(t *testing.T) {
	c, scr, _ := cairnClient(t) // cairn-tf's /addworld runs wpmu's (/@addworld), which takes the settings
	var file, gt string
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld -Ttiny.mush Typhon typhon.example.org 1701 game_type=cobramush lua_mode=mudlet script_memory=64M")
		in.Exec("/addworld Moo moo.example.org 7777 a=b")
		in.Exec("/addtiny Tiny tiny.example.org 4201 game_type=pennmush")
		in.Exec("/worldset")
		if w, ok := in.World("Moo"); ok {
			file = w.MFile
		}
		gt, _ = c.ws.book.Setting("Tiny", "game_type")
	})
	waitScreen(t, c, scr, "/worldset Typhon game_type=cobramush lua_mode=mudlet script_memory=64M")
	if file != "a=b" {
		t.Fatalf("macro file %q", file)
	}
	if gt != "pennmush" {
		t.Fatalf("/addtiny game_type %q", gt)
	}
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld Bad bad.example.org 1 game_type=klingon")
	})
	waitScreen(t, c, scr, "unknown game type")
}

func TestSplitAddworld(t *testing.T) {
	for _, c := range []struct{ in, tf, name, pairs string }{
		{"w h 1", "w h 1", "", ""},
		{"-x -Ttiny w h 1 game_type=evennia tls=pin", "-x -Ttiny w h 1", "w", "game_type=evennia tls=pin"},
		{"w c p h 1 file.tf script_deadline=2s", "w c p h 1 file.tf", "w", "script_deadline=2s"},
		{"w h 1 notes=x", "w h 1 notes=x", "", ""},
	} {
		tf, name, pairs := splitAddworld(c.in)
		if tf != c.tf || name != c.name || strings.Join(pairs, " ") != c.pairs {
			t.Errorf("%q: %q %q %q", c.in, tf, name, pairs)
		}
	}
}
