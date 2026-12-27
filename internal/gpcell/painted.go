// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

// A drawing that comes without character art is painted from its vector art where characters
// would be drawn: a small terminal, a column beside the text, a widget's box. A package's own
// character art is always used in those places when it has it.

import (
	"math"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/wpmu/internal/cellpix"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/svgpix"
)

// maxPainters is how many painted drawings keep what they painted last.
const maxPainters = 64

// formless reports whether a drawing has vector art and no character art, on a terminal that can
// show it painted.
func (r *renderer) formless(d *gplus.Drawing) bool {
	if d == nil || r.o.Art == nil || r.o.ASCII || r.o.Depth < layout.Depth256 {
		return false
	}
	doc := r.o.Art(d.Package, d.Art)
	if doc == nil || len(doc.Info().Cells) > 0 {
		return false
	}
	k := r.resolve(d, true)
	return k != nil && k.ok
}

// composer makes one that paints room with p.
func (r *renderer) composer(p *Pixels, room layout.Rect) *composer {
	if p.parsed == nil {
		p.parsed = map[string]Vector{}
	}
	if p.im == nil || p.im.W != room.W*sx || p.im.H != room.H*sy {
		p.im = svgpix.NewImage(room.W*sx, room.H*sy)
		p.cells = make([]cellpix.Cell, room.W*room.H)
		p.means = make([]svgpix.RGB, room.W*room.H)
		p.last = nil
	}
	aspect := p.CellAspect
	if !(aspect >= 1.2 && aspect <= 3) {
		aspect = 2
	}
	return &composer{r: r, p: p, ay: float64(sy) / float64(sx) / aspect, area: room, solid: make([]bool, room.W*room.H)}
}

// painter is the pixel renderer of one painted drawing, kept so that only changes are painted.
func (r *renderer) painter(id string) *Pixels {
	s := r.o.State
	p := s.painters[id]
	if p == nil {
		if s.painters == nil || len(s.painters) >= maxPainters {
			s.painters = map[string]*Pixels{}
		}
		p = &Pixels{}
		s.painters[id] = p
	}
	if own := r.o.Pixels; own != nil {
		p.Tier, p.CellAspect, p.FontInk, p.Convert, p.Load = own.Tier, own.CellAspect, own.FontInk, own.Convert, own.Load
	} else {
		p.Tier = cellpix.Quadrant // the player turned painted screens off: still better than nothing
	}
	return p
}

// paintedHere paints a drawing that has no character art into area, with what is anchored on it.
// It reports false for any other drawing.
func (r *renderer) paintedHere(cv *canvas, n *gplus.Node, area layout.Rect, c ctx) bool {
	if area.W < 2 || area.H < 1 || area.W*area.H > maxPictureCells || !r.formless(n.Drawing) {
		return false
	}
	comp := r.composer(r.painter(c.scope+n.ID), area)
	// the composer's rooms are its own, from its top left
	c.painted, c.minCol = true, pixColumn
	comp.node(n, frect{0, 0, float64(area.W * sx), float64(area.H * sy)}, c, c.depth)
	bg := svgpix.RGB{}
	if k := cv.g.At(area.X, area.Y).A.BG; k.Kind == layout.RGB {
		bg = svgpix.RGB{R: k.R, G: k.G, B: k.B}
	}
	comp.emit(cv, bg)
	return true
}

// paintedRows is the height a drawing with no character art has at w columns, in its own shape.
func (r *renderer) paintedRows(d *gplus.Drawing, w int) (int, bool) {
	if !r.formless(d) {
		return 0, false
	}
	vb := r.resolve(d, true).pix.ViewBox
	return max(min(int(math.Round(float64(w)*vb[3]/(2*vb[2]))), maxDrawnRows), 1), true
}
