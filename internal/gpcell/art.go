// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

// Character art (gmcpkg document 14, section 7): the grids a .mudart file carries, the largest
// that fits. Nothing is rasterised. It needs UTF-8 and at least 256 colours.

import (
	"math"
	"slices"
	"strings"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/mudart"
	"github.com/waypointmu/wpmu/internal/layout"
)

// frame resolves a drawing with its changes; ok is false when it has no character art to show.
func (r *renderer) frame(d *gplus.Drawing) (mudart.Frame, bool) {
	if d == nil || r.o.Art == nil || r.o.ASCII || r.o.Depth < layout.Depth256 {
		return mudart.Frame{}, false
	}
	doc := r.o.Art(d.Package, d.Art)
	if doc == nil {
		return mudart.Frame{}, false
	}
	st := d.State
	st.Cells = true
	f, err := doc.Frame(st)
	if err != nil || len(f.Cells) == 0 || len(f.ViewBox) != 4 || !(f.ViewBox[2] > 0) || !(f.ViewBox[3] > 0) {
		return f, false
	}
	return f, true
}

// grids are the sizes that fit in w by h, the largest first.
func grids(f mudart.Frame, w, h int) []mudart.CellGrid {
	var out []mudart.CellGrid
	for _, g := range f.Cells {
		if g.Cols <= w && g.Rows <= h {
			out = append(out, g)
		}
	}
	slices.SortStableFunc(out, func(a, b mudart.CellGrid) int { return b.Cols*b.Rows - a.Cols*a.Rows })
	return out
}

// partRect is the cells a box of the drawing covers in a grid.
func partRect(box, view []float64, g mudart.CellGrid) layout.Rect {
	if len(box) != 4 {
		return layout.Rect{}
	}
	sx, sy := float64(g.Cols)/view[2], float64(g.Rows)/view[3]
	clamp := func(v float64, n int) int {
		if !(v >= 0) {
			return 0
		}
		return int(math.Min(math.Round(v), float64(n)))
	}
	x0, y0 := clamp((box[0]-view[0])*sx, g.Cols), clamp((box[1]-view[1])*sy, g.Rows)
	x1, y1 := clamp((box[0]+box[2]-view[0])*sx, g.Cols), clamp((box[1]+box[3]-view[1])*sy, g.Rows)
	return layout.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// paint draws a grid with its top left corner at x0, y0.
func paint(cv *canvas, x0, y0 int, g mudart.CellGrid) {
	for _, p := range g.Parts {
		for i, line := range p.Lines {
			x, y := p.X, p.Y+i
			for _, v := range line {
				if n, ok := v.(int); ok {
					x += n
					continue
				}
				run, ok := v.([]any)
				if !ok || len(run) != 4 {
					continue
				}
				s, _ := run[0].(string)
				var a layout.Attr
				if c, ok := colour(run[1]); ok {
					a.FG = c
				}
				if c, ok := colour(run[2]); ok {
					a.BG = c
				}
				width, _ := run[3].(int)
				if width > 0 {
					if n := len([]rune(s)); n < width {
						s += strings.Repeat(" ", width-n)
					}
				} else {
					width = textWidth(s)
				}
				end := x + width
				for _, ch := range s {
					if x >= end {
						break
					}
					n := 1
					if y >= 0 && y < g.Rows && x >= 0 && x < g.Cols {
						n = cv.put(x0+x, y0+y, x0+min(end, g.Cols), ch, a)
					}
					x += n
				}
				x = end
			}
		}
	}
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
	if f, ok := r.frame(n.Drawing); ok {
		if g := grids(f, w, 1000); len(g) > 0 {
			return g[0].Rows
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
func (r *renderer) drawing(cv *canvas, n *gplus.Node, at layout.Rect, c ctx) {
	d := n.Drawing
	if d == nil {
		return
	}
	f, ok := r.frame(d)
	if ok {
		if g := grids(f, at.W, at.H); len(g) > 0 {
			paint(cv, at.X, at.Y, g[0])
			hits(cv, c.scope, d, f, func(h mudart.Hit, _ int) layout.Rect {
				q := partRect([]float64{h.X, h.Y, h.W, h.H}, f.ViewBox, g[0])
				return layout.Rect{X: at.X + q.X, Y: at.Y + q.Y, W: max(q.W, 1), H: max(q.H, 1)}
			}, r.focused)
			return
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
		cv.text(at.X, at.Y, at.W, s, text)
		at.Y, at.H = at.Y+1, at.H-1
	}
	for i, h := range d.Hits {
		if i >= at.H {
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
		used := cv.text(at.X, at.Y+i, at.W, "[ "+nz(h.Name, h.Value)+" ]", a)
		cv.ctl = append(cv.ctl, Control{ID: id, Kind: "hit", Label: nz(h.Name, h.Value), Letter: h.Key, Why: h.Unavailable,
			Disabled: h.Unavailable != "", Event: gplus.Event{Target: d.Target, Event: "click", Ref: h.Ref, Key: h.Value},
			Rect: layout.Rect{X: at.X, Y: at.Y + i, W: used, H: 1}})
	}
}
