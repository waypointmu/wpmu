// SPDX-License-Identifier: GPL-3.0-or-later

package client

// A widget's title is taken with the mouse and dropped in another zone; a click without a move still folds it.

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gmcpkg"
	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
)

func TestGMCPPlusDragWidget(t *testing.T) {
	c, scr, d := newTestClient(t)
	run := func(cmd string) {
		c.Do(func(in *gtfparser.Interp) { in.Exec(cmd); c.afterTask() })
		c.Flush()
	}
	keys := func(s string) {
		c.Do(func(*gtfparser.Interp) { c.onKeys(s); c.afterTask() })
		c.Flush()
	}
	run("/addworld w localhost 4000")
	run("/connect w")
	g := &gpGame{t: t, srv: <-d.srv}
	g.srv.Send(nettest.IAC(telnet.WILL, telnet.OptGMCP))
	g.wait(`"GNext 1"`)
	archive, sha := gpPackage(t)
	g.send("GNext.Core.Welcome", map[string]any{"edition": 1, "limits": map[string]any{},
		"packages": []any{map[string]any{"id": "game/hud", "version": "1.0.0", "manifest_sha256": sha,
			"sha256": gmcpkg.Hash(archive), "size": len(archive)}}})
	g.send("GNext.Package.Chunk", map[string]any{"id": "game/hud", "version": "1.0.0", "n": 1, "of": 1,
		"data": base64.StdEncoding.EncodeToString(archive)})
	waitScreen(t, c, scr, "Run its code?")
	keys("y")
	waitScreen(t, c, scr, "Install it?")
	keys("y")
	g.wait(`"state":"running"`)
	g.send("Player.Place", map[string]any{"places": []any{map[string]any{"kind": "room", "id": "bar"}}})
	g.wait(`"Char.Vitals 1"`)
	run("/widget view widgets")
	run("/widget add where")
	run("/widget pin where")
	waitScreen(t, c, scr, "in the bar room")

	zone := func() string {
		z := ""
		c.Do(func(*gtfparser.Interp) {
			for _, x := range c.fg.gpv.world.Catalogue() {
				if x.ID == "where" {
					z = x.Zone
				}
			}
		})
		return z
	}
	title := func() (int, int) {
		t.Helper()
		for y, line := range strings.Split(scr.Text(), "\n") {
			if i := strings.Index(line, "Where am I"); i >= 0 {
				return len([]rune(line[:i])), y
			}
		}
		t.Fatalf("no title:\n%s", scr.Text())
		return 0, 0
	}
	tx, ty := title()
	size := func() [2]int {
		var z [2]int
		c.Do(func(*gtfparser.Interp) { z = c.fg.gpv.result.Sizes["where"] })
		return z
	}
	before := size()
	from := zone()
	if from == "right" {
		t.Fatal("the test needs the widget somewhere but the right", from)
	}
	// press, move, release at the right edge
	w := c.ui.W
	keys(fmt.Sprintf("\x1b[<0;%d;%dM", tx+1, ty+1))
	keys(fmt.Sprintf("\x1b[<32;%d;%dM", tx+5, ty+1))
	keys(fmt.Sprintf("\x1b[<32;%d;%dM", w-2, ty+1))
	// while it goes, the widget itself is where the pointer has it
	for range 100 {
		c.Flush()
		if x, _ := title(); x > w/2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if after := size(); before[0] == 0 || after != before {
		t.Fatalf("the widget changed size as it was carried: %v -> %v", before, after)
	}
	if x, _ := title(); x < w/2 {
		t.Fatalf("the widget did not follow the pointer to the right: its title is at column %d\n%s", x, scr.Text())
	}
	keys(fmt.Sprintf("\x1b[<0;%d;%dm", w-2, ty+1))
	if z := zone(); z != "right" {
		t.Fatalf("dropped at the right edge: it is in %q (was %q)\n%s", z, from, scr.Text())
	}
	// Esc during a drag leaves it where it is
	tx, ty = title()
	keys(fmt.Sprintf("\x1b[<0;%d;%dM", tx+1, ty+1))
	keys(fmt.Sprintf("\x1b[<32;%d;%dM", 2, ty+1))
	keys("\x1b")
	keys(fmt.Sprintf("\x1b[<0;%d;%dm", 2, ty+1))
	if z := zone(); z != "right" {
		t.Fatalf("after Esc: %q", z)
	}
	// with Ctrl held it is not docked, even at an edge: it floats where it is let go
	tx, ty = title()
	keys(fmt.Sprintf("\x1b[<0;%d;%dM", tx+1, ty+1))
	keys(fmt.Sprintf("\x1b[<%d;%d;%dM", 32|16, 3, ty+1))
	keys(fmt.Sprintf("\x1b[<%d;%d;%dM", 32|16, 2, ty+1))
	keys(fmt.Sprintf("\x1b[<0;%d;%dm", 2, ty+1))
	if z := zone(); z != "float" {
		t.Fatalf("a Ctrl drop to the left edge: it is in %q\n%s", z, scr.Text())
	}
}
