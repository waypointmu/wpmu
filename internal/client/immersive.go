// SPDX-License-Identifier: GPL-3.0-or-later

package client

// immersive.go: the player's widgets that also show in Immersive View, docked in a column beside
// the game's screen or floating over it.

import (
	"strings"

	"github.com/waypointmu/waypointmu/widgetset"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
)

type immWidget struct {
	w    snapWidget
	dock bool
}

type immState struct {
	hits  []snapHit
	boxes []layout.Rect
}

// setImmersive keeps the choice for this world; a widget that is off is switched on.
func (c *Client) setImmersive(w widgetset.Status, mode string) error {
	set := c.userWidgets()
	if err := set.SetImmersive(c.jsWorld(), w.ID, mode); err != nil {
		return err
	}
	if mode != "" && !w.Enabled {
		_, err := set.On(c.jsWorld(), w.ID, false)
		return err
	}
	return nil
}

// immWidgets are the package windows of the widgets chosen for Immersive View.
func (c *Client) immWidgets() []immWidget {
	all := (pkgWidgets{}).widgets(c)
	if len(all) == 0 {
		return nil
	}
	var out []immWidget
	for _, s := range c.gpOwnWidgets() {
		if s.Immersive == "" || !s.Enabled {
			continue
		}
		for _, w := range all {
			if s.Package != "" && w.origin == s.Package || s.Script != "" && w.origin == "" && strings.EqualFold(w.title, s.Title()) {
				w.src = pkgWidgets{}
				out = append(out, immWidget{w, s.Immersive == widgetset.ImmersiveDock})
			}
		}
	}
	return out
}

// immRoom is the columns the docked ones take from the screen's area; none where the screen
// would be left too narrow, and they float instead.
func immRoom(list []immWidget, w int) int {
	for _, x := range list {
		if x.dock {
			if col := min(max(w/5, 30), 46); w-col >= 60 {
				return col
			}
			break
		}
	}
	return 0
}

// immDraw draws the widgets into the frame: the docked ones in the column right of area, the
// others over its bottom right corner.
func (c *Client) immDraw(list []immWidget, area layout.Rect, col int, g *layout.Grid, over []bool) {
	if len(list) == 0 {
		return
	}
	world := c.fg().scriptWorld()
	if m := c.fgWM(); m != nil {
		if w, h := c.ui.W, c.ui.OutRows(); c.mui.world != world || c.mui.headW != float64(w) || c.mui.headH != float64(h) {
			c.mui.world, c.mui.headW, c.mui.headH = world, float64(w), float64(h)
			m.AttachHead(c.jsHeadInfo())
		}
	}
	docked, floating := []snapWidget{}, []snapWidget{}
	for _, x := range list {
		if x.dock && col > 0 {
			docked = append(docked, x.w)
		} else {
			floating = append(floating, x.w)
		}
	}
	ascii := c.asciiOnly()
	box := func(w snapWidget, r layout.Rect) {
		if r.W < 12 || r.H < 4 || r.X < 0 || r.Y < 0 || r.X+r.W > g.W || r.Y+r.H > g.H {
			return
		}
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				g.Set(x, y, layout.Cell{R: ' '})
				if len(over) == g.W*g.H {
					over[y*g.W+x] = true
				}
			}
		}
		c.imm.hits = append(c.imm.hits, w.src.draw(c, w, r, false, g)...)
		drawPanelTitle(g, r, w.title, ascii, c.ui.Depth)
		c.imm.boxes = append(c.imm.boxes, r)
	}
	for i, w := range docked {
		h := area.H / len(docked)
		r := layout.Rect{X: area.X + area.W, Y: area.Y + i*h, W: col, H: h}
		if i == len(docked)-1 {
			r.H = area.H - i*h
		}
		box(w, r)
	}
	y := area.Y + area.H
	x := area.X + area.W
	for _, w := range floating {
		bw, bh := min(46, area.W/2), min(14, area.H/2)
		if y-bh < area.Y {
			y, x = area.Y+area.H, x-bw
		}
		y -= bh
		box(w, layout.Rect{X: x - bw, Y: y, W: bw, H: bh})
	}
}

// drawPanelTitle is a title bar with the name only.
func drawPanelTitle(g *layout.Grid, r layout.Rect, title string, ascii bool, depth layout.Depth) {
	a := gpcell.Chip(depth, gpcell.ChipFront)
	name := []rune(" " + gpcell.Clean(title) + " ")
	for x := range r.W {
		cl := layout.Cell{R: ' ', A: layout.Attr{Dim: true}}
		if ascii {
			cl.R = '-'
		} else {
			cl.R = '─'
		}
		if x < len(name) {
			cl = layout.Cell{R: name[x], A: a}
		}
		g.Set(r.X+x, r.Y, cl)
	}
}

// immMouse: a press on one of these widgets is the widget's, never the screen's under it.
func (c *Client) immMouse(b, x, y int) bool {
	if !c.gp.active || b&(3|32|64) != 0 {
		return false
	}
	inside := false
	for _, r := range c.imm.boxes {
		inside = inside || inRect(r, x, y)
	}
	if !inside {
		return false
	}
	for i := len(c.imm.hits) - 1; i >= 0; i-- {
		if h := c.imm.hits[i]; inRect(h.r, x, y) && h.click != nil {
			h.click()
			c.scheduleRender()
			break
		}
	}
	return true
}
