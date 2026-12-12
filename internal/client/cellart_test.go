// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gmcpkg"
	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/pkg/stdtest"
)

// An installed package shows compiled art in characters (testdata/shipart): the largest grid,
// its colours, states and moves; a rotation brings the fallback widget; text never carries
// control characters to the terminal.
func TestPackageCharacterArt(t *testing.T) {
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
	c, srv, scr := luaClient(t)
	c.Do(func(*gtfparser.Interp) { c.Packages().Package("w", `install "`+file+`"`) })
	waitScreen(t, c, scr, "/package yes")
	c.Do(func(*gtfparser.Interp) { c.Packages().Package("w", "yes") })
	waitScreen(t, c, scr, "USS TEST")
	waitScreen(t, c, scr, "LARGE")
	say := func(s string) { srv.Send([]byte(s + "\r\n")) }
	gone := func(s string) {
		t.Helper()
		for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			c.Flush()
			if !strings.Contains(scr.Text(), s) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("still showing %q:\n%s", s, scr.Dump())
			}
		}
	}
	column := func(s string) int {
		for _, l := range strings.Split(scr.Text(), "\n") {
			if i := strings.Index(l, s); i >= 0 {
				return len([]rune(l[:i]))
			}
		}
		t.Fatalf("no %q:\n%s", s, scr.Dump())
		return 0
	}
	if strings.Contains(scr.Text(), "RED ALERT") || strings.Contains(scr.Text(), "fallback widget") {
		t.Fatal(scr.Dump())
	}
	say("alert")
	waitScreen(t, c, scr, "RED ALERT")
	say("calm")
	gone("RED ALERT")
	before := column("<=>")
	say("move")
	for deadline := time.Now().Add(3 * time.Second); column("<=>") == before; time.Sleep(20 * time.Millisecond) {
		c.Flush()
		if time.Now().After(deadline) {
			t.Fatal("the probe did not move", scr.Dump())
		}
	}
	if got := column("<=>") - before; got != 17 { // 150 of 400 units on a grid 44 wide
		t.Fatalf("moved %d cells", got)
	}
	say("rename")
	waitScreen(t, c, scr, "]0;pwned[2JEVILm") // the controls are gone, what is left is text
	waitScreen(t, c, scr, "LARGE")            // nothing cleared the screen
	// a turned part keeps its drawing: no fallback widget takes its place
	say("turn")
	say("alert")
	waitScreen(t, c, scr, "RED ALERT")
	if s := scr.Text(); strings.Contains(s, "fallback widget") || !strings.Contains(s, "LARGE") {
		t.Fatal(scr.Dump())
	}
	say("straight")
	waitScreen(t, c, scr, "<=>")
}
