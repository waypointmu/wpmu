// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"testing"

	"github.com/waypointmu/gtfparser"
)

// In the terminal, a chord bound from Lua and one from JavaScript run on the key's bytes, a GMCP
// message reaches a listener of each (Lua with no JavaScript yet), and line.style works in both.
func TestScriptKeysGMCPAndStyleInBothLanguages(t *testing.T) {
	c, scr, d := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w 127.0.0.1 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/lua wpmu.keys.bind("Ctrl+F5", function() wpmu.echo("lua pressed") end) wpmu.gmcp.on("Room.Info", function(n, d) wpmu.echo("lua room " .. d.name) end) wpmu.triggers.add({pattern="orc", style="regex", fn=function() wpmu.line.replace("an orc") wpmu.line.style({b=true}, 0, 2) end}) wpmu.echo("lua ready")`)
	})
	waitScreen(t, c, scr, "lua ready")
	c.Do(func(*gtfparser.Interp) { _, _ = c.gm.Feed("w", []byte(`Room.Info {"name":"Cellar"}`)) })
	waitScreen(t, c, scr, "lua room Cellar")
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b[15;5~") })
	waitScreen(t, c, scr, "lua pressed")

	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/js wpmu.keys.bind("Alt+k", () => wpmu.tf.eval("/echo js pressed")); wpmu.gmcp.on("Room.Info", (n, d) => wpmu.tf.eval("/echo js room " + d.name)); wpmu.triggers.add({pattern: "elf", style: "regex", fn: () => { wpmu.line.replace("an elf"); wpmu.line.style({b: true}, 0, 2); }}); wpmu.tf.eval("/echo js ready")`)
	})
	waitScreen(t, c, scr, "js ready")
	c.Do(func(*gtfparser.Interp) { _, _ = c.gm.Feed("w", []byte(`Room.Info {"name":"Attic"}`)) })
	waitScreen(t, c, scr, "js room Attic")
	waitScreen(t, c, scr, "lua room Attic")
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1bk") })
	waitScreen(t, c, scr, "js pressed")

	srv.Send([]byte("the orc waits\r\nthe elf waits\r\n"))
	waitScreen(t, c, scr, "an orc")
	waitScreen(t, c, scr, "an elf")
}

// A key the player bound in TinyFugue stays TinyFugue's.
func TestScriptKeyGivesWayToTFBinding(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/def -b'^[k' = /echo tf took it`)
		in.Exec(`/js wpmu.keys.bind("Alt+k", () => wpmu.tf.eval("/echo script took it")); wpmu.tf.eval("/echo ready")`)
	})
	waitScreen(t, c, scr, "ready")
	c.Do(func(*gtfparser.Interp) {
		if c.scriptKey("\x1bk") {
			t.Error("the script binding took the player's key")
		}
		c.onKeys("\x1bk")
	})
	waitScreen(t, c, scr, "tf took it")
}
