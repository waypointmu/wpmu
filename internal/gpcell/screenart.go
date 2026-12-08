// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

// A screen on its drawing: the drawing fills the room, each anchored part sits in the cells its
// anchor covers (scrolling when it is shorter than its content), a slot draws the other screen
// with that screen's own drawing, and parts with no anchor have rows of their own below.

import (
	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/mudart"
	"github.com/waypointmu/wpmu/internal/layout"
)

// What a screen's drawing needs: below this the screen is laid out in its flow instead, where
// every control is reachable.
const (
	artCols = 60
	artRows = 8
)

// unanchored are the parts a drawing gives no place: those with no anchor and none inside.
func unanchored(list []*gplus.Node, depth int) []*gplus.Node {
	var out []*gplus.Node
	for _, n := range list {
		if n.Anchor != "" || n.Widget == "textport" {
			continue
		}
		inside := false
		anchored([]*gplus.Node{n}, depth, func(*gplus.Node) { inside = true })
		if !inside {
			out = append(out, n)
		} else if depth < maxDepth {
			out = append(out, unanchored(n.Children, depth+1)...)
		}
	}
	return out
}

func anchored(list []*gplus.Node, depth int, found func(*gplus.Node)) {
	for _, n := range list {
		if n.Anchor != "" {
			found(n)
			continue
		}
		if depth < maxDepth {
			anchored(n.Children, depth+1, found)
		}
	}
}

// over is a style whose text lets the drawing behind it show.
func over(s style) style {
	s.base.BG, s.accent.BG, s.dim.BG, s.warn.BG = layout.Color{}, layout.Color{}, layout.Color{}, layout.Color{}
	s.onArt = true
	return s
}

// drawn draws a screen on its drawing in room. textAnchor, when set, is the part the player's
// text goes in, which then gets at least textRows: the rows above and below give way. ok is false
// when the drawing cannot be shown there, and nothing is drawn then.
func (r *renderer) drawn(cv *canvas, s *gplus.Screen, room layout.Rect, c ctx, textAnchor string, textRows int) (text layout.Rect, ok bool) {
	f, ok := r.frame(s.Art)
	if !ok || room.W < artCols || room.H < artRows {
		return text, false
	}
	loose := unanchored(s.Nodes, 0)
	looseRows := 0
	if len(loose) > 0 {
		nat, _ := r.measureColumn(loose, room.W, 0, c)
		looseRows = min(nat, room.H/4)
	}
	h := room.H - looseRows
	// the drawing keeps its own height where the room is taller, unless the text lies inside it
	if textAnchor == "" {
		natural := int(float64(room.W)*f.ViewBox[3]/(2*f.ViewBox[2]) + 0.5)
		h = min(h, max(natural*5/4, artRows))
	}
	g, cols, rows, ok := f.sized(room.W, h)
	if !ok || rows < artRows {
		return text, false
	}
	p := f.kept.picture(g, f.ViewBox, f.ghosts)
	if p == nil {
		return text, false
	}
	shown := p.fit(cols, rows)
	if box := f.Boxes[textAnchor]; textAnchor != "" {
		if len(box) != 4 {
			return text, false
		}
		// where the anchor is in the picture's own rows
		own := fitted{p, shown.x, nil}
		for i := range p.rows {
			own.y = append(own.y, i)
		}
		q := own.rect(box)
		t0, t1 := q.Y, q.Y+q.H
		if t1 <= t0 {
			return text, false
		}
		want := max(textRows, q.H*rows/p.rows)
		rest := rows - want
		// above and below keep a row for each of the picture's two, at least
		if rest < min(artRows, t0+p.rows-t1) {
			return text, false
		}
		above := rest
		if t0+p.rows-t1 > 0 {
			above = (rest*t0 + (t0+p.rows-t1)/2) / (t0 + p.rows - t1)
		}
		diff := p.differences(false)
		y := seams(diff[:t0], above)
		for _, v := range seams(diff[t0:t1], want) {
			y = append(y, v+t0)
		}
		for _, v := range seams(diff[t1:], rest-above) {
			y = append(y, v+t1)
		}
		shown.y = y
	}
	x0, y0 := room.X+(room.W-cols)/2, room.Y
	part := func(name string) layout.Rect {
		q := shown.rect(f.Boxes[name])
		q.X, q.Y = q.X+x0, q.Y+y0
		return q
	}
	shown.paint(cv, x0, y0)
	if textAnchor != "" {
		text = part(textAnchor)
	}
	hits(cv, c.scope, s.Art, f.Frame, func(h mudart.Hit, _ int) layout.Rect {
		q := shown.rect([]float64{h.X, h.Y, h.W, h.H})
		return layout.Rect{X: x0 + q.X, Y: y0 + q.Y, W: max(q.W, 1), H: max(q.H, 1)}
	}, r.focused)
	inner := c
	inner.s = over(c.s)
	var parts []*gplus.Node
	var rects []layout.Rect
	anchored(s.Nodes, 0, func(n *gplus.Node) {
		if n.Widget != "textport" {
			parts, rects = append(parts, n), append(rects, part(n.Anchor))
		}
	})
	apart(rects, func(i int) []float64 { return f.Boxes[parts[i].Anchor] }, func(i int) int { return textWidth(Clean(words(parts[i]))) })
	for i, n := range parts {
		if at := rects[i]; at.W > 0 && at.H > 0 {
			r.anchorPart(cv, n, at, inner)
		}
	}
	if looseRows > 0 {
		below := layout.Rect{X: room.X, Y: y0 + rows, W: room.W, H: looseRows}
		nat, _ := r.measureColumn(loose, below.W, 0, c)
		r.viewport(cv, "loose:"+c.scope+s.ID, below, nat, c.s.base, func(v *canvas) {
			r.column(v, loose, layout.Rect{W: below.W, H: v.g.H}, 0, c)
		})
	}
	return text, true
}

// words are what a part has written on it.
func words(n *gplus.Node) string {
	if s := propText(n, "text"); s != "" || n.Drawing == nil {
		return s
	}
	parts, _ := n.Drawing.State.Parts.(map[string]any)
	for _, v := range parts {
		if m, ok := v.(map[string]any); ok {
			if s, ok := m["text"].(string); ok {
				return s
			}
		}
	}
	return ""
}

// apart keeps a cell between parts that the drawing has apart and that rounding to cells brought
// together, so that two buttons do not read as one.
func apart(rects []layout.Rect, box func(int) []float64, least func(int) int) {
	for i := range rects {
		a, p := &rects[i], box(i)
		for j := range rects {
			b, q := rects[j], box(j)
			if i == j || len(p) != 4 || len(q) != 4 {
				continue
			}
			rows := a.Y < b.Y+b.H && b.Y < a.Y+a.H
			cols := a.X < b.X+b.W && b.X < a.X+a.W
			if rows && a.X+a.W == b.X && q[0] > p[0]+p[2] && a.W > max(5, least(i)) {
				a.W--
			}
			if cols && a.Y+a.H == b.Y && q[1] > p[1]+p[3] && a.H > 1 {
				a.H--
			}
		}
	}
}

// anchorPart draws a part into its anchor; one taller than that scrolls to what has the keyboard.
func (r *renderer) anchorPart(cv *canvas, n *gplus.Node, at layout.Rect, c ctx) {
	if n.Widget != "drawing" && n.Widget != "slot" && n.Widget != "list" && n.Widget != "table" && n.Widget != "log" {
		if _, least := r.measure(n, at.W, c); least > at.H {
			// what is behind stays where the scrolled part has nothing of its own
			src := newCanvas(at.W, least, r.o.ASCII, layout.Attr{})
			for y := range src.g.H {
				for x := range src.g.W {
					src.g.Set(x, y, layout.Cell{R: ' ', A: layout.Attr{BG: cv.g.At(at.X+x, at.Y+min(y, at.H-1)).A.BG}})
				}
			}
			r.node(src, n, layout.Rect{W: at.W, H: least}, c)
			r.scrolled(cv, "a:"+c.scope+n.ID, at, src)
			return
		}
	}
	r.node(cv, n, at, c)
}
