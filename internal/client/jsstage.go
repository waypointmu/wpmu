// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// jsstage.go: JavaScript in wpmu (waypointmu lang/js on QuickJS), the window manager it draws
// into (waypointmu ui and ui/wm, rendered with front/tui inside wpmu's own screen).
//
// Nothing here exists until it is used: the first /js or /loadjs creates the
// stage, so TF behaves byte for byte as gtf did when no JS runs. JS joins the engine's
// trigger dispatch after Lua (decision C14), and /scripts off stops it with Lua.
//
// Script libraries are never compiled into the binary (ruling R6): they are
// found, in order, in $WPMU_SCRIPTLIBS/<id>, the library folder an installer put next to this binary
// (<prefix>/lib/wpmu/<id>), <exe>/../share/waypointmu/libs/<id>, and ~/.wpmu/lib (packages.json).

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/waypointmu/waypointmu/core"
	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/waypointmu/fetch"
	"github.com/waypointmu/waypointmu/gmcp"
	"github.com/waypointmu/waypointmu/lang/js"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/perm"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/waypointmu/tfe"
	wui "github.com/waypointmu/waypointmu/ui"
	"github.com/waypointmu/waypointmu/ui/wm"
)

// tuiHead is the local terminal's head in every world's window manager.
const tuiHead = "tui"

type jsStage struct {
	bus     *hostBus
	rs      *js.Runtimes
	stores  *js.Stores // each package's private storage per world (localStorage, wpmu.store, wpmu.fs)
	trees   *wui.Trees
	pm      *perm.Manager
	wms     map[string]*wm.WM
	wmNames map[string]*wmName              // each window manager's world as it is named now (worldrename.go)
	console map[string]*js.Realm            // /js: one console realm per world
	pending map[string][]func(*js.Realm)    // /js code waiting for the world's console realm to load
	scripts map[string]map[string]*js.Realm // /loadjs: per world, by file
	// loading: /loadjs files (world, NUL, path) whose realm is still starting; false once unloaded
	loading map[string]bool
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
		pending: map[string][]func(*js.Realm){}, loading: map[string]bool{}}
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
	bus := c.scripts().bus
	st.bus = bus
	st.stores = js.NewStores(c.jsStorageDir())
	rs, err := js.New(js.Options{
		Focus:       c.winnavAPI,     // wpmu.ui.focus
		Use:         c.jsUse,         // wpmu.use (userwidgets.go)
		Echo:        c.jsEcho,        // wpmu.echo
		Hints:       c.hintsAPI,      // wpmu.hints (hintbar.go)
		Sessions:    jsSessions{c},   // wpmu.session
		PkgSettings: c.jsPkgSettings, // wpmu.pkg.settings (pkgsettings.go)
		Items:       c.itemTree,      // wpmu.items (scriptdata.go)
		Clipboard:   func(_, text string) error { return c.clipFromScript(text) },
		Input:       termInput{c},      // wpmu.input (scriptinput.go)
		Settings:    scriptSettings{c}, // wpmu.settings
		Storage:     st.stores.Open,
		Events:      bus,
		Keys:        c.scripts().keys, // wpmu.keys (scriptkeys.go)
		KeyCommand:  c.keyCommand,
		Loop:        c.run.loop,
		Src:         srcEngine,
		Front:       tf.FrontTUI, // wpmu.front
		Limits:      func(world string) core.ScriptLimits { return c.WorldScriptLimits(world) },
		Cache:       js.NewCache(filepath.Join(wpmuHome(c.cfg.HomeDir), "cache", "js"), nil),
		Triggers:    c.scripts().reg,
		GMCP:        c.gm,
		GNext:       c.gnextClient(), // GMCP+ packages' gnext (gmcpplus.go)
		// wpmu.ui.arrangement (pkgarrange.go)
		ArrangementPath:    c.layoutsPath,
		ArrangementDefault: c.pkgLayoutDefault,
		UI:                 st.trees,
		Perm:               st.pm,
		Session:            func(world string) string { return world },
		Display:            c.scriptDisplay,
		Fetch: func(p perm.Principal) *fetch.Client {
			// http:// only with %cmcp_dev_loopback_http
			http := onVar(c.in.Var("cmcp_dev_loopback_http"))
			return fetch.New(fetch.Config{CacheDir: filepath.Join(wpmuHome(c.cfg.HomeDir), "cache", "fetch"),
				AllowHTTP: http, UserAgent: "wpmu/" + Version})
		},
		Send: (&luaHost{c: c}).Send, // a package's api.send goes where a Lua package's does
		Log:  func(level, pkg, text string) { c.jsLog("", level, pkg, text) },
		// a world's own runtime (a timer in it): its world, whichever is in front
		LogWorld: c.jsLog,
		TF:       func(world, code string) error { return (&luaHost{c: c}).RunTF(world, code) },
		WM:       func(world string) *wm.WM { return c.jsWM(st, world) },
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
	s := c.sess(world)
	if s == nil || !s.open() {
		c.echoLine("% " + world + ": not connected (" + command + ")")
		return
	}
	text, ok := c.atSend(world, command)
	if !ok {
		return
	}
	c.echoTo(s.scr, "", "ui> "+text)
	_ = s.sendLine(text)
}

// jsLog shows a script's message on its world's screen; world "" is the one being processed.
func (c *Client) jsLog(world, level, pkg, text string) {
	if c.devtoolsLog(world, level, "js", pkg, text) {
		return
	}
	who := "js"
	if pkg != "" && pkg != "console" {
		who = "js " + pkg
	}
	switch level {
	case "error":
		c.echoWorld(world, "% "+who+" error: "+text)
	case "warn":
		c.echoWorld(world, "% "+who+" warning: "+text)
	default:
		c.echoWorld(world, "% "+who+": "+text)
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
	return st.console[world] != nil || len(st.scripts[world]) > 0 ||
		st.rs.Listening(world) // an installed package's line and input listeners
}

// jsConnection gives world's installed JavaScript packages "connect" and "disconnect".
func (c *Client) jsConnection(world, name string) {
	if c.js != nil && !c.scriptsDisabled(world) {
		c.js.rs.ConnectionEvent(world, name) // it ignores every other event
	}
}

// jsClose stops one world's JavaScript (the kill switch).
func (c *Client) jsClose(world string) {
	st := c.js
	if st == nil {
		return
	}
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
	for _, w := range worlds {
		c.jsClose(w)
	}
}

// jsWorld is the world a /js command acts for: the current context, else the foreground world.
func (c *Client) jsWorld() string { return c.luaWorld() }

func (c *Client) jsOffNote(world string) tfe.Value {
	if world == "" {
		c.echoLine("% JS is off (/scripts on to turn it back on).")
	} else {
		c.echoLine("% JS is off for " + world + " (/scripts on -w " + world + ").")
	}
	return tfe.Int(0)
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
func (c *Client) cmdJS(_ *tfe.Interp, args string) tfe.Value {
	code := strings.TrimSpace(args)
	if code == "" {
		c.echoLine("% usage: /js <code>")
		return tfe.Int(0)
	}
	w := c.jsWorld()
	if c.scriptsDisabled(w) {
		return c.jsOffNote(w)
	}
	if err := c.jsConsole(w, func(r *js.Realm) { _ = r.Eval(code) }); err != nil {
		c.echoLine("% /js: " + err.Error())
	}
	return tfe.Int(1)
}

// /loadjs <file>: load an ES module (export function start) into the current world, in its own
// realm. A relative name resolves in ~/.wpmu/js. Loading the same file again replaces it.
func (c *Client) cmdLoadJS(_ *tfe.Interp, args string) tfe.Value {
	name := strings.TrimSpace(args)
	if name == "" {
		c.echoLine("% usage: /loadjs <file>")
		return tfe.Int(0)
	}
	w := c.jsWorld()
	if c.scriptsDisabled(w) {
		return c.jsOffNote(w)
	}
	if !c.loadJSFile(w, name) {
		return tfe.Int(0)
	}
	c.keepScript(userScript{World: w, Lang: "js", Name: name})
	return tfe.Int(1)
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
	c.loadJSRealm(st, w, owner, base, name, path, src)
	return true
}

func (c *Client) loadJSRealm(st *jsStage, w string, owner perm.Principal, base, name, path string, src []byte) {
	lk := w + "\x00" + path
	st.loading[lk] = true
	c.jsRuntimeDbg(st, w).Load(owner, js.Package{Files: map[string]string{base: string(src)}, Entry: base}, func(r *js.Realm, err error) {
		keep, was := st.loading[lk]
		delete(st.loading, lk)
		if err == nil && was && !keep { // switched off while it started (/widget off)
			r.Close()
			return
		}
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

// jsAsker answers permission questions from JS: a person answers them (scope.go).
type jsAsker struct{ c *Client }

func (a jsAsker) Ask(q perm.Question, answer func(perm.Answer)) {
	c := a.c
	cp := string(q.Cap)
	if c.cfg.Headless { // nobody to ask
		c.echoLine(fmt.Sprintf("%% %s asks for %s (%s): refused; nobody can answer a headless wpmu.", q.Principal.ID, cp, q.Why))
		answer(perm.DenyAnswer)
		return
	}
	c.permAsk(q, answer) // scope.go
}

// jsBusRaised sees every raise on the JS host bus, for DevTools.
func (c *Client) jsBusRaised(world, name string, args []any) {
	c.devtoolsEvent(world, name, "js", args...)
}

// hostBus is the scripts' event bus: wpmu.events between the Lua and JavaScript of a world, and
// the GMCP messages wpmu.gmcp.on listens for.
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
