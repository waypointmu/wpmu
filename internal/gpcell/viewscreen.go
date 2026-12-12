// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

import (
	"math"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/wpmu/internal/cellpix"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/svgpix"
)

// viewscreen paints the picture a package draws for its viewscreen into a box of cells, as the
// pixel painter's blocks are made: the picture covers the box (its edges are cut, it is not
// stretched) and each cell takes the character and the two colours that show its pixels best. It
// reports false when there is no picture yet: the widget's fallback is written instead.
func (r *renderer) viewscreen(cv *canvas, n *gplus.Node, at layout.Rect) bool {
	if r.o.Viewscreen == nil || at.W < 2 || at.H < 1 {
		return false
	}
	img, _ := r.o.Viewscreen(n.Hosts, at.W*cellpix.SX, at.H*cellpix.SY)
	if img == nil {
		return false
	}
	sb := img.Bounds()
	sw, sh := float64(sb.Dx()), float64(sb.Dy())
	if sw < 1 || sh < 1 {
		return false
	}
	o := cellpix.Options{Indexed: r.o.Depth < layout.DepthTrue}
	if p := r.o.Pixels; p != nil {
		o.Tier, o.FontInk = p.Tier, p.FontInk
	}
	convert := cellpix.Convert
	if r.o.Pixels != nil && r.o.Pixels.Convert != nil {
		convert = r.o.Pixels.Convert
	}
	w, h := float64(at.W*cellpix.SX), float64(at.H*cellpix.SY)
	k := math.Max(w/sw, h/sh)
	var block cellpix.Block
	for cy := range at.H {
		for cx := range at.W {
			for j := range cellpix.SY {
				for i := range cellpix.SX {
					x, y := float64(cx*cellpix.SX+i)+0.5, float64(cy*cellpix.SY+j)+0.5
					u := min(max(sb.Min.X+int((x-w/2)/k+sw/2), sb.Min.X), sb.Max.X-1)
					v := min(max(sb.Min.Y+int((y-h/2)/k+sh/2), sb.Min.Y), sb.Max.Y-1)
					pr, pg, pb, _ := img.At(u, v).RGBA()
					block[j*cellpix.SX+i] = svgpix.RGB{R: uint8(pr >> 8), G: uint8(pg >> 8), B: uint8(pb >> 8)}
				}
			}
			q := convert(&block, o)
			cv.g.Set(at.X+cx, at.Y+cy, layout.Cell{R: q.R, A: layout.Attr{
				FG: layout.Color{Kind: layout.RGB, R: q.FG.R, G: q.FG.G, B: q.FG.B},
				BG: layout.Color{Kind: layout.RGB, R: q.BG.R, G: q.BG.G, B: q.BG.B}}})
		}
	}
	return true
}
