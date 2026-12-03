// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// cmcpdump.go: the interpreted state behind a drawn CMCP screen, the same for both clients: what the
// client made of the game's JSON (the session.UI fields the screen code reads, the live documents),
// the screen chosen, the bound tree (every node's widget, path, layout, order, visibility, enabled
// state and bound props), the frame's environment (menu, title, status strip, theme, notice) and the
// keyboard state. The parity test compares it field for field at every step of a recorded session.

import (
	"encoding/json"
	"sort"

	"github.com/itsnotyoutoday/cmcp/sdks/go/pack"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
	"github.com/itsnotyoutoday/gtfparser"
	cmcpui "github.com/itsnotyoutoday/waypointmu/front/tui/cmcpcell"
)

type dumpNode struct {
	Path     string         `json:"path"`
	ID       string         `json:"id,omitempty"`
	Widget   string         `json:"widget"`
	Visible  bool           `json:"visible"`
	Enabled  bool           `json:"enabled"`
	Order    *int           `json:"order,omitempty"`
	Layout   pack.Layout    `json:"layout"`
	Props    map[string]any `json:"props,omitempty"`
	On       []string       `json:"on,omitempty"`
	Children []*dumpNode    `json:"children,omitempty"`
}

func dumpTree(b *pack.BoundNode) *dumpNode {
	if b == nil {
		return nil
	}
	n := &dumpNode{Path: b.Node.Path, ID: b.Node.ID, Widget: b.Widget, Visible: b.Visible, Enabled: b.Enabled, Order: b.Order, Layout: b.Layout, Props: b.Props}
	n.Layout.Cell, n.Layout.GPU = nil, nil // applied already
	for ev, acts := range b.Node.On {
		for _, a := range acts {
			n.On = append(n.On, ev+":"+[]string{"cmd", "set", "sound", "show"}[a.Kind]+":"+a.Cmd)
		}
	}
	sort.Strings(n.On)
	for _, k := range b.Children {
		n.Children = append(n.Children, dumpTree(k))
	}
	return n
}

type dumpEntry struct {
	Key, Type, Scope, ID, Name, Title, Layout, Theme, EffectiveLayout, Surface string
	Ctx                                                                        int64
	Layouts, Commands                                                          []string
	Level, Priority                                                            int
	Data                                                                       json.RawMessage
	Readonly, Active, AmbientOn                                                bool
	Ambient                                                                    *bool
}

type dumpUI struct {
	State                                                   session.State
	Generation                                              int
	TextClient, CatalogueComplete, Readonly, AI, Ambience   bool
	Alert, Title, ConsoleTheme, ShipTheme, LocalScreen      string
	Commands, Layouts                                       []string
	CtxLevel, EffectiveLevel                                int
	Screen                                                  session.ScreenRef
	Screens                                                 []session.ScreenOption
	Stack                                                   []dumpEntry
	CtxType, CtxScope, CtxKey, CtxID, CtxLayout, CtxSurface string
	LayoutBy, LayoutByValue, LayoutFallback                 string
	CtxData                                                 map[string]any
	CtxAmbient                                              bool
	Panes                                                   map[string][]session.PaneView
	Owners                                                  map[string]any
	Docs                                                    map[string]any
}

type dumpEnv struct {
	Nav                                                  []cmcpui.NavEntry
	Status, Tags                                         []string
	Vars                                                 map[string]any
	Title, Ship, Header, Alert, ScreenID, Consent, Theme string
	Layout, AlertRecolour, Notice                        string
	NoAlert, NoNav, Builtin, Expanded, ASCII, PulseDim   bool
	TextRows, TextCols                                   int
	PulseDepth                                           float64
	Mnemonics                                            map[string]string
}

type dumpFocus struct {
	Active bool
	Focus  string
	Order  []string
	UI     map[string]any
}

type dumpModel struct {
	UI     dumpUI
	Screen string
	Env    dumpEnv
	Tree   *dumpNode
	Focus  dumpFocus
}

// cmcpModel is the interpreted state of one draw as JSON (map keys sorted).
func cmcpModel(u *session.UI, id string, tree *pack.BoundNode, ce cmcpui.Env, st *cmcpui.State, notice string) string {
	d := dumpModel{Screen: id, Tree: dumpTree(tree)}
	if !u.V2 {
		// before the game named its protocol (Cobra.Server) there is nothing interpreted yet: the
		// built-in client's UI then holds protocol 1 defaults
		d.UI = dumpUI{State: u.State}
		b, _ := json.MarshalIndent(d, "", " ")
		return string(b)
	}
	d.UI = dumpUI{State: u.State, Generation: u.Generation, TextClient: u.TextClient, CatalogueComplete: u.CatalogueComplete, Readonly: u.Readonly,
		AI: u.AI, Ambience: u.Ambience, Alert: u.Alert, Title: u.Title, ConsoleTheme: u.ConsoleTheme, ShipTheme: u.ShipTheme, LocalScreen: u.LocalScreen,
		Commands: u.Commands, Layouts: u.Layouts, CtxLevel: u.CtxLevel, EffectiveLevel: u.EffectiveLevel, Screen: u.Screen, Screens: u.Screens,
		CtxType: u.CtxType, CtxScope: u.CtxScope, CtxKey: u.CtxKey, CtxID: u.CtxID, CtxLayout: u.CtxLayout, CtxSurface: u.CtxSurface,
		LayoutBy: u.LayoutBy, LayoutByValue: u.LayoutByValue, LayoutFallback: u.LayoutFallback, CtxData: u.CtxData, CtxAmbient: u.CtxAmbient,
		Panes: u.Panes, Docs: u.Docs, Owners: map[string]any{}}
	if len(d.UI.Commands) == 0 {
		d.UI.Commands = nil // no verb offered, however the list was built
	}
	if len(d.UI.Layouts) == 0 {
		d.UI.Layouts = nil
	}
	d.UI.Screen.PackWanted = nil // the built-in client's pack bookkeeping, not an interpretation
	for _, e := range u.Stack2 {
		d.UI.Stack = append(d.UI.Stack, dumpEntry{Key: e.Key, Type: e.Type, Scope: e.Scope, ID: e.ID, Name: e.Name, Title: e.Title, Layout: e.Layout,
			Theme: e.Theme, EffectiveLayout: e.EffectiveLayout, Surface: e.Surface, Ctx: e.Ctx, Layouts: e.Layouts, Commands: e.Commands, Level: e.Level,
			Priority: e.Priority, Data: e.Data, Readonly: e.Readonly, Active: e.Active, AmbientOn: e.Ambient, Ambient: e.ContextEntryV2.Ambient})
	}
	for n, sc := range u.Scopes {
		if sc.Owner != nil {
			o := *sc.Owner
			o.Packs, o.Pack = nil, nil
			d.UI.Owners[n] = o
		} else {
			d.UI.Owners[n] = nil
		}
	}
	d.Env = dumpEnv{Nav: ce.Nav, Status: ce.Status, Tags: ce.Tags, Vars: ce.Vars, Title: ce.Title, Ship: ce.Ship, Header: ce.Header, Alert: ce.Alert,
		ScreenID: ce.ScreenID, Consent: ce.Consent, Theme: ce.Theme.Name, Layout: ce.Layout, AlertRecolour: ce.AlertRecolour, Notice: notice,
		NoAlert: ce.NoAlert, NoNav: ce.NoNav, Builtin: ce.Builtin, Expanded: ce.Expanded, ASCII: ce.ASCII, PulseDim: ce.PulseDim, TextRows: ce.TextRows,
		TextCols: ce.TextCols, PulseDepth: ce.PulseDepth, Mnemonics: ce.Mnemonics}
	d.Focus = dumpFocus{Active: st.Active, Focus: st.Focus, Order: st.Order, UI: st.UI}
	b, err := json.MarshalIndent(d, "", " ")
	if err != nil {
		return "dump: " + err.Error()
	}
	return string(b)
}

// CmcpModel is the interpreted state behind the foreground world's last drawn CMCP screen ("" when
// none was drawn): see cmcpModel. For the parity test.
func (c *Client) CmcpModel() string {
	out := make(chan string, 1)
	c.Do(func(*gtfparser.Interp) {
		c.checkLayoutDeps()
		c.Render()
		if s := c.fg; s != nil && s.cs != nil {
			out <- s.cs.model
			return
		}
		out <- ""
	})
	return <-out
}
