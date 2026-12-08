// SPDX-License-Identifier: GPL-3.0-or-later

package client

// The [x] of a widget's title, x on a focused title, and /widget undo.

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
	g.wait(`"GNext.Package 1"`)
	archive, sha := gpPackage(t)
	g.send("GNext.Core.Welcome", map[string]any{"edition": 1, "limits": map[string]any{}, "commands": []any{},
		"packages": []any{map[string]any{"id": "game/hud", "version": "1.0.0", "manifest_sha256": sha,
			"sha256": gmcpkg.Hash(archive), "size": len(archive)}}})
	g.send("GNext.Package.Chunk", map[string]any{"id": "game/hud", "version": "1.0.0", "n": 1, "of": 1,
		"data": base64.StdEncoding.EncodeToString(archive)})
	waitScreen(t, c, scr, "Run its code?")
	keys("y")
	waitScreen(t, c, scr, "Install it?")
	keys("y")
	g.wait(`"state":"running"`)
	g.send("Player.Place", map[string]any{"f": map[string]any{"places": []any{map[string]any{"kind": "room", "id": "bar"}}}})
	g.wait(`"Char.Vitals"`)
	run("/widget view widgets")
	run("/widget add where")
	run("/widget pin where")
	waitScreen(t, c, scr, "in the bar room")

	// a click on the [x] beside its title
	click := func(name string) {
		t.Helper()
		for y, line := range strings.Split(scr.Text(), "\n") {
			i := strings.Index(line, name)
			if i < 0 {
				continue
			}
			if j := strings.Index(line[i:], "[x]"); j >= 0 {
				x := len([]rune(line[:i+j])) + 2
				keys(fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<0;%d;%dm", x, y+1, x, y+1))
				return
			}
		}
		t.Fatalf("no [x] for %q:\n%s", name, scr.Text())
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
		for _, x := range c.fg.gpv.world.Catalogue() {
			if x.ID == "where" && (!x.Pinned || !x.Chosen || x.Zone != "left") {
				t.Errorf("after undo: %+v", x)
			}
		}
	})
	run("/widget undo")
	waitScreen(t, c, scr, "nothing to put back")

	// x on a focused title
	c.Do(func(*gtfparser.Interp) {
		v := c.fg.gpv
		v.focus, v.state.Focus = true, "title:where"
		c.scheduleRender()
	})
	c.Flush()
	keys("x")
	gone(t, c, scr, "in the bar room")
}
