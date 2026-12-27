// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

// Character art (gmcpkg document 14, section 7): the grids a .mudart file carries, shown at the
// size of their room (picture.go). It needs UTF-8 and at least 256 colours.

import (
	"hash/maphash"
	"math"
	"slices"
	"time"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/mudart"
	"github.com/waypointmu/wpmu/internal/layout"
)

// maxDrawnRows is the height a package's own widget asks for at most.
const maxDrawnRows = 24

type artFrame struct {
	mudart.Frame
	round  bool
	ghosts int // the fading copies behind a turning line
	kept   *kept
}

// frame resolves a drawing with its changes; ok is false when it has no character art to show.
// With motion, a repeating animation is sampled at the clock, and the result says that the
// screen has to be drawn again.
func (r *renderer) frame(d *gplus.Drawing) (artFrame, bool) {
	if d == nil || r.o.Art == nil || r.o.ASCII || r.o.Depth < layout.Depth256 {
		return artFrame{}, false
	}
	k := r.resolve(d, false)
	if k == nil {
		return artFrame{}, false
	}
	return k.cells, k.ok
}

// resolve composes a drawing, or finds it composed. nil: there is no art, or no time for it.
func (r *renderer) resolve(d *gplus.Drawing, pixels bool) *kept {
	doc := r.o.Art(d.Package, d.Art)
	if doc == nil {
		return nil
	}
	cache := r.o.State.art(r.m)
	info := cache.info(doc)
	st := d.State
	key := frameKey{doc: doc, state: cache.state(d), pixels: pixels}
	moving := false
	// a drawing that costs too much to move stands still
	if r.o.Motion && info.slow < 2 {
		var runs any
		if runs, moving = sampled(info, st.Animations, r.o.Clock); moving {
			st.Animations = runs
			key.state = (key.state ^ maphash.Comparable(hashSeed, r.o.Clock)) * 1099511628211
			r.animating = true
		}
	}
	if k := cache.get(key); k != nil {
		return k
	}
	if r.late() {
		r.degraded = true
		return nil
	}
	if pixels {
		st.Place, st.Draws, st.Cells = true, "full", false
	} else {
		st.Cells = true
		st.Draws = "pictures" // no SVG is composed for a terminal
	}
	start := time.Now()
	f, err := doc.Frame(st)
	if time.Since(start) > r.budget/2 {
		info.slow++
	}
	k := &kept{}
	if pixels {
		k.pix = pixFrame{Frame: f}
		k.ok = err == nil && len(f.ViewBox) == 4 && usable(f.ViewBox[2]) && usable(f.ViewBox[3]) &&
			slices.ContainsFunc(f.Layers, func(l mudart.Layer) bool { return l.SVG != "" })
		k.pix.ok = k.ok
	} else {
		k.cells = artFrame{Frame: f, round: info.round, kept: k}
		if moving {
			k.cells.ghosts = 3
		}
		k.ok = err == nil && len(f.Cells) > 0 && len(f.ViewBox) == 4 && f.ViewBox[2] > 0 && f.ViewBox[3] > 0
	}
	cache.put(key, k)
	return k
}

// sampled gives the running repeating animations the time to show: those that start with the
// drawing, and those the screen plays.
func sampled(info *docInfo, runs any, clock int64) (any, bool) {
	if len(info.repeats) == 0 {
		return runs, false
	}
	at := float64(clock % 3600000)
	list, _ := runs.([]any)
	out := slices.Clone(list)
	listed := map[string]bool{}
	moving := false
	for i, v := range out {
		m, _ := v.(map[string]any)
		id, _ := m["id"].(string)
		listed[id] = true
		if info.repeats[id] && m["stop"] != true && m["play"] != nil && m["play"] != false {
			out[i], moving = map[string]any{"id": id, "at": at}, true
		}
	}
	for _, id := range info.load {
		if !listed[id] {
			out, moving = append(out, map[string]any{"id": id, "at": at}), true
		}
	}
	return out, moving
}

// aspect is the rows w columns of the drawing have in its own proportions, as far as its grids go.
func (f artFrame) aspect(w int) int {
	most := 0
	for _, g := range f.Cells {
		most = max(most, g.Rows)
	}
	rows := int(math.Round(float64(w) * f.ViewBox[3] / (2 * f.ViewBox[2])))
	return max(min(rows, most*5/4), 1)
}

// natural is the rows a drawing takes at w columns: its proportions, a cell twice as high as wide.
func (f artFrame) natural(w int) int {
	most := 0
	for _, g := range f.Cells {
		most = max(most, g.Rows)
	}
	rows := int(math.Round(float64(w) * f.ViewBox[3] / (2 * f.ViewBox[2])))
	return max(min(rows, most, maxDrawnRows), 1)
}

// sized chooses the grid to show in a room of w by h and the size to show it at. A round drawing
// keeps its proportions; any other fills the room. ok is false when the room is too small for
// every grid.
func (f artFrame) sized(w, h int) (g mudart.CellGrid, cols, rows int, ok bool) {
	if w <= 0 || h <= 0 {
		return g, 0, 0, false
	}
	cols, rows = w, h
	if f.round {
		ratio := 2 * f.ViewBox[2] / f.ViewBox[3] // columns to a row
		cols = min(w, int(math.Round(float64(h)*ratio)))
		rows = max(min(int(math.Round(float64(cols)/ratio)), h), 1)
	}
	best := math.Inf(1)
	for _, c := range f.Cells {
		d := math.Abs(math.Log(float64(c.Cols)/float64(cols))) + math.Abs(math.Log(float64(c.Rows)/float64(rows)))
		if c.Cols > cols {
			d *= 1.5 // leaving columns out loses more than repeating them
		}
		if d < best {
			g, best = c, d
		}
	}
	ok = g.Cols > 0 && cols*5 >= g.Cols*2 && (!f.round || cols >= 10 && rows >= 5)
	return g, cols, rows, ok
}

// hits makes controls of a drawing's clickable parts; rect gives where each is shown.
func hits(cv *canvas, scope string, d *gplus.Drawing, f mudart.Frame, rect func(mudart.Hit, int) layout.Rect, focused func(string) bool) {
	for i, h := range f.Hits {
		info := gplus.HitInfo{}
		for _, x := range d.Hits {
			if x.Ref == h.Ref {
				info = x
			}
		}
		ref := h.Ref
		if h.Rows != "" {
			ref = h.Rows
		}
		name := gplus.Text(h.Name)
		if name == "" {
			name = nz(info.Name, nz(gplus.Text(h.Key), h.Ref))
		}
		id := scope + d.Target + "#" + ref + "#" + gplus.Text(h.Key)
		k := Control{ID: id, Kind: "hit", Label: name, Letter: info.Key, Why: info.Unavailable, Disabled: info.Unavailable != "",
			Event: gplus.Event{Target: d.Target, Event: "click", Ref: ref, Key: h.Key}, Rect: rect(h, i)}
		if focused(id) {
			for y := k.Rect.Y; y < k.Rect.Y+k.Rect.H; y++ {
				for x := k.Rect.X; x < k.Rect.X+k.Rect.W; x++ {
					if x >= 0 && y >= 0 && x < cv.g.W && y < cv.g.H {
						c := cv.g.At(x, y)
						c.A.Reverse = true
						cv.g.Set(x, y, c)
					}
				}
			}
		}
		cv.ctl = append(cv.ctl, k)
	}
}

// drawingHeight is what a package's own widget asks for.
func (r *renderer) drawingHeight(n *gplus.Node, w int, c ctx) int {
	if rows, ok := r.paintedRows(n.Drawing, w); ok {
		return rows
	}
	if f, ok := r.frame(n.Drawing); ok {
		if _, _, rows, ok := f.sized(w, f.natural(w)); ok {
			return rows
		}
	}
	rows := 0
	if nz(propText(n, "label"), n.Name) != "" {
		rows = 1
	}
	if n.Drawing != nil {
		rows += len(n.Drawing.Hits)
	}
	return max(rows, 1)
}

// drawing draws a package's own widget: its character art, else its name and its controls.
func (r *renderer) drawing(cv *canvas, n *gplus.Node, area layout.Rect, c ctx) {
	d := n.Drawing
	if d == nil {
		return
	}
	if r.paintedHere(cv, n, area, c) {
		return
	}
	if f, ok := r.frame(d); ok {
		h := area.H
		switch {
		case c.fill:
			// given more than its proportions, a drawing keeps them rather than stretch
			h = min(h, max(f.aspect(area.W), f.natural(area.W)))
		case f.round:
			h = min(h, max(f.natural(area.W), h*2/3))
		}
		if g, cols, rows, ok := f.sized(area.W, h); ok {
			if p := f.kept.picture(g, f.ViewBox, f.ghosts); p != nil {
				shown := p.fit(cols, rows)
				x0, y0 := area.X+(area.W-cols)/2, area.Y
				shown.paint(cv, x0, y0)
				hits(cv, c.scope, d, f.Frame, func(h mudart.Hit, _ int) layout.Rect {
					q := shown.rect([]float64{h.X, h.Y, h.W, h.H})
					return layout.Rect{X: x0 + q.X, Y: y0 + q.Y, W: max(q.W, 1), H: max(q.H, 1)}
				}, r.focused)
				// what is anchored to a layer of the drawing is drawn over it (3.2.21)
				inner := c
				inner.s = over(c.s)
				for _, k := range n.Children {
					if box := f.Boxes[k.Anchor]; k.Anchor != "" && len(box) == 4 {
						q := shown.rect(box)
						q.X, q.Y = q.X+x0, q.Y+y0
						if q.W > 0 && q.H > 0 {
							r.anchorPart(cv, k, q, inner)
						}
					}
				}
				return
			}
		}
	}
	text := c.s.base
	if n.Unavailable != "" {
		text = c.s.dim
	}
	if s := nz(propText(n, "label"), n.Name); s != "" {
		if say(n, c) {
			s += " (" + n.Unavailable + ")"
		}
		cv.text(area.X, area.Y, area.W, s, text)
		area.Y, area.H = area.Y+1, area.H-1
	}
	for i, h := range d.Hits {
		if i >= area.H {
			break
		}
		id := c.scope + d.Target + "#" + h.Ref + "#" + h.Value
		a := c.s.accent
		if h.Unavailable != "" {
			a = c.s.dim
		}
		if r.focused(id) {
			a.Reverse = true
		}
		label := "[ " + nz(h.Name, h.Value) + " ]"
		if !cv.ascii && r.o.Depth >= layout.Depth256 {
			tone := ChipIdle
			if r.focused(id) {
				tone = ChipOn
			}
			label, a = " "+nz(h.Name, h.Value)+" ", Chip(r.o.Depth, tone)
		}
		used := cv.text(area.X, area.Y+i, area.W, label, a)
		cv.ctl = append(cv.ctl, Control{ID: id, Kind: "hit", Label: nz(h.Name, h.Value), Letter: h.Key, Why: h.Unavailable,
			Disabled: h.Unavailable != "", Event: gplus.Event{Target: d.Target, Event: "click", Ref: h.Ref, Key: h.Value},
			Rect: layout.Rect{X: area.X, Y: area.Y + i, W: used, H: 1}})
	}
}
