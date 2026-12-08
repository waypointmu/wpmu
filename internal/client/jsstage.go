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
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/core"
	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/waypointmu/fetch"
	"github.com/waypointmu/waypointmu/gmcp"
	"github.com/waypointmu/waypointmu/lang/js"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/perm"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	wui "github.com/waypointmu/waypointmu/ui"
	"github.com/waypointmu/waypointmu/ui/wm"
)

// cmcpExtID is the built-in CMCP 0.2 client extension (waypointmu-libs cmcp-0.2).
const cmcpExtID = "cmcp-0.2"

// tuiHead is the local terminal's head in every world's window manager.
const tuiHead = "tui"

type jsStage struct {
	rs      *js.Runtimes
	stores  *js.Stores // each package's private storage per world (localStorage, wpmu.store, wpmu.fs)
	trees   *wui.Trees
	pm      *perm.Manager
	wms     map[string]*wm.WM
	wmNames map[string]*wmName              // each window manager's world as it is named now (worldrename.go)
	console map[string]*js.Realm            // /js: one console realm per world
	pending map[string][]func(*js.Realm)    // /js code waiting for the world's console realm to load
	scripts map[string]map[string]*js.Realm // /loadjs: per world, by file
	cmcp    map[string]*js.Realm            // the cmcp-0.2 extension per world
	loading map[string]bool                 // cmcp-0.2 is being loaded for the world
	autoMu  sync.Mutex                      // guards auto: read by /cmcp status and tests off the loop
	auto    map[string][]perm.Capability    // automatic grants of cmcp-0.2, per world (revoked when CMCP stops)
}

// jsDir is where /loadjs resolves relative names: ~/.wpmu/js.
func (c *Client) jsDir() string { return filepath.Join(wpmuHome(c.cfg.HomeDir), "js") }

// jsStorageDir holds each JavaScript package's private storage, per world: ~/.wpmu/js-storage.
func (c *Client) jsStorageDir() string { return filepath.Join(wpmuHome(c.cfg.HomeDir), "js-storage") }

// jsStage returns the stage, creating it on first use.
func (c *Client) jsStageGet() (*jsStage, error) {
	if c.js != nil {
		return c.js, nil
	}
	st := &jsStage{wms: map[string]*wm.WM{}, wmNames: map[string]*wmName{}, console: map[string]*js.Realm{}, scripts: map[string]map[string]*js.Realm{},
		cmcp: map[string]*js.Realm{}, loading: map[string]bool{}, pending: map[string][]func(*js.Realm){}, auto: map[string][]perm.Capability{}}
	st.trees = wui.NewTrees(wui.Options{
		Events: uiSink(func(o wui.Owner, e wui.Event) {
			if c.mudletUIEvent(o, e) {
				return
			}
			if st.rs != nil {
				st.rs.HandleUIEvent(e.Session, o, e)
			}
		}),
		Commands: uiCommands(func(session string, o wui.Owner, command string, _ map[string]wui.Value) {
			// a package's button sends only with the "send" permission
			if !c.pkgManager().MaySend(session, string(o)) {
				c.echoLine("% " + strings.TrimPrefix(strings.TrimPrefix(string(o), "pkg:"), "ext:") + " may not send commands (" + command + ").")
				return
			}
			c.jsRunCommand(session, command)
		}),
	})
	st.trees.Subscribe(func(u wui.Update) { c.scheduleRender(); c.postTreeUpdate(u) })
	st.pm = c.newPerm() // scope.go
	bus := &hostBus{subs: map[string]map[int]func(args ...any){}, hook: c.jsBusRaised}
	st.stores = js.NewStores(c.jsStorageDir())
	rs, err := js.New(js.Options{
		Focus:       c.winnavAPI,     // wpmu.ui.focus
		Hints:       c.hintsAPI,      // wpmu.hints (hintbar.go)
		Sessions:    jsSessions{c},   // wpmu.session
		PkgSettings: c.jsPkgSettings, // wpmu.pkg.settings (pkgsettings.go)
		Items:       c.itemTree,      // wpmu.items (scriptdata.go)
		Clipboard:   func(_, text string) error { return c.clipFromScript(text) },
		Input:       termInput{c},      // wpmu.input (scriptinput.go)
		Settings:    scriptSettings{c}, // wpmu.settings
		Storage:     st.stores.Open,
		Events:      bus,
		Loop:        c.run.loop,
		Src:         srcEngine,
		Front:       tf.FrontTUI, // wpmu.front
		Limits:      func(world string) core.ScriptLimits { return c.WorldScriptLimits(world) },
		Cache:       js.NewCache(filepath.Join(wpmuHome(c.cfg.HomeDir), "cache", "js"), nil),
		Triggers:    c.scripts().reg,
		GMCP:        c.gm,
		GNext:       c.gnextClient(), // GMCP+ packages' gnext (gmcpplus.go)
		CMCP:        c.cmcpHub(),
		UI:          st.trees,
		Perm:        st.pm,
		Session:     func(world string) string { return world },
		Display:     c.scriptDisplay,
		Fetch: func(p perm.Principal) *fetch.Client {
			// http:// only with %cmcp_dev_loopback_http (game content is the CMCP core's, cmcp.go)
			http := onVar(c.in.Var("cmcp_dev_loopback_http"))
			return fetch.New(fetch.Config{CacheDir: filepath.Join(wpmuHome(c.cfg.HomeDir), "cache", "fetch"),
				AllowHTTP: http, UserAgent: "wpmu/" + Version})
		},
		Send: (&luaHost{c: c}).Send, // a package's api.send goes where a Lua package's does
		Log:  func(level, pkg, text string) { c.jsLog(level, pkg, text) },
		TF:   func(world, code string) error { return (&luaHost{c: c}).RunTF(world, code) },
		WM:   func(world string) *wm.WM { return c.jsWM(st, world) },
		Libraries: func(id string) (fs.FS, bool) {
			d, ok := c.scriptLib(id)
			if !ok {
				return nil, false
			}
			return os.DirFS(d), true
		},
	})
	if err != nil {
		st.stores.Close()
		return nil, err
	}
	rs.SetContexts(c.cx.cs) // each world's realms in its world context (contexts.go)
	st.rs = rs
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
	if c.devtoolsLog(level, "js", pkg, text) {
		return
	}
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
	// the window manager outlives a rename of its world: its callbacks ask for the name now
	name := &wmName{s: world}
	m, err := wm.New(wm.Options{Trees: st.trees, Session: world, Layouts: c.liveLayoutStore(name), Events: func(e wm.Event) {
		world := name.s
		if st.rs != nil {
			st.rs.WMEvent(world, e)
		}
		if e.Kind == "panel" && e.ByUser && e.Head != "" && e.Head != tuiHead {
			// a remote display's own layout: kept per display, never this terminal's hooks
			c.saveHeadProfile(world, e.Head) // hostdisplays.go
			return
		}
		if e.Kind == "panel" && c.heads != nil {
			c.postRemoteLayouts() // attention, opened and closed panels reach the displays' lists
		}
		c.wmPanelHook(e) // PANEL_OPEN, PANEL_CLOSE, PANEL_ATTENTION (focus.go)
		if e.Kind == "panel" && e.ByUser && e.Head == tuiHead {
			c.saveWMProfile(world) // the user's layout of the world's own panels (19 section 6)
		}
		c.scheduleRender()
	},
		// /worldset <world> ui_place=allow|ask|deny: what a game's new panel does (19 section 5.3)
		Policy: func(string) wm.Policy {
			v, _ := c.ws.book.Setting(name.s, "ui_place")
			return wm.ParsePolicy(strings.ToLower(strings.TrimSpace(v)))
		},
		Budget: c.wmBudget(),
		// ui:focus: an extension needs it in its manifest, then focus_installed decides; the
		// player's own scripts follow focus_user; games never (19 section 5.3)
		FocusPolicy: wm.PermFocus(wm.FocusHost{Perm: st.pm, World: world, Name: func() string { return name.s },
			Declared: func(id string) bool {
				dir, ok := c.scriptLib(id)
				if !ok {
					return false
				}
				m, _ := mpkg.ReadExtManifest(dir)
				return m.Declares(string(perm.UIFocus))
			},
			Setting: func(s perm.CommandScope) string { return c.focusSetting(name.s, s) }}),
	})
	if err != nil {
		return nil
	}
	if !c.cfg.Headless {
		m.AttachHead(c.jsHeadInfo())
		m.SetProfile(tuiHead, c.profileFor(world)) // shared with wpmu's own panels (wmhost.go)
	}
	c.attachRemotesTo(m, world)
	publishGMCP(st, c.gm, world)
	st.wms[world] = m
	st.wmNames[world] = name
	return m
}

// publishGMCP gives the widget trees a world's GMCP tree, which "gmcp:" bindings read.
func publishGMCP(st *jsStage, g *gmcp.State, world string) {
	if t := g.Tree(world); len(t) > 0 {
		_ = st.trees.SetData("engine", world, "gmcp", t)
	}
}

// wmName is a window manager's world, renamed with it.
type wmName struct{ s string }

func (c *Client) jsHeadInfo() wm.HeadInfo {
	caps := c.jsCaps()
	return wm.HeadInfo{ID: tuiHead, Front: "tui", W: float64(c.ui.W), H: float64(c.ui.OutRows()),
		CellW: float64(caps.Cell.PxW), CellH: float64(caps.Cell.PxH), // the terminal's cell in px (0: 8 x 16)
		Supports: func(f string) bool {
			return caps.Supports(f, display.SupportOptions{JS: true, Session: true}) != display.None
		}}
}

// scriptLib finds an installed script library by id (see the file comment for the order).
func (c *Client) scriptLib(id string) (string, bool) {
	if c.boot != nil && c.boot.Mode().Safe {
		return "", false // safe mode: no libraries
	}
	if d, ok := c.devLib(id); ok {
		return d, true // /extensions dev: a development copy in place of the installed one
	}
	return findScriptLib(c.cfg.HomeDir, id)
}

// findScriptLib is scriptLib before a Client exists (the first-run library check).
func findScriptLib(home, id string) (string, bool) {
	var dirs []string
	if d := override(home, "WPMU_SCRIPTLIBS"); d != "" {
		dirs = append(dirs, filepath.Join(d, id))
	}
	dirs = append(dirs, besideDirs(home, id)...)
	for _, d := range dirs {
		if st, err := os.Stat(filepath.Join(d, id+".js")); err == nil && !st.IsDir() {
			return d, true
		}
	}
	if f, ok := newLibs(home).Find(needFor(id)); ok {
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
	return st.console[world] != nil || len(st.scripts[world]) > 0 || st.cmcp[world] != nil ||
		st.rs.Listening(world) // an installed package's line and input listeners
}

// jsConnection gives world's installed JavaScript packages "connect" and "disconnect".
func (c *Client) jsConnection(world, name string) {
	if c.js != nil && !c.scriptsDisabled(world) {
		c.js.rs.ConnectionEvent(world, name) // it ignores every other event
	}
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
	c.jsRuntimeDbg(st, world).Load(owner, js.Package{Files: map[string]string{"console.js": "export function start() {}\n"}, Entry: "console.js"}, func(r *js.Realm, err error) {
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
	if !c.loadJSFile(w, name) {
		return gtfparser.Int(0)
	}
	c.keepScript(userScript{World: w, Lang: "js", Name: name})
	return gtfparser.Int(1)
}

// loadJSFile loads the player's script name into world w.
func (c *Client) loadJSFile(w, name string) bool {
	path := name
	if !filepath.IsAbs(path) {
		path = filepath.Join(c.jsDir(), filepath.FromSlash(name))
	}
	src, err := os.ReadFile(path)
	if err != nil {
		c.echoLine("% /loadjs: " + err.Error())
		return false
	}
	st, err := c.jsStageGet()
	if err != nil {
		c.echoLine("% /loadjs: " + err.Error())
		return false
	}
	base := filepath.Base(path)
	owner := perm.Principal{Kind: perm.User, ID: "loadjs:" + base, World: w}
	c.loadJSRealm(st, w, owner, base, name, path, src) // wpmu-ui is not offered here (25 4.5): a script that needs it is told how to install it
	return true
}

func (c *Client) loadJSRealm(st *jsStage, w string, owner perm.Principal, base, name, path string, src []byte) {
	c.jsRuntimeDbg(st, w).Load(owner, js.Package{Files: map[string]string{base: string(src)}, Entry: base}, func(r *js.Realm, err error) {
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

// cmcpUses is the CMCP client session s runs: the world's choice (cmcpClient). Both presentations
// run only where the cmcp-0.2 package is installed and active (cmcpActive, waypointmu
// docs/design/25 4.5): the built-in Go screens are its presentation then, never a stand-in for a
// missing package. With scripts off for the world it stays "js", so the kill switch keeps CMCP off
// (jsCmcpStart).
func (c *Client) cmcpUses(s *Session) string {
	if c.cmcpClient(s.World.Name) != "js" {
		return "native"
	}
	return "js"
}

// jsCmcpStart starts the cmcp-0.2 extension for s's world (GMCP came on, CMCP is on, cmcpUses is
// js): the presentation of the screens over the engine's CMCP core (cmcp.go). It is granted, for
// this world only, the Cobra namespace its pack actions send commands through (wpmu.cmcp.cmd).
func (c *Client) jsCmcpStart(s *Session) {
	world := s.World.Name
	if !c.extSwitches().Enabled(world, cmcpExtID) {
		c.echoLine("% cmcp-0.2 is off in " + world + " (/package -e cmcp-0.2 turns it on); no CMCP there.")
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
	dir, ok := c.scriptLib(cmcpExtID)
	if !ok {
		// cmcpActive checks it before this is reached; the library vanished since
		c.echoLine("% cmcp-0.2 is no longer installed, so " + world + " shows no CMCP screens until it reconnects.")
		return
	}
	if err := checkExtManifest(dir); err != nil { // its manifest asks for more than its scope may (scope.go)
		c.echoLine("% cmcp-0.2 is not loaded: " + err.Error())
		return
	}
	s.cmcpJS = true
	p := perm.Principal{Kind: perm.Extension, ID: cmcpExtID, World: world}
	c.jsAutoGrant(st, p, perm.GMCP("Cobra"))
	st.loading[world] = true
	c.jsRuntimeDbg(st, world).LoadExtension(cmcpExtID, func(r *js.Realm, err error) {
		delete(st.loading, world)
		if err != nil {
			c.echoLine("% cmcp-0.2: " + err.Error())
			c.jsRevokeAuto(st, world)
			return
		}
		if c.scriptsDisabled(world) || !s.cmcpJS {
			r.Close()
			c.jsRevokeAuto(st, world)
			return
		}
		st.cmcp[world] = r
		c.jsApplyTheme(st, world)
		if s.cm != nil {
			s.cm.SetTrees(st.trees) // the "cmcp" data root the extension's bindings read
		}
		// wpmu draws the CMCP screen with its own screen code: the extension mounts the screens wpmu
		// asks for and runs their actions (cmcpjs.go). Headless wpmu draws nothing: the extension
		// keeps its own view over the engine's core, whose widget trees and window-manager windows
		// go to the attached heads (remoteheads.go), as in the WaypointMU Client
		if !c.cfg.Headless {
			st.rs.Raise(world, "cmcp.host", map[string]any{"level_cap": float64(c.cmcpLevelCap())})
		}
		c.scheduleRender()
	})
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
	if s := c.sessions[world]; s != nil {
		s.jsc = nil
	}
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
	if c.cfg.Headless { // nobody to ask
		c.echoLine(fmt.Sprintf("%% %s asks for %s (%s): refused; nobody can answer a headless wpmu.", q.Principal.ID, cp, q.Why))
		answer(perm.DenyAnswer)
		return
	}
	c.permAsk(q, answer) // scope.go
}

// ---- the CMCP screen of cmcp-0.2 ----
//
// wpmu draws it with its own screen code (cmcpscreen.go, cmcpjs.go): the extension mounts the
// screen's tree for wpmu and runs the pack's actions; the window manager arranges nothing of it.

// JSPress fires a widget's event in a world's CMCP screen exactly as pressing that widget does
// (the tree's event goes to its owner, so cmcp-0.2 runs the pack's actions): node is the widget's
// id in the mounted screen's tree, with or without the mount prefix ("teams" finds "c3.teams");
// value is the event's value (a team-assigner's {team, system}). For the CMCP parity replay and
// for scripted operation of a screen.
func (c *Client) JSPress(world, node, event string, value any) error {
	errc := make(chan error, 1)
	c.Do(func(*gtfparser.Interp) { errc <- c.jsPress(world, node, event, value) })
	return <-errc
}

func (c *Client) jsPress(world, node, event string, value any) error {
	st := c.js
	s := c.sessions[world]
	if st == nil || s == nil || s.jsc == nil || s.jsc.mount.tree == "" {
		return fmt.Errorf("%s: no CMCP screen mounted by cmcp-0.2", world)
	}
	tr, ok := st.trees.Tree(s.jsc.mount.tree)
	if !ok {
		return fmt.Errorf("%s: the CMCP screen's tree is gone", world)
	}
	id, ok := findNodeID(tr.Root, node)
	if !ok {
		return fmt.Errorf("%s: no widget %q on the screen", world, node)
	}
	return c.jsCmcpEmit(s, id, event, value)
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

// jsBusRaised sees every raise on the JS host bus: the cmcp-0.2 extension's events, and DevTools.
func (c *Client) jsBusRaised(world, name string, args []any) {
	c.devtoolsEvent(world, name, "js", args...)
	c.jsCmcpEvent(world, name, args)
}

// hostBus is the event bus of wpmu's JavaScript: wpmu.events between scripts of a world, and the
// cmcp-0.2 extension's events to wpmu (cmcpjs.go) seen on the way.
type hostBus struct {
	subs map[string]map[int]func(args ...any)
	n    int
	hook func(session, name string, args []any)
}

func (b *hostBus) Subscribe(session, name string, fn func(args ...any)) func() {
	k := session + "\x00" + name
	if b.subs[k] == nil {
		b.subs[k] = map[int]func(args ...any){}
	}
	b.n++
	id := b.n
	b.subs[k][id] = fn
	return func() { delete(b.subs[k], id) }
}

func (b *hostBus) Raise(session, name string, args ...any) {
	m := b.subs[session+"\x00"+name]
	ids := make([]int, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		if fn := m[id]; fn != nil {
			fn(args...)
		}
	}
	if b.hook != nil {
		b.hook(session, name, args)
	}
}
