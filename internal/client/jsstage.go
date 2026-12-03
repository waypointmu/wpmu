// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// jsstage.go: JavaScript in wpmu (waypointmu lang/js on QuickJS), the window manager it draws
// into (waypointmu ui and ui/wm, rendered with front/tui inside wpmu's own screen) and the
// cmcp-0.2 CMCP path.
//
// Nothing here exists until it is used: the first /js, /loadjs or a world whose CMCP runs on cmcp-0.2
// creates the stage, so TF behaves byte for byte as gtf did when no JS runs. JS joins the engine's
// trigger dispatch after Lua (decision C14), and /scripts off stops it with Lua.
//
// Script libraries (wpmu-ui, cmcp-0.2) are never compiled into the binary (ruling R6): they are
// found, in order, in $WPMU_SCRIPTLIBS/<id>, the library folder an installer put next to this binary
// (<prefix>/lib/wpmu/<id>), <exe>/../share/waypointmu/libs/<id>, and ~/.wpmu/libs (libs.lock).

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/core"
	"github.com/itsnotyoutoday/waypointmu/display"
	"github.com/itsnotyoutoday/waypointmu/fetch"
	"github.com/itsnotyoutoday/waypointmu/front/tui"
	"github.com/itsnotyoutoday/waypointmu/gmcp"
	"github.com/itsnotyoutoday/waypointmu/lang/js"
	"github.com/itsnotyoutoday/waypointmu/perm"
	"github.com/itsnotyoutoday/waypointmu/pkg"
	wui "github.com/itsnotyoutoday/waypointmu/ui"
	"github.com/itsnotyoutoday/waypointmu/ui/wm"

	"github.com/itsnotyoutoday/wpmu/internal/layout"
	"github.com/itsnotyoutoday/wpmu/internal/ui"
)

// cmcpExtID is the built-in CMCP 0.2 client extension (waypointmu-libs cmcp-0.2).
const cmcpExtID = "cmcp-0.2"

// tuiHead is the local terminal's head in every world's window manager.
const tuiHead = "tui"

type jsStage struct {
	rs      *js.Runtimes
	trees   *wui.Trees
	pm      *perm.Manager
	wms     map[string]*wm.WM
	console map[string]*js.Realm            // /js: one console realm per world
	pending map[string][]func(*js.Realm)    // /js code waiting for the world's console realm to load
	scripts map[string]map[string]*js.Realm // /loadjs: per world, by file
	cmcp    map[string]*js.Realm            // the cmcp-0.2 extension per world
	loading map[string]bool                 // cmcp-0.2 is being loaded for the world
	held    map[string][][2]string          // GMCP (name, raw) received while cmcp-0.2 loads, fed when it has (gmcpFeed)
	autoMu  sync.Mutex                      // guards auto: read by /cmcp status and tests off the loop
	auto    map[string][]perm.Capability    // automatic grants of cmcp-0.2, per world (revoked when CMCP stops)
	nav     *tui.Renderer                   // focus ring and hints over the drawn screen (keys and clicks)
	navOn   bool                            // keys go to the screen (Tab from an empty input line; Esc leaves)
}

// jsDir is where /loadjs resolves relative names: ~/.wpmu/js.
func (c *Client) jsDir() string { return filepath.Join(wpmuHome(c.cfg.HomeDir), "js") }

// jsStage returns the stage, creating it on first use.
func (c *Client) jsStageGet() (*jsStage, error) {
	if c.js != nil {
		return c.js, nil
	}
	st := &jsStage{wms: map[string]*wm.WM{}, console: map[string]*js.Realm{}, scripts: map[string]map[string]*js.Realm{},
		cmcp: map[string]*js.Realm{}, loading: map[string]bool{}, held: map[string][][2]string{}, pending: map[string][]func(*js.Realm){}, auto: map[string][]perm.Capability{}}
	st.trees = wui.NewTrees(wui.Options{
		Events: uiSink(func(o wui.Owner, e wui.Event) {
			if st.rs != nil {
				st.rs.HandleUIEvent(e.Session, o, e)
			}
		}),
		Commands: uiCommands(func(session string, _ wui.Owner, command string, _ map[string]wui.Value) {
			c.jsRunCommand(session, command)
		}),
	})
	st.trees.Subscribe(func(wui.Update) { c.scheduleRender() })
	st.pm = perm.NewManager(perm.Options{Asker: jsAsker{c}})
	rs, err := js.New(js.Options{
		Loop:     c.run.loop,
		Src:      srcEngine,
		Limits:   func(world string) core.ScriptLimits { return c.WorldScriptLimits(world) },
		Cache:    js.NewCache(filepath.Join(wpmuHome(c.cfg.HomeDir), "cache", "js"), nil),
		Triggers: c.scripts().reg,
		GMCP:     c.gm,
		UI:       st.trees,
		Perm:     st.pm,
		Session:  func(world string) string { return world },
		Display:  func(string) display.Caps { return c.jsCaps() },
		Fetch: func(p perm.Principal) *fetch.Client {
			// http:// as the built-in client allows it (fetchPolicy): with %cmcp_dev_loopback_http, or for
			// cmcp-0.2 when the game runs on this machine (its net: grants are then loopback hosts only)
			http := onVar(c.in.Var("cmcp_dev_loopback_http"))
			if s := c.sessions[p.World]; !http && p.ID == cmcpExtID && s != nil && loopbackHost(s.World.Host) {
				http = true
			}
			return fetch.New(fetch.Config{CacheDir: filepath.Join(wpmuHome(c.cfg.HomeDir), "cache", "fetch"),
				AllowHTTP: http, UserAgent: "wpmu/" + Version})
		},
		Log: func(level, pkg, text string) { c.jsLog(level, pkg, text) },
		TF:  func(world, code string) error { return (&luaHost{c: c}).RunTF(world, code) },
		WM:  func(world string) *wm.WM { return c.jsWM(st, world) },
		Libraries: func(id string) (fs.FS, bool) {
			d, ok := c.scriptLib(id)
			if !ok {
				return nil, false
			}
			return os.DirFS(d), true
		},
	})
	if err != nil {
		return nil, err
	}
	st.rs = rs
	st.nav = tui.NewRenderer(io.Discard, c.jsCaps())
	c.js = st
	return st, nil
}

type uiSink func(wui.Owner, wui.Event)

func (f uiSink) Callback(o wui.Owner, e wui.Event) { f(o, e) }

type uiCommands func(string, wui.Owner, string, map[string]wui.Value)

func (f uiCommands) RunCommand(s string, o wui.Owner, c string, a map[string]wui.Value) {
	f(s, o, c, a)
}

// jsRunCommand sends a widget's command to its world as the player would type it: through the
// send boundary (decision C14), echoed as a client-generated line.
func (c *Client) jsRunCommand(world, command string) {
	s := c.sessions[world]
	if s == nil || !s.open() {
		c.echoLine("% " + world + ": not connected (" + command + ")")
		return
	}
	text, ok := c.atSend(world, command)
	if !ok {
		return
	}
	c.echoTo(s.scr, "", "cmcp> "+text)
	_ = s.sendLine(text)
}

func (c *Client) jsLog(level, pkg, text string) {
	who := "js"
	if pkg != "" && pkg != "console" {
		who = "js " + pkg
	}
	switch level {
	case "error":
		c.echoLine("% " + who + " error: " + text)
	case "warn":
		c.echoLine("% " + who + " warning: " + text)
	default:
		c.echoLine("% " + who + ": " + text)
	}
}

// jsCaps is the local terminal's display record (a 24-bit cell terminal when there is none, as
// in tests and headless).
func (c *Client) jsCaps() display.Caps {
	caps := display.Caps{Frontend: display.TUI, Depth: display.Depth24, Cols: c.ui.W, Rows: c.ui.OutRows(), UTF8: true}
	if c.term.on {
		caps = c.term.caps
	} else if c.cfg.Headless {
		caps.Frontend, caps.Depth = display.Headless, 0
	}
	// the application, as scripts and protocols name it (Core.Hello, Cobra.Hello's client)
	caps.Client.Name, caps.Client.Version = WireName, Version
	return caps
}

// jsWM returns world's window manager with the terminal head attached at the current size.
func (c *Client) jsWM(st *jsStage, world string) *wm.WM {
	if m, ok := st.wms[world]; ok {
		return m
	}
	m, err := wm.New(wm.Options{Trees: st.trees, Session: world, Events: func(e wm.Event) {
		if st.rs != nil {
			st.rs.WMEvent(world, e)
		}
		c.scheduleRender()
	}})
	if err != nil {
		return nil
	}
	if !c.cfg.Headless {
		m.AttachHead(c.jsHeadInfo())
	}
	st.wms[world] = m
	return m
}

func (c *Client) jsHeadInfo() wm.HeadInfo {
	caps := c.jsCaps()
	return wm.HeadInfo{ID: tuiHead, Front: "tui", W: float64(c.ui.W), H: float64(c.ui.OutRows()),
		Supports: func(f string) bool {
			return caps.Supports(f, display.SupportOptions{JS: true, Session: true}) != display.None
		}}
}

// scriptLib finds an installed script library by id (see the file comment for the order).
func (c *Client) scriptLib(id string) (string, bool) { return findScriptLib(c.cfg.HomeDir, id) }

// findScriptLib is scriptLib before a Client exists (the first-run library check).
func findScriptLib(home, id string) (string, bool) {
	var dirs []string
	if d := os.Getenv("WPMU_SCRIPTLIBS"); d != "" {
		dirs = append(dirs, filepath.Join(d, id))
	}
	if d, _, ok := installedLib(home); ok {
		dirs = append(dirs, filepath.Join(d, id))
	}
	if exe := exePath(); exe != "" {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "..", "share", "waypointmu", "libs", id))
	}
	for _, d := range dirs {
		if st, err := os.Stat(filepath.Join(d, id+".js")); err == nil && !st.IsDir() {
			return d, true
		}
	}
	if f, ok := newLibs(home).Find(pkg.Need{ID: id, Range: "*"}); ok {
		if st, err := os.Stat(filepath.Join(f.Dir, id+".js")); err == nil && !st.IsDir() {
			return f.Dir, true
		}
	}
	return "", false
}

// jsActive reports whether world has running JavaScript, without creating any.
func (c *Client) jsActive(world string) bool {
	if c.js == nil || c.scriptsDisabled(world) {
		return false
	}
	st := c.js
	return st.console[world] != nil || len(st.scripts[world]) > 0 || st.cmcp[world] != nil
}

// jsClose stops one world's JavaScript (the kill switch, a disconnect of a CMCP world).
func (c *Client) jsClose(world string) {
	st := c.js
	if st == nil {
		return
	}
	c.jsCmcpStop(world, "scripts off")
	for _, r := range st.scripts[world] {
		r.Close()
	}
	delete(st.scripts, world)
	if r := st.console[world]; r != nil {
		r.Close()
		delete(st.console, world)
	}
	c.scheduleRender()
}

// jsCloseAll stops every world's JavaScript.
func (c *Client) jsCloseAll() {
	if c.js == nil {
		return
	}
	var worlds []string
	for w := range c.js.console {
		worlds = append(worlds, w)
	}
	for w := range c.js.scripts {
		worlds = append(worlds, w)
	}
	for w := range c.js.cmcp {
		worlds = append(worlds, w)
	}
	for _, w := range worlds {
		c.jsClose(w)
	}
}

// jsWorld is the world a /js command acts for: the current context, else the foreground world.
func (c *Client) jsWorld() string { return c.luaWorld() }

func (c *Client) jsOffNote(world string) gtfparser.Value {
	if world == "" {
		c.echoLine("% JS is off (/scripts on to turn it back on).")
	} else {
		c.echoLine("% JS is off for " + world + " (/scripts on -w " + world + ").")
	}
	return gtfparser.Int(0)
}

// jsConsole runs fn with world's console realm, loading it first when needed.
func (c *Client) jsConsole(world string, fn func(*js.Realm)) error {
	st, err := c.jsStageGet()
	if err != nil {
		return err
	}
	if r := st.console[world]; r != nil {
		fn(r)
		return nil
	}
	// Code typed while the realm loads waits for it, in order (one realm per world, not one per line).
	if q, loading := st.pending[world]; loading {
		st.pending[world] = append(q, fn)
		return nil
	}
	st.pending[world] = []func(*js.Realm){fn}
	owner := perm.Principal{Kind: perm.User, ID: "console", World: world}
	st.rs.World(world).Load(owner, js.Package{Files: map[string]string{"console.js": "export function start() {}\n"}, Entry: "console.js"}, func(r *js.Realm, err error) {
		q := st.pending[world]
		delete(st.pending, world)
		if err != nil {
			c.echoLine("% js: " + err.Error())
			return
		}
		if c.scriptsDisabled(world) {
			r.Close()
			return
		}
		st.console[world] = r
		for _, f := range q {
			f(r)
		}
	})
	return nil
}

// /js <code>: run code in the current world's JS console (global code; wpmu.* is there).
func (c *Client) cmdJS(_ *gtfparser.Interp, args string) gtfparser.Value {
	code := strings.TrimSpace(args)
	if code == "" {
		c.echoLine("% usage: /js <code>")
		return gtfparser.Int(0)
	}
	w := c.jsWorld()
	if c.scriptsDisabled(w) {
		return c.jsOffNote(w)
	}
	if err := c.jsConsole(w, func(r *js.Realm) { _ = r.Eval(code) }); err != nil {
		c.echoLine("% /js: " + err.Error())
		return gtfparser.Int(0)
	}
	return gtfparser.Int(1)
}

// /loadjs <file>: load an ES module (export function start) into the current world, in its own
// realm. A relative name resolves in ~/.wpmu/js. Loading the same file again replaces it.
func (c *Client) cmdLoadJS(_ *gtfparser.Interp, args string) gtfparser.Value {
	name := strings.TrimSpace(args)
	if name == "" {
		c.echoLine("% usage: /loadjs <file>")
		return gtfparser.Int(0)
	}
	w := c.jsWorld()
	if c.scriptsDisabled(w) {
		return c.jsOffNote(w)
	}
	path := name
	if !filepath.IsAbs(path) {
		path = filepath.Join(c.jsDir(), filepath.FromSlash(name))
	}
	src, err := os.ReadFile(path)
	if err != nil {
		c.echoLine("% /loadjs: " + err.Error())
		return gtfparser.Int(0)
	}
	st, err := c.jsStageGet()
	if err != nil {
		c.echoLine("% /loadjs: " + err.Error())
		return gtfparser.Int(0)
	}
	base := filepath.Base(path)
	owner := perm.Principal{Kind: perm.User, ID: "loadjs:" + base, World: w}
	st.rs.World(w).Load(owner, js.Package{Files: map[string]string{base: string(src)}, Entry: base}, func(r *js.Realm, err error) {
		if err != nil {
			c.echoLine("% /loadjs " + name + ": " + err.Error())
			return
		}
		if c.scriptsDisabled(w) {
			r.Close()
			return
		}
		if st.scripts[w] == nil {
			st.scripts[w] = map[string]*js.Realm{}
		}
		if old := st.scripts[w][path]; old != nil {
			old.Close()
		}
		st.scripts[w][path] = r
	})
	return gtfparser.Int(1)
}

// ---- the CMCP switch (decisions R4, C19) ----

// builtinCmcpVar switches a world to wpmu's built-in Go CMCP 0.2 client; the cmcp-0.2 JavaScript
// extension is the default. /worldset <world> enable_builtin_cmcp2 wins over /set.
const builtinCmcpVar = "enable_builtin_cmcp2"

// cmcpClient is the CMCP 0.2 client a world asks for: "js" (the cmcp-0.2 QuickJS extension, the
// default) or "native" (wpmu's built-in Go client, with enable_builtin_cmcp2 on). cmcpUses decides
// what a connection actually runs.
func (c *Client) cmcpClient(world string) string {
	if c.builtinCmcp(world) {
		return "native"
	}
	return "js"
}

// builtinCmcp reads enable_builtin_cmcp2 for a world: its /worldset, then /set, then an old
// /set cmcp_client (accepted, with a notice once; old /worldset lines are mapped as they load).
func (c *Client) builtinCmcp(world string) bool {
	if c.ws.book != nil && world != "" {
		if v, ok := c.ws.book.Setting(world, builtinCmcpVar); ok {
			return truthy(v)
		}
	}
	if v := strings.TrimSpace(c.in.Var(builtinCmcpVar)); v != "" {
		return truthy(v)
	}
	if v := strings.TrimSpace(c.in.Var("cmcp_client")); v != "" {
		on := strings.EqualFold(v, "native")
		if !c.cmcpLegacyNoted {
			c.cmcpLegacyNoted = true
			c.echoLine(fmt.Sprintf("%% cmcp_client is replaced by %s: /set cmcp_client=%s is read as /set %s=%v.", builtinCmcpVar, v, builtinCmcpVar, on))
		}
		return on
	}
	return false
}

// truthy reads a TF-style boolean (on, 1, true, yes).
func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "on", "true", "yes":
		return true
	}
	return false
}

// cmcpUses is the CMCP client session s runs: the world's choice (cmcpClient), except that "js"
// falls back to the built-in client for the connection when the cmcp-0.2 library is not installed.
// The fallback is decided once per connection and said in one line; CMCP is never switched off for
// it. With scripts off for the world it stays "js", so the kill switch keeps CMCP off (jsCmcpStart).
func (c *Client) cmcpUses(s *Session) string {
	world := s.World.Name
	if c.cmcpClient(world) != "js" || s.cmcpNative {
		return "native"
	}
	if c.scriptsDisabled(world) {
		return "js"
	}
	if _, ok := c.scriptLib(cmcpExtID); ok {
		return "js"
	}
	s.cmcpNative = true
	c.echoLine("% cmcp-0.2 is not installed, so " + world + " uses wpmu's built-in CMCP client; run `wpmu --fetch-libs` to install it.")
	return "native"
}

// jsCmcpStart starts the cmcp-0.2 extension for s's world (GMCP came on, CMCP is on, cmcpUses
// is js). It grants the extension what it always needs (its own Cobra and Sound namespaces, the
// Core.Supports gate and downloads from the game's own host) for this world only; data packages its game's definition declares are granted
// as it asks for them (jsAsker).
func (c *Client) jsCmcpStart(s *Session) {
	world := s.World.Name
	if c.scriptsDisabled(world) {
		c.echoLine("% cmcp-0.2: scripts are off for " + world + "; CMCP stays off.")
		return
	}
	st, err := c.jsStageGet()
	if err != nil {
		c.echoLine("% cmcp-0.2: " + err.Error())
		return
	}
	if st.cmcp[world] != nil || st.loading[world] {
		return
	}
	if _, ok := c.scriptLib(cmcpExtID); !ok {
		// cmcpUses falls back to the built-in client before this is reached; the library vanished since
		c.echoLine("% cmcp-0.2 is no longer installed, so CMCP is off for " + world + " until it reconnects.")
		return
	}
	s.cmcpJS = true
	p := perm.Principal{Kind: perm.Extension, ID: cmcpExtID, World: world}
	// net:<world host>: the game's own origin, where its definition and packs are announced (the
	// extension downloads them with wpmu.fetch, sha256-checked). The address the connection reached
	// is the game's own too: a world opened as localhost announces http://127.0.0.1:... (as the
	// built-in client's fetch policy accepts).
	caps := []perm.Capability{perm.GMCP("Cobra"), perm.GMCP("Sound"), perm.GMCPSupports, perm.Net(s.World.Host)}
	if f := strings.Fields(s.addr); len(f) > 0 && !strings.EqualFold(f[0], s.World.Host) {
		caps = append(caps, perm.Net(f[0]))
	}
	for _, cp := range caps {
		c.jsAutoGrant(st, p, cp)
	}
	st.loading[world] = true
	st.rs.World(world).LoadExtension(cmcpExtID, func(r *js.Realm, err error) {
		delete(st.loading, world)
		// what the game sent while the extension loaded (a real game answers the gate with
		// Cobra.Server at once) reaches the GMCP layer now, in order, so the extension sees it
		defer c.jsFeedHeld(st, world)
		if err != nil {
			c.echoLine("% cmcp-0.2: " + err.Error())
			c.jsRevokeAuto(st, world)
			c.jsReleaseGate(world)
			return
		}
		if c.scriptsDisabled(world) || !s.cmcpJS {
			r.Close()
			c.jsRevokeAuto(st, world)
			c.jsReleaseGate(world)
			return
		}
		st.cmcp[world] = r
		c.jsApplyTheme(st, world)
		c.scheduleRender()
	})
}

// jsHoldGMCP keeps a GMCP message for world back from the GMCP layer while cmcp-0.2 is loading
// there: the extension subscribes when it starts, and a message fed before would never reach it.
func (c *Client) jsHoldGMCP(world, name, raw string) bool {
	st := c.js
	if st == nil || !st.loading[world] {
		return false
	}
	st.held[world] = append(st.held[world], [2]string{name, raw})
	return true
}

// jsFeedHeld feeds what jsHoldGMCP kept, in the order it arrived.
func (c *Client) jsFeedHeld(st *jsStage, world string) {
	held := st.held[world]
	delete(st.held, world)
	for _, m := range held {
		p := m[0]
		if m[1] != "" {
			p += " " + m[1]
		}
		_, _ = c.gm.Feed(world, []byte(p))
	}
}

// jsCmcpCanRun reports whether the cmcp-0.2 extension can run for a world (installed, scripts on):
// then the CMCP gate is held for it from the start (gmcpOption).
func (c *Client) jsCmcpCanRun(world string) bool {
	if c.scriptsDisabled(world) {
		return false
	}
	_, ok := c.scriptLib(cmcpExtID)
	return ok
}

// jsReleaseGate lets go of the gate wpmu held for the extension (gmcpOption); the game is told
// when nothing else holds it.
func (c *Client) jsReleaseGate(world string) {
	_ = c.gm.RemoveSupportsAs(world, "cmcp", gmcp.CobraGate)
}

// jsApplyTheme makes %cmcp_theme the player's theme in the world's window manager when it names
// one the extension registered (cmcp-0.2 announces the player's choice in Cobra.Hello, as wpmu's
// built-in client announces %cmcp_theme); unset or plain leaves the window manager's choice.
func (c *Client) jsApplyTheme(st *jsStage, world string) {
	name := strings.TrimSpace(c.in.Var("cmcp_theme"))
	m := st.wms[world]
	if m == nil || name == "" {
		return
	}
	if _, ok := m.ThemeByName(name); ok {
		_ = m.SetTheme("user", name)
	}
}

// jsCmcpStop ends the extension for a world (CMCP off, the world disconnected, scripts off) and
// revokes its automatic grants.
func (c *Client) jsCmcpStop(world, why string) {
	st := c.js
	if st == nil {
		return
	}
	if s := c.sessions[world]; s != nil {
		s.cmcpJS = false
	}
	if r := st.cmcp[world]; r != nil {
		r.Close()
		delete(st.cmcp, world)
	}
	c.jsRevokeAuto(st, world)
	c.jsReleaseGate(world)
	_ = why
	c.scheduleRender()
}

func (c *Client) jsAutoGrant(st *jsStage, p perm.Principal, cp perm.Capability) {
	if err := st.pm.Grant(p, cp, false); err == nil {
		st.addAuto(p.World, cp)
	}
}

func (c *Client) jsRevokeAuto(st *jsStage, world string) {
	p := perm.Principal{Kind: perm.Extension, ID: cmcpExtID, World: world}
	st.autoMu.Lock()
	caps := st.auto[world]
	delete(st.auto, world)
	st.autoMu.Unlock()
	for _, cp := range caps {
		_ = st.pm.Revoke(p, cp)
	}
}

func (st *jsStage) addAuto(world string, cp perm.Capability) {
	st.autoMu.Lock()
	defer st.autoMu.Unlock()
	st.auto[world] = append(st.auto[world], cp)
}

// CmcpAutoGrants lists the automatic grants of cmcp-0.2 in a world (for /cmcp status and tests).
func (c *Client) CmcpAutoGrants(world string) []string {
	if c.js == nil {
		return nil
	}
	var out []string
	c.js.autoMu.Lock()
	for _, cp := range c.js.auto[world] {
		out = append(out, string(cp))
	}
	c.js.autoMu.Unlock()
	sort.Strings(out)
	return out
}

// jsAsker answers permission questions from JS. The built-in cmcp-0.2 extension gets the GMCP data
// packages its game's definition declares, for its world only and only while CMCP runs there through
// it: recorded as automatic session grants, revoked when CMCP stops. Anything else is refused with a
// note (wpmu has no permission prompt yet).
type jsAsker struct{ c *Client }

func (a jsAsker) Ask(q perm.Question, answer func(perm.Answer)) {
	c := a.c
	cp := string(q.Cap)
	if q.Principal.Kind == perm.Extension && q.Principal.ID == cmcpExtID && strings.HasPrefix(cp, "gmcp:") && q.Cap != perm.GMCPSupports {
		if s := c.sessions[q.Principal.World]; s != nil && s.cmcpJS && c.js != nil {
			c.js.addAuto(q.Principal.World, q.Cap)
			answer(perm.AllowOnce)
			return
		}
	}
	c.echoLine(fmt.Sprintf("%% %s asks for %s (%s): refused; wpmu has no permission prompt yet.", q.Principal.ID, cp, q.Why))
	answer(perm.DenyAnswer)
}

// ---- drawing: the window manager inside wpmu's screen ----

// jsSyncSurface draws s's world's window manager into wpmu's screen when CMCP runs through the
// extension: the WM arranges the windows for the terminal head, front/tui paints them, and the
// console window's box is where wpmu's own text view (scrollback and input) goes, so TF's screen is
// unchanged inside it. It reports whether a surface was set.
func (c *Client) jsSyncSurface(s *Session) bool {
	st := c.js
	if st == nil || s == nil {
		return false
	}
	m := st.wms[s.World.Name]
	if m == nil {
		return false
	}
	w, h := c.ui.W, c.ui.OutRows()
	if w <= 0 || h <= 0 {
		return false
	}
	m.AttachHead(c.jsHeadInfo())
	sc, err := tui.SceneFromWM(m, tuiHead)
	if err != nil {
		return false
	}
	var text *wm.Rect
	others := 0
	for _, p := range sc.Arrange.Windows {
		if p.Hidden {
			continue
		}
		if p.Window == wm.ConsoleID {
			b := p.Box
			text = &b
			continue
		}
		others++
	}
	if others == 0 && sc.Frame == nil {
		return false // only the console: the text view has the whole area
	}
	// A screen with a textport (a CMCP pack's game-output panel) gets the text view there, as
	// wpmu's built-in client draws it: the real text pane inside the console's own layout.
	if tp := tui.WidgetRects(sc, "textport"); len(tp) > 0 && tp[0].Rect.W > 0 && tp[0].Rect.H > 0 {
		b := wm.Rect{X: float64(tp[0].Rect.X), Y: float64(tp[0].Rect.Y), W: float64(tp[0].Rect.W), H: float64(tp[0].Rect.H)}
		text = &b
	}
	buf, _ := tui.Compose(sc)
	if text == nil || buf.W != w || buf.H != h {
		return false
	}
	g := layout.NewGrid(w, h)
	for i, cell := range buf.Cells {
		g.Cells[i] = toLayoutCell(cell)
	}
	r := layout.Rect{X: int(text.X), Y: int(text.Y), W: int(text.W), H: int(text.H)}
	if r.W <= 0 || r.H <= 0 {
		return false
	}
	for y := r.Y; y < r.Y+r.H && y < h; y++ {
		for x := r.X; x < r.X+r.W && x < w; x++ {
			g.Cells[y*w+x] = layout.Cell{R: ' '}
		}
	}
	st.nav.SetCaps(c.jsCaps())
	_ = st.nav.Render(sc) // keeps the focus ring and hint targets in step (written to io.Discard)
	c.ui.Surf = &ui.Surface{Grid: g, Text: r}
	return true
}

func toLayoutCell(cl tui.Cell) layout.Cell {
	if cl.Cont {
		return layout.Cell{R: 0}
	}
	var a layout.Attr
	if cl.HasFG {
		a.FG = layout.Color{Kind: layout.RGB, R: cl.FG.R, G: cl.FG.G, B: cl.FG.B}
	}
	if cl.HasBG {
		a.BG = layout.Color{Kind: layout.RGB, R: cl.BG.R, G: cl.BG.G, B: cl.BG.B}
	}
	a.Bold = cl.Attr&tui.Bold != 0
	a.Dim = cl.Attr&tui.Dim != 0
	a.Italic = cl.Attr&tui.Italic != 0
	a.Underline = cl.Attr&tui.Underline != 0
	a.Reverse = cl.Attr&tui.Reverse != 0
	r := cl.R
	if r == 0 {
		r = ' '
	}
	return layout.Cell{R: r, A: a}
}

// jsScreenOn reports whether the foreground world shows a screen drawn by the window manager.
func (c *Client) jsScreenOn() bool {
	return c.fg != nil && c.fg.cmcpJS && c.js != nil && c.ui.Surf != nil
}

// jsKeys handles keys for a drawn screen: Tab from an empty input line enters it, then Tab and
// Shift-Tab move the focus ring, F6 cycles windows, Alt-; shows hints, Enter or Space activates
// and Esc leaves (front/tui's keyboard). It reports whether it took the key.
func (c *Client) jsKeys(raw string) bool {
	if !c.jsScreenOn() {
		return false
	}
	st := c.js
	ev, ok := tuiKey(raw)
	if !ok {
		return false
	}
	if !st.navOn {
		if ev.Key == tui.KeyTab && ev.Mod == 0 && c.in.Input().Text() == "" {
			st.navOn = true
			_, _ = st.nav.Handle(ev)
			c.scheduleRender()
			return true
		}
		return false
	}
	if ev.Key == tui.KeyEsc && ev.Mod == 0 {
		st.navOn = false
		c.scheduleRender()
		return true
	}
	acts, _ := st.nav.Handle(ev)
	c.jsActivate(acts)
	c.scheduleRender()
	return true
}

// jsClick routes a left click inside a drawn screen (outside the text view) to the widget under it.
func (c *Client) jsClick(x, y int) bool {
	if !c.jsScreenOn() {
		return false
	}
	t := c.ui.Surf.Text
	if x >= t.X && x < t.X+t.W && y >= t.Y && y < t.Y+t.H {
		return false
	}
	acts, _ := c.js.nav.Handle(tui.Event{Kind: tui.MouseEvent, X: x, Y: y, Button: 1, Pressed: true})
	c.jsActivate(acts)
	c.scheduleRender()
	return len(acts) > 0
}

// jsActivate hands activations to the window manager (focus) and the trees (widget events).
func (c *Client) jsActivate(acts []tui.Activation) {
	st := c.js
	if st == nil || c.fg == nil {
		return
	}
	m := st.wms[c.fg.World.Name]
	if m == nil {
		return
	}
	for _, a := range acts {
		if a.Event == "focus" {
			_ = m.Focus("engine", tuiHead, a.Window)
			continue
		}
		if tree, ok := m.WindowTree(a.Window); ok {
			if err := st.trees.Emit(tree, a.Node, a.Event, nil); err != nil && !errors.Is(err, wui.ErrNoTree) {
				c.jsLog("warn", "", err.Error())
			}
		}
	}
}

// JSPress fires a widget's event in a world's drawn screen exactly as pressing that widget does
// (the tree's event goes to its owner, so cmcp-0.2 runs the pack's actions): node is the widget's
// id in its tree, with or without the mount prefix ("teams" finds "c3.teams"), among the windows
// visible on the terminal head; value is the event's value (a team-assigner's {team, system}).
// For the CMCP parity replay and for scripted operation of a screen.
func (c *Client) JSPress(world, node, event string, value any) error {
	errc := make(chan error, 1)
	c.Do(func(*gtfparser.Interp) { errc <- c.jsPress(world, node, event, value) })
	return <-errc
}

func (c *Client) jsPress(world, node, event string, value any) error {
	st := c.js
	if st == nil || st.wms[world] == nil {
		return fmt.Errorf("%s: no screen drawn by the window manager", world)
	}
	m := st.wms[world]
	m.AttachHead(c.jsHeadInfo())
	sc, err := tui.SceneFromWM(m, tuiHead)
	if err != nil {
		return err
	}
	for _, v := range sc.Views {
		id, ok := findNodeID(v.Root, node)
		if !ok {
			continue
		}
		tree, ok := m.WindowTree(v.Window)
		if !ok {
			continue
		}
		err := st.trees.Emit(tree, id, event, value)
		c.scheduleRender()
		return err
	}
	return fmt.Errorf("%s: no widget %q on the screen", world, node)
}

// findNodeID finds a node by id or by the id after its mount prefix ("c3.teams" for "teams").
func findNodeID(n *wui.Node, id string) (wui.NodeID, bool) {
	if n == nil {
		return "", false
	}
	if s := string(n.ID); s == id || strings.HasSuffix(s, "."+id) {
		return n.ID, true
	}
	for _, k := range n.Children {
		if got, ok := findNodeID(k, id); ok {
			return got, true
		}
	}
	return "", false
}

// jsShowScreen shows a screen of the active console through the extension (/cmcp screen <id> with
// the cmcp-0.2 extension): a local choice, as with the built-in client; "" returns to the game's choice.
func (c *Client) jsShowScreen(world, id string) {
	if st := c.js; st != nil && st.rs != nil {
		st.rs.Raise(world, "cmcp.show", id)
	}
}

// tuiKey turns a raw key sequence from wpmu's reader into a front/tui event.
func tuiKey(raw string) (tui.Event, bool) {
	k := tui.Event{Kind: tui.KeyEvent}
	switch raw {
	case "\t":
		k.Key = tui.KeyTab
	case "\x1b[Z":
		k.Key = tui.KeyBacktab
	case "\r", "\n":
		k.Key = tui.KeyEnter
	case "\x1b":
		k.Key = tui.KeyEsc
	case "\x1b[A", "\x1bOA":
		k.Key = tui.KeyUp
	case "\x1b[B", "\x1bOB":
		k.Key = tui.KeyDown
	case "\x1b[C", "\x1bOC":
		k.Key = tui.KeyRight
	case "\x1b[D", "\x1bOD":
		k.Key = tui.KeyLeft
	case "\x1b[17~":
		k.Key = tui.KeyF6
	case "\x1b[17;2~":
		k.Key, k.Mod = tui.KeyF6, tui.ModShift
	case "\x1b;":
		k.Key, k.Rune, k.Mod = tui.KeyRune, ';', tui.ModAlt
	case " ":
		k.Key, k.Rune = tui.KeyRune, ' '
	default:
		rs := []rune(raw)
		if len(rs) != 1 || rs[0] < 0x20 {
			return k, false
		}
		k.Key, k.Rune = tui.KeyRune, rs[0]
	}
	return k, true
}
