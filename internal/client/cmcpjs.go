// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// cmcpjs.go: CMCP through the cmcp-0.2 extension, drawn and operated by the same screen code as
// wpmu's built-in client (cmcpscreen.go). The extension interprets the protocol and the layout
// packs; it tells wpmu what it interpreted through events (host.ts in waypointmu-libs):
//
//   - cmcp.ui: the snapshot, the fields of the CMCP Go SDK's session.UI the screen code reads,
//     computed by the SDK's rules (jsCore.UI turns it back into a session.UI);
//   - cmcp.screen: the screen it mounted for wpmu (cmcp.mount) as a window whose ui tree holds the
//     pack's nodes with their props bound, and each node's layout metadata (front/tui CmcpBound
//     makes the bound tree wpmu's cell renderer draws from it);
//   - cmcp.pack: a verified pack's text (for the pictures: sprites and scenes), once per pack;
//   - cmcp.notice, cmcp.event, cmcp.echo, cmcp.uistate, cmcp.override, cmcp.catalogue.
//
// jsCore is the extension seen through those events as the screen code's cmcpCore (the built-in
// client is the other one): the notice line, the ambience and the hit shake are kept here with the
// SDK's own packages, so both clients time them alike.

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/ambient"
	"github.com/itsnotyoutoday/cmcp/sdks/go/defs"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/notice"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pack"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
	"github.com/itsnotyoutoday/cmcp/sdks/go/shake"
	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/front/tui"
	wui "github.com/itsnotyoutoday/waypointmu/ui"
)

// cmcpCore is what the screen code asks of a CMCP client: the built-in session client
// (*session.Client) or the cmcp-0.2 extension (*jsCore).
type cmcpCore interface {
	UI() *session.UI
	Ambient(now time.Time) ambient.Look
	Shake(now time.Time) session.ShakeState
	Notice(now time.Time) *notice.Notice
	Notify(now time.Time, n notice.Notice)
	SetAmbient(cfg *session.AmbientConfig)
	SetShake(cfg *session.ShakeConfig)
	ShowScreen(now time.Time, id string) error
	NextScreen(now time.Time) (string, error)
	PrevScreen(now time.Time) (string, error)
	Command(now time.Time, name string, args map[string]any) (session.Ticket, error)
	CloseContext(now time.Time, reason string) (uint32, error)
}

// cmcore is the session's CMCP client for the screen code, nil when none runs.
func (s *Session) cmcore() cmcpCore {
	switch {
	case s.cm != nil:
		return s.cm
	case s.cmcpJS && s.jsc != nil && s.jsc.have:
		return s.jsc
	}
	return nil
}

// ---- the snapshot ----

type jsSnapEntry struct {
	Key             string          `json:"key"`
	Ctx             int64           `json:"ctx"`
	Type            string          `json:"type"`
	Scope           string          `json:"scope"`
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	Title           string          `json:"title"`
	Layout          string          `json:"layout"`
	Layouts         []string        `json:"layouts"`
	Level           int             `json:"level"`
	Priority        int             `json:"priority"`
	Commands        []string        `json:"commands"`
	Data            json.RawMessage `json:"data"`
	Readonly        bool            `json:"readonly"`
	MannedBy        string          `json:"manned_by"`
	Theme           string          `json:"theme"`
	Ambient         *bool           `json:"ambient"`
	Active          bool            `json:"active"`
	EffectiveLayout string          `json:"effective_layout"`
	AmbientOn       bool            `json:"ambient_on"`
	Surface         string          `json:"surface"`
}

type jsSnapPane struct {
	Surface  string          `json:"surface"`
	Key      string          `json:"key"`
	Ctx      int64           `json:"ctx"`
	Type     string          `json:"type"`
	Scope    string          `json:"scope"`
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Title    string          `json:"title"`
	Layout   string          `json:"layout"`
	Priority int             `json:"priority"`
	Readonly bool            `json:"readonly"`
	Commands []string        `json:"commands"`
	Data     json.RawMessage `json:"data"`
	Layouts  []string        `json:"layouts"`
}

type jsSnap struct {
	Proto             int                    `json:"proto"`
	State             string                 `json:"state"`
	Generation        int                    `json:"generation"`
	TextClient        bool                   `json:"text_client"`
	Alert             string                 `json:"alert"`
	CatalogueComplete bool                   `json:"catalogue_complete"`
	Stack             []jsSnapEntry          `json:"stack"`
	Scopes            map[string]jsSnapScope `json:"scopes"`
	DefLayouts        []defs.LayoutPack      `json:"def_layouts"`
	ThemePacks        []msg.PackRef          `json:"theme_packs"`
	Packs             []string               `json:"packs"`
	LocalScreen       string                 `json:"local_screen"`
	ShipTheme         string                 `json:"ship_theme"`
	Ambience          bool                   `json:"ambience"`
	Readonly          bool                   `json:"readonly"`
	Title             string                 `json:"title"`
	ConsoleTheme      string                 `json:"console_theme"`
	Commands          []string               `json:"commands"`
	Layouts           []string               `json:"layouts"`
	Screens           []struct {
		ID     string `json:"id"`
		Active bool   `json:"active"`
	} `json:"screens"`
	Panes  map[string][]jsSnapPane `json:"panes"`
	Ctx    *jsSnapCtx              `json:"ctx"`
	Screen struct {
		ID       string `json:"id"`
		Resolved string `json:"resolved"`
		PackID   string `json:"pack_id"`
		Fallback bool   `json:"fallback"`
	} `json:"screen"`
	CtxLevel       int `json:"ctx_level"`
	EffectiveLevel int `json:"effective_level"`
}

type jsSnapScope struct {
	Title string          `json:"title"`
	Owner *msg.ScopeOwner `json:"owner"`
}

type jsSnapCtx struct {
	Type          string          `json:"type"`
	Scope         string          `json:"scope"`
	Key           string          `json:"key"`
	ID            string          `json:"id"`
	Layout        string          `json:"layout"`
	Surface       string          `json:"surface"`
	LayoutBy      string          `json:"layout_by"`
	LayoutByValue string          `json:"layout_by_value"`
	LayoutFall    string          `json:"layout_fallback"`
	Data          json.RawMessage `json:"data"`
	Ambient       bool            `json:"ambient"`
	Level         int             `json:"level"`
}

// jsMount is the screen the extension mounted for wpmu.
type jsMount struct {
	id, window, tree string
	meta             map[string]tui.CmcpNodeMeta
	ui               map[string]any // the screen's $ui as the extension holds it
}

// jsCore is the cmcp-0.2 extension of one connection, seen through its events.
type jsCore struct {
	c       *Client
	s       *Session
	have    bool // a snapshot arrived
	snap    jsSnap
	cat     map[string]msg.CommandSpec
	catOrd  []string
	mount   jsMount
	asked   string // the screen id last asked to mount ("" none)
	notes   notice.Queue
	amb     *session.AmbientConfig
	shk     *session.ShakeConfig
	hit     *jsHit
	limiter shake.Limiter
	told    bool
}

type jsHit struct {
	start         time.Time
	strength      float64
	layer, facing string
}

func (s *Session) jsCoreGet() *jsCore {
	if s.jsc == nil {
		s.jsc = &jsCore{c: s.c, s: s}
	}
	return s.jsc
}

// UI is the snapshot as a session.UI, with the documents of the extension's "cmcp" data root.
func (j *jsCore) UI() *session.UI {
	sn := j.snap
	u := &session.UI{State: session.State(sn.State), Proto: sn.Proto, V2: sn.Proto == 2, Generation: sn.Generation, TextClient: sn.TextClient,
		Alert: sn.Alert, CatalogueComplete: sn.CatalogueComplete, Catalogue: j.cat, Docs: j.docs(), Seqs: map[string]int64{},
		Readonly: sn.Readonly, Title: sn.Title, ConsoleTheme: sn.ConsoleTheme, ShipTheme: sn.ShipTheme, Commands: sn.Commands,
		Layouts: sn.Layouts, LocalScreen: sn.LocalScreen, Ambience: sn.Ambience, CtxLevel: sn.CtxLevel, EffectiveLevel: sn.EffectiveLevel,
		Surfaces: []string{session.SurfaceScreen, "panel"}, Panes: map[string][]session.PaneView{}}
	u.Screen = session.ScreenRef{ID: sn.Screen.ID, Resolved: sn.Screen.Resolved, PackID: sn.Screen.PackID, Fallback: sn.Screen.Fallback}
	if len(sn.ThemePacks) > 0 {
		u.Welcome = &msg.Welcome{}
		for _, p := range sn.ThemePacks {
			p.Kind = "theme"
			u.Welcome.Packs = append(u.Welcome.Packs, p)
		}
	}
	if sn.Scopes != nil {
		u.Definition = &defs.Doc{Layouts: sn.DefLayouts}
		u.Scopes = map[string]session.ScopeView{}
		for n, sc := range sn.Scopes {
			u.Scopes[n] = session.ScopeView{Name: n, Title: sc.Title, Owner: sc.Owner}
		}
		for _, l := range sn.DefLayouts {
			u.DefLayouts = append(u.DefLayouts, msg.PackRef{ID: l.ID, Kind: "layout", Version: l.Version, SHA256: l.SHA256})
		}
	}
	for _, e := range sn.Stack {
		p := e.Priority
		ce := msg.ContextEntryV2{Key: e.Key, Ctx: e.Ctx, Type: e.Type, Scope: e.Scope, ID: e.ID, Name: e.Name, Title: e.Title, Layout: e.Layout,
			Layouts: e.Layouts, Level: e.Level, Priority: &p, Commands: e.Commands, Readonly: e.Readonly, MannedBy: e.MannedBy, Theme: e.Theme, Ambient: e.Ambient}
		if len(e.Data) > 0 && string(e.Data) != "null" {
			ce.Data = e.Data
		}
		u.Stack2 = append(u.Stack2, session.StackEntryV2{ContextEntryV2: ce, Priority: e.Priority, Active: e.Active, EffectiveLayout: e.EffectiveLayout,
			Ambient: e.AmbientOn, Surface: e.Surface})
	}
	for sf, ps := range sn.Panes {
		for _, p := range ps {
			pv := session.PaneView{Surface: p.Surface, Key: p.Key, Ctx: p.Ctx, Type: p.Type, Scope: p.Scope, ID: p.ID, Name: p.Name, Title: p.Title,
				Layout: p.Layout, Priority: p.Priority, Readonly: p.Readonly, Commands: p.Commands, Layouts: p.Layouts, OmitTextport: true, Level: 3}
			if len(p.Data) > 0 {
				var d map[string]any
				if json.Unmarshal(p.Data, &d) == nil {
					pv.Data = d
				}
			}
			u.Panes[sf] = append(u.Panes[sf], pv)
		}
	}
	if x := sn.Ctx; x != nil {
		u.CtxType, u.CtxScope, u.CtxKey, u.CtxID, u.CtxLayout, u.CtxSurface = x.Type, x.Scope, x.Key, x.ID, x.Layout, x.Surface
		u.LayoutBy, u.LayoutByValue, u.LayoutFallback, u.CtxAmbient = x.LayoutBy, x.LayoutByValue, x.LayoutFall, x.Ambient
		if len(x.Data) > 0 {
			var d map[string]any
			if json.Unmarshal(x.Data, &d) == nil {
				u.CtxData = d
			}
		}
	}
	// the screen menu: the layouts the active context allows, titled as the SDK titles them from
	// the host's screen catalogue (the built-in std.* screens), the rest by their id
	cat := pack.SessionCatalog()
	for _, o := range sn.Screens {
		opt := session.ScreenOption{ID: o.ID, Title: o.ID, State: session.StateViewable, Available: true, Active: o.Active}
		for _, i := range cat {
			if i.ID == o.ID {
				if i.Title != "" {
					opt.Title = i.Title
				}
				opt.Needs = i.Needs
			}
		}
		u.Screens = append(u.Screens, opt)
	}
	return u
}

// docs are the merged documents the extension published ("cmcp" data root).
func (j *jsCore) docs() map[string]any {
	st := j.c.js
	if st == nil {
		return map[string]any{}
	}
	v, ok := st.trees.Data(j.s.World.Name, "cmcp")
	if !ok {
		return map[string]any{}
	}
	m, _ := v.(map[string]any)
	if m == nil {
		return map[string]any{}
	}
	return m
}

// Ambient is the ship-wide alert ambience (session.Client.Ambient: the alert of an ambient context
// with an owner, the theme's edge and the player's setting).
func (j *jsCore) Ambient(time.Time) ambient.Look {
	cfg := j.amb
	if cfg == nil || !j.snap.Ambience {
		return ambient.Look{}
	}
	return ambient.LookFor(j.snap.Alert, cfg.Tuning, cfg.Player, cfg.RecolourMode, cfg.ThemeEdge, cfg.YellowR, 1)
}

// Shake is the hit shake now (session.Client.Shake for the cell class).
func (j *jsCore) Shake(now time.Time) session.ShakeState {
	cfg, cur := j.shk, j.hit
	if cfg == nil || cur == nil || !j.snap.Ambience {
		return session.ShakeState{Index: -1}
	}
	t := float64(now.Sub(cur.start)) / float64(time.Millisecond)
	steps := shake.CellSteps(cur.strength, cur.layer, cur.facing, cfg.Calm, cfg.Reduced)
	i := int(t / shake.CellStepMS)
	if t < 0 || i >= len(steps) {
		return session.ShakeState{Index: -1}
	}
	return session.ShakeState{Active: true, Step: steps[i], Index: i}
}

// onHit starts a shake for a hit on the player's own ship (session.Client.onHit).
func (j *jsCore) onHit(now time.Time, data map[string]any) {
	cfg := j.shk
	if cfg == nil || !j.snap.Ambience || !shake.Enabled(cfg.Player, cfg.Tuning) {
		return
	}
	if cid, _ := data["cid"].(string); cid != "self" {
		return
	}
	st := shake.Strength(data, 0)
	if !j.limiter.Admit(shake.Hit{T: float64(now.UnixNano()) / 1e6, Strength: st}) {
		return
	}
	facing, _ := data["facing"].(string)
	j.hit = &jsHit{start: now, strength: st, layer: shake.Layer(data), facing: facing}
}

func (j *jsCore) Notice(now time.Time) *notice.Notice   { return j.notes.Current(now) }
func (j *jsCore) Notify(now time.Time, n notice.Notice) { j.notes.Post(now, n) }
func (j *jsCore) SetAmbient(cfg *session.AmbientConfig) { j.amb = cfg }
func (j *jsCore) SetShake(cfg *session.ShakeConfig)     { j.shk, j.hit = cfg, nil }

// ShowScreen is the screen menu's choice (session.Client.ShowScreen in protocol 2): the extension
// makes it its local screen when the active context allows that layout.
func (j *jsCore) ShowScreen(_ time.Time, id string) error {
	if j.snap.State != string(session.StateReady) {
		return session.ErrNotReady
	}
	found := false
	for _, o := range j.snap.Screens {
		found = found || o.ID == id
	}
	if !found {
		return session.ErrNoSuchScreen
	}
	j.raise("cmcp.local", id)
	return nil
}

func (j *jsCore) NextScreen(now time.Time) (string, error) { return j.cycle(now, 1) }
func (j *jsCore) PrevScreen(now time.Time) (string, error) { return j.cycle(now, -1) }

// cycle steps through the available screens of the menu, wrapping (session.Client.cycleScreen).
func (j *jsCore) cycle(now time.Time, dir int) (string, error) {
	opts := j.snap.Screens
	if len(opts) == 0 {
		return "", session.ErrNoSuchScreen
	}
	cur := -1
	for i, o := range opts {
		if o.Active {
			cur = i
		}
	}
	next := 0
	if cur >= 0 {
		next = (cur + dir + len(opts)) % len(opts)
	} else if dir < 0 {
		next = len(opts) - 1
	}
	id := opts[next].ID
	return id, j.ShowScreen(now, id)
}

// Command sends a verb through the extension (the alert control); it checks and echoes it there.
func (j *jsCore) Command(_ time.Time, name string, args map[string]any) (session.Ticket, error) {
	if _, ok := j.cat[name]; !ok {
		return session.Ticket{}, fmt.Errorf("%w: %s", session.ErrUnknownVerb, name)
	}
	j.raise("cmcp.cmd", name, args)
	return session.Ticket{Cmd: name}, nil
}

// CloseContext asks the extension to tell the game the player closed the active screen.
func (j *jsCore) CloseContext(_ time.Time, reason string) (uint32, error) {
	if j.snap.Ctx == nil {
		return 0, session.ErrNoActiveContext
	}
	j.raise("cmcp.close", reason)
	return 0, nil
}

func (j *jsCore) raise(name string, args ...any) {
	if st := j.c.js; st != nil && st.rs != nil {
		st.rs.Raise(j.s.World.Name, name, args...)
	}
}

// ---- events from the extension ----

// jsCmcpEvent takes an event the extension raised in world (the host bus sees every raise).
func (c *Client) jsCmcpEvent(world, name string, args []any) {
	s := c.sessions[world]
	if s == nil || !s.cmcpJS || !strings.HasPrefix(name, "cmcp.") {
		return
	}
	j := s.jsCoreGet()
	arg := func(i int) any {
		if i < len(args) {
			return args[i]
		}
		return nil
	}
	now := c.cfg.Now()
	switch name {
	case "cmcp.ui":
		var sn jsSnap
		if b, err := json.Marshal(arg(0)); err == nil && json.Unmarshal(b, &sn) == nil {
			j.snap, j.have = sn, true
			if sn.State == string(session.StateReady) && !j.told && c.cmcpScreensOn() {
				j.told = true
				c.echoTo(s.scr, "", "% CMCP: interface available. Tab: screen keys, F3: log view, F4: screen off, /cmcp status.")
			}
		}
	case "cmcp.catalogue":
		var verbs []msg.CommandSpec
		if b, err := json.Marshal(arg(0)); err == nil && json.Unmarshal(b, &verbs) == nil {
			j.cat, j.catOrd = map[string]msg.CommandSpec{}, nil
			for _, v := range verbs {
				j.cat[v.Name] = v
				j.catOrd = append(j.catOrd, v.Name)
			}
		}
	case "cmcp.pack":
		c.jsCmcpPack(s, arg(0))
	case "cmcp.screen":
		m, _ := arg(0).(map[string]any)
		j.mount = jsMount{}
		if m != nil && m["missing"] != true {
			j.mount.id, _ = m["id"].(string)
			j.mount.window, _ = m["window"].(string)
			j.mount.tree, _ = m["tree"].(string)
			j.mount.meta, _ = tui.DecodeCmcpMeta(m["meta"])
			j.mount.ui, _ = m["ui"].(map[string]any)
		}
	case "cmcp.uistate":
		if id, _ := arg(0).(string); id == j.mount.id {
			j.mount.ui, _ = arg(1).(map[string]any)
		}
	case "cmcp.notice":
		m, _ := arg(0).(map[string]any)
		n := notice.Notice{Kind: notice.Info}
		n.ID, _ = m["id"].(string)
		n.Text, _ = m["text"].(string)
		if k, _ := m["kind"].(string); k != "" {
			n.Kind = k
		}
		n.State, _ = m["state"].(string)
		if n.State == notice.Active {
			done, _ := m["done"].(float64)
			total, _ := m["total"].(float64)
			n.Progress = &notice.Progress{Done: int64(done), Total: int64(total)}
		}
		if n.ID == "" {
			n.ID = fmt.Sprintf("n%d", now.UnixNano())
		}
		j.notes.Post(now, n)
	case "cmcp.event":
		if m, _ := arg(0).(map[string]any); m != nil && m["type"] == "hit" {
			d, _ := m["data"].(map[string]any)
			j.onHit(now, d)
		}
	case "cmcp.echo":
		if t, _ := arg(0).(string); t != "" {
			c.cmcpEcho(s, t)
		}
	case "cmcp.override":
		if id, _ := arg(0).(string); id != "" {
			s.cmScr().override = id
		}
	}
	c.scheduleRender()
}

// jsCmcpPack parses a pack the extension verified (its pictures and screens, and the screen
// choice: a pack screen is shown when its pack is held).
func (c *Client) jsCmcpPack(s *Session, v any) {
	m, _ := v.(map[string]any)
	text, _ := m["text"].(string)
	kind, _ := m["kind"].(string)
	if text == "" || (kind != "" && kind != "layout") {
		return
	}
	p, err := pack.Parse([]byte(text), pack.Options{})
	if err != nil {
		c.cmcpDebug("cmcp-0.2 pack %v: %v", m["id"], err)
		return
	}
	s.cmScr().packs[p.ID] = p
	s.jsCoreGet().asked = "" // a screen that was missing its pack is asked for again
}

// ---- the mounted screen ----

// jsCmcpTree is the bound tree of screen id for the cmcp-0.2 extension: the extension is asked to
// mount it when it has another (with the screen's tree when it is not a pack's: a built-in std.*
// screen, the generic frame, a pane), and its window's tree is bound as the built-in client binds
// a screen. nodes maps the tree's pack nodes to the ui nodes their events go to.
func (c *Client) jsCmcpTree(s *Session, u *session.UI, id string, scr *pack.Screen, p *pack.Pack) (*pack.BoundNode, map[*pack.Node]wui.NodeID) {
	j := s.jsCoreGet()
	st := c.js
	if st == nil {
		return nil, nil
	}
	if j.mount.id != id || j.mount.tree == "" {
		if j.asked != id {
			j.asked = id
			req := map[string]any{"id": id}
			if p == nil || p.Builtin || !strings.Contains(id, "/") || p.Screens[strings.TrimPrefix(id, p.ID+"/")] != scr {
				if scr != nil && len(scr.Raw) > 0 {
					var root map[string]any
					if json.Unmarshal(scr.Raw, &root) == nil {
						req["root"] = root["root"]
					}
				}
			}
			j.raise("cmcp.mount", req)
		}
		if j.mount.id != id {
			return nil, nil
		}
	}
	tr, ok := st.trees.Tree(j.mount.tree)
	if !ok || tr.Root == nil {
		return nil, nil
	}
	return tui.CmcpBound(tr.Root, j.mount.meta, u.CanSend)
}

// jsCmcpEmit sends a widget event of the drawn screen to the extension (the tree's owner runs the
// pack's actions there).
func (c *Client) jsCmcpEmit(s *Session, node wui.NodeID, ev string, value any) error {
	j := s.jsCoreGet()
	if c.js == nil || j.mount.tree == "" {
		return errors.New("cmcp-0.2: no screen mounted")
	}
	err := c.js.trees.Emit(j.mount.tree, node, ev, value)
	c.scheduleRender()
	return err
}

var _ = gtfparser.Int
