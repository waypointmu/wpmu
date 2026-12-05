// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// mudletmode.go: Mudlet compatibility for a world's Lua (waypointmu lang/lua/mudlet, rulings R5 and
// R6). It is off by default: `/worldset <world> lua_mode=mudlet` turns it on for one world, and
// that world's Lua state then runs Mudlet's own Lua library (the mudlet-lua library, loaded from
// disk) on waypointmu's wrappers: /lua and /loadlua scripts see cecho, tempTrigger, gmcp and the
// rest. Other worlds, TF and native Lua are unchanged.
//
// mudlet-lua is found, in order: /set mudlet_lua_dir, $WPMU_MUDLET_LUA, $WPMU_SCRIPTLIBS/mudlet-lua,
// the installed library directory's mudlet-lua, <exe>/../share/waypointmu/libs/mudlet-lua, then a
// copy fetched under ~/.wpmu/libs. When none is there, Mudlet mode stays off for the world with a
// notice and its Lua runs as native wpmu Lua. The world's Mudlet files (getMudletHomeDir, io,
// table.save) live in ~/.wpmu/mudlet/<world>.

import (
	"github.com/itsnotyoutoday/waypointmu/lang/tf/boot"
	"github.com/itsnotyoutoday/waypointmu/pkg/mpkg"
	"os"
	"path/filepath"
	"strings"

	"github.com/itsnotyoutoday/waypointmu/lang/lua"
	"github.com/itsnotyoutoday/waypointmu/lang/lua/mudlet"
	"github.com/itsnotyoutoday/waypointmu/perm"
	"github.com/itsnotyoutoday/waypointmu/swp/proto"
	"github.com/itsnotyoutoday/waypointmu/ui/wm"
	"github.com/itsnotyoutoday/waypointmu/vfs"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
	"github.com/itsnotyoutoday/wpmu/internal/ui"
)

const mudletLuaID = "mudlet-lua"

// luaMode is a world's lua_mode setting. Unset, it is "mudlet" for a world with a Mudlet package
// installed (the package needs it: installing one turns it on, packages.go) and "native" otherwise.
func (c *Client) luaMode(world string) string {
	if v, ok := c.ws.book.Setting(world, "lua_mode"); ok && strings.TrimSpace(v) != "" {
		return strings.ToLower(strings.TrimSpace(v))
	}
	if world != "" && c.pkgManager().WantsMudlet(world) {
		return "mudlet"
	}
	return "native"
}

// luaForceMudlet is a world's lua_force_mudlet (waypointmu docs/design/16 2.7): module names, or
// "all", that resolve to Mudlet's real module whatever the compatibility table says. /worldset for
// one world, else /set for every world; "" none.
func (c *Client) luaForceMudlet(world string) string {
	if v, ok := c.ws.book.Setting(world, "lua_force_mudlet"); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return strings.TrimSpace(c.in.Var("lua_force_mudlet"))
}

// packageMudletMode is mpkg's Options.MudletMode: a Mudlet package arrived in a world whose Lua
// runs native. Unless the world's lua_mode says native, its Lua state starts again in Mudlet mode
// (the new Mudlet layer loads the world's enabled packages). It reports whether the world runs
// Mudlet mode now.
func (c *Client) packageMudletMode(world string) bool {
	if world == "" || c.luaMode(world) != "mudlet" || c.scriptsDisabled(world) {
		return false
	}
	if c.ls != nil {
		if _, ok := c.ls.worlds.Lookup(world); ok {
			c.ls.worlds.Close(world)
			delete(c.ls.mudlet, world)
			c.pkgOutput(world, "% "+world+" runs Mudlet mode for its Mudlet packages: its Lua state was started again in that mode.")
		}
	}
	c.luaRuntime(world)
	return c.ls != nil && c.ls.mudlet[world] != nil
}

// mudletLuaDir finds the mudlet-lua library (see the file comment for the order).
func (c *Client) mudletLuaDir() (string, bool) {
	if c.boot != nil && c.boot.Mode().Safe {
		return "", false // safe mode: no libraries
	}
	return findMudletLua(c.cfg.HomeDir, c.in.Var("mudlet_lua_dir"))
}

// findMudletLua is mudletLuaDir before a Client exists (the first-run library check); set is
// /set mudlet_lua_dir ("" when there is none).
func findMudletLua(home, set string) (string, bool) {
	var dirs []string
	if set != "" {
		dirs = append(dirs, set)
	}
	if d := os.Getenv("WPMU_MUDLET_LUA"); d != "" {
		dirs = append(dirs, d)
	}
	if d := os.Getenv("WPMU_SCRIPTLIBS"); d != "" {
		dirs = append(dirs, filepath.Join(d, mudletLuaID))
	}
	if d, _, ok := installedLib(home); ok {
		dirs = append(dirs, filepath.Join(d, mudletLuaID))
	}
	if exe := exePath(); exe != "" {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "..", "share", "waypointmu", "libs", mudletLuaID))
	}
	for _, d := range dirs {
		if mudlet.CheckDir(d) == nil {
			return d, true
		}
	}
	if f, ok := newLibs(home).Find(needFor(mudletLuaID)); ok && mudlet.CheckDir(f.Dir) == nil {
		return f.Dir, true
	}
	return "", false
}

// mudletHome is the folder behind a world's /profile.
func (c *Client) mudletHome(world string) string {
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		case r >= 'A' && r <= 'Z':
			return r + ('a' - 'A')
		}
		return '_'
	}, world)
	if safe == "" || strings.Trim(safe, ".") == "" {
		safe = "_"
	}
	return filepath.Join(wpmuHome(c.cfg.HomeDir), "mudlet", safe)
}

// luaSetupMode applies a world's lua_mode to its new Lua state.
func (c *Client) luaSetupMode(world string, rt *lua.Runtime) {
	switch mode := c.luaMode(world); mode {
	case "native":
		return
	case "mudlet":
	default:
		c.echoLine("% lua_mode for " + world + " is \"" + mode + "\": it must be native or mudlet, so " + world + " runs native Lua.")
		return
	}
	dir, ok := c.mudletLuaDir()
	if !ok {
		c.echoLine("% Mudlet's Lua library (mudlet-lua) is not installed, so Mudlet mode is off for " + world +
			" (lua_mode=mudlet) and its Lua runs as native wpmu Lua for now. Point /set mudlet_lua_dir at a copy, or install it: /lib install " + mudletLuaID + ".")
		c.offerMudletLua(world)
		return
	}
	home, err := vfs.NewDir(c.mudletHome(world), vfs.Options{Create: true})
	if err != nil {
		c.echoLine("% Mudlet mode for " + world + ": " + err.Error())
		return
	}
	if old := c.ls.homes[world]; old != nil {
		_ = old.Close()
	}
	c.ls.homes[world] = home
	opts := mudlet.Options{World: world, Dir: dir, Home: home, WindowSize: func() (int, int) {
		return c.ui.W * 8, c.ui.OutRows() * 16
	}, UI: func() *wm.WM { return c.mudletWM(world) },
		Items: c.itemTree(world)} // shared with wpmu.items in Lua and JS (scriptdata.go)
	c.mudletLayerOptions(world, &opts)
	layer := mudlet.New(opts)
	c.ls.mudlet[world] = layer // before Use: the packages it loads look for it
	if err := rt.Use(layer); err != nil {
		delete(c.ls.mudlet, world)
		c.echoLine("% Mudlet mode for " + world + " did not start (" + err.Error() + "); its Lua runs as native wpmu Lua.")
		return
	}
	c.ls.mudlet[world] = layer
	// Mudlet 5's stt table over the engine's recognizer (speech.go); it installs after the layer
	_ = rt.Use(&mudlet.STT{Layer: layer, Speech: c.speechMgr,
		Principal: func(w, owner string) perm.Principal { return (&luaHost{c: c}).SpeechPrincipal(w, owner) }})
}

// offerMudletLua offers mudlet-lua when world needs it (its Mudlet packages chose Mudlet's library;
// waypointmu docs/design/25 4.5), once per world and session; when it is installed the world's Lua
// state starts again in Mudlet mode, whose layer loads the world's packages.
func (c *Client) offerMudletLua(world string) {
	if c.mudletOffered == nil {
		c.mudletOffered = map[string]bool{}
	}
	if c.mudletOffered[world] {
		return
	}
	c.mudletOffered[world] = true
	restart := func(ok bool) {
		if !ok || c.ls == nil {
			return
		}
		if _, running := c.ls.worlds.Lookup(world); running {
			c.ls.worlds.Close(world)
			delete(c.ls.mudlet, world)
		}
		c.luaRuntime(world)
		c.pkgOutput(world, "% "+world+" runs Mudlet mode now: its Lua state was started again with Mudlet's Lua library.")
	}
	if c.pkgManager().LuaLibrary(world) == mpkg.LuaMudlet {
		c.pkgManager().EnsureLua(world, restart) // its Mudlet packages chose Mudlet's library
		return
	}
	if c.boot != nil { // /worldset <world> lua_mode=mudlet, with no package asking for it
		c.boot.Offer(mudletLuaID, world+" runs Mudlet mode (lua_mode=mudlet), which needs Mudlet's own Lua library.", func(r string) {
			restart(r == boot.OfferInstalled)
		})
	}
}

// luaModeChanged restarts a world's Lua state when its lua_mode changes, so the new mode applies.
func (c *Client) luaModeChanged(world string) {
	if c.ls == nil {
		return
	}
	if _, ok := c.ls.worlds.Lookup(world); !ok {
		return
	}
	c.ls.worlds.Close(world)
	delete(c.ls.mudlet, world)
	c.echoLine("% lua_mode for " + world + " is now " + c.luaMode(world) + ": its Lua state was stopped; /lua or /loadlua starts it again in that mode.")
}

// spansToCells converts wire spans to display cells (cellsToSpans' inverse): palette 0-15 are ANSI
// colours, 16-255 indexed, truecolor RGB.
func spansToCells(spans []proto.Span) []layout.Cell {
	var out []layout.Cell
	for _, sp := range spans {
		a := layout.Attr{FG: cellColor(sp.Fg), BG: cellColor(sp.Bg), Bold: sp.B, Dim: sp.Dim, Italic: sp.I,
			Underline: sp.U, Reverse: sp.Rev}
		for _, r := range sp.S {
			out = append(out, layout.Cell{R: r, A: a})
		}
	}
	return out
}

func cellColor(c *proto.Color) layout.Color {
	switch {
	case c == nil:
		return layout.Color{}
	case c.IsTrueColor():
		r, g, b := c.Components()
		return layout.Color{Kind: layout.RGB, R: r, G: g, B: b}
	case c.Index() < 16:
		return layout.Color{Kind: layout.ANSI, N: c.Index()}
	}
	return layout.Color{Kind: layout.Indexed, N: c.Index()}
}

// echoCells shows a styled local line on scr, as echoTo does for plain text.
func (c *Client) echoCells(scr *ui.Screen, cells []layout.Cell) {
	if !c.addLine(scr, cells) {
		c.recallKeep(cells)
		if scr == c.base || scr == c.fgScreen() {
			c.in.RecordLocalLine(ui.StripCells(cells))
		}
	}
	c.scheduleRender()
}
