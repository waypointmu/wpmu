// SPDX-License-Identifier: GPL-3.0-or-later

package client

// gpview.go: what stays over widgets the client arranges itself. A GMCP+ game's view switch
// (gpcell.ViewBar) keeps its row above them, by mouse and by keyboard; and a widget that has no
// title bar shows it while pointed at or focused.

import (
	"maps"
	"strings"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/wm"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
)

// textOnly reports whether the world in front is in Text Only, where no widget shows, the
// game's or the player's own.
func (c *Client) textOnly() bool {
	s := c.fg()
	return s != nil && s.gpv != nil && len(s.gpv.world.Packages()) > 0 && c.gpModel(s.gpv).Presentation == gplus.TextOnly
}

// gpViewBar draws the switch for s, w cells wide.
func (c *Client) gpViewBar(s *Session, w int) gpcell.Result {
	v := s.gpv
	state := gpcell.NewState()
	state.Focus = c.snap.viewFocus
	return gpcell.ViewBar(c.gpModel(v), gpcell.Options{W: w, Depth: c.ui.Depth, ASCII: c.asciiOnly(), State: state,
		Focused: c.snap.viewFocus != "", Developer: c.gpDeveloper(), Widgets: len(v.world.Catalogue()) > 0})
}

// gpViewRow puts the switch (and a notice under it) in rows above a drawn arrangement.
func (c *Client) gpViewRow(g *layout.Grid, over []bool) (*layout.Grid, []bool) {
	bar := c.gpViewBar(c.fg(), g.W).Grid
	top := bar.H
	full, all := layout.NewGrid(g.W, g.H+top), make([]bool, g.W*(g.H+top))
	for x := range g.W {
		for y := range top {
			if x < bar.W {
				full.Set(x, y, bar.At(x, y))
			}
			all[y*g.W+x] = true
		}
		for y := range g.H {
			full.Set(x, y+top, g.At(x, y))
			all[(y+top)*g.W+x] = over[y*g.W+x]
		}
	}
	return full, all
}

// gpViewClick is a press on the switch's rows.
func (c *Client) gpViewClick(b, x, y int, release bool) bool {
	s := c.fg()
	if release || b&(3|32|64) != 0 || y < 0 || y >= c.snap.top || s == nil || s.gpv == nil {
		return false
	}
	c.snap.menu, c.snap.viewFocus = nil, ""
	for _, k := range c.gpViewBar(s, c.ui.W).Controls {
		if inRect(k.Rect, x, y) {
			c.gpActivate(s, k)
			c.afterTask()
			break
		}
	}
	return true
}

// gpViewKey is the keyboard on the switch while the client arranges the widgets: the screen's
// focus key on an empty input line goes there, arrows and Tab move, Enter chooses, Esc goes back.
func (c *Client) gpViewKey(s *Session, raw string) bool {
	if !c.snapDrawn() || c.snap.top == 0 || c.gp.picker != nil || c.snap.menu != nil {
		c.snap.viewFocus = ""
		return false
	}
	if gpKeyIs(raw, c.gpKeySetting("gmcpplus_key_screen", "F4")) {
		c.snap.viewFocus = ""
		c.gpScreenToggle(s)
		return true
	}
	list := c.gpViewBar(s, c.ui.W).Controls
	if len(list) == 0 {
		return false
	}
	if c.snap.viewFocus == "" {
		key := c.gpKeySetting("gmcpplus_key_focus", "Tab")
		if !gpKeyIs(raw, key) || strings.EqualFold(key, "tab") && (c.in.Input().Text() != "" || s.scr.Paused || c.snapFocused() != "") {
			return false
		}
		c.snap.viewFocus = list[0].ID
		c.scheduleRender()
		return true
	}
	i := max(gpIndex(list, c.snap.viewFocus), 0)
	defer c.scheduleRender()
	switch gpKeyNames[raw] {
	case "tab", "right":
		c.snap.viewFocus = list[(i+1)%len(list)].ID
	case "btab", "left":
		c.snap.viewFocus = list[(i+len(list)-1)%len(list)].ID
	case "enter", "space":
		c.snap.viewFocus = ""
		c.gpActivate(s, list[i])
	case "esc":
		c.snap.viewFocus = ""
	default:
		c.snap.viewFocus = ""
		return false
	}
	return true
}

// ---- title bars that show only when wanted ----

// windowUntitled is the engine's rule for a script's window (wm.Untitled).
func (c *Client) windowUntitled(m *wm.WM, spec wm.WindowSpec) bool {
	win, ok := m.WindowTree(spec.ID)
	if !ok {
		return wm.Untitled(spec.Chrome, nil)
	}
	t, ok := c.js.trees.Tree(win)
	if !ok {
		return wm.Untitled(spec.Chrome, nil)
	}
	return wm.Untitled(spec.Chrome, t.Root)
}

// snapLookID is what the arrangement calls a widget: the name the graphical client keeps too.
func (c *Client) snapLookID(a *snapArr, key string) string {
	byKey, _ := c.snapAliases()
	if _, ok := a.Look[key]; !ok {
		if id, ok := byKey[key]; ok {
			if _, ok := a.Look[id]; ok {
				return id
			}
		}
	}
	return key
}

// snapBare reports whether a widget has no title bar: the player's choice, else its own.
func (c *Client) snapBare(a *snapArr, key string) bool {
	if on, ok := a.Look[c.snapLookID(a, key)]["bare"].(bool); ok {
		return on
	}
	w, _ := c.snapWidget(key)
	return w.bare
}

// snapSetBare keeps the player's choice.
func (c *Client) snapSetBare(key string, bare bool) {
	a := c.snapNow()
	id := c.snapLookID(a, key)
	look := maps.Clone(a.Look)
	if look == nil {
		look = map[string]map[string]any{}
	}
	own := maps.Clone(look[id])
	if own == nil {
		own = map[string]any{}
	}
	own["bare"] = bare
	look[id], a.Look = own, look
	c.snapSave(a)
	c.afterTask()
}

// snapHasBare says whether any shown widget waits for the pointer to show its title bar.
func (c *Client) snapHasBare() bool {
	if !c.snapDrawn() {
		return false
	}
	a := c.snapNow()
	for _, s := range c.snap.shown {
		if len(s.tabs) == 1 && c.snapBare(a, s.active) {
			return true
		}
	}
	return false
}

// snapHover follows the pointer: x, y are in the arrangement's cells.
func (c *Client) snapHover(x, y int) {
	on := ""
	for _, s := range c.snap.shown { // the last drawn is on top
		if inRect(s.rect, x, y) {
			on = ""
			if y == s.rect.Y {
				on = s.active
			}
		}
	}
	lit := -1
	for i, h := range c.snap.hits {
		if inRect(h.r, x, y) {
			lit = i // the last is the innermost and the one on top
		}
	}
	moved := !c.snap.pointed || lit != c.snap.lit
	c.snap.px, c.snap.py, c.snap.lit, c.snap.pointed = x, y, lit, true
	if on != c.snap.hover || moved && c.snap.pills {
		c.snap.hover = on
		c.scheduleRender()
	}
}
