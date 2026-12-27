// SPDX-License-Identifier: GPL-3.0-or-later

package client

// widgetmenu.go: the menu under "Widgets ▾": what is on here, switched in place, with each
// widget's other choices in a menu beside its row.

import (
	"slices"
	"strings"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/widgetset"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

type gpPicker struct {
	s      *Session
	layout bool   // the menu under "Layout ▾" (layoutmenu.go), not the widgets'
	sel    int    // the game's entries, then the player's own
	typed  string // the start of a key being typed
	off    int
	at     layout.Rect // where it was drawn
	rows   []int       // the entry on each row inside it, -1 for none
	sub    bool        // the choices of the selected entry are open
	pick   int         // the choice selected in them
	subAt  layout.Rect
}

// menuChoice is one line of the menu beside a row.
type menuChoice struct {
	label string
	on    bool
	run   func() error
}

// gpMenuLists is what the menu lists. Beside a game's own screen only the player's widgets are
// switched: the screen lays its own out.
func (c *Client) gpMenuLists(s *Session) (game []gplus.WidgetInfo, own []widgetset.Status) {
	if m := c.gpModel(s.gpv); m.Presentation != gplus.Immersive || len(m.Screens) == 0 {
		game = s.gpv.world.Catalogue()
	}
	return game, c.gpOwnWidgets()
}

// gpMenuChoices are the other choices of the selected entry.
func (c *Client) gpMenuChoices(p *gpPicker, game []gplus.WidgetInfo, own []widgetset.Status) []menuChoice {
	w := p.s.gpv.world
	var out []menuChoice
	if p.sel >= len(game) {
		if p.sel-len(game) >= len(own) {
			return nil
		}
		o := own[p.sel-len(game)]
		for _, m := range []struct{ mode, label string }{{widgetset.ImmersiveDock, "docked"}, {widgetset.ImmersiveFloat, "floating"}} {
			on := o.Immersive == m.mode
			out = append(out, menuChoice{"Also in Immersive View, " + m.label, on, func() error {
				if on {
					return c.setImmersive(o, "")
				}
				return c.setImmersive(o, m.mode)
			}})
		}
		return out
	}
	x := game[p.sel]
	if !x.Chosen {
		return nil
	}
	out = append(out, menuChoice{"Pinned", x.Pinned, func() error { return w.Pin(x.ID, !x.Pinned) }})
	for _, z := range gpZones {
		out = append(out, menuChoice{"Zone " + z, x.Zone == z, func() error { return w.Move(x.ID, z, 0, 0, -1) }})
	}
	if len(x.Styles) > 1 {
		for _, st := range x.Styles {
			out = append(out, menuChoice{"Style " + st.ID, x.Style == st.ID, func() error { return w.SetStyle(x.ID, st.ID) }})
		}
	}
	return out
}

// gpMenuAnchor is the cell under the button the menu hangs from.
func (c *Client) gpMenuAnchor(s *Session) (x, y int) {
	var lists [][]gpcell.Control
	if c.gpArranged(s) {
		lists = append(lists, c.gpViewBar(s, c.ui.W).Controls)
	}
	lists = append(lists, s.gpv.result.Controls)
	ids := []string{"bar:picker", "bar:widgets"}
	if c.gp.picker != nil && c.gp.picker.layout {
		ids = []string{"bar:layout"}
	}
	for _, id := range ids {
		for _, list := range lists {
			for _, k := range list {
				if k.ID == id && k.Rect.W > 0 {
					return k.Rect.X, k.Rect.Y + 1
				}
			}
		}
	}
	return c.ui.W / 3, 1
}

// menuBox draws a bordered list into a grid of its own; line gives each row's text and look.
func (c *Client) menuBox(w, h int, fill layout.Attr, line func(row int) (string, layout.Attr)) *layout.Grid {
	g := layout.NewGrid(w, h)
	hl, vl, tl, tr, bl, br := '─', '│', '╭', '╮', '╰', '╯'
	if c.asciiOnly() {
		hl, vl, tl, tr, bl, br = '-', '|', '+', '+', '+', '+'
	}
	for y := range h {
		text, a := "", fill
		if y > 0 && y < h-1 {
			text, a = line(y - 1)
		}
		cells := ui.PlainCells(gpcell.Clean(text), a)
		for x := range w {
			cl := layout.Cell{R: ' ', A: a}
			switch {
			case y == 0 || y == h-1:
				cl = layout.Cell{R: hl, A: fill}
				switch {
				case x == 0 && y == 0:
					cl.R = tl
				case x == 0:
					cl.R = bl
				case x == w-1 && y == 0:
					cl.R = tr
				case x == w-1:
					cl.R = br
				}
			case x == 0 || x == w-1:
				cl = layout.Cell{R: vl, A: fill}
			case x-1 < len(cells):
				cl = cells[x-1]
			}
			g.Set(x, y, cl)
		}
	}
	return g
}

// gpDrawPicker puts the open menu over the screen.
func (c *Client) gpDrawPicker() {
	p := c.gp.picker
	if p == nil || p.s != c.fg() || p.s.gpv == nil {
		return
	}
	if p.layout {
		c.layoutMenuDraw(p)
		return
	}
	game, own := c.gpMenuLists(p.s)
	n := len(game) + len(own)
	if n == 0 {
		c.gpClosePicker()
		return
	}
	p.sel = max(min(p.sel, n-1), 0)
	ascii := c.asciiOnly()
	more := "›"
	if ascii {
		more = ">"
	}
	var keys map[string]string
	if c.gpKeysShown() {
		keys = c.gpWidgetKeys(p.s)
	}
	type row struct {
		text, key string
		more      bool
		item      int
	}
	var list []row
	at := 0
	add := func(on bool, name, key string, hasMore bool, i int) {
		if i == p.sel {
			at = len(list)
		}
		list = append(list, row{" " + gpcell.CheckMark(on, ascii) + " " + name, strings.ToUpper(key), hasMore, i})
	}
	for i, x := range game {
		add(x.Chosen, x.Name, keys[x.ID], x.Chosen, i)
	}
	if len(game) > 0 && len(own) > 0 {
		list = append(list, row{item: -1})
	}
	for i, x := range own {
		add(x.Enabled && len(c.gpOwnClosed(x)) == 0, x.Title(), "", true, len(game)+i)
	}
	wide := 16
	for _, r := range list {
		wide = max(wide, len([]rune(r.text))+len([]rune(r.key))+6)
	}
	w := min(wide, c.ui.W)
	ax, ay := c.gpMenuAnchor(p.s)
	h := min(len(list)+2, max(c.ui.OutRows()-ay, 3))
	rows := h - 2
	p.off = max(min(p.off, at, len(list)-rows), 0, min(at-rows+1, len(list)-rows))
	fill, pick := layout.Attr{}, layout.Attr{Reverse: true, Bold: true}
	if c.ui.Depth >= layout.Depth256 {
		fill, pick = gpcell.Chip(c.ui.Depth, gpcell.ChipIdle), gpcell.Chip(c.ui.Depth, gpcell.ChipOn)
		fill.Bold = false
	}
	c.mouseWant = true
	p.rows = p.rows[:0]
	cur := 1
	g := c.menuBox(w, h, fill, func(y int) (string, layout.Attr) {
		r := list[p.off+y]
		p.rows = append(p.rows, r.item)
		if r.item < 0 {
			line := "─"
			if ascii {
				line = "-"
			}
			return strings.Repeat(line, w-2), fill
		}
		end := r.key
		if r.more {
			end += " " + more + " "
		}
		text := r.text + strings.Repeat(" ", max(w-2-len([]rune(r.text))-len([]rune(end)), 0)) + end
		if r.item == p.sel {
			cur = y + 1
			return text, pick
		}
		return text, fill
	})
	p.at = layout.Rect{X: max(min(ax, c.ui.W-w), 0), Y: ay, W: w, H: h}
	c.ui.Overlay = &ui.Overlay{X: p.at.X, Y: p.at.Y, Grid: g, CurX: 2, CurY: cur}
	p.subAt = layout.Rect{}
	if !p.sub {
		return
	}
	choices := c.gpMenuChoices(p, game, own)
	if len(choices) == 0 {
		p.sub = false
		return
	}
	p.pick = max(min(p.pick, len(choices)-1), 0)
	sw := 0
	for _, ch := range choices {
		sw = max(sw, len([]rune(ch.label))+7)
	}
	sw = min(sw, c.ui.W)
	sh := min(len(choices)+2, c.ui.OutRows())
	sx := p.at.X + p.at.W
	if sx+sw > c.ui.W {
		sx = max(p.at.X-sw, 0)
	}
	sy := max(min(p.at.Y+cur-1, c.ui.OutRows()-sh), 0)
	sg := c.menuBox(sw, sh, fill, func(y int) (string, layout.Attr) {
		ch := choices[y]
		text := " " + gpcell.CheckMark(ch.on, ascii) + " " + ch.label
		text += strings.Repeat(" ", max(sw-2-len([]rune(text)), 0))
		if y == p.pick {
			return text, pick
		}
		return text, fill
	})
	p.subAt = layout.Rect{X: sx, Y: sy, W: sw, H: sh}
	// one overlay holds both menus, the cells between them left as they are
	box := layout.Rect{X: min(p.at.X, sx), Y: min(p.at.Y, sy)}
	box.W = max(p.at.X+p.at.W, sx+sw) - box.X
	box.H = max(p.at.Y+p.at.H, sy+sh) - box.Y
	all := layout.NewGrid(box.W, box.H)
	for y := range box.H {
		for x := range box.W {
			cx, cy := box.X+x, box.Y+y
			switch {
			case inRect(p.subAt, cx, cy):
				all.Set(x, y, sg.At(cx-sx, cy-sy))
			case inRect(p.at, cx, cy):
				all.Set(x, y, g.At(cx-p.at.X, cy-p.at.Y))
			case c.ui.Surf != nil && c.ui.Surf.Grid != nil && cx < c.ui.Surf.Grid.W && cy < c.ui.Surf.Grid.H:
				all.Set(x, y, c.ui.Surf.Grid.At(cx, cy))
			}
		}
	}
	c.ui.Overlay = &ui.Overlay{X: box.X, Y: box.Y, Grid: all, CurX: sx - box.X + 2, CurY: sy - box.Y + 1 + p.pick}
}

// gpPickerMouse: pointing selects, a click switches or opens the choices, a click outside closes.
func (c *Client) gpPickerMouse(b, x, y int) {
	p := c.gp.picker
	if p.layout {
		c.layoutMenuMouse(p, b, x, y)
		return
	}
	motion := b&32 != 0
	switch {
	case b&64 != 0:
		p.sel, p.sub = max(p.sel+b&3*2-1, 0), false
	case !motion && b&3 != 0:
		return
	case p.sub && inRect(p.subAt, x, y):
		if i := y - p.subAt.Y - 1; i >= 0 && i < p.subAt.H-2 {
			p.pick = i
			if !motion {
				c.gpPickerKeys(" ")
			}
		}
	case inRect(p.at, x, y):
		i := y - p.at.Y - 1
		if i < 0 || i >= len(p.rows) || p.rows[i] < 0 {
			return
		}
		if p.sel != p.rows[i] {
			p.sel, p.sub = p.rows[i], false
		}
		if motion {
			break
		}
		if x >= p.at.X+p.at.W-4 { // the "›" at the end of the row
			p.sub, p.pick = !p.sub, 0
			break
		}
		p.sub = false
		c.gpPickerKeys(" ")
	default:
		if !motion {
			c.gpClosePicker()
		}
		return
	}
	c.scheduleRender()
}

// gpPickerKeys takes every key while the menu is open.
func (c *Client) gpPickerKeys(raw string) bool {
	p := c.gp.picker
	if p == nil {
		return false
	}
	if p.s != c.fg() || p.s.gpv == nil {
		c.gpClosePicker()
		return false
	}
	if p.layout {
		c.layoutMenuKey(p, raw)
		return true
	}
	s, w := p.s, p.s.gpv.world
	game, own := c.gpMenuLists(s)
	n := len(game) + len(own)
	if n == 0 {
		c.gpClosePicker()
		return true
	}
	p.sel = max(min(p.sel, n-1), 0)
	var x gplus.WidgetInfo // the game's entry under the cursor, none on the player's own
	if p.sel < len(game) {
		x = game[p.sel]
	}
	var err error
	name := gpKeyNames[raw]
	switch {
	case p.sub:
		choices := c.gpMenuChoices(p, game, own)
		switch {
		case name == "esc" || name == "left" || len(choices) == 0:
			p.sub = false
		case name == "up":
			p.pick = max(p.pick-1, 0)
		case name == "down":
			p.pick = min(p.pick+1, len(choices)-1)
		case name == "space" || name == "enter" || raw == " ":
			err = choices[min(p.pick, len(choices)-1)].run()
		}
	case c.gpPickerJump(p, game, raw):
	case name == "esc" || name == "enter" || raw == "q" || raw == "\x07":
		c.gpClosePicker()
		return true
	case name == "up":
		p.sel = max(p.sel-1, 0)
	case name == "down":
		p.sel = min(p.sel+1, n-1)
	case name == "right":
		p.sub, p.pick = len(c.gpMenuChoices(p, game, own)) > 0, 0
	case raw == "v":
		m := w.Model()
		err = w.SetView(nextOf(m.Available, m.Presentation))
	case (name == "space" || raw == " ") && p.sel >= len(game):
		err = c.gpOwnSwitch(own[p.sel-len(game)])
	case p.sel >= len(game): // the rest is about a game's widget
	case name == "space" || raw == " ":
		if x.Chosen {
			err = c.gpRemove(s, x.ID, false)
		} else {
			err = w.Choose(x.ID)
		}
	case raw == "s":
		var ids []string
		for _, st := range x.Styles {
			ids = append(ids, st.ID)
		}
		if len(ids) > 0 && slices.Contains(ids, x.Style) {
			err = w.SetStyle(x.ID, nextOf(ids, x.Style))
		}
	case raw == "p":
		err = w.Pin(x.ID, !x.Pinned)
	}
	c.gpError(s, err)
	s.gpv.dirty = true
	c.scheduleRender()
	return true
}
