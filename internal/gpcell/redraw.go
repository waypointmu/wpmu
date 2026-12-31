// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

// A frame of a painted screen redoes only what moved. The rectangles of what changed are painted
// again, each on its own; under a drawing of which only some layers move, the raster of those
// before them is kept and put back; and a cell whose pixels came out as they were keeps its
// character. The result is the one a whole repaint would give.

import (
	"hash/maphash"
	"image"
	"slices"

	"github.com/waypointmu/wpmu/internal/cellpix"
	"github.com/waypointmu/wpmu/internal/svgpix"
)

// maxBases is how many moving places of a screen keep the raster under them.
const maxBases = 16

// base is the raster of a rectangle with everything painted that lies under the first moving
// layer of a drawing.
type base struct {
	under uint64 // of the state of the screen and what is painted before the drawing
	n     int    // layers of the drawing in it
	cum   uint64 // what stands for them
	pix   []svgpix.RGB
}

// render paints what changed since the last frame and converts those cells.
func (c *composer) render(bg svgpix.RGB, indexed bool) {
	p := c.p
	w, h := c.area.W, c.area.H
	key := pixKey{w, h, bg, p.Tier, indexed, p.FontInk}
	now := make(map[itemKey]int, len(c.items))
	for _, it := range c.items {
		now[it.itemKey]++
	}
	full := image.Rect(0, 0, w*sx, h*sy)
	whole := key != p.key || p.last == nil
	var dirty []image.Rectangle
	if whole {
		dirty, p.layers, p.bases = []image.Rectangle{full}, nil, nil
	} else {
		for k, n := range now {
			if p.last[k] != n {
				dirty = addCells(dirty, k.r.Intersect(full))
			}
		}
		for k, n := range p.last {
			if now[k] != n {
				dirty = addCells(dirty, k.r.Intersect(full))
			}
		}
	}
	// what changed is told apart before p.last is replaced
	changed := func(k itemKey) bool { return !whole && p.last[k] != now[k] }
	p.Painted = 0
	im := p.im
	if len(dirty) > 0 {
		im.Refill()
	}
	complete := true
	for _, area := range dirty {
		if complete = c.repaint(area, bg, indexed, whole, changed); !complete {
			break
		}
	}
	if complete {
		p.key, p.last = key, now
		layers := make(map[image.Rectangle][]uint64, len(p.layers))
		for _, it := range c.items {
			if it.layers != nil {
				layers[it.r] = it.layers
			}
		}
		p.layers = layers
	} else {
		// what is not painted is painted by a later frame
		p.key, p.last, p.bases = key, nil, nil
	}
}

// repaint paints one rectangle of whole cells again and converts the cells that came out
// different. It reports false when the frame's budget ran out before all of it was painted.
func (c *composer) repaint(area image.Rectangle, bg svgpix.RGB, indexed, whole bool, changed func(itemKey) bool) bool {
	p := c.p
	w, im := c.area.W, p.im
	if !whole {
		p.old = copyOut(p.old[:0], im, area)
	}
	im.Clip(area.Min.X, area.Min.Y, area.Max.X, area.Max.Y)

	var items []paintItem
	for _, it := range c.items {
		if it.r.Overlaps(area) {
			items = append(items, it)
		}
	}
	// the first drawing here that changed, and how many of its layers are as they were
	moving := slices.IndexFunc(items, func(it paintItem) bool { return it.layers != nil && changed(it.itemKey) })
	still := 0
	var under uint64
	if moving >= 0 {
		it := items[moving]
		for was := p.layers[it.r]; still < min(len(was), len(it.layers)) && was[still] == it.layers[still]; {
			still++
		}
		var h maphash.Hash
		h.SetSeed(pixSeed)
		maphash.WriteComparable(&h, c.r.rev)
		maphash.WriteComparable(&h, bg)
		maphash.WriteComparable(&h, it.r)
		for _, q := range items[:moving] {
			maphash.WriteComparable(&h, q.itemKey)
		}
		under = h.Sum64()
	}
	late := false
	paint := func(list []paintItem) {
		for _, it := range list {
			if late = late || c.r.late(); late {
				c.r.degraded = true
				return
			}
			it.paint(im)
		}
	}
	rest := items
	var kept *base
	if moving >= 0 {
		if b := p.bases[area]; b != nil && b.under == under && b.n >= still && b.n <= len(items[moving].layers) &&
			items[moving].layers[b.n-1] == b.cum {
			kept = b
		}
	}
	if kept != nil {
		copyIn(im, area, kept.pix)
		it := items[moving]
		it.part(im, kept.n, len(it.layers))
		rest = items[moving+1:]
	} else {
		im.Fill(bg)
		if still > 0 {
			paint(items[:moving])
			it := items[moving]
			if !late {
				it.part(im, 0, still)
				// a raster cut short by either budget is not one to keep
				if im.Work > 0 && !c.r.late() {
					if p.bases == nil || len(p.bases) >= maxBases {
						p.bases = map[image.Rectangle]*base{}
					}
					p.bases[area] = &base{under, still, it.layers[still-1], copyOut(nil, im, area)}
				}
				it.part(im, still, len(it.layers))
			}
			rest = items[moving+1:]
		}
	}
	paint(rest)

	convert := p.Convert
	if convert == nil {
		convert = cellpix.Convert
	}
	o := cellpix.Options{Tier: p.Tier, Indexed: indexed, FontInk: p.FontInk}
	var block cellpix.Block
	aw := area.Dx()
	for y := area.Min.Y / sy; y < area.Max.Y/sy; y++ {
		for x := area.Min.X / sx; x < area.Max.X/sx; x++ {
			same := !whole
			var r, g, b int
			for j := range sy {
				at := y*sy + j
				row := im.Pix[at*im.W+x*sx:][:sx]
				if same {
					was := p.old[(at-area.Min.Y)*aw+x*sx-area.Min.X:][:sx]
					same = slices.Equal(row, was)
				}
				copy(block[j*sx:], row)
				for _, q := range row {
					r, g, b = r+int(q.R), g+int(q.G), b+int(q.B)
				}
			}
			if same {
				continue
			}
			p.cells[y*w+x] = convert(&block, o)
			p.means[y*w+x] = svgpix.RGB{R: uint8(r / (sx * sy)), G: uint8(g / (sx * sy)), B: uint8(b / (sx * sy))}
			p.Painted++
		}
	}
	return !late
}

// addCells adds the whole cells of r to a list of rectangles that do not overlap: one that does
// joins those it overlaps.
func addCells(list []image.Rectangle, r image.Rectangle) []image.Rectangle {
	if r.Empty() {
		return list
	}
	r = image.Rect(r.Min.X/sx*sx, r.Min.Y/sy*sy, (r.Max.X+sx-1)/sx*sx, (r.Max.Y+sy-1)/sy*sy)
	for i := 0; i < len(list); i++ {
		if list[i].Overlaps(r) {
			r = r.Union(list[i])
			list = slices.Delete(list, i, i+1)
			i = -1
		}
	}
	return append(list, r)
}

func copyOut(to []svgpix.RGB, im *svgpix.Image, r image.Rectangle) []svgpix.RGB {
	to = slices.Grow(to, r.Dx()*r.Dy())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		to = append(to, im.Pix[y*im.W+r.Min.X:y*im.W+r.Max.X]...)
	}
	return to
}

func copyIn(im *svgpix.Image, r image.Rectangle, from []svgpix.RGB) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		copy(im.Pix[y*im.W+r.Min.X:y*im.W+r.Max.X], from[(y-r.Min.Y)*r.Dx():])
	}
}
