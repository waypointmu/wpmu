// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
)

// pinnedMudletLua is the repository's pinned copy of mudlet-lua (Mudlet-4.22.0, unmodified).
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
