// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
)

// pinnedMudletLua is the repository's pinned copy of mudlet-lua (mudlet-lua 4.22.1: Mudlet-4.22.0 with its Lua translations, unmodified).
func pinnedMudletLua(t *testing.T) string {
	t.Helper()
	d, err := filepath.Abs("../../testdata/libs/mudlet-lua")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// lua_mode=mudlet: the world's Lua runs Mudlet's library; a Mudlet trigger restyles and replaces a
// game line, its cecho shows after it, and a Mudlet alias sends at the send boundary.
func TestMudletModeTriggerAndAlias(t *testing.T) {
	c, srv, scr := luaClient(t, `/set mudlet_lua_dir=`+pinnedMudletLua(t))
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/worldset w lua_mode=mudlet`)
		in.Exec(`/lua tempTrigger("orc", function() if selectString("orc", 1) > -1 then setFgColor(255, 0, 0) replace("ORC") end cecho("\n<green>an orc was seen") end)`)
		in.Exec(`/lua tempAlias("^kk (.+)$", function() send("kill " .. matches[2]) end)`)
	})
	srv.Send([]byte("there is an orc here\r\nlast line\r\n"))
	waitScreen(t, c, scr, "last line")
	text := scr.Text()
	for _, want := range []string{"there is an ORC here", "an orc was seen"} {
		if !strings.Contains(text, want) {
			t.Fatalf("%q not on screen:\n%s", want, scr.Dump())
		}
	}
	if strings.Index(text, "an orc was seen") < strings.Index(text, "there is an ORC here") {
		t.Fatalf("the trigger's echo should follow the line:\n%s", scr.Dump())
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec(`/send kk orc`) })
	srv.Expect([]byte("kill orc\r\n"))
}

// Mudlet mode is off by default: without lua_mode a world's Lua is native (no cecho).
func TestMudletModeOffByDefault(t *testing.T) {
	c, _, scr := luaClient(t, `/set mudlet_lua_dir=`+pinnedMudletLua(t))
	c.Do(func(in *gtfparser.Interp) { in.Exec(`/lua wpmu.echo(type(cecho))`) })
	waitScreen(t, c, scr, "nil")
}

// A missing mudlet-lua gives one clear notice and native Lua.
func TestMudletModeNotInstalled(t *testing.T) {
	c, _, scr := luaClient(t, `/set mudlet_lua_dir=/nonexistent/mudlet-lua`)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/worldset w lua_mode=mudlet`)
		in.Exec(`/lua wpmu.echo("native " .. type(cecho))`)
	})
	waitScreen(t, c, scr, "native nil")
	if !strings.Contains(scr.Text(), "mudlet-lua) is not installed") {
		t.Fatalf("no notice:\n%s", scr.Dump())
	}
}

// Changing lua_mode stops the world's Lua state so the next /lua starts it in the new mode.
func TestMudletModeSwitch(t *testing.T) {
	c, _, scr := luaClient(t, `/set mudlet_lua_dir=`+pinnedMudletLua(t))
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/lua x = 1`)
		in.Exec(`/worldset w lua_mode=mudlet`)
	})
	waitScreen(t, c, scr, "lua_mode for w is now mudlet")
	c.Do(func(in *gtfparser.Interp) { in.Exec(`/lua echo("mudlet " .. type(cecho) .. "\n")`) })
	waitScreen(t, c, scr, "mudlet function")
}

// Mudlet's windows show in wpmu's screen: a Geyser label and gauge are drawn over the output, the
// borders move the game text, and a click on the label runs its callback.
func TestMudletGeyserDrawn(t *testing.T) {
	c, srv, scr := luaClient(t, `/set mudlet_lua_dir=`+pinnedMudletLua(t))
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/worldset w lua_mode=mudlet`)
		in.Exec(`/lua setBorderTop(32) clicks = 0 ` +
			`hp = Geyser.Gauge:new({name = "hp", x = 0, y = 0, width = 240, height = 16}) hp:setValue(7, 10, "HP 7/10") ` +
			`btn = Geyser.Label:new({name = "btn", x = 320, y = 0, width = 160, height = 16, message = "CLICK ME"}) ` +
			`btn:setStyleSheet("background-color: #003300; color: #00ff00;") ` +
			`btn:setClickCallback(function() clicks = clicks + 1 echo("clicked " .. clicks .. "\n") end)`)
	})
	srv.Send([]byte("the game says hello\r\n"))
	waitScreen(t, c, scr, "CLICK ME")
	waitScreen(t, c, scr, "HP 7/10")
	lines := strings.Split(scr.Text(), "\n")
	if !strings.Contains(lines[0], "HP 7/10") || !strings.Contains(lines[0], "CLICK ME") {
		t.Fatalf("the labels should be on the first row:\n%s", scr.Dump())
	}
	if strings.Contains(lines[0], "the game says hello") || strings.Contains(lines[1], "the game says hello") {
		t.Fatalf("the border should keep the game text below row 2:\n%s", scr.Dump())
	}
	c.Do(func(*gtfparser.Interp) {
		if !c.mudletClick(42, 0) {
			t.Error("no Mudlet label under the click")
		}
	})
	waitScreen(t, c, scr, "clicked 1")
}
