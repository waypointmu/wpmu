// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/waypointmu/waypointmu/front/tui"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/waypointmu/ui"
	"github.com/waypointmu/waypointmu/ui/wm"
	"github.com/waypointmu/wpmu/internal/layout"
)

// wmel.go: the native window model (waypointmu docs/design/16 4.9, P1) in the terminal. Scripts'
// wpmu.ui.el elements live in each world's window manager (Lua through lua.Runtime.SetWM, JS
// through its Options.WM); their windows ("el:<name>", and "elmain:<owner>" for an owner's
// main-area elements) are drawn with the Mudlet windows (mudletui.go). A floating element window
// gets the chrome its WindowSpec.Chrome asks for (title and edges, edges only, title only, none),
// and is moved and resized with the mouse through the window manager's own hit-testing
// (WM.HitTest, WM.BeginDrag), which honours Movable and Resizable. Saved element layouts
// (saveLayout/loadLayout) persist in ~/.wpmu/ui-layouts/<world>/ (wm.Options.Layouts).

// isElementWindow reports whether a window id is one of the element registry's.
func isElementWindow(id string) bool {
	return strings.HasPrefix(id, "el:") || strings.HasPrefix(id, "elmain:")
}

// hasElementWindows reports whether a window manager holds any element window (the engine sees
// every owner's windows).
func hasElementWindows(m *wm.WM) bool {
	for _, win := range m.Windows("") {
		if isElementWindow(win.Spec.ID) {
			return true
		}
	}
	return false
}

// isScriptWindow reports whether a window is one a package or script opened itself
// (wpmu.ui._raw.wm.window: cairn, api.panel), not an element's or the Mudlet layer's.
func isScriptWindow(id string, owner ui.Owner) bool {
	k := wm.KindOf(owner)
	return id != wm.ConsoleID && !isElementWindow(id) && (k == wm.Game || k == wm.Extension)
}

func hasScriptWindows(m *wm.WM) bool {
	for _, win := range m.Windows("") {
		if isScriptWindow(win.Spec.ID, win.Owner) {
			return true
		}
	}
	return false
}

// layoutStore keeps owners' saved element layouts of one world as files.
type layoutStore struct {
	dir string
	at  func() string // when set, the folder now (the world may be renamed while its window manager lives)
}

// liveLayoutStore is the store of the world a window manager has, following its renames.
func (c *Client) liveLayoutStore(name *wmName) layoutStore {
	return layoutStore{at: func() string { return c.layoutStore(name.s).dir }}
}

func (s layoutStore) root() string {
	if s.at != nil {
		return s.at()
	}
	return s.dir
}

func (c *Client) layoutStore(world string) layoutStore {
	return layoutStore{dir: filepath.Join(wpmuHome(c.cfg.HomeDir), "ui-layouts", mpkg.SafeWorld(nzWorld(world)))}
}

func nzWorld(w string) string {
	if w == "" {
		return "_global"
	}
	return w
}

func (s layoutStore) path(owner ui.Owner, name string) string {
	return filepath.Join(s.root(), url.PathEscape(string(owner)), url.PathEscape(name)+".json")
}

// LoadLayout implements wm.LayoutStore.
func (s layoutStore) LoadLayout(owner ui.Owner, name string) ([]byte, bool, error) {
	b, err := os.ReadFile(s.path(owner, name))
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return b, true, nil
}

// SaveLayout implements wm.LayoutStore.
func (s layoutStore) SaveLayout(owner ui.Owner, name string, data []byte) error {
	p := s.path(owner, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

var _ wm.LayoutStore = layoutStore{}

// drawElementChrome draws a floating element window's chrome over its box: edges unless Chrome
// says "title" or "none", the title on the top row unless it says "border" or "none". The window
// manager's hit zones (title row, edges, corners) are the same cells.
func drawElementChrome(g *layout.Grid, over []bool, p wm.Placement, title string) {
	if !isElementWindow(p.Window) || p.Hidden || (p.Surface != wm.Float && p.Surface != wm.Overlay) {
		return
	}
	chrome := p.Spec.Chrome
	if chrome == "none" {
		return
	}
	b := rectOf(p.Box)
	if b.W < 2 || b.H < 2 {
		return
	}
	at := layout.Attr{Dim: true}
	set := func(x, y int, r rune, a layout.Attr) {
		if x < 0 || y < 0 || x >= g.W || y >= g.H {
			return
		}
		g.Set(x, y, layout.Cell{R: r, A: a})
		over[y*g.W+x] = true
	}
	x1, y1 := b.X+b.W-1, b.Y+b.H-1
	if chrome == "" || chrome == "border" {
		for x := b.X + 1; x < x1; x++ {
			set(x, b.Y, '─', at)
			set(x, y1, '─', at)
		}
		for y := b.Y + 1; y < y1; y++ {
			set(b.X, y, '│', at)
			set(x1, y, '│', at)
		}
		set(b.X, b.Y, '┌', at)
		set(x1, b.Y, '┐', at)
		set(b.X, y1, '└', at)
		set(x1, y1, '┘', at)
	}
	if (chrome == "" || chrome == "title") && title != "" {
		x := b.X + 1
		if chrome == "title" {
			x = b.X
			for i := b.X; i <= x1; i++ {
				set(i, b.Y, ' ', layout.Attr{Reverse: true})
			}
		}
		ta := layout.Attr{Bold: true, Reverse: chrome == "title"}
		for _, r := range " " + title + " " {
			if x >= x1 {
				break
			}
			if tui.RuneWidth(r) == 0 {
				continue // a title never carries controls to the terminal
			}
			set(x, b.Y, r, ta)
			x++
		}
	}
}

// elDragState is a drag of an element window in progress (the window manager's Drag).
type elDragState struct {
	d *wm.Drag
}

// elMouse moves or resizes a script's element window: a press on its title row or edges starts
// the window manager's drag, motion follows it, the release ends it. It reports whether it used
// the report.
func (c *Client) elMouse(b, x, y int, release bool) bool {
	motion := b&32 != 0
	fx, fy := float64(x)+0.5, float64(y)+0.5
	if e := c.mui.eld; e != nil {
		if release {
			_, _ = e.d.Move(fx, fy)
			_ = e.d.End()
			c.mui.eld = nil
			c.scheduleRender()
			return true
		}
		if motion {
			_, _ = e.d.Move(fx, fy)
			c.scheduleRender()
			return true
		}
	}
	if release || motion || b&64 != 0 || b&3 != 0 || c.js == nil || c.fg() == nil {
		return false
	}
	m := c.js.wms[c.fg().scriptWorld()]
	if m == nil {
		return false
	}
	hits, err := m.HitTest(tuiHead, fx, fy)
	if err != nil || len(hits) == 0 || !isElementWindow(hits[0].Window) || hits[0].Zone == wm.ZoneBody {
		return false
	}
	d, err := m.BeginDrag(tuiHead, fx, fy)
	if err != nil {
		return false
	}
	c.mui.eld = &elDragState{d: d}
	return true
}

// elDragCancel puts a dragged element window back (Esc).
func (c *Client) elDragCancel() bool {
	if c.mui.eld == nil {
		return false
	}
	c.mui.eld.d.Cancel()
	c.mui.eld = nil
	c.scheduleRender()
	return true
}
