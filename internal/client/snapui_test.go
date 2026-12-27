// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"encoding/base64"
	"os"
	"slices"
	"testing"

	"github.com/waypointmu/gmcpkg"
	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/waypointmu/pkg/stdtest"
)

// A widget a GMCP+ game offers and a window a package opens are arranged together: /widget moves,
// sizes, folds and tabs both, undo takes a step back, and the arrangement is the world's on disk.
func TestSnapBothSources(t *testing.T) {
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

	read := func(name string) string {
		b, err := os.ReadFile("testdata/shipart/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	key, err := gmcpkg.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	file := stdtest.File(t, key, "ship.mudcpk", read("mudpackage.json"),
		map[string]string{"main.lua": read("main.lua"), "art/ship.mudart": read("art/ship.mudart")})
	c.Do(func(*gtfparser.Interp) { c.Packages().Package("w", `install "`+file+`"`) })
	waitScreen(t, c, scr, "/package yes")
	c.Do(func(*gtfparser.Interp) { c.Packages().Package("w", "yes") })
	waitScreen(t, c, scr, "Ship")

	const ship = "Ship"
	look := func() (a *snapArr, pkg string) {
		c.Do(func(*gtfparser.Interp) {
			c.snapReady()
			a = c.snapNow()
			if w, ok := c.snapRef(ship); ok {
				pkg = w.key
			}
		})
		return
	}
	a, pkg := look()
	if pkg == "" || a.regionOf(pkg) == nil || a.regionOf("where") == nil {
		t.Fatalf("both widgets are placed: %q %+v", pkg, a)
	}
	in := func(id, zone string) bool {
		a, _ := look()
		r := a.regionOf(id)
		return r != nil && slices.Contains(a.group(zone), r)
	}
	run("/widget move Ship left")
	if !in(pkg, "left") {
		t.Fatal("the package's widget did not move left")
	}
	run("/widget move where top")
	if !in("where", "top") {
		t.Fatal("the game's widget did not move to the top")
	}
	run("/widget size Ship 34")
	run("/widget fold Ship")
	if a, _ := look(); !slices.Contains(a.Collapsed, pkg) {
		t.Fatal("not folded")
	}
	run("/widget undo")
	if a, _ := look(); slices.Contains(a.Collapsed, pkg) {
		t.Fatal("undo did not unfold")
	}
	run("/widget tab where Ship")
	if a, _ := look(); a.regionOf("where") == nil || a.regionOf("where") != a.regionOf(pkg) {
		t.Fatalf("not one group: %+v", a.Root)
	}
	run("/snapregion off left")
	if in(pkg, "left") {
		t.Fatal("still in a region that is off")
	}
	run("/snapregion on left")
	if !in(pkg, "left") {
		t.Fatal("did not come back with its region")
	}
	// read again from disk
	var again *snapArr
	c.Do(func(*gtfparser.Interp) {
		c.wprof = nil
		again = c.snapStored()
	})
	if again == nil || again.regionOf(pkg) == nil {
		t.Fatalf("the arrangement was not kept: %+v", again)
	}
}
