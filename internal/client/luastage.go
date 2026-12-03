// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/lang/lua"
	"github.com/itsnotyoutoday/waypointmu/swp/proto"
	"github.com/itsnotyoutoday/waypointmu/trigger"
)

// luaStage is Lua in wpmu: one gopher-lua state per world (waypointmu lang/lua Worlds) and the
// engine's trigger dispatch (waypointmu trigger.Registry) in the fixed order of decision C14:
// TF runs first, exactly as before (gtfparser, in processLine and the typed-input path), then Lua.
// It is created on the first /lua, /loadlua or /lua_reload, so a session that never uses Lua pays
// nothing and TF behaves byte for byte as gtf did.
type luaStage struct {
	worlds *lua.Worlds
}

// scriptState is what Lua and JS share: the engine's trigger dispatch (one registry, the fixed
// order TF, Lua, JS of decision C14) and the /scripts kill switch.
type scriptState struct {
	reg    *trigger.Registry
	allOff bool            // /scripts off
	off    map[string]bool // /scripts off -w <world>
}

// scripts returns the shared state, creating it on first use.
func (c *Client) scripts() *scriptState {
	if c.sc == nil {
		c.sc = &scriptState{off: map[string]bool{}, reg: trigger.New(trigger.Options{Timers: c.run.loop})}
	}
	return c.sc
}

// scriptsDisabled reports whether /scripts off covers world.
func (c *Client) scriptsDisabled(world string) bool {
	return c.sc != nil && (c.sc.allOff || c.sc.off[world])
}

// luaDir is where /loadlua resolves relative script names: ~/.wpmu/lua.
func (c *Client) luaDir() string { return filepath.Join(wpmuHome(c.cfg.HomeDir), "lua") }

// lua returns the stage, creating it on first use.
func (c *Client) lua() *luaStage {
	if c.ls != nil {
		return c.ls
	}
	ls := &luaStage{}
	ls.worlds = lua.NewWorlds(func(world string) lua.Host { return &luaHost{c: c} }, lua.Options{
		Script:   c.ScriptLimits(),
		Watchdog: c.run.loop.Watchdog(),
	})
	_ = c.scripts().reg.RegisterMatcher(lua.Matcher{Worlds: ls.worlds})
	c.ls = ls
	return ls
}

// luaRuntime returns world's runtime with its limits brought up to date, or nil when scripts are
// off for it.
func (c *Client) luaRuntime(world string) *lua.Runtime {
	ls := c.lua()
	if c.scriptsDisabled(world) {
		return nil
	}
	ls.worlds.SetLimits(c.ScriptLimits())
	if world != "" {
		ls.worlds.SetWorldLimits(world, c.WorldScriptLimits(world))
	}
	return ls.worlds.Get(world)
}

// luaActive reports whether world has a running Lua state, without creating one.
func (c *Client) luaActive(world string) bool {
	if c.ls == nil || c.scriptsDisabled(world) {
		return false
	}
	_, ok := c.ls.worlds.Lookup(world)
	return ok
}

// scriptsActive reports whether world has a Lua state or a JS runtime, so a line or a send has to
// go through the dispatch after TF.
func (c *Client) scriptsActive(world string) bool { return c.luaActive(world) || c.jsActive(world) }

// luaLine runs a game line through the stages after TF: Lua, then JS (decision C14). tfGag says TF
// gagged it. It returns their verdict: gag, and the replacement text when a rule changed it.
func (c *Client) luaLine(world, text string, tfGag bool) (gag bool, replaced string, changed bool) {
	if !c.scriptsActive(world) {
		return false, "", false
	}
	cur := &luaCursor{text: text, gag: tfGag}
	c.sc.reg.DispatchLine(&trigger.Context{Session: world, World: world, Cursor: cur})
	return cur.gag && !tfGag, cur.text, cur.text != text
}

// atSend is the send boundary (decision C14): what TF sends to a world goes through the Lua aliases,
// then the JS ones. It returns the text to send and false when an alias consumed the line.
func (c *Client) atSend(world, text string) (string, bool) {
	if !c.scriptsActive(world) {
		return text, true
	}
	return c.sc.reg.AtSend(world, world, text)
}

// luaEvent delivers an event (connect, disconnect, gmcp) to world's Lua handlers, if it has Lua.
func (c *Client) luaEvent(world, name string, payload any) {
	if !c.luaActive(world) {
		return
	}
	if rt, ok := c.ls.worlds.Lookup(world); ok {
		rt.FireEventFor(world, name, payload, true)
	}
}

func (c *Client) luaGMCP(world, pkg, raw string) {
	if !c.luaActive(world) {
		return
	}
	data := json.RawMessage(raw)
	if !json.Valid(data) {
		b, _ := json.Marshal(raw)
		data = b
	}
	c.luaEvent(world, "gmcp", proto.GmcpMsg{T: "gmcp", Session: world, Package: pkg, Data: data})
}

// luaWorld is the world a /lua command acts for: the current context, else the foreground world.
func (c *Client) luaWorld() string {
	if w := c.CurrentWorld(); w != "" {
		return w
	}
	if c.fg != nil {
		return c.fg.World.Name
	}
	return ""
}

func (c *Client) luaOffNote(world string) gtfparser.Value {
	if world == "" {
		c.echoLine("% Lua is off (/scripts on to turn it back on).")
	} else {
		c.echoLine("% Lua is off for " + world + " (/scripts on -w " + world + ").")
	}
	return gtfparser.Int(0)
}

// /lua <code>: run code in the current world's Lua state (its console environment).
func (c *Client) cmdLua(_ *gtfparser.Interp, args string) gtfparser.Value {
	code := strings.TrimSpace(args)
	if code == "" {
		c.echoLine("% usage: /lua <code>")
		return gtfparser.Int(0)
	}
	w := c.luaWorld()
	rt := c.luaRuntime(w)
	if rt == nil {
		return c.luaOffNote(w)
	}
	if err := rt.Exec(w, code); err != nil {
		return gtfparser.Int(0) // the error was reported through Host.Log
	}
	return gtfparser.Int(1)
}

// /loadlua <file>: load a script (its own private environment) into the current world's state. A
// relative name resolves in ~/.wpmu/lua.
func (c *Client) cmdLoadLua(_ *gtfparser.Interp, args string) gtfparser.Value {
	name := strings.TrimSpace(args)
	if name == "" {
		c.echoLine("% usage: /loadlua <file>")
		return gtfparser.Int(0)
	}
	w := c.luaWorld()
	rt := c.luaRuntime(w)
	if rt == nil {
		return c.luaOffNote(w)
	}
	if err := rt.LoadFile(name); err != nil {
		return gtfparser.Int(0)
	}
	return gtfparser.Int(1)
}

// /lua_reload: restart the current world's Lua state and load its scripts again.
func (c *Client) cmdLuaReload(_ *gtfparser.Interp, _ string) gtfparser.Value {
	w := c.luaWorld()
	rt := c.luaRuntime(w)
	if rt == nil {
		return c.luaOffNote(w)
	}
	if err := rt.Reload(); err != nil {
		c.echoLine("% /lua_reload: " + err.Error())
		return gtfparser.Int(0)
	}
	return gtfparser.Int(1)
}

// /scripts [on|off] [-w world]: the kill switch (docs/design/06-preferences-security.md). Off stops
// every Lua state and JS runtime (or one world's) at once; TF macros the player wrote are not touched. It stays
// off until /scripts on.
func (c *Client) cmdScripts(_ *gtfparser.Interp, args string) gtfparser.Value {
	f := strings.Fields(args)
	verb, world := "", ""
	for i := 0; i < len(f); i++ {
		switch {
		case f[i] == "-w" && i+1 < len(f):
			world = f[i+1]
			i++
		case strings.HasPrefix(f[i], "-w") && len(f[i]) > 2:
			world = f[i][2:]
		case verb == "":
			verb = f[i]
		default:
			c.echoLine("% usage: /scripts [on|off] [-w world]")
			return gtfparser.Int(0)
		}
	}
	sc := c.scripts()
	switch verb {
	case "":
		state := "on"
		if sc.allOff {
			state = "off"
		}
		c.echoLine("% Scripts are " + state + ".")
		var offs []string
		for w, o := range sc.off {
			if o {
				offs = append(offs, w)
			}
		}
		sort.Strings(offs)
		for _, w := range offs {
			c.echoLine("% Scripts are off for " + w + ".")
		}
	case "off":
		if world == "" {
			sc.allOff = true
			if c.ls != nil {
				c.ls.worlds.CloseAll()
			}
			c.jsCloseAll()
			c.echoLine("% Scripts off: every Lua state and JS runtime stopped.")
		} else {
			sc.off[world] = true
			if c.ls != nil {
				c.ls.worlds.Close(world)
			}
			c.jsClose(world)
			c.echoLine("% Scripts off for " + world + ".")
		}
	case "on":
		if world == "" {
			sc.allOff = false
			clear(sc.off)
			c.echoLine("% Scripts on.")
		} else {
			delete(sc.off, world)
			c.echoLine("% Scripts on for " + world + ".")
		}
	default:
		c.echoLine("% usage: /scripts [on|off] [-w world]")
		return gtfparser.Int(0)
	}
	return gtfparser.Int(1)
}

// luaCursor is the line the stages after TF act on.
type luaCursor struct {
	text string
	gag  bool
}

func (l *luaCursor) Text() string        { return l.text }
func (l *luaCursor) Gag()                { l.gag = true }
func (l *luaCursor) Gagged() bool        { return l.gag }
func (l *luaCursor) Replace(text string) { l.text = text }

// luaHost adapts the client to lang/lua's Host. Every method runs on the engine loop.
type luaHost struct{ c *Client }

func (h *luaHost) screenOf(world string) *Session { return h.c.sessions[world] }

func (h *luaHost) Echo(world string, spans []proto.Span) {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.S)
	}
	if s := h.screenOf(world); s != nil {
		h.c.echoTo(s.scr, "", b.String())
		return
	}
	h.c.echoLine(b.String())
}

func (h *luaHost) Notify(title, body string) {
	h.c.echoLine("% " + strings.TrimSpace(title+": "+body))
}

func (h *luaHost) Log(level lua.LogLevel, plugin, text string) {
	who := "lua"
	if plugin != "" && plugin != "console" {
		who = "lua " + plugin
	}
	switch level {
	case lua.LogError:
		h.c.echoLine("% " + who + " error: " + text)
	case lua.LogWarn:
		h.c.echoLine("% " + who + " warning: " + text)
	default:
		h.c.echoLine("% " + who + ": " + text)
	}
}

// Send sends straight to the world: a script's own send does not go through the aliases again.
func (h *luaHost) Send(world, text string) error {
	s := h.c.pick(world)
	if s == nil || !s.open() {
		return errors.New("not connected")
	}
	return s.sendLine(text)
}

func (h *luaHost) WorldName(world string) string { return world }

func (h *luaHost) Schedule(d time.Duration, fn func()) (cancel func()) {
	id := h.c.run.loop.After(d, fn)
	return func() { h.c.run.loop.Stop(id) }
}

func (h *luaHost) path(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(h.c.luaDir(), filepath.FromSlash(name))
}

func (h *luaHost) ReadScript(name string) ([]byte, error) { return os.ReadFile(h.path(name)) }

func (h *luaHost) ListScripts() ([]string, error) {
	root := h.c.luaDir()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out, err
}

// RunTF runs one line of TinyFugue for wpmu.tf, as if typed in world.
func (h *luaHost) RunTF(world, line string) error {
	if s := h.c.sessions[world]; s != nil {
		h.c.withWorld(s, func() { h.c.in.ExecFull(line) })
		return nil
	}
	h.c.in.ExecFull(line)
	return nil
}
