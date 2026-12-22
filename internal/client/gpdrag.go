// SPDX-License-Identifier: GPL-3.0-or-later

package client

// gpdrag.go: moving a GMCP+ widget between the zones of the screen with the mouse. A press on a
// widget's title and a drag takes it; the zone under the pointer is named in the hint bar; letting
// go puts the widget there (docked left, right, top or bottom, in the place the pointer is at, or
// floating where it was dropped). A press and release without moving is the click it always was
// (fold the widget). Esc during the drag puts nothing anywhere. Locked widgets are not taken.

import (
	"strings"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
)

// gpDragState is a widget being carried.
type gpDragState struct {
	s      *Session
	id     string
	k      gpcell.Control // the title that was pressed
	x0, y0 int
	moved  bool
	px, py int    // the pointer now
	w, h   int    // the box it had where it was taken
	noDock bool   // Ctrl or Alt: it floats where it is let go, whatever it is near
	zone   string // where it would land now
	text   string // for the hint bar
}

// gpDragTitle is the widget title under a point, when the screen can have its widgets moved.
func (c *Client) gpDragTitle(x, y int) (*Session, gpcell.Control, *gplus.PlacedWidget, bool) {
	if !c.gp.active || c.fg() == nil || c.fg().gpv == nil || c.gp.picker != nil || c.dtv != nil && c.dtv.zoom {
		return nil, gpcell.Control{}, nil, false
	}
	s, v := c.fg(), c.fg().gpv
	for _, k := range v.result.Controls {
		if k.Kind != "title" || !strings.HasPrefix(k.Action, "title:") || !inRect(k.Rect, x, y) {
			continue
		}
		id := strings.TrimPrefix(k.Action, "title:")
		for _, p := range c.gpModel(v).Widgets {
			if p.ID == id && !p.Locked {
				return s, k, p, true
			}
		}
	}
	return nil, gpcell.Control{}, nil, false
}

// gpZoneAt is the zone a drop at x, y means: the outer fifth of the output area on each side docks
// there, the rest floats.
func (c *Client) gpZoneAt(x, y int) string {
	w, h := c.ui.W, c.ui.OutRows()
	switch {
	case x < max(w/5, 6):
		return gplus.ZoneLeft
	case x >= w-max(w/5, 6):
		return gplus.ZoneRight
	case y < max(h/6, 3):
		return gplus.ZoneTop
	case y >= h-max(h/6, 3):
		return gplus.ZoneBottom
	}
	return gplus.ZoneFloat
}

// gpMouse takes a report for a widget drag: a press on a title, the motion, the release. It
// reports whether it used the report.
func (c *Client) gpMouse(b, x, y int, release bool) bool {
	motion := b&32 != 0
	if d := c.gpDrag; d != nil {
		if release {
			c.gpDragEnd(x, y)
			return true
		}
		if motion && b&3 == 0 {
			if abs(x-d.x0)+abs(y-d.y0) > 0 {
				d.moved = true
			}
			d.noDock, d.px, d.py = b&(8|16) != 0, x, y // Alt (8) or Ctrl (16)
			if d.moved {
				d.zone = c.gpZoneAt(x, y)
				if d.noDock {
					d.zone = gplus.ZoneFloat
				}
				d.text = "move " + d.id + " to: " + d.zone
				if d.noDock {
					d.text += " (no docking)"
				} else if d.zone != gplus.ZoneFloat {
					d.text += " (Ctrl: no docking)"
				}
				c.scheduleRender()
			}
			return true
		}
	}
	if release || motion || b&64 != 0 || b&3 != 0 {
		return false
	}
	s, k, p, ok := c.gpDragTitle(x, y)
	if !ok {
		return false
	}
	sz := s.gpv.result.Sizes[p.ID]
	c.gpDrag = &gpDragState{s: s, id: p.ID, k: k, x0: x, y0: y, w: sz[0], h: sz[1]}
	return true
}

// gpDragCancel is Esc during the drag.
func (c *Client) gpDragCancel() bool {
	if c.gpDrag == nil {
		return false
	}
	c.gpDrag = nil
	c.scheduleRender()
	return true
}

func (c *Client) gpDragEnd(x, y int) {
	d := c.gpDrag
	c.gpDrag = nil
	defer c.afterTask()
	if d == nil || d.s.gpv == nil {
		return
	}
	if !d.moved {
		c.gpActivate(d.s, d.k) // a click, as before
		return
	}
	v := d.s.gpv
	zone := c.gpZoneAt(x, y)
	if d.noDock {
		zone = gplus.ZoneFloat
	}
	fx, fy := float64(x), float64(y-1)
	index := -1
	if zone != gplus.ZoneFloat {
		// before the widgets of that zone whose titles the pointer is not past
		index = 0
		for _, p := range c.gpModel(v).Widgets {
			if p.Zone != zone || p.ID == d.id {
				continue
			}
			for _, k := range v.result.Controls {
				if k.Kind == "title" && k.Action == "title:"+p.ID && k.Rect.W > 0 {
					before := k.Rect.Y < y
					if zone == gplus.ZoneTop || zone == gplus.ZoneBottom {
						before = k.Rect.X < x
					}
					if before {
						index++
					}
				}
			}
		}
	}
	c.gpError(d.s, v.world.Move(d.id, zone, fx, fy, index))
	v.dirty = true
	c.scheduleRender()
}

// gpDragLabel is the widget being carried, as the chip that follows the pointer says it.
func (c *Client) gpDragLabel(d *gpDragState) string {
	if d.s != nil && d.s.gpv != nil {
		for _, p := range c.gpModel(d.s.gpv).Widgets {
			if p.ID == d.id {
				return p.Name
			}
		}
	}
	return d.id
}

// drawGpDragFeedback shows the carried widget as it goes: a chip with its name under the pointer, and
// a dashed outline of the zone (or of the float's box) where letting go would put it.
func (c *Client) drawGpDragFeedback(g *layout.Grid, over []bool) {
	d := c.gpDrag
	if d == nil || !d.moved {
		return
	}
	if d.zone == gplus.ZoneFloat {
		return // the widget itself is where it would land
	}
	w, h := g.W, g.H
	var r layout.Rect
	switch d.zone {
	case gplus.ZoneLeft:
		r = layout.Rect{W: max(w/5, 6), H: h}
	case gplus.ZoneRight:
		r = layout.Rect{X: w - max(w/5, 6), W: max(w/5, 6), H: h}
	case gplus.ZoneTop:
		r = layout.Rect{W: w, H: max(h/6, 3)}
	case gplus.ZoneBottom:
		r = layout.Rect{Y: h - max(h/6, 3), W: w, H: max(h/6, 3)}
	default:
		fw, fh := 30, 8
		if d.s != nil && d.s.gpv != nil {
			for _, p := range c.gpModel(d.s.gpv).Widgets {
				if p.ID == d.id {
					if p.W > 0 {
						fw = int(p.W)
					}
					if p.H > 0 {
						fh = int(p.H) + 2
					}
				}
			}
		}
		fw, fh = min(fw, w), min(fh, h)
		r = layout.Rect{X: min(max(d.px-d.k.Rect.W/2, 0), w-fw), Y: min(max(d.py, 0), h-fh), W: fw, H: fh}
	}
	put := func(x, y int, ch rune, a layout.Attr) {
		// the outline goes only where nothing is written: the widget in hand stays whole
		if x >= 0 && y >= 0 && x < w && y < h && !over[y*w+x] && (g.At(x, y).R == ' ' || g.At(x, y).R == 0) {
			g.Set(x, y, layout.Cell{R: ch, A: a})
			over[y*w+x] = true
		}
	}
	line := layout.Attr{FG: dtWarn, BG: dtBg, Bold: true}
	for x := r.X; x < r.X+r.W; x++ {
		put(x, r.Y, '┄', line)
		put(x, r.Y+r.H-1, '┄', line)
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		put(r.X, y, '┆', line)
		put(r.X+r.W-1, y, '┆', line)
	}

}

// gpCarry is where the widget being carried is drawn: the pointer holds it by the place it was taken,
// in the cells of the area the screen is drawn in. nil when nothing is carried (or not yet moved).
func (c *Client) gpCarry(s *Session, area layout.Rect) *gpcell.Carry {
	d := c.gpDrag
	if d == nil || !d.moved || d.s != s {
		return nil
	}
	// the float's frame is a cell around its title: the title stays under the pointer
	return &gpcell.Carry{ID: d.id, X: d.px - (d.x0 - d.k.Rect.X) - 1 - area.X, Y: d.py - 1 - area.Y, W: d.w, H: d.h}
}
