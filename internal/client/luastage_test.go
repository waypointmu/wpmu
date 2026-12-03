// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"strings"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/net/nettest"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

// luaClient is a connected test client (world "w") with its screen.
func luaClient(t *testing.T, setup ...string) (*Client, *nettest.Server, *vt.Screen) {
	t.Helper()
	var cp *Client
	d := &mxpDialer{fakeDialer: fakeDialer{t: t, srv: make(chan *nettest.Server, 4)}, c: &cp}
	c, scr, _ := newTestClientWith(t, d)
	cp = c
	c.Do(func(in *gtfparser.Interp) {
		for _, s := range setup {
			in.Exec(s)
		}
		in.Exec("/addworld w localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var up bool
		c.Do(func(*gtfparser.Interp) { s := c.sessionOf("w"); up = s != nil && s.conn != nil })
		if up {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("never connected")
		}
	}
	return c, srv, scr
}

// Without Lua nothing is created and lines take TF's path alone.
func TestNoLuaNoStage(t *testing.T) {
	c, srv, scr := luaClient(t)
	srv.Send([]byte("plain line\r\n"))
	waitScreen(t, c, scr, "plain line")
	var ls *luaStage
	c.Do(func(*gtfparser.Interp) { ls = c.ls })
	if ls != nil {
		t.Fatal("a session that never used Lua created the Lua stage")
	}
}

// TF first, then Lua: a TF gag stays gagged; a Lua gag hides a line TF let through; a Lua replace is
// what is displayed (decision C14).
func TestLuaGagAndReplaceOnScreen(t *testing.T) {
	c, srv, scr := luaClient(t, `/def -i -ag -t'*secret*' tfgag`)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/lua wpmu.on('line', function(l) if l.text:find('hides') then return {gag = true} end if l.text:find('rewrites') then return {spans = {{s = 'REWRITTEN BY LUA'}}} end end)`)
	})
	srv.Send([]byte("A secret note.\r\nLua hides this one.\r\nLua rewrites this one.\r\nlast line\r\n"))
	waitScreen(t, c, scr, "last line")
	text := scr.Text()
	if !strings.Contains(text, "REWRITTEN BY LUA") {
		t.Fatalf("replacement not shown:\n%s", scr.Dump())
	}
	for _, gone := range []string{"A secret note.", "Lua hides this one.", "Lua rewrites this one."} {
		if strings.Contains(text, gone) {
			t.Fatalf("%q should not be on screen:\n%s", gone, scr.Dump())
		}
	}
}

// A Lua alias runs at the send boundary: it consumes the line and sends its own.
func TestLuaAliasAtSend(t *testing.T) {
	c, srv, _ := luaClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/lua wpmu.alias{match = '^kk (.+)$', regex = true, fn = function(m) wpmu.send('kill ' .. m[1]) end}`)
		in.Exec(`/send kk orc`)
		in.Exec(`/send look`)
	})
	srv.Expect([]byte("kill orc\r\n"), []byte("look\r\n"))
}

// A runaway handler is interrupted at script_deadline and reported; TF keeps working.
func TestLuaRunawayInterrupted(t *testing.T) {
	c, srv, scr := luaClient(t, `/set script_deadline=200`, `/def -i -t'tick*' tftick = /echo TF saw %{*}`)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/lua wpmu.on('line', function(l) if l.text == 'tick 1' then while true do end end end)`)
	})
	srv.Send([]byte("tick 1\r\ntick 2\r\n"))
	waitScreen(t, c, scr, "TF saw tick 2")
	waitScreen(t, c, scr, "lua")
	if !strings.Contains(strings.ToLower(scr.Text()), "timeout") && !strings.Contains(strings.ToLower(scr.Text()), "exceeded") {
		t.Fatalf("the interruption was not reported:\n%s", scr.Dump())
	}
}

// /scripts off -w stops that world's Lua; /lua then refuses until /scripts on.
func TestScriptsOffStopsLuaOnly(t *testing.T) {
	c, _, scr := luaClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/lua x = 1`)
		in.Exec(`/scripts off -w w`)
	})
	var active bool
	c.Do(func(*gtfparser.Interp) { active = c.luaActive("w") })
	if active {
		t.Fatal("Lua still active after /scripts off -w w")
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec(`/lua x = 2`) })
	waitScreen(t, c, scr, "Lua is off for w")
	c.Do(func(in *gtfparser.Interp) { in.Exec(`/scripts on -w w`); in.Exec(`/lua x = 3`) })
	c.Do(func(*gtfparser.Interp) { active = c.luaActive("w") })
	if !active {
		t.Fatal("/scripts on did not let /lua start a fresh state")
	}
}
