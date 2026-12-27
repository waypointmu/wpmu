// SPDX-License-Identifier: GPL-3.0-or-later

package client

// Close in a panel's "…" menu, x on a focused title, and /widget undo.

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/waypointmu/gmcpkg"
	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
)

func TestGMCPPlusRemoveWidget(t *testing.T) {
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
		"packages": []any{map[string]any{"id": "mu/game/hud", "version": "1.0.0", "manifest_sha256": sha,
			"sha256": gmcpkg.Hash(archive), "size": len(archive)}}})
	g.send("GNext.Package.Chunk", map[string]any{"id": "mu/game/hud", "version": "1.0.0", "n": 1, "of": 1,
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

	// a click on the "…" of its title bar, then on Close in the menu
	at := func(text string, from int) (int, int, bool) {
		for y, line := range strings.Split(scr.Text(), "\n") {
			i := strings.Index(line, text)
			if i < 0 {
				continue
			}
			if from > 0 { // the first "…" after the name
				j := strings.Index(line[i:], "…")
				if j < 0 {
					continue
				}
				i += j
			}
			return len([]rune(line[:i])) + 1, y + 1, true
		}
		return 0, 0, false
	}
	press := func(x, y int) { keys(fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<0;%d;%dm", x, y, x, y)) }
	click := func(name string) {
		t.Helper()
		x, y, ok := at(name, 1)
		if !ok {
			t.Fatalf("no … for %q:\n%s", name, scr.Text())
		}
		press(x, y)
		waitScreen(t, c, scr, "Arrange all panels")
		if x, y, ok = at("Close", 0); !ok {
			t.Fatalf("no Close in the menu:\n%s", scr.Text())
		}
		press(x, y)
	}
	run("/widget lock where")
	click("Where am I")
	waitScreen(t, c, scr, "is locked")
	waitScreen(t, c, scr, "in the bar room")
	run("/widget unlock where")
	click("Where am I")
	gone(t, c, scr, "in the bar room")
	waitScreen(t, c, scr, "Removed Where am I and unpinned it. /widget undo")
	run("/widget undo")
	waitScreen(t, c, scr, "in the bar room")
	c.Do(func(*gtfparser.Interp) {
		for _, x := range c.fg().gpv.world.Catalogue() {
			if x.ID == "where" && (!x.Pinned || !x.Chosen || x.Zone != "left") {
				t.Errorf("after undo: %+v", x)
			}
		}
	})

	// ^X 0 on the focused widget
	run("/winnav goto Where am I")
	keys("\x180")
	gone(t, c, scr, "in the bar room")
}
