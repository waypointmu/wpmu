// SPDX-License-Identifier: GPL-3.0-or-later

package client

// The widgets' short keys: in the titles, in /widget, and in the picker.

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/waypointmu/gmcpkg"
	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
)

func TestGMCPPlusWidgetKeys(t *testing.T) {
	c, scr, d := newTestClient(t)
	run := func(cmd string) {
		c.Do(func(in *gtfparser.Interp) { in.Exec(cmd); c.afterTask() })
		c.Flush()
	}
	press := func(s string) {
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
	press("y")
	waitScreen(t, c, scr, "Install it?")
	press("y")
	g.wait(`"state":"running"`)
	g.send("Player.Place", map[string]any{"f": map[string]any{"places": []any{map[string]any{"kind": "room", "id": "bar"}}}})
	g.wait(`"Char.Vitals"`)
	run("/widget view widgets")
	run("/widget add where")
	run("/widget pin where")
	waitScreen(t, c, scr, "in the bar room")

	var key, zone string
	look := func() {
		c.Do(func(*gtfparser.Interp) {
			key = c.gpWidgetKeys(c.fg)["where"]
			for _, x := range c.fg.gpv.world.Catalogue() {
				if x.ID == "where" {
					zone = x.Zone
				}
			}
		})
	}
	look()
	if key == "" {
		t.Fatal("no key")
	}
	shown := strings.ToUpper(key) + "[x]"
	waitScreen(t, c, scr, shown)
	run("/widget move " + strings.ToUpper(key) + " right")
	if look(); zone != "right" {
		t.Fatal("move by key:", zone)
	}
	run("/widget list")
	waitScreen(t, c, scr, strings.ToUpper(key)+"  [x] Where am I")
	run("/hints off")
	gone(t, c, scr, shown)
	run("/hints on")
	waitScreen(t, c, scr, shown)
	run("/widget keys")
	gone(t, c, scr, shown)
	run("/widget keys on")
	waitScreen(t, c, scr, shown)
	run("/hints toggle")
	gone(t, c, scr, shown)
	run("/widget remove " + key)
	gone(t, c, scr, "in the bar room")

	run("/widget")
	for _, r := range key {
		press(string(r))
	}
	c.Do(func(*gtfparser.Interp) {
		if x := c.fg.gpv.world.Catalogue()[c.gp.picker.sel]; x.ID != "where" {
			t.Error("the picker is on", x.ID)
		}
	})
}
