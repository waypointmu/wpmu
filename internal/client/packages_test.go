// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/lang/lua/mudlet"
	"github.com/waypointmu/waypointmu/swp/proto"
)

func TestMudletKeyOf(t *testing.T) {
	for in, want := range map[string][2]int{
		"\x1bOP":     {qtF1, 0},
		"\x1bOS":     {qtF1 + 3, 0},
		"\x1b[15~":   {qtF1 + 4, 0},
		"\x1b[24~":   {qtF1 + 11, 0},
		"\x1b[1;2P":  {qtF1, mudlet.ModShift},
		"\x1b[15;5~": {qtF1 + 4, mudlet.ModControl},
		"\x1bk":      {'K', mudlet.ModAlt},
	} {
		code, mods, ok := mudletKeyOf(in)
		if !ok || code != want[0] || mods != want[1] {
			t.Errorf("%q: %x %x %v, want %x %x", in, code, mods, ok, want[0], want[1])
		}
	}
	for _, in := range []string{"a", "\x1b[A", "\r", "\x1b[99~"} {
		if _, _, ok := mudletKeyOf(in); ok {
			t.Errorf("%q should stay TinyFugue's", in)
		}
	}
	// the keys offered only when TinyFugue has no use for them
	for in, want := range map[string][2]int{
		"\x14":      {'T', mudlet.ModControl},
		"\x1b[A":    {qtUp, 0},
		"\x1bOD":    {qtLeft, 0},
		"\x1b[1;5C": {qtRight, mudlet.ModControl},
		"\x1b[3~":   {qtDelete, 0},
		"\x1b[6;2~": {qtPageDown, mudlet.ModShift},
		"\x1b[Z":    {qtBacktab, mudlet.ModShift},
		"\x1b.":     {'.', mudlet.ModAlt},
	} {
		code, mods, ok := mudletKeyMore(in)
		if !ok || code != want[0] || mods != want[1] {
			t.Errorf("more %q: %x %x %v, want %x %x", in, code, mods, ok, want[0], want[1])
		}
	}
	for _, in := range []string{"a", "A", "\r", "\n", "\t", "\b", "\x7f", "\x1b", "\x1b[99~", "\x1bk"} {
		if _, _, ok := mudletKeyMore(in); ok {
			t.Errorf("more %q should stay TinyFugue's", in)
		}
	}
}

// A Mudlet binding on a key TinyFugue does not use (Ctrl+O, Ctrl+Shift+Up) takes it; a key TF
// binds (Ctrl+T in kbbind.tf, or Ctrl+O once /bind names it) stays TF's.
func TestMudletKeyBeyondFKeys(t *testing.T) {
	c, _, scr := luaClient(t, `/set mudlet_lua_dir=`+pinnedMudletLua(t))
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/worldset w lua_mode=mudlet`)
		in.Exec(`/lua tempKey(mudlet.keymodifier.Control, mudlet.key.O, function() echo("MUDLET CTRL O\n") end)`)
		in.Exec(`/lua tempKey(mudlet.keymodifier.Control, mudlet.key.T, function() echo("MUDLET CTRL T\n") end)`)
		in.Exec(`/lua tempKey(mudlet.keymodifier.Control + mudlet.keymodifier.Shift, mudlet.key.Up, function() echo("MUDLET UP\n") end)`)
	})
	c.Do(func(in *gtfparser.Interp) {
		if _, ok := in.FindKey("\x14"); !ok {
			t.Error("kbbind.tf should bind ^T")
		}
	})
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x0f") })
	waitScreen(t, c, scr, "MUDLET CTRL O")
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b[1;6A") })
	waitScreen(t, c, scr, "MUDLET UP")
	c.Do(func(in *gtfparser.Interp) {
		c.onKeys("\x14")
		in.Exec(`/bind ^O=/echo TF CTRL O`)
		c.onKeys("\x0f")
	})
	waitScreen(t, c, scr, "TF CTRL O")
	if strings.Count(scr.Text(), "MUDLET CTRL O") != 1 || strings.Contains(scr.Text(), "MUDLET CTRL T") {
		t.Errorf("a key TF binds went to Mudlet:\n%s", scr.Dump())
	}
}

// A package linked into a Mudlet-mode world whose Lua has not started yet: its scripts' output
// (an echoLink among it) shows at the first /package link, not only after a reload.
func TestMudletPackageLinkEchoes(t *testing.T) {
	for _, tc := range []struct {
		name       string
		started    bool // the world's Lua is running before the link
		endNewline bool
	}{{"cold", false, true}, {"cold-open-line", false, false}, {"started", true, true}, {"started-open-line", true, false}} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "linkpkg")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			end := ""
			if tc.endNewline {
				end = `echo("\n")`
			}
			xml := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE MudletPackage>
<MudletPackage version="1.001"><ScriptPackage><Script isActive="yes" isFolder="no"><name>hello</name><script>
cecho("\n&lt;green&gt;PLAIN HELLO\n")
echoLink("CLICK HERE", [[send("clicked")]], "a hint")
` + end + `
</script><eventHandlerList/></Script></ScriptPackage></MudletPackage>`
			if err := os.WriteFile(filepath.Join(dir, "linkpkg.xml"), []byte(xml), 0o644); err != nil {
				t.Fatal(err)
			}
			c, _, scr := luaClient(t, `/set mudlet_lua_dir=`+pinnedMudletLua(t))
			c.Do(func(in *gtfparser.Interp) {
				in.Exec(`/worldset w lua_mode=mudlet`)
				if tc.started {
					in.Exec(`/lua echo("STARTED\n")`)
				}
				asTyped(c, in, `/package link `+dir)
			})
			waitScreen(t, c, scr, "Link the Mudlet package")
			c.Do(func(in *gtfparser.Interp) { asTyped(c, in, `/package yes`) })
			waitScreen(t, c, scr, "Linked linkpkg")
			waitScreen(t, c, scr, "PLAIN HELLO")
			waitScreen(t, c, scr, "CLICK HERE")
			if n := strings.Count(scr.Text(), "CLICK HERE"); n != 1 {
				t.Errorf("the script's output shows %d times:\n%s", n, scr.Dump())
			}
		})
	}
}

func TestMudletLinkCells(t *testing.T) {
	c := &Client{}
	cells := c.mudletLinkCells("w", []proto.Span{{S: "go "}, {S: "north", Link: "mudlet:3"}})
	if len(cells) != 8 || cells[0].L != 0 || cells[3].L == 0 || cells[7].L != cells[3].L {
		t.Fatalf("links: %+v", cells)
	}
	k := c.mx.links[cells[3].L]
	if k.mudletWorld != "w" || k.mudletHref != "mudlet:3" {
		t.Errorf("link: %+v", k)
	}
}
