// SPDX-License-Identifier: GPL-3.0-or-later

package client

// layoutmenu.go: the menu under "Layout ▾" on the view switch: the arrangement's editor, what
// was taken off brought back, and the layout as it came.

import (
	"slices"
	"strings"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

// layoutChoices are the menu's lines: only what there is something to do for.
func (c *Client) layoutChoices(s *Session) []menuChoice {
	world := s.scriptWorld()
	w := s.gpv.world
	widgetsView := func() error {
		s.gpv.off, s.gpv.dirty = false, true
		var err error
		if m := c.gpModel(s.gpv); m.Presentation != gplus.Widgets && slices.Contains(m.Available, gplus.Widgets) {
			err = w.SetView(gplus.Widgets)
			s.gpv.dirty = true
		}
		c.Render()
		return err
	}
	out := []menuChoice{{label: "Edit snap regions", run: func() error {
		if err := widgetsView(); err != nil {
			return err
		}
		c.snapEditOpen()
		return nil
	}}}
	// the panels closed or hidden here, and the game's own that were taken off
	var shut []string
	if c.snap.world == world {
		for _, x := range c.snapHidden() {
			shut = append(shut, x.key)
		}
	}
	for _, k := range c.snapNow().Closed {
		if !slices.Contains(shut, k) {
			shut = append(shut, k)
		}
	}
	for k, p := range c.hostProfile().Panels {
		if p != nil && p.Hidden && !slices.Contains(shut, k) {
			shut = append(shut, k)
		}
	}
	var gone []string
	for _, x := range w.Catalogue() {
		if x.Default && !x.Chosen {
			gone = append(gone, x.ID)
		}
	}
	if len(shut)+len(gone) > 0 {
		out = append(out, menuChoice{label: "Restore hidden panels", run: func() error {
			for _, id := range gone {
				if err := w.Choose(id); err != nil {
					return err
				}
			}
			if err := widgetsView(); err != nil {
				return err
			}
			for _, k := range shut {
				if p := c.hostProfile().Panels[k]; p != nil {
					p.Hidden = false
				}
				c.snapDo("show", k)
			}
			c.saveWorldProfile()
			return nil
		}})
	}
	if r := c.pkgLayouts().Load(world); r != nil && r.Player {
		out = append(out, menuChoice{label: "Use the package's layout", run: func() error { return c.pkgLayouts().Use(world) }})
	}
	return append(out, menuChoice{label: "Reset layout", run: func() error {
		c.snap.undo = append(c.snap.undo, slices.Clone(c.hostProfile().Widgets))
		c.hostProfile().Widgets = nil
		for _, p := range c.hostProfile().Panels {
			if p != nil {
				p.Hidden = false
			}
		}
		c.saveWorldProfile()
		view := c.gpModel(s.gpv).Presentation
		if err := w.Reset(); err != nil {
			return err
		}
		s.gpv.dirty = true
		if c.gpModel(s.gpv).Presentation == view {
			return nil
		}
		return w.SetView(view) // the layout goes back, not the view being looked at
	}})
}

func (c *Client) gpOpenLayoutMenu(s *Session) {
	c.gp.picker = &gpPicker{s: s, layout: true}
	c.scheduleRender()
}

func (c *Client) layoutMenuDraw(p *gpPicker) {
	list := c.layoutChoices(p.s)
	p.sel = max(min(p.sel, len(list)-1), 0)
	wide := 0
	for _, x := range list {
		wide = max(wide, len([]rune(x.label))+4)
	}
	w := min(wide, c.ui.W)
	ax, ay := c.gpMenuAnchor(p.s)
	h := min(len(list)+2, max(c.ui.OutRows()-ay, 3))
	fill, pick := layout.Attr{}, layout.Attr{Reverse: true, Bold: true}
	if c.ui.Depth >= layout.Depth256 {
		fill, pick = gpcell.Chip(c.ui.Depth, gpcell.ChipIdle), gpcell.Chip(c.ui.Depth, gpcell.ChipOn)
		fill.Bold = false
	}
	c.mouseWant = true
	p.rows = p.rows[:0]
	g := c.menuBox(w, h, fill, func(y int) (string, layout.Attr) {
		p.rows = append(p.rows, y)
		text := " " + list[y].label
		text += strings.Repeat(" ", max(w-2-len([]rune(text)), 0))
		if y == p.sel {
			return text, pick
		}
		return text, fill
	})
	p.at = layout.Rect{X: max(min(ax, c.ui.W-w), 0), Y: ay, W: w, H: h}
	c.ui.Overlay = &ui.Overlay{X: p.at.X, Y: p.at.Y, Grid: g, CurX: 2, CurY: p.sel + 1}
}

// layoutMenuRun does the line chosen and closes the menu.
func (c *Client) layoutMenuRun(p *gpPicker) {
	list := c.layoutChoices(p.s)
	s := p.s
	c.gpClosePicker()
	if p.sel >= 0 && p.sel < len(list) {
		c.gpError(s, list[p.sel].run())
		s.gpv.dirty = true
		c.afterTask()
	}
}

func (c *Client) layoutMenuKey(p *gpPicker, raw string) {
	switch gpKeyNames[raw] {
	case "up":
		p.sel = max(p.sel-1, 0)
	case "down":
		p.sel++
	case "enter", "space":
		c.layoutMenuRun(p)
	case "esc", "left":
		c.gpClosePicker()
	}
	c.scheduleRender()
}

func (c *Client) layoutMenuMouse(p *gpPicker, b, x, y int) {
	motion := b&32 != 0
	if b&64 != 0 || !motion && b&3 != 0 {
		return
	}
	i := y - p.at.Y - 1
	switch {
	case inRect(p.at, x, y) && i >= 0 && i < len(p.rows):
		p.sel = i
		if !motion {
			c.layoutMenuRun(p)
		}
	case !motion:
		c.gpClosePicker()
		return
	}
	c.scheduleRender()
}
