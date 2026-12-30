// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/keys"
	"github.com/waypointmu/waypointmu/lang/lua"
	"github.com/waypointmu/waypointmu/lang/lua/mudlet"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/waypointmu/trigger"
	"github.com/waypointmu/waypointmu/vfs"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

// luaStage is Lua in wpmu: one gopher-lua state per world (waypointmu lang/lua Worlds) and the
// engine's trigger dispatch (waypointmu trigger.Registry) in the fixed order of decision C14:
// TF runs first, exactly as before (gtfparser, in processLine and the typed-input path), then Lua.
// It is created on the first /lua, /loadlua or /lua_reload, so a session that never uses Lua pays
// nothing and TF behaves byte for byte as gtf did.
type luaStage struct {
	worlds *lua.Worlds
	homes  map[string]*vfs.Dir      // Mudlet mode: each world's /profile folder (mudletmode.go)
	mudlet map[string]*mudlet.Layer // Mudlet mode: each world's layer (mudletui.go draws its windows)
}

// scriptState is what Lua and JS share: the engine's trigger dispatch (one registry, the fixed
// order TF, Lua, JS of decision C14) and the /scripts kill switch.
type scriptState struct {
	reg    *trigger.Registry
	bus    *hostBus        // wpmu.events and GMCP, shared by Lua and JavaScript
	keys   *keys.Registry  // wpmu.keys (scriptkeys.go)
	allOff bool            // /scripts off
	off    map[string]bool // /scripts off -w <world>
}

// scripts returns the shared state, creating it on first use.
func (c *Client) scripts() *scriptState {
	if c.sc == nil {
		c.sc = &scriptState{off: map[string]bool{}, reg: trigger.New(trigger.Options{Timers: c.run.loop}),
			bus:  &hostBus{subs: map[string]map[int]func(args ...any){}, hook: c.jsBusRaised},
			keys: c.newScriptKeys()}
	}
	return c.sc
}

// scriptsDisabled reports whether /scripts off covers world.
func (c *Client) scriptsDisabled(world string) bool {
	if c.sc == nil {
		return false
	}
	// /scripts off -w takes the TF name; scripts name an attached world by its relay identity
	return c.sc.allOff || c.sc.off[world] || c.sc.off[c.tfWorld(world)] || c.sc.off[c.scriptWorld(world)]
}

// luaDir is where /loadlua resolves relative script names: ~/.wpmu/lua.
func (c *Client) luaDir() string { return filepath.Join(wpmuHome(c.cfg.HomeDir), "lua") }

// lua returns the stage, creating it on first use.
func (c *Client) lua() *luaStage {
	if c.ls != nil {
		return c.ls
	}
	// the presentation gives GNext its local data (gnext:publish), and a package's code starts with its
	// world, before the game has turned GMCP on
	c.gpClient()
	ls := &luaStage{homes: map[string]*vfs.Dir{}, mudlet: map[string]*mudlet.Layer{}}
	ls.worlds = lua.NewWorlds(func(world string) lua.Host { return &luaHost{c: c, w: world} }, lua.Options{
		Script:   c.ScriptLimits(),
		Watchdog: c.run.loop.Watchdog(),
		Front:    tf.FrontTUI, // wpmu.front
		GMCP:     c.gm,        // wpmu.gmcp.send, as JavaScript has it
		Events:   c.scripts().bus,
		GNext:    &lua.GNextBinding{Client: c.gnextClient()}, // GMCP+ packages' gnext (gmcpplus.go)
	})
	// each world's state in its world context (contexts.go); a package active in a world is
	// confined to it there (scope.go)
	ls.worlds.SetContexts(c.cx.cs, mpkg.Confined)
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
	_, existed := ls.worlds.Lookup(world)
	rt := ls.worlds.Get(world)
	if !existed {
		rt.SetFocus(c.winnavAPI)           // wpmu.ui.focus
		rt.SetHints(c.hintsAPI)            // wpmu.hints (hintbar.go)
		rt.SetPanels(c.panelsAPI)          // wpmu.ui.panels
		rt.SetClipboard(c.scriptClipboard) // wpmu.clipboard.set
		rt.SetWM(c.mudletWM)               // wpmu.ui.el over the world's window manager (wmel.go)
		rt.SetUse(c.luaUse)                // wpmu.use (userwidgets.go)
		// wpmu.ui.arrangement (pkgarrange.go)
		rt.SetArrangement(lua.ArrangementHost{Path: c.layoutsPath, Default: c.pkgLayoutDefault, WM: c.mudletWM, Front: tf.FrontTUI,
			Changed: func(world string) { c.adoptArrangement(world); c.afterTask() }})
	}
	if !existed {
		c.syncDebug() // the debugger's agent, before the world's scripts load (debugger.go)
	}
	if !existed && world != "" {
		c.luaSetupMode(world, rt)
		c.packagesNative(world, rt)
	}
	return rt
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

// luaResult is the verdict of the stages after TF on one game line.
type luaResult struct {
	gag     bool           // a script gagged it (TF's own gag not counted)
	changed bool           // a script changed its text or style
	text    string         // the new text
	cells   []layout.Cell  // the new line, styled (Mudlet's setFgColor, replace...)
	after   [][]proto.Span // lines a script wrote while handling it, shown after it
}

// luaLine runs a game line through the stages after TF: Lua, then JS (decision C14). tfGag says TF
// gagged it; cells are the line as the game styled it.
func (c *Client) luaLine(world, text string, cells []layout.Cell, tfGag bool) luaResult {
	if !c.scriptsActive(world) {
		return luaResult{}
	}
	cur := &luaCursor{text: text, gag: tfGag, cells: cells}
	c.sc.reg.DispatchLine(&trigger.Context{Session: world, World: world, Cursor: cur})
	r := luaResult{gag: cur.gag && !tfGag, text: cur.text, changed: cur.text != text || cur.styled, after: cur.after}
	if cur.styled {
		r.cells = c.mudletLinkCells(world, cur.spans)
	} else {
		r.cells = ui.PlainCells(cur.text, layout.Attr{})
	}
	return r
}

// showAfter shows the lines a script wrote while a game line was handled, after it.
func (c *Client) showAfter(s *Session, after [][]proto.Span) {
	for _, a := range after {
		c.echoCells(s.scr, c.mudletLinkCells(s.World.Name, a))
	}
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
// JavaScript packages get the connection events here too.
func (c *Client) luaEvent(world, name string, payload any) {
	c.devtoolsEvent(world, name, "lua", payload)
	c.jsConnection(world, name)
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
		return c.scriptWorld(w) // an attached world's relay identity (relayworld.go)
	}
	if c.fg() != nil {
		return c.fg().scriptWorld()
	}
	return ""
}

func (c *Client) luaOffNote(world string) tfe.Value {
	if world == "" {
		c.echoLine("% Lua is off (/scripts on to turn it back on).")
	} else {
		c.echoLine("% Lua is off for " + world + " (/scripts on -w " + world + ").")
	}
	return tfe.Int(0)
}

// /lua <code>: run code in the current world's Lua state (its console environment).
func (c *Client) cmdLua(_ *tfe.Interp, args string) tfe.Value {
	code := strings.TrimSpace(args)
	if code == "" {
		c.echoLine("% usage: /lua <code>")
		return tfe.Int(0)
	}
	w := c.luaWorld()
	rt := c.luaRuntime(w)
	if rt == nil {
		return c.luaOffNote(w)
	}
	if err := rt.Exec(w, code); err != nil {
		return tfe.Int(0) // the error was reported through Host.Log
	}
	return tfe.Int(1)
}

// /loadlua <file>: load a script (its own private environment) into the current world's state. A
// relative name resolves in ~/.wpmu/lua.
func (c *Client) cmdLoadLua(_ *tfe.Interp, args string) tfe.Value {
	name := strings.TrimSpace(args)
	if name == "" {
		c.echoLine("% usage: /loadlua <file>")
		return tfe.Int(0)
	}
	w := c.luaWorld()
	rt := c.luaRuntime(w)
	if rt == nil {
		return c.luaOffNote(w)
	}
	if err := rt.LoadFile(name); err != nil {
		// an error raised while the file runs is not logged: unsaid, the script just stops short
		c.echoLine("% /loadlua " + name + ": " + err.Error())
		return tfe.Int(0)
	}
	c.keepScript(userScript{World: w, Lang: "lua", Name: name})
	return tfe.Int(1)
}

// /lua_reload: restart the current world's Lua state and load its scripts again.
func (c *Client) cmdLuaReload(_ *tfe.Interp, _ string) tfe.Value {
	w := c.luaWorld()
	rt := c.luaRuntime(w)
	if rt == nil {
		return c.luaOffNote(w)
	}
	if err := rt.Reload(); err != nil {
		c.echoLine("% /lua_reload: " + err.Error())
		return tfe.Int(0)
	}
	return tfe.Int(1)
}

// /scripts [on|off] [-w world]: the kill switch (docs/design/06-preferences-security.md). Off stops
// every Lua state and JS runtime (or one world's) at once; TF macros the player wrote are not touched. It stays
// off until /scripts on.
func (c *Client) cmdScripts(_ *tfe.Interp, args string) tfe.Value {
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
			c.echoLine("% usage: /scripts [on|off|timing] [-w world]")
			return tfe.Int(0)
		}
	}
	sc := c.scripts()
	// switching scripts back on is the player's alone
	if verb == "on" && !tf.PlayerTyped(c, args, "scripts") {
		c.echoLine(mpkg.NotTyped)
		return tfe.Int(0)
	}
	switch verb {
	case "timing":
		for _, l := range c.run.loop.Watchdog().TimingLines(40) {
			c.echoLine("% " + l)
		}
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
			c.userScripts = nil // stopped: /scripts on does not bring them back, nor does /restart
			if c.ls != nil {
				c.ls.worlds.CloseAll()
			}
			c.jsCloseAll()
			if c.pkgs != nil {
				c.pkgs.ScriptsStopped("")
			}
			c.echoLine("% Scripts off: every Lua state and JS runtime stopped.")
		} else {
			sc.off[world] = true
			c.userScripts = slices.DeleteFunc(c.userScripts, func(u userScript) bool { return u.World == world })
			if c.ls != nil {
				c.ls.worlds.Close(world)
			}
			c.jsClose(world)
			if c.pkgs != nil {
				c.pkgs.ScriptsStopped(world)
			}
			c.echoLine("% Scripts off for " + world + ".")
		}
	case "on":
		if world == "" {
			sc.allOff = false
			clear(sc.off)
			c.echoLine("% Scripts on.")
			for _, s := range c.order() {
				c.packagesConnect(s.scriptWorld())
			}
		} else {
			delete(sc.off, world)
			c.echoLine("% Scripts on for " + world + ".")
			if c.sess(world) != nil {
				c.packagesConnect(world)
			}
		}
	default:
		c.echoLine("% usage: /scripts [on|off] [-w world]")
		return tfe.Int(0)
	}
	return tfe.Int(1)
}

// luaCursor is the line the stages after TF act on. It carries the line's styled spans
// (lua.SpanCursor) and takes lines to show after it (lua.LineAppender), for the Mudlet layer.
type luaCursor struct {
	text   string
	gag    bool
	cells  []layout.Cell
	spans  []proto.Span
	styled bool // a stage set new spans
	after  [][]proto.Span
}

func (l *luaCursor) Text() string { return l.text }
func (l *luaCursor) Gag()         { l.gag = true }
func (l *luaCursor) Gagged() bool { return l.gag }
func (l *luaCursor) Replace(text string) {
	l.text = text
	l.spans = nil // read again from the new text (Spans)
	if l.styled {
		l.spans = []proto.Span{{S: text}}
	}
}

// Spans implements lua.SpanCursor.
func (l *luaCursor) Spans() []proto.Span {
	if l.spans == nil {
		if l.cells != nil && ui.StripCells(l.cells) == l.text {
			l.spans = cellsToSpans(l.cells)
		}
		if l.spans == nil {
			l.spans = []proto.Span{{S: l.text}}
		}
	}
	return l.spans
}

// SetSpans implements lua.SpanCursor.
func (l *luaCursor) SetSpans(sp []proto.Span) {
	l.spans, l.styled = sp, true
	var b strings.Builder
	for _, s := range sp {
		b.WriteString(s.S)
	}
	l.text = b.String()
}

// AppendLine implements lua.LineAppender.
func (l *luaCursor) AppendLine(sp []proto.Span) { l.after = append(l.after, sp) }

var (
	_ lua.SpanCursor   = (*luaCursor)(nil)
	_ lua.LineAppender = (*luaCursor)(nil)
)

// luaHost adapts the client to lang/lua's Host. Every method runs on the engine loop.
type luaHost struct {
	c *Client
	w string // the world whose Lua state this is, where it is one's
}

func (h *luaHost) screenOf(world string) *Session { return h.c.sess(world) }

func (h *luaHost) Echo(world string, spans []proto.Span) {
	var b strings.Builder
	styled := false
	for _, s := range spans {
		b.WriteString(s.S)
		if !s.SameStyle(proto.Span{}) {
			styled = true
		}
	}
	scr := h.c.screenFor()
	if s := h.screenOf(world); s != nil {
		scr = s.scr
	}
	if styled && !strings.Contains(b.String(), "\n") {
		h.c.echoCells(scr, h.c.mudletLinkCells(world, spans))
		return
	}
	h.c.echoTo(scr, "", b.String())
}

// SendGMCP implements mudlet.GMCPSender: a Mudlet script's sendGMCP goes out on the world's
// connection as the client's own GMCP does.
func (h *luaHost) SendGMCP(world, pkg, data string) error {
	s := h.c.sess(world)
	if s == nil || !s.open() {
		return errors.New("not connected")
	}
	if s.remote != nil {
		return h.c.attachSendGMCP(s, pkg, data) // an attached world: through its relay (attachlocal.go)
	}
	var v any
	if data != "" {
		v = data
	}
	return s.sendProto("gmcp", pkg, v)
}

func (h *luaHost) Notify(title, body string) {
	h.c.echoLine("% " + strings.TrimSpace(title+": "+body))
}

func (h *luaHost) Log(level lua.LogLevel, plugin, text string) {
	lv := "info"
	switch level {
	case lua.LogError:
		lv = "error"
	case lua.LogWarn:
		lv = "warn"
	}
	if h.c.devtoolsLog(h.w, lv, "lua", plugin, text) {
		return
	}
	who := "lua"
	if plugin != "" && plugin != "console" {
		who = "lua " + plugin
	}
	switch level {
	case lua.LogError:
		h.c.echoWorld(h.w, "% "+who+" error: "+text)
	case lua.LogWarn:
		h.c.echoWorld(h.w, "% "+who+" warning: "+text)
	default:
		h.c.echoWorld(h.w, "% "+who+": "+text)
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
	if s := h.c.sess(world); s != nil {
		h.c.withWorld(s, func() { h.c.in.ExecFull(line) })
		return nil
	}
	h.c.in.ExecFull(line)
	return nil
}
