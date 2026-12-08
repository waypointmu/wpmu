// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

// The text where a screen places its textport (SPEC.3 3.2.13, rule 3, "auto"). The screen is laid
// out as designed with the textport in its flow: the text keeps at least the player's size
// (ctx.textH rows, ctx.textW columns), the other parts give way and each scrolls to what has the
// keyboard when it is shorter than its content. No part that holds the textport is ever scrolled.

import (
	"slices"
	"strconv"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/wpmu/internal/layout"
)

const (
	partRows = 3  // what a part of the screen keeps beside the text, in rows
	partCols = 12 // and in columns
)

// holds reports whether a node is the textport or has it inside.
func holds(n *gplus.Node, depth int) bool {
	if n == nil || depth > maxDepth {
		return false
	}
	if n.Widget == "textport" {
		return true
	}
	kids := n.Children
	if n.Slot != nil {
		kids = n.Slot.Nodes
	}
	return slices.ContainsFunc(kids, func(k *gplus.Node) bool { return holds(k, depth+1) })
}

func holdsAny(list []*gplus.Node) bool {
	return slices.ContainsFunc(list, func(k *gplus.Node) bool { return holds(k, 0) })
}

// boxed is a grid that holds the textport as rows of boxes, so that its rows share the height as
// a column does and the textport's column keeps its width.
func (r *renderer) boxed(n *gplus.Node, w int, c ctx) *gplus.Node {
	if n.Widget != "grid" || c.textH <= 0 || !holds(n, 0) {
		return n
	}
	cols := gridColumns(n, w)
	if (w-(cols-1))/cols < c.textW {
		cols = 1
	}
	out := &gplus.Node{ID: n.ID, Widget: "vbox", Props: n.Props}
	for i := 0; i < len(n.Children); i += cols {
		row := n.Children[i:min(i+cols, len(n.Children))]
		if len(row) == 1 {
			out.Children = append(out.Children, row[0])
			continue
		}
		out.Children = append(out.Children, &gplus.Node{ID: n.ID + "/row" + strconv.Itoa(i), Widget: "hbox", Children: row})
	}
	return out
}

// boxColumns are the widths of an hbox's children, the one with the textport at least as wide
// as the player's text; nil when they are to be stacked.
func (r *renderer) boxColumns(n *gplus.Node, w int, c ctx) []int {
	narrowest := c.minCol
	if c.painted && flow2(n) {
		narrowest = 1 // buttons stand side by side however narrow
	}
	out := columns(n, w, narrowest)
	if out == nil || c.textH <= 0 {
		return out
	}
	t := slices.IndexFunc(n.Children, func(k *gplus.Node) bool { return holds(k, 0) })
	if t < 0 {
		return out
	}
	for out[t] < c.textW {
		wide := -1
		for i, v := range out {
			if i != t && v > partCols && (wide < 0 || v > out[wide]) {
				wide = i
			}
		}
		if wide < 0 {
			return nil
		}
		out[wide]--
		out[t]++
	}
	return out
}

// floor is the least rows a node can be given beside the text.
func (r *renderer) floor(n *gplus.Node, w int, c ctx) int {
	if n == nil || c.depth > maxDepth {
		return 0
	}
	key := keyOfMeasure(n, w, c, true)
	if m, ok := r.measures[key]; ok {
		return m.nat
	}
	if r.spent() {
		return 1
	}
	rows := r.floorNode(n, w, c)
	r.remember(key, measured{rows, rows})
	return rows
}

func (r *renderer) floorNode(n *gplus.Node, w int, c ctx) int {
	if !holds(n, 0) {
		_, least := r.measure(n, w, c)
		switch n.Widget {
		case "vbox", "hbox", "grid", "stack", "slot", "list", "table", "log":
			return min(least, partRows)
		}
		return least
	}
	c.depth++
	c.across = false
	n = r.boxed(n, w, c)
	title := 0
	if propText(n, "title") != "" {
		title = 1
	}
	rows := 0
	switch n.Widget {
	case "textport":
		return c.textH + title
	case "hbox":
		cols := r.boxColumns(n, w, c)
		if cols == nil {
			return title + r.floorColumn(n.Children, w, 0, c)
		}
		for i, k := range n.Children {
			c.across = true
			rows = max(rows, r.floor(k, cols[i], c))
		}
	case "stack":
		for _, k := range n.Children {
			rows = max(rows, r.floor(k, w, c))
		}
	case "slot":
		if n.Slot != nil {
			rows = r.floorColumn(n.Slot.Nodes, w, 0, c)
		}
	default:
		rows = r.floorColumn(n.Children, w, max(cells(n, "gap", 16), 0), c)
	}
	return rows + title
}

// floorColumn is the floor of a column that holds the textport: the parts before and after it
// need no more than partRows each, however many they are.
func (r *renderer) floorColumn(kids []*gplus.Node, w, gap int, c ctx) int {
	total, run, shown := 0, 0, 0
	end := func() {
		if run > 0 {
			total, shown, run = total+min(run, partRows), shown+1, 0
		}
	}
	for _, k := range kids {
		if holds(k, 0) {
			end()
			total, shown = total+r.floor(k, w, c), shown+1
			continue
		}
		run += r.floor(k, w, c)
	}
	end()
	return total + gap*max(shown-1, 0)
}

// share gives h rows to a column that holds the textport: what has no weight takes what it asks
// for, the rest is shared by weight, nothing below its floor. When even the floors do not fit,
// the parts around the text are first grouped into one scrolling part on each side.
func (r *renderer) share(kids []*gplus.Node, w, h, gap int, c ctx) ([]*gplus.Node, []int) {
	floors := 0
	for _, k := range kids {
		floors += r.floor(k, w, c)
	}
	if floors+gap*max(len(kids)-1, 0) > h {
		var grouped, run []*gplus.Node
		end := func() {
			if len(run) > 1 {
				grouped = append(grouped, &gplus.Node{ID: run[0].ID + "/run", Widget: "vbox", Children: run})
			} else {
				grouped = append(grouped, run...)
			}
			run = nil
		}
		for _, k := range kids {
			if holds(k, 0) {
				end()
				grouped = append(grouped, k)
				continue
			}
			run = append(run, k)
		}
		end()
		kids = grouped
	}
	n := len(kids)
	out, low, wt := make([]int, n), make([]int, n), make([]float64, n)
	free := h
	shown := 0
	for i, k := range kids {
		nat, _ := r.measure(k, w, c)
		low[i] = r.floor(k, w, c)
		sized := cells(k, "size", 16) >= 0
		switch {
		case weight(k) > 0 && !sized:
			wt[i] = weight(k)
		case !sized && (grows(k) || holds(k, 0)):
			wt[i] = 1
		default:
			out[i] = max(nat, low[i])
		}
		if wt[i] > 0 || out[i] > 0 {
			shown++
		}
		free -= out[i]
	}
	free -= gap * max(shown-1, 0)
	// the weighted: whoever's share is under its floor gets the floor, the others share again
	set := make([]bool, n)
	for {
		total := 0.0
		for i := range kids {
			if wt[i] > 0 && !set[i] {
				total += wt[i]
			}
		}
		short := false
		for i := range kids {
			if wt[i] > 0 && !set[i] && float64(max(free, 0))*wt[i]/total < float64(low[i]) {
				out[i], set[i], short = low[i], true, true
				free -= low[i]
				break
			}
		}
		if short {
			continue
		}
		left, last := max(free, 0), -1
		for i := range kids {
			if wt[i] > 0 && !set[i] {
				out[i] = int(float64(max(free, 0)) * wt[i] / total)
				left, last = left-out[i], i
			}
		}
		if last >= 0 {
			out[last] += left
			free = 0
		}
		break
	}
	// too much without weight: the tallest of them give way, to their floors
	for free < 0 {
		tall := -1
		for i := range kids {
			if out[i] > low[i] && (tall < 0 || out[i]-low[i] > out[tall]-low[tall]) {
				tall = i
			}
		}
		if tall < 0 {
			break
		}
		out[tall]--
		free++
	}
	return kids, out
}

// raise gives a column that holds a raised text its floors, and the text's holder the rest.
func (r *renderer) raise(kids []*gplus.Node, w, h, gap int, c ctx) ([]*gplus.Node, []int) {
	kids, out := r.share(kids, w, h, gap, c)
	t := slices.IndexFunc(kids, func(k *gplus.Node) bool { return holds(k, 0) })
	free := h - gap*max(len(kids)-1, 0)
	for i, k := range kids {
		if i != t {
			out[i] = min(out[i], r.floor(k, w, c))
			free -= out[i]
		}
	}
	out[t] = max(free, 0)
	return kids, out
}

// part draws a node; beside the text, one shorter than its content scrolls. A row of columns
// does not scroll as a whole: each of its columns does.
func (r *renderer) part(cv *canvas, n *gplus.Node, at layout.Rect, c ctx) {
	row := n.Widget == "hbox" && !flow(n.Children) && columns(n, at.W, c.minCol) != nil
	if c.textH > 0 && !c.scrolled && !row && at.W > 0 && at.H > 0 && !holds(n, 0) {
		if _, least := r.measure(n, at.W, c); least > at.H {
			inner := c
			inner.scrolled = true
			r.viewport(cv, "n:"+c.scope+n.ID, at, least, c.s.base, func(v *canvas) {
				r.node(v, n, layout.Rect{W: at.W, H: v.g.H}, inner)
			})
			return
		}
	}
	r.node(cv, n, at, c)
}

// placed draws the screens in area with the text where the textport is. ok is false when no
// screen places one, or the area is too small to honour it; nothing is drawn then.
func (r *renderer) placed(cv *canvas, area layout.Rect) (layout.Rect, bool) {
	screens := r.m.Screens
	var kids []*gplus.Node
	c := r.screenCtx(screens[0])
	if len(screens) == 1 {
		kids = screens[0].Nodes
		if why := screens[0].Unavailable; why != "" {
			c.reason = why
		}
	} else {
		for i, s := range screens {
			kids = append(kids, &gplus.Node{ID: "screen" + strconv.Itoa(i), Widget: "slot", Slot: s})
		}
	}
	if !holdsAny(kids) {
		return layout.Rect{}, false
	}
	said := 0
	if c.reason != "" {
		said = 1
	}
	var text layout.Rect
	c.text, c.textW = &text, min(r.needW, area.W)
	c.textH = min(r.needH, area.H)
	room := area.H - said
	if r.floorColumn(kids, area.W, 0, c) > room {
		return layout.Rect{}, false
	}
	if r.o.Raised {
		// as high as the other parts' floors leave it, and they keep no more than those
		around := r.floorColumn(kids, area.W, 0, c) - c.textH
		c.textH, c.raised = max(c.textH, min(area.H*raisedShare/100, room-around)), true
	}
	src := newCanvas(area.W, area.H, r.o.ASCII, c.s.base)
	if said > 0 {
		src.text(0, 0, area.W, "("+c.reason+")", c.s.dim)
	}
	r.column(src, kids, layout.Rect{Y: said, W: area.W, H: room}, 0, c)
	if text.H < c.textH || text.W < c.textW {
		return layout.Rect{}, false
	}
	cv.blit(src, area, 0)
	text.X, text.Y = text.X+area.X, text.Y+area.Y
	return text, true
}
