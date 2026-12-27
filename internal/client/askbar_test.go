// SPDX-License-Identifier: GPL-3.0-or-later

package client

// A waiting package question stays above the input line; only the player answers it.

import (
	"encoding/base64"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waypointmu/gmcpkg"
	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

func askGame(t *testing.T) (c *Client, scr *vt.Screen, g *gpGame, keys func(string), run func(string)) {
	t.Helper()
	c, scr, d := newTestClient(t)
	run = func(cmd string) {
		c.Do(func(in *gtfparser.Interp) { in.Exec(cmd); c.afterTask() })
		c.Flush()
	}
	keys = func(s string) {
		c.Do(func(*gtfparser.Interp) { c.keyboardKeys(s); c.afterTask() })
		c.Flush()
	}
	run("/addworld w localhost 4000")
	run("/connect w")
	g = &gpGame{t: t, srv: <-d.srv}
	g.srv.Send(nettest.IAC(telnet.WILL, telnet.OptGMCP))
	g.wait(`"GNext 1"`)
	archive, sha := gpPackage(t)
	g.send("GNext.Core.Welcome", map[string]any{"edition": 1, "limits": map[string]any{},
		"packages": []any{map[string]any{"id": "mu/game/hud", "version": "1.0.0", "manifest_sha256": sha,
			"sha256": gmcpkg.Hash(archive), "size": len(archive)}}})
	g.send("GNext.Package.Chunk", map[string]any{"id": "mu/game/hud", "version": "1.0.0", "n": 1, "of": 1,
		"data": base64.StdEncoding.EncodeToString(archive)})
	waitScreen(t, c, scr, "[yes] [no]")
	return c, scr, g, keys, run
}

// clickButton presses and releases the mouse on a button of the bar, as the terminal reports it.
func clickButton(t *testing.T, scr *vt.Screen, keys func(string), button string) {
	t.Helper()
	for y, line := range strings.Split(scr.Text(), "\n") {
		if i := strings.Index(line, button); i >= 0 && strings.Contains(line, "[no]") {
			x := len([]rune(line[:i])) + 2
			keys(fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<0;%d;%dm", x, y+1, x, y+1))
			return
		}
	}
	t.Fatalf("no %s:\n%s", button, scr.Text())
}

func TestAskBarStaysAndClicks(t *testing.T) {
	c, scr, g, keys, run := askGame(t)
	for i := range 80 {
		g.srv.Send(fmt.Appendf(nil, "room text %d\r\n", i))
	}
	waitScreen(t, c, scr, "room text 79")
	waitScreen(t, c, scr, "[yes] [no]")
	waitScreen(t, c, scr, "Screens are waiting for your answer. Press y or n")
	run("/widgets")
	waitScreen(t, c, scr, "answer the question above the input line first")

	keys("look")
	waitScreen(t, c, scr, "The input line is not empty")
	keys("y") // typed, not an answer
	waitScreen(t, c, scr, "looky")
	waitScreen(t, c, scr, "[yes] [no]")
	keys("\x15")
	waitScreen(t, c, scr, "Press y or n")

	// another world's screen does not show it, and its keys do not answer it
	run("/addworld other localhost 4001")
	run("/connect other")
	gone(t, c, scr, "[yes] [no]")
	keys("y")
	keys("\x15")
	run("/fg w")
	waitScreen(t, c, scr, "[yes] [no]")

	// The clicks' times are the test's: how long a question takes to appear (a few hundred
	// milliseconds, varying with the machine) must not decide what counts as a double click.
	var clock atomic.Int64
	clock.Store(time.Now().UnixNano())
	c.Do(func(*gtfparser.Interp) { c.cfg.Now = func() time.Time { return time.Unix(0, clock.Load()) } })
	clickButton(t, scr, keys, "[yes]") // trust
	waitScreen(t, c, scr, "Install ")
	waitScreen(t, c, scr, "[yes] [no]")
	// a double click (within 400 ms on one spot) selects a word: it never answers the next question
	clock.Add(int64(100 * time.Millisecond))
	clickButton(t, scr, keys, "[yes]")
	waitScreen(t, c, scr, "[yes] [no]")
	clock.Add(int64(500 * time.Millisecond))
	clickButton(t, scr, keys, "[yes]")
	g.wait(`"state":"running"`)
	gone(t, c, scr, "[yes] [no]")
}

func TestAskBarOnlyThePlayerAnswers(t *testing.T) {
	c, scr, g, keys, run := askGame(t)
	pending := func() (n int) {
		c.Do(func(*gtfparser.Interp) { n = len(c.asks) })
		return n
	}
	first := func() (id int) {
		c.Do(func(*gtfparser.Interp) { id = c.asks[0].id })
		return id
	}
	was := first()
	run("/package yes")
	run("/pkg yes")
	run("/def say_yes = /package yes")
	run("/say_yes")
	run("/dokey newline")
	run("/test kbhead() , kbdel(0)")
	c.Do(func(in *gtfparser.Interp) {
		// what a script or an attached display can press, and a mouse report a script made up
		for _, k := range []string{"y", "\r", "\x1b[<0;2;20M\x1b[<0;2;20m"} {
			c.in.KeyPressed(k)
		}
		c.in.Input().Set("/package yes", 12)
		c.keyboardKeys("\r") // the player's Enter on a line a script wrote
		c.afterTask()
	})
	if pending() != 1 || first() != was {
		t.Fatalf("a script answered:\n%s", scr.Text())
	}
	keys("\x15")
	keys("/package yes\r")
	waitScreen(t, c, scr, "Install ")
	keys("/package no\r")
	g.wait(`"state":"refused"`)
	waitScreen(t, c, scr, "this game's screens are not installed: you said no.")
	waitScreen(t, c, scr, "then /connect w).")
}

func TestAskBarForATypedQuestion(t *testing.T) {
	c, scr, _ := newTestClient(t)
	keys := func(s string) {
		c.Do(func(*gtfparser.Interp) { c.keyboardKeys(s); c.afterTask() })
		c.Flush()
	}
	keys("/package developer on\r")
	waitScreen(t, c, scr, "[yes] [no]")
	waitScreen(t, c, scr, "Nothing changes until you answer. Type /package yes or /package no")
	clickButton(t, scr, keys, "[no]")
	gone(t, c, scr, "[yes] [no]")
	c.Do(func(*gtfparser.Interp) {
		if c.pkgManager().Developer() {
			t.Error("developer mode went on after no")
		}
	})
}
