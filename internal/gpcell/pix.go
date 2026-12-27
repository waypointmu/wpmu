// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

// The graphical layout in sub-cell pixels. Where a screen is drawn art (.mudart SVG layers) and the
// terminal has at least 256 colours, the screen is laid out as the desktop lays it out: the art
// fitted to the room, each part where its anchor is, at pixel precision. Everything that is a shape
// is painted into a pixel buffer (internal/svgpix) at the size it is shown, and the buffer is
// turned into block characters (internal/cellpix). Everything that is words is then written in the
// terminal's own characters at its place, and the player's text goes where the textport is.
//
// Only what changed is painted and converted again: each drawing is one item of a display list
// with a hash of what it shows, and a moving radar sweep costs its own box and nothing else.

import (
	"cmp"
	"hash/maphash"
	"image"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/mudart"
	"github.com/waypointmu/wpmu/internal/cellpix"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/svgpix"
)

// Below this the words do not fit their places: the other layouts are used. A screen with no
// drawing of its own is laid out in cells' units, so it does with less across.
const (
	pixCols  = 116
	flowCols = 100
	pixRows  = 28
	// pixColumn is the narrowest a column of a row may be, painted, before they are stacked.
	pixColumn = 11
)

const (
	maxStretch = 1.18 // a drawing is stretched to its room by no more than this
	maxParsed  = 8 << 20
	sx, sy     = cellpix.SX, cellpix.SY
)

// Vector is one layer of art ready to paint: shapes, fills and strokes go into the image, words
// are handed to Options.Text, and Options carries where the layer is (and its pivot, as a
// transform). svgpix.Doc is the one provider now; a packed form for terminals can be another.
type Vector interface {
	Draw(*svgpix.Image, svgpix.Options)
}

// Pixels is the pixel renderer of one connection: what the terminal can show, and what was painted
// last, so that only the changes are painted again.
type Pixels struct {
	Tier cellpix.Tier
	// CellAspect is a cell's height over its width; 0: 2.
	CellAspect float64
	// FontInk: block characters come from a font that does not fill the cell with them.
	FontInk bool
	// Convert decides each cell; nil: cellpix.Convert.
	Convert cellpix.Converter
	// Load gives a layer's art; nil, or a nil result: its SVG is read.
	Load func(mudart.Layer) Vector

	parsed     map[string]Vector
	parsedSize int

	im    *svgpix.Image
	cells []cellpix.Cell
	means []svgpix.RGB
	last  map[itemKey]int
	key   pixKey

	// Painted is how many cells the last frame painted again.
	Painted int
	// Dropped is how many words of the last frame had no room.
	Dropped int
}

type pixKey struct {
	w, h    int
	bg      svgpix.RGB
	tier    cellpix.Tier
	indexed bool
	fontInk bool
}

type pixFrame struct {
	mudart.Frame
	pkg, art string // the drawing's package and file, to resolve the raster pictures it names
	ok       bool
}

type itemKey struct {
	r    image.Rectangle
	hash uint64
}

type paintItem struct {
	itemKey
	paint func(*svgpix.Image)
}

type word struct {
	s          string
	x, y, size float64 // pixels: the anchor on the baseline, the type's height
	anchor     int
	bold       bool
	fg         svgpix.RGB
	alpha      float64
	box        layout.Rect // cells it belongs in
	// row is set for a name on a picture (a contact on a screen): there may be many, and those
	// without room are left out. selected ones are written first.
	row, selected bool
	part, key     string // of a repeated part: which part, of which row
	caption       bool   // of a control: abbreviated where it is too long
	named         bool   // the name of a table's row
}

// frect is a rectangle in pixels.
type frect struct{ x0, y0, x1, y1 float64 }

func (f frect) w() float64 { return f.x1 - f.x0 }
func (f frect) h() float64 { return f.y1 - f.y0 }

func (f frect) pixels() image.Rectangle {
	return image.Rect(int(math.Floor(f.x0)), int(math.Floor(f.y0)), int(math.Ceil(f.x1)), int(math.Ceil(f.y1)))
}

// cells is the nearest rectangle of cells, at least one each way.
func (f frect) cells() layout.Rect {
	x0, y0 := int(math.Round(f.x0/sx)), int(math.Round(f.y0/sy))
	x1, y1 := int(math.Round(f.x1/sx)), int(math.Round(f.y1/sy))
	return layout.Rect{X: x0, Y: y0, W: max(x1-x0, 1), H: max(y1-y0, 1)}
}

// inside is the cells wholly inside.
func (f frect) inside() layout.Rect {
	x0, y0 := int(math.Ceil(f.x0/sx-0.15)), int(math.Ceil(f.y0/sy-0.15))
	x1, y1 := int(math.Floor(f.x1/sx+0.15)), int(math.Floor(f.y1/sy+0.15))
	return layout.Rect{X: x0, Y: y0, W: max(x1-x0, 0), H: max(y1-y0, 0)}
}

func ofCells(r layout.Rect) frect {
	return frect{float64(r.X * sx), float64(r.Y * sy), float64((r.X + r.W) * sx), float64((r.Y + r.H) * sy)}
}

// bands map a drawing's units to pixels: straight across, and down in pieces, so that the part the
// player's text is in can be taller than designed.
type bands struct {
	ox, kx, vx float64
	list       []band
}

type band struct{ v0, v1, p0, p1 float64 }

func (b band) k() float64 { return (b.p1 - b.p0) / (b.v1 - b.v0) }

func (b bands) x(v float64) float64 { return b.ox + (v-b.vx)*b.kx }

func (b bands) y(v float64) float64 {
	for i, s := range b.list {
		if v <= s.v1 || i == len(b.list)-1 {
			return s.p0 + (v-s.v0)*s.k()
		}
	}
	return 0
}

func (b bands) rect(q []float64) frect {
	return frect{b.x(q[0]), b.y(q[1]), b.x(q[0] + q[2]), b.y(q[1] + q[3])}
}

// fitArt places a drawing of view box vb in a room, keeping its shape but for a little stretch.
// ay is how many pixels down are as long as one across.
func fitArt(vb []float64, room frect, ay float64) bands {
	kx, ky := room.w()/vb[2], room.h()/vb[3]
	switch ratio := ky / (kx * ay); {
	case ratio > maxStretch:
		ky = kx * ay * maxStretch
	case ratio < 1/maxStretch:
		kx = ky / ay * maxStretch
	}
	ox, oy := room.x0+(room.w()-vb[2]*kx)/2, room.y0+(room.h()-vb[3]*ky)/2
	return bands{ox: ox, kx: kx, vx: vb[0], list: []band{{vb[1], vb[1] + vb[3], oy, oy + vb[3]*ky}}}
}

// composer gathers one frame.
type composer struct {
	r     *renderer
	p     *Pixels
	ay    float64
	area  layout.Rect // the room, in cells
	items []paintItem
	words []word
	// after draws what is made of characters, once the pixels are in place
	after   []func(cv *canvas)
	scratch *canvas
	ctl     []Control
	text    layout.Rect // cells of the room
	has     bool        // there is a textport
	// solid are the cells that hold characters of their own: no word is written over them
	solid []bool
}

var pixSeed = maphash.MakeSeed()

// usable is a view box side a layout can be made from.
func usable(v float64) bool { return v >= 1 && v <= 1e6 }

// held keeps a room inside the picture: a package's anchors may say anything.
func (c *composer) held(r frect) frect {
	w, h := float64(c.area.W*sx), float64(c.area.H*sy)
	in := func(v, most float64) float64 {
		if !(v > 0) {
			return 0
		}
		return math.Min(v, most)
	}
	return frect{in(r.x0, w), in(r.y0, h), in(r.x1, w), in(r.y1, h)}
}

// frame resolves a drawing for painting.
func (c *composer) frame(d *gplus.Drawing) pixFrame {
	if d == nil || c.r.o.Art == nil {
		return pixFrame{}
	}
	if k := c.r.resolve(d, true); k != nil {
		f := k.pix
		f.pkg, f.art = d.Package, d.Art
		return f
	}
	return pixFrame{}
}

// imageFor reads the raster pictures a drawing names, relative to the drawing's own file. nil
// when the client has no image reader: such pictures are left out.
func (c *composer) imageFor(f pixFrame) func(string) (image.Image, error) {
	if c.r.o.Image == nil || f.art == "" {
		return nil
	}
	base := path.Dir(f.art)
	return func(href string) (image.Image, error) {
		if strings.HasPrefix(href, "data:") { // an inline picture in the drawing, not a file
			return c.r.o.Image(f.pkg, href)
		}
		return c.r.o.Image(f.pkg, path.Join(base, href))
	}
}

// vector is a layer's art, read once and kept.
func (p *Pixels) vector(l mudart.Layer) Vector {
	if p.Load != nil {
		if v := p.Load(l); v != nil {
			return v
		}
	}
	v, ok := p.parsed[l.SVG]
	if !ok {
		if d, err := svgpix.Parse(l.SVG); err == nil {
			v = d
		}
		if p.parsedSize+len(l.SVG) > maxParsed || len(p.parsed) > 4096 {
			clear(p.parsed)
			p.parsedSize = 0
		}
		p.parsed[l.SVG] = v
		p.parsedSize += len(l.SVG)
	}
	return v
}

func options(l mudart.Layer, b bands, s band) svgpix.Options {
	k := s.k()
	o := svgpix.Options{To: svgpix.Matrix{b.kx, 0, 0, k, b.ox - b.vx*b.kx, s.p0 - s.v0*k}, MinStroke: 1.4}
	if l.Place != nil {
		o.PlaceSet, o.Place, o.Opacity = true, l.Place.Transform, l.Place.Opacity
		if o.Opacity <= 0 {
			o.Alpha = 1e-9 // placed fully transparent
		}
	}
	return o
}

// drawing adds a drawing laid out by b: its shapes to the display list, its words to the words,
// held in box. A table with no room as a picture is returned instead, for the caller to write.
func (c *composer) drawing(f pixFrame, b bands, box layout.Rect, listable bool) [][]*word {
	var h maphash.Hash
	h.SetSeed(pixSeed)
	var layers []mudart.Layer
	var docs []Vector
	// the rows of a repeat that show a part saying they are chosen
	var chosenRows map[string]bool
	for _, l := range f.Layers {
		if part, row, ok := strings.Cut(l.Key, "@"); ok && (strings.HasSuffix(part, "sel") || part == "selected") && !l.Hidden {
			if chosenRows == nil {
				chosenRows = map[string]bool{}
			}
			chosenRows[row] = true
		}
	}
	// nothing of a drawing shows outside it
	held := b.rect(f.ViewBox)
	start := len(c.words)
	for _, l := range f.Layers {
		if l.SVG == "" || l.Hidden {
			continue
		}
		d := c.p.vector(l)
		if d == nil {
			continue
		}
		h.WriteString(l.SVG)
		if l.Place != nil {
			h.WriteString(l.Place.Transform)
			maphash.WriteComparable(&h, l.Place.Opacity)
		}
		layers, docs = append(layers, l), append(docs, d)
		if !strings.Contains(l.SVG, "<text") {
			continue
		}
		part, row, repeated := strings.Cut(l.Key, "@")
		selected := repeated && chosenRows[row]
		for _, s := range b.list {
			o := options(l, b, s)
			o.Image = c.imageFor(f)
			if o.Alpha == 1e-9 {
				continue
			}
			o.TextOnly = true
			o.Text = func(t svgpix.Text) {
				// a word belongs to the band its line is in
				if (t.Y >= s.p0 && t.Y < s.p1 || len(b.list) == 1) && t.X >= held.x0-1 && t.X <= held.x1+1 && t.Y >= held.y0 && t.Y <= held.y1+1 {
					w := word{s: t.S, x: t.X, y: t.Y, size: t.Size, anchor: t.Anchor, bold: t.Bold,
						fg: t.Colour, alpha: t.Alpha, box: box, row: repeated && len(b.list) == 1, selected: selected, part: part, key: row,
						caption: len(f.Hits) == 1 && !repeated}
					if w.row {
						// a label stays off the frame around its drawing
						if in := held.inside(); in.W > 0 && in.H > 0 {
							w.box = in
						}
					}
					c.words = append(c.words, w)
				}
			}
			d.Draw(c.p.im, o)
		}
	}
	if own := c.words[start:]; columnar(own) {
		in := held.inside()
		if in.W <= 0 || in.H <= 0 {
			in = box
		}
		fixed := slices.ContainsFunc(own, func(t word) bool { return !t.row })
		original := slices.Clone(own)
		if rows := tableRows(own); !settle(rows, in) && listable && !fixed {
			c.words = c.words[:start]
			return tableRows(original)
		}
	}
	if len(docs) == 0 {
		return nil
	}
	first, last := b.list[0], b.list[len(b.list)-1]
	all := frect{b.x(f.ViewBox[0]) - 2, first.p0 - 2, b.x(f.ViewBox[0]+f.ViewBox[2]) + 2, last.p1 + 2}
	for _, s := range b.list {
		maphash.WriteComparable(&h, s)
	}
	maphash.WriteComparable(&h, [2]float64{b.ox, b.kx})
	c.items = append(c.items, paintItem{itemKey{all.pixels(), h.Sum64()}, func(im *svgpix.Image) {
		x0, y0, x1, y1 := im.Bounds()
		defer im.Clip(x0, y0, x1, y1)
		left, right := max(int(math.Floor(held.x0)), x0), min(int(math.Ceil(held.x1)), x1)
		for i, s := range b.list {
			top, bottom := int(math.Round(s.p0)), int(math.Round(s.p1))
			if i == 0 {
				top = int(math.Floor(s.p0))
			}
			if i == len(b.list)-1 {
				bottom = int(math.Ceil(s.p1))
			}
			if max(top, y0) >= min(bottom, y1) || left >= right {
				continue
			}
			im.Clip(left, max(top, y0), right, min(bottom, y1))
			for j, d := range docs {
				o := options(layers[j], b, s)
				o.Image = c.imageFor(f)
				if o.Alpha != 1e-9 {
					d.Draw(im, o)
				}
			}
		}
	}})
	return nil
}

// shape adds one painted polygon.
func (c *composer) shape(at frect, fill svgpix.RGB, radius float64, edge float64) {
	poly := svgpix.RoundRect(at.x0, at.y0, at.w(), at.h(), radius)
	if len(poly) == 0 {
		return
	}
	var h maphash.Hash
	h.SetSeed(pixSeed)
	maphash.WriteComparable(&h, at)
	maphash.WriteComparable(&h, fill)
	maphash.WriteComparable(&h, [2]float64{radius, edge})
	c.items = append(c.items, paintItem{itemKey{at.pixels().Inset(-2), h.Sum64()}, func(im *svgpix.Image) {
		polys := [][]svgpix.Point{poly}
		if edge > 0 {
			polys = svgpix.Stroke(polys, []bool{true}, edge, false)
		}
		im.Polys(polys, false, fill, 1, nil)
	}})
}

func (c *composer) focusRing(at frect) {
	c.shape(frect{at.x0 + 0.5, at.y0 + 0.5, at.x1 - 0.5, at.y1 - 0.5}, svgpix.RGB{R: 255, G: 255, B: 255}, 3, 2)
}

// screen lays a screen out in a room: on its art, or as a column.
func (c *composer) screen(s *gplus.Screen, room frect, cx ctx, depth int) {
	if depth > maxDepth {
		return
	}
	f := c.frame(s.Art)
	if !f.ok {
		// a column of characters stays inside its room: it does not take the frame around it
		c.column(s.Nodes, ofCells(room.inside()), 0, cx)
		return
	}
	loose := unanchored(s.Nodes, 0)
	if len(loose) > 0 {
		// what has no place on the drawing has rows of its own below
		nat, _ := c.r.measureColumn(loose, room.cells().W, 0, cx)
		h := math.Min(float64(nat*sy), room.h()/4)
		c.column(loose, frect{room.x0, room.y1 - h, room.x1, room.y1}, 0, cx)
		room.y1 -= h
	}
	b := fitArt(f.ViewBox, room, c.ay)
	c.onArt(s, f, b, cx, depth)
}

// onArt paints a screen's drawing and puts each part where its anchor is.
func (c *composer) onArt(s *gplus.Screen, f pixFrame, b bands, cx ctx, depth int) {
	art := b.rect(f.ViewBox)
	c.drawing(f, b, art.cells(), false)
	c.hits(cx.scope, s.Art, f.Frame, b)
	anchored(s.Nodes, 0, func(n *gplus.Node) {
		if q := f.Boxes[n.Anchor]; len(q) == 4 {
			c.node(n, b.rect(q), cx, depth+1)
		}
	})
}

func (c *composer) hits(scope string, d *gplus.Drawing, f mudart.Frame, b bands) {
	tmp := newCanvas(0, 0, false, layout.Attr{})
	var ring []frect
	hits(tmp, scope, d, f, func(h mudart.Hit, i int) layout.Rect {
		at := b.rect([]float64{h.X, h.Y, h.W, h.H})
		ring = append(ring, at)
		return at.cells()
	}, func(string) bool { return false })
	for i, k := range tmp.ctl {
		if c.r.focused(k.ID) && i < len(ring) {
			c.focusRing(ring[i])
		}
	}
	c.ctl = append(c.ctl, tmp.ctl...)
}

// column gives a column's parts their rooms, by the same rules as in cells.
func (c *composer) column(kids []*gplus.Node, room frect, gap int, cx ctx) {
	at := room.cells()
	var h []int
	switch {
	case cx.textH > 0 && holdsAny(kids) && cx.raised:
		kids, h = c.r.raise(kids, at.W, at.H, gap, cx)
	case cx.textH > 0 && holdsAny(kids):
		kids, h = c.r.share(kids, at.W, at.H, gap, cx)
	default:
		if c.short(kids, at, gap, cx) {
			// first the rows of buttons close up; a column that still does not fit, and holds
			// no columns of its own, scrolls to what has the keyboard as it would in cells
			cx.compact = true
			if c.short(kids, at, gap, cx) && !slices.ContainsFunc(kids, func(k *gplus.Node) bool { return branches(k, 0) }) &&
				slices.ContainsFunc(kids, func(k *gplus.Node) bool { return operable(k, 0) }) {
				c.scrolls(kids, at, gap, cx)
				return
			}
		}
		h = c.r.heights(kids, at.W, at.H, gap, cx)
		// still too much: the tallest give way, so that every part has a place and each that
		// has columns of its own can do the same inside it
		over := gap*max(len(h)-1, 0) - at.H
		for _, v := range h {
			over += v
		}
		for ; over > 0; over-- {
			tall := 0
			for i, v := range h {
				if v > h[tall] {
					tall = i
				}
			}
			if h[tall] <= 1 {
				break
			}
			h[tall]--
		}
	}
	y := at.Y
	for i, k := range kids {
		if h[i] <= 0 || y >= at.Y+at.H {
			continue
		}
		c.node(k, ofCells(layout.Rect{X: at.X, Y: y, W: at.W, H: min(h[i], at.Y+at.H-y)}), cx, cx.depth+1)
		y += h[i] + gap
	}
}

// flow2 reports a row of buttons, also where one stands in a column of its own.
func flow2(n *gplus.Node) bool {
	return len(n.Children) > 0 && !slices.ContainsFunc(n.Children, func(k *gplus.Node) bool {
		if k.Widget == "vbox" && len(k.Children) == 1 {
			k = k.Children[0]
		}
		return k.Widget != "button" && k.Widget != "toggle" && !(k.Widget == "drawing" && len(k.Events) > 0 || k.Widget == "drawing" && k.Drawing != nil && len(k.Drawing.Hits) > 0)
	})
}

// branches reports whether a part has columns side by side inside it (rows of a few small things
// are not columns).
func branches(n *gplus.Node, depth int) bool {
	if n == nil || depth > maxDepth {
		return false
	}
	column := func(k *gplus.Node) bool { return k.Widget == "vbox" && len(k.Children) > 1 }
	if n.Slot != nil || n.Widget == "textport" || n.Widget == "hbox" && len(n.Children) > 1 && slices.ContainsFunc(n.Children, column) {
		return true
	}
	return slices.ContainsFunc(n.Children, func(k *gplus.Node) bool { return branches(k, depth+1) })
}

// paintedHeight is the rows a drawing asks for where it is painted to the size of its room: its
// proportions, and it does with a few.
func (r *renderer) paintedHeight(n *gplus.Node, w int) (nat, least int) {
	if d := n.Drawing; d != nil && r.o.Art != nil {
		if doc := r.o.Art(d.Package, d.Art); doc != nil {
			if k := r.resolve(d, true); k != nil && k.ok {
				vb := k.pix.ViewBox
				nat = max(min(int(float64(w)*vb[3]/(2*vb[2])+0.5), maxDrawnRows), 1)
				if len(d.Hits) > 0 {
					return min(nat, 3), 1
				}
				return nat, min(nat, 3)
			}
		}
	}
	nat = r.drawingHeight(n, w, ctx{})
	return nat, nat
}

// operable reports whether a part has something the player can use.
func operable(n *gplus.Node, depth int) bool {
	if n == nil || depth > maxDepth {
		return false
	}
	if len(n.Events) > 0 || n.Drawing != nil && len(n.Drawing.Hits) > 0 {
		return true
	}
	return slices.ContainsFunc(n.Children, func(k *gplus.Node) bool { return operable(k, depth+1) })
}

// short reports whether a column's parts cannot all be given the least they do with.
func (c *composer) short(kids []*gplus.Node, at layout.Rect, gap int, cx ctx) bool {
	_, least := c.r.measureColumn(kids, at.W, gap, cx)
	return least > at.H
}

// scrolls draws a column in characters, in a part that scrolls.
func (c *composer) scrolls(kids []*gplus.Node, at layout.Rect, gap int, cx ctx) {
	r := c.r
	cx.flat, cx.painted, cx.compact = false, false, false
	_, least := r.measureColumn(kids, at.W, gap, cx)
	id := ""
	if len(kids) > 0 {
		id = kids[0].ID
	}
	c.after = append(c.after, func(cv *canvas) {
		q := layout.Rect{X: c.area.X + at.X, Y: c.area.Y + at.Y, W: min(at.W, c.area.W-at.X), H: min(at.H, c.area.H-at.Y)}
		s := cx
		s.s = over(s.s)
		own := c.apart(cv)
		r.viewport(own, "p:"+s.scope+id, q, least, s.s.base, func(v *canvas) {
			r.column(v, kids, layout.Rect{W: q.W, H: v.g.H}, gap, s)
		})
		c.take(cv, own)
	})
}

func rgbOf(a layout.Color, or svgpix.RGB) svgpix.RGB {
	if a.Kind != layout.RGB {
		return or
	}
	return svgpix.RGB{R: a.R, G: a.G, B: a.B}
}

// node paints or lays out one part in its room.
func (c *composer) node(n *gplus.Node, room frect, cx ctx, depth int) {
	room = c.held(room)
	if n == nil || depth > maxDepth || room.w() < 2 || room.h() < 2 || c.r.spent() {
		return
	}
	cx.depth = depth
	r := c.r
	at := room.cells()
	if t := propText(n, "title"); t != "" && n.Widget != "drawing" {
		line, a := layout.Rect{X: at.X, Y: at.Y, W: at.W, H: 1}, cx.s.accent
		a.BG = layout.Color{}
		c.after = append(c.after, func(cv *canvas) {
			own := c.apart(cv)
			own.text(c.area.X+line.X, c.area.Y+line.Y, line.W, t, a)
			c.take(cv, own)
		})
		room.y0 += sy
		at = room.cells()
	}
	if panelled := cx.flat && n.Widget == "vbox" && heading(n); panelled {
		c.panel(room, cx)
	}
	if cx.flat {
		switch n.Widget {
		case "list", "table", "log":
			c.panel(room, cx)
		case "bar", "gauge":
			if c.meter(n, room, cx) {
				return
			}
		}
	}
	switch n.Widget {
	case "textport":
		c.text, c.has = room.inside(), true
	case "slot":
		if s := n.Slot; s != nil {
			inner := cx
			inner.s, inner.pkg = r.style(s.Tokens), s.Package
			if cx.flat {
				inner.s = panelled(inner.s)
			}
			c.screen(s, room, inner, depth+1)
		}
	case "vbox":
		c.column(n.Children, room, max(cells(n, "gap", 16), 0), cx)
	case "hbox", "grid":
		var cols []int
		per := len(n.Children)
		// buttons that share their row by weight fill it, as on the desktop
		wrapped := n.Widget == "hbox" && flow(n.Children) && !(cx.flat && slices.ContainsFunc(n.Children, func(k *gplus.Node) bool { return weight(k) > 0 }))
		if n.Widget == "grid" {
			per = gridColumns(n, at.W)
		} else if !wrapped {
			cols = c.r.boxColumns(n, at.W, cx)
		}
		switch {
		case wrapped:
			rects, _ := flowRows(n.Children, at.W)
			for i, k := range n.Children {
				q := rects[i]
				c.node(k, ofCells(layout.Rect{X: at.X + q.X, Y: at.Y + q.Y, W: q.W, H: 1}), cx, depth+1)
			}
		case n.Widget == "hbox" && cols == nil:
			c.column(n.Children, room, 0, cx)
		case n.Widget == "hbox":
			x, gap := at.X, max(cells(n, "gap", 8), 1)
			for i, k := range n.Children {
				c.node(k, ofCells(layout.Rect{X: x, Y: at.Y, W: min(cols[i], at.X+at.W-x), H: at.H}), cx, depth+1)
				x += cols[i] + gap
			}
		default:
			w, y := max((at.W-(per-1))/per, 1), at.Y
			for i := 0; i < len(n.Children) && y < at.Y+at.H; i += per {
				row := n.Children[i:min(i+per, len(n.Children))]
				h := 0
				for _, k := range row {
					nat, _ := r.measure(k, w, cx)
					h = max(h, nat)
				}
				for j, k := range row {
					c.node(k, ofCells(layout.Rect{X: at.X + j*(w+1), Y: y, W: w, H: min(h, at.Y+at.H-y)}), cx, depth+1)
				}
				y += h
			}
		}
	case "stack":
		for _, k := range n.Children {
			c.node(k, room, cx, depth+1)
		}
	case "button", "toggle":
		c.button(n, room, cx)
	case "viewscreen":
		c.viewscreen(n, room, cx)
	case "drawing":
		if f := c.frame(n.Drawing); f.ok {
			b := fitArt(f.ViewBox, room, c.ay)
			if n.Anchor != "" && room.w() > 0 && room.h() > 0 {
				// what is anchored fills its place, as on the desktop, whatever the shape of
				// either: a view fills its window from edge to edge
				vb := f.ViewBox
				b = bands{ox: room.x0, kx: room.w() / vb[2], vx: vb[0], list: []band{{vb[1], vb[1] + vb[3], room.y0, room.y1}}}
			}
			if cx.flat && at.H <= 4 && len(n.Drawing.Hits) > 0 {
				// a button that is a drawing fills its place, however flat: its words are
				// the terminal's own, whatever the shape does
				vb := f.ViewBox
				b = bands{ox: room.x0, kx: room.w() / vb[2], vx: vb[0], list: []band{{vb[1], vb[1] + vb[3], room.y0, room.y0 + oddRows(room.h())}}}
			}
			// a table: in the room it was given, not the shape it was drawn
			if rows := c.drawing(f, b, at, true); rows != nil {
				c.list(rows, room.inside(), n, f.Frame, cx)
				return
			}
			c.hits(cx.scope, n.Drawing, f.Frame, b)
			// what is anchored to a layer of the drawing is placed over it (3.2.21): a viewscreen in its window
			for _, k := range n.Children {
				if q := f.Boxes[k.Anchor]; k.Anchor != "" && len(q) == 4 {
					c.node(k, b.rect(q), cx, depth+1)
				}
			}
			return
		}
		fallthrough
	default:
		// words, rows, bars and the like are the cell renderer's, on what is behind them
		s := cx
		c.after = append(c.after, func(cv *canvas) {
			q := layout.Rect{X: c.area.X + at.X, Y: c.area.Y + at.Y, W: min(at.W, c.area.W-at.X), H: min(at.H, c.area.H-at.Y)}
			s.s = over(s.s)
			s.s.onArt = true
			// drawn apart first, then only the cells it wrote on are taken: the rest keeps the
			// picture's full detail
			own := c.apart(cv)
			r.node(own, n, q, s)
			c.take(cv, own)
		})
	}
}

// heading reports whether a column begins with a title of its own: a panel of the screen.
func heading(n *gplus.Node) bool {
	if propText(n, "title") != "" {
		return true
	}
	if len(n.Children) < 2 {
		return false
	}
	k := n.Children[0]
	return (k.Widget == "drawing" || k.Widget == "label") && len(k.Events) == 0 && cells(k, "size", 16) > 0 && words(k) != ""
}

// panel is the ground a part of a screen with no drawing stands on, with its frame.
func (c *composer) panel(room frect, cx ctx) {
	at := frect{room.x0 - 1, room.y0, room.x1 + 1, room.y1}
	c.shape(at, rgbOf(cx.s.panel, svgpix.RGB{R: 23, G: 28, B: 38}), 4, 0)
	c.shape(frect{at.x0 + 0.5, at.y0 + 0.5, at.x1 - 0.5, at.y1 - 0.5}, rgbOf(mix(cx.s.panel, cx.s.rule, 0.45), svgpix.RGB{R: 60, G: 70, B: 90}), 4, 1)
}

// meter paints a bar or a gauge: its words on one line, the track under them where there is a
// second, else beside the label. false: it has nothing to measure, and is written instead.
func (c *composer) meter(n *gplus.Node, room frect, cx ctx) bool {
	v, has := n.Props["value"].(float64)
	at := room.inside()
	if !has || n.Unavailable != "" || at.W < 6 || at.H < 1 {
		return false
	}
	hi := propNum(n, "max", 100)
	frac := 0.0
	if hi > 0 {
		frac = math.Max(0, math.Min(v/hi, 1))
	}
	fill, own := chosen(n, cx.s)
	if !own {
		switch {
		case frac < 0.25:
			fill = cx.s.alarm
		case frac < 0.5:
			fill = cx.s.caution
		default:
			fill = cx.s.ok
		}
	}
	label, value := Clean(nz(propText(n, "label"), n.Name)), number(v)+"/"+number(hi)
	line := float64(at.Y * sy)
	x0, x1 := float64(at.X*sx), float64((at.X+at.W)*sx)
	say := func(s string, x float64, anchor, y int, box layout.Rect) {
		c.words = append(c.words, word{s: s, x: x, y: float64(y*sy) + 0.85*sy, size: sy, anchor: anchor, caption: true,
			fg: rgbOf(cx.s.ink, svgpix.RGB{R: 220, G: 230, B: 240}), alpha: 1, box: box})
	}
	row := layout.Rect{X: at.X, Y: at.Y, W: at.W, H: 1}
	t0, t1 := line+sy*0.25, line+sy*0.75
	if at.H > 1 {
		t0, t1 = line+sy*1.2, line+sy*1.7
		say(label, x0, -1, at.Y, layout.Rect{X: at.X, Y: at.Y, W: max(at.W-1, 1), H: 1})
		// the value beside the label, else under the track
		switch {
		case textWidth(label)+textWidth(value)+1 < at.W:
			say(value, x1, 1, at.Y, row)
		case at.H > 2:
			say(value, x0, -1, at.Y+2, layout.Rect{X: at.X, Y: at.Y + 2, W: at.W, H: 1})
		}
	} else {
		// the label has a third of the line, or more while the track keeps a few cells
		vw := textWidth(value)
		lw := min(textWidth(label), max(at.W/3, at.W-vw-6))
		say(label, x0, -1, at.Y, layout.Rect{X: at.X, Y: at.Y, W: lw, H: 1})
		if at.W-lw-vw >= 6 {
			say(value, x1, 1, at.Y, layout.Rect{X: at.X + at.W - vw, Y: at.Y, W: vw, H: 1})
			x1 -= float64((vw + 1) * sx)
		}
		x0 += float64((lw + 1) * sx)
	}
	if x1-x0 > 4 {
		c.shape(frect{x0, t0, x1, t1}, rgbOf(mix(cx.s.panel, cx.s.ink, 0.18), svgpix.RGB{R: 50, G: 56, B: 68}), (t1-t0)/2, 0)
		if w := (x1 - x0) * frac; w >= 1 {
			c.shape(frect{x0, t0, x0 + w, t1}, rgbOf(fill, svgpix.RGB{R: 111, G: 207, B: 151}), math.Min((t1-t0)/2, w/2), 0)
		}
	}
	return true
}

// apart is an empty canvas the size of cv, for one part drawn in characters.
func (c *composer) apart(cv *canvas) *canvas {
	if c.scratch == nil {
		c.scratch = newCanvas(cv.g.W, cv.g.H, false, layout.Attr{})
		clear(c.scratch.g.Cells)
	}
	c.scratch.ctl = nil
	return c.scratch
}

// take puts the characters of own on the picture, each cell it used made one colour first, and
// leaves own empty.
func (c *composer) take(cv, own *canvas) {
	for y := range own.g.H {
		for x := range own.g.W {
			q := own.g.At(x, y)
			if q == (layout.Cell{}) {
				continue
			}
			if q.A.BG.Kind == layout.Default {
				i := (y-c.area.Y)*c.area.W + x - c.area.X
				if x < c.area.X || y < c.area.Y || x >= c.area.X+c.area.W || i >= len(c.p.means) {
					continue
				}
				m := c.p.means[i]
				q.A.BG = layout.Color{Kind: layout.RGB, R: m.R, G: m.G, B: m.B}
			}
			cv.g.Set(x, y, q)
			if i := (y-c.area.Y)*c.area.W + x - c.area.X; q.R != ' ' && x >= c.area.X && y >= c.area.Y && x < c.area.X+c.area.W && i < len(c.solid) {
				c.solid[i] = true
			}
		}
	}
	cv.ctl = append(cv.ctl, own.ctl...)
	clear(own.g.Cells)
}

// oddRows is the height of a button in a place h high: an even number of rows has no middle one
// for the words, which would sit on an edge of the shape, so it gives one up.
func oddRows(h float64) float64 {
	if n := int(math.Round(h / sy)); n > 0 && n%2 == 0 {
		return h - sy
	}
	return h
}

// button is a plain button: a rounded shape in the skin's colour with its words on it.
func (c *composer) button(n *gplus.Node, room frect, cx ctx) {
	r := c.r
	id := cx.scope + n.ID
	on, set := n.Props["enabled"].(bool)
	disabled := n.Disabled || set && !on || n.Unavailable != ""
	fill, own := chosen(n, cx.s)
	if !own {
		fill = cx.s.mark
		// a screen with no drawing: plain buttons are quiet, as on the desktop
		if value, _ := n.Props["value"].(bool); cx.flat && !value {
			fill = mix(cx.s.panel, cx.s.ink, 0.2)
		}
	}
	label := strings.TrimSuffix(strings.TrimPrefix(buttonText(n), "[ "), " ]")
	if n.Widget == "toggle" {
		v, _ := n.Props["value"].(bool)
		label = CheckMark(v, false) + label[3:]
	}
	switch value, _ := n.Props["value"].(bool); {
	case disabled && cx.flat:
		fill = mix(cx.s.panel, cx.s.ink, 0.07)
	case disabled:
		fill = mix(cx.s.rule, cx.s.panel, 0.65)
	case n.Widget == "toggle" && !value:
		fill = mix(fill, cx.s.panel, 0.6)
	}
	// no taller than a button is: three rows, and a gap to its neighbours
	h := oddRows(math.Min(room.h(), 3*sy))
	box := frect{room.x0 + 1, room.y0 + 0.5, room.x1 - 1, room.y0 + h - 0.5}
	if h <= sy {
		box.y0, box.y1 = room.y0, room.y0+h
	}
	c.shape(box, rgbOf(fill, svgpix.RGB{R: 90, G: 120, B: 160}), math.Min(box.h()/2.4, 6), 0)
	if r.focused(id) {
		c.focusRing(box)
	}
	ink := 1.0
	if disabled && cx.flat {
		ink = 0.55
	}
	c.words = append(c.words, word{s: label, x: box.x0 + box.w()/2, y: box.y0 + box.h()/2 + 0.35*sy, size: sy, anchor: 0, bold: !disabled, caption: true,
		fg: rgbOf(inkOn(fill), svgpix.RGB{}), alpha: ink, box: box.cells()})
	if len(n.Events) > 0 {
		k := Control{ID: id, Kind: n.Widget, Label: nz(n.Name, propText(n, "text")), Letter: n.Key,
			Event: gplus.Event{Target: n.ID, Event: n.Events[0]}, Disabled: disabled, Why: n.Unavailable, Rect: box.cells()}
		if n.Widget == "toggle" {
			v, _ := n.Props["value"].(bool)
			k.Event.Value = !v
		}
		c.ctl = append(c.ctl, k)
	}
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
	dirty := image.Rectangle{}
	full := image.Rect(0, 0, w*sx, h*sy)
	if key != p.key || p.last == nil {
		dirty = full
	} else {
		for k, n := range now {
			if p.last[k] != n {
				dirty = dirty.Union(k.r)
			}
		}
		for k, n := range p.last {
			if now[k] != n {
				dirty = dirty.Union(k.r)
			}
		}
	}
	p.key, p.last = key, now
	dirty = dirty.Intersect(full)
	p.Painted = 0
	if dirty.Empty() {
		return
	}
	cx0, cy0, cx1, cy1 := dirty.Min.X/sx, dirty.Min.Y/sy, (dirty.Max.X+sx-1)/sx, (dirty.Max.Y+sy-1)/sy
	im := p.im
	im.Clip(cx0*sx, cy0*sy, cx1*sx, cy1*sy)
	im.Refill()
	im.Fill(bg)
	area := image.Rect(cx0*sx, cy0*sy, cx1*sx, cy1*sy)
	for _, it := range c.items {
		if it.r.Overlaps(area) {
			if c.r.late() {
				// what is not painted is painted by a later frame
				c.r.degraded, p.last = true, nil
				break
			}
			it.paint(im)
		}
	}
	convert := p.Convert
	if convert == nil {
		convert = cellpix.Convert
	}
	o := cellpix.Options{Tier: p.Tier, Indexed: indexed, FontInk: p.FontInk}
	var block cellpix.Block
	for y := cy0; y < cy1; y++ {
		for x := cx0; x < cx1; x++ {
			var r, g, b int
			for j := range sy {
				row := im.Pix[(y*sy+j)*im.W+x*sx:][:sx]
				copy(block[j*sx:], row)
				for _, q := range row {
					r, g, b = r+int(q.R), g+int(q.G), b+int(q.B)
				}
			}
			p.cells[y*w+x] = convert(&block, o)
			p.means[y*w+x] = svgpix.RGB{R: uint8(r / (sx * sy)), G: uint8(g / (sx * sy)), B: uint8(b / (sx * sy))}
		}
	}
	p.Painted = (cx1 - cx0) * (cy1 - cy0)
}

func luma(c svgpix.RGB) int { return (299*int(c.R) + 587*int(c.G) + 114*int(c.B)) / 1000 }

// legible is a text colour that reads on bg, as near c as it can be.
func legible(c, bg svgpix.RGB) svgpix.RGB {
	d := luma(c) - luma(bg)
	if d < 0 {
		d = -d
	}
	if d >= 70 {
		return c
	}
	to := 255
	if luma(bg) > 128 {
		to = 0
	}
	for _, f := range []int{50, 75, 100} {
		m := func(v uint8) uint8 { return uint8((int(v)*(100-f) + to*f) / 100) }
		n := svgpix.RGB{R: m(c.R), G: m(c.G), B: m(c.B)}
		if e := luma(n) - luma(bg); e >= 70 || e <= -70 || f == 100 {
			return n
		}
	}
	return c
}

// under is the colour behind a character of a word: the picture on the line through the middle of
// the word's own type, where the words would be painted, so that a cell half off a bar still reads
// as on the bar.
func (c *composer) under(x, row int, middle float64) svgpix.RGB {
	y := max(min(int(middle), row*sy+sy-2), row*sy+1)
	var r, g, b []int
	for _, d := range [][2]int{{0, -1}, {sx - 1, -1}, {1, 0}, {2, 0}, {0, 1}, {sx - 1, 1}} {
		q := c.p.im.Pix[(y+d[1])*c.p.im.W+x*sx+d[0]]
		r, g, b = append(r, int(q.R)), append(g, int(q.G)), append(b, int(q.B))
	}
	// the median of each: a thin line or a speck there does not colour the cell
	mid := func(v []int) uint8 { slices.Sort(v); return uint8((v[2] + v[3]) / 2) }
	q := svgpix.RGB{R: mid(r), G: mid(g), B: mid(b)}
	if c.p.key.indexed {
		x := display.Xterm256(int(display.Fast256(display.RGB{R: q.R, G: q.G, B: q.B})))
		q = svgpix.RGB{R: x.R, G: x.G, B: x.B}
	}
	return q
}

// write puts the words on the picture, the largest first: each at its place, kept inside what it
// belongs to, moved a row or a few columns aside rather than written over another.
func (c *composer) write(cv *canvas) {
	w, h := c.area.W, c.area.H
	used := make([]bool, w*h)
	copy(used, c.solid)
	if c.has {
		for y := max(c.text.Y, 0); y < min(c.text.Y+c.text.H, h); y++ {
			for x := max(c.text.X, 0); x < min(c.text.X+c.text.W, w); x++ {
				used[y*w+x] = true
			}
		}
	}
	// The fixed words first, larger type before smaller and the drawing's order among equals.
	// Then the labels of rows: the chosen one, then the last drawn first, which is the nearest.
	var order, labels, chosen []int
	for i := range c.words {
		switch t := &c.words[i]; {
		case t.row && t.selected:
			chosen = append(chosen, i)
		case t.row:
			labels = append(labels, i)
		default:
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(math.Round(c.words[b].size), math.Round(c.words[a].size))
	})
	slices.Reverse(labels)
	order = append(append(order, chosen...), labels...)
	free := func(x, y, n int) bool {
		if y < 0 || y >= h || x < 0 || x+n > w {
			return false
		}
		for i := max(x-1, 0); i < min(x+n+1, w); i++ {
			if used[y*w+i] {
				return false
			}
		}
		return true
	}
	c.p.Dropped = 0
	put := func(t *word, s string, col, row int) {
		n := textWidth(s)
		// a name on a picture has one dark ground of its own, whatever is behind each letter
		var ground svgpix.RGB
		if t.row && n > 0 {
			var r, g, b int
			for i := col; i < col+n; i++ {
				q := c.under(i, row, t.y-0.34*t.size)
				r, g, b = r+int(q.R), g+int(q.G), b+int(q.B)
			}
			ground = svgpix.RGB{R: uint8(r / n / 3), G: uint8(g / n / 3), B: uint8(b / n / 3)}
		}
		for i := col; i < col+n; i++ {
			used[row*w+i] = true
		}
		x := col
		for _, ch := range s {
			if !Printable(ch) {
				continue
			}
			bg := ground
			if !t.row {
				bg = c.under(x, row, t.y-0.34*t.size)
			}
			fg := t.fg
			if t.alpha < 0.99 {
				m := func(a, b uint8) uint8 { return uint8(float64(b) + (float64(a)-float64(b))*t.alpha) }
				fg = svgpix.RGB{R: m(fg.R, bg.R), G: m(fg.G, bg.G), B: m(fg.B, bg.B)}
			}
			fg = legible(fg, bg)
			a := layout.Attr{Bold: t.bold, FG: layout.Color{Kind: layout.RGB, R: fg.R, G: fg.G, B: fg.B},
				BG: layout.Color{Kind: layout.RGB, R: bg.R, G: bg.G, B: bg.B}}
			x += cv.put(c.area.X+x, c.area.Y+row, c.area.X+col+n, ch, a)
		}
	}
	// one place for a line: where it should be, else close by
	place := func(t *word, s string, col, row, lo, hi int) bool {
		n := textWidth(s)
		if n == 0 || n > w {
			return false
		}
		if n > hi-lo {
			return false
		}
		col = max(min(col, hi-n), lo)
		col = max(min(col, w-n), 0)
		for _, dy := range []int{0, -1, 1} {
			for _, dx := range []int{0, -1, 1, -2, 2, -3, 3} {
				y := row + dy
				if dy != 0 && (y < t.box.Y || y >= t.box.Y+t.box.H) {
					continue
				}
				if col+dx >= lo && col+dx+n <= hi && free(col+dx, y, n) {
					put(t, s, col+dx, y)
					return true
				}
			}
		}
		return false
	}
	// Names on a picture keep clear of one another by two columns and a row, and are few: the
	// chosen one and the nearest. Plain short names (places on a chart) go on while they cover
	// little of the picture; where names carry more with them (a range) there are no more.
	var marks []layout.Rect
	names, ink, long := map[layout.Rect]int{}, map[layout.Rect]int{}, map[layout.Rect]bool{}
	for i := range c.words {
		if t := &c.words[i]; t.row && strings.Contains(t.s, "  ") {
			long[t.box] = true
		}
	}
	label := func(t *word, s string, col, row int) bool {
		n := textWidth(s)
		lo, hi := max(t.box.X, 0), min(t.box.X+t.box.W, w)
		if n == 0 || n > hi-lo || names[t.box] >= fewNames && (long[t.box] || ink[t.box]+n > t.box.W*t.box.H*inkShare/100) {
			return false
		}
		col = max(min(col, hi-n), lo)
		for _, dy := range []int{0, 1, -1} {
			y := row + dy
			if y < t.box.Y || y >= t.box.Y+t.box.H || !free(col, y, n) {
				continue
			}
			if slices.ContainsFunc(marks, func(m layout.Rect) bool {
				return y >= m.Y-1 && y <= m.Y+1 && col < m.X+m.W+2 && m.X < col+n+2
			}) {
				continue
			}
			marks = append(marks, layout.Rect{X: col, Y: y, W: n, H: 1})
			names[t.box], ink[t.box] = names[t.box]+1, ink[t.box]+n
			put(t, s, col, y)
			return true
		}
		return false
	}
	for _, i := range order {
		t := &c.words[i]
		s := Clean(t.s)
		if s == "" || t.alpha < 0.08 {
			continue
		}
		lo, hi := max(t.box.X, 0), min(t.box.X+t.box.W, w)
		row := int(math.Floor((t.y - 0.34*t.size) / sy))
		if t.box.H > 0 {
			row = max(min(row, t.box.Y+t.box.H-1), t.box.Y)
		}
		row = max(min(row, h-1), 0)
		if lo >= w || hi <= lo {
			c.p.Dropped++
			continue
		}
		col := t.column
		if t.row {
			// the whole label, else its name alone (what is before a wide space), else nothing
			// (a long one on a narrow picture is its name alone from the start)
			name, _, more := strings.Cut(s, "  ")
			if more && !t.selected && textWidth(s) > t.box.W*2/5 {
				s = name
			}
			if !label(t, s, col(textWidth(s)), row) && !(more && label(t, name, col(textWidth(name)), row)) {
				c.p.Dropped++
			}
			continue
		}
		if textWidth(s) > hi-lo && strings.Contains(s, "  ") {
			s = strings.Join(strings.Fields(s), " ")
		}
		// what stands just before it (the next button's words) keeps a space from it
		if lo > 0 && lo < hi-1 && used[row*w+lo-1] {
			lo++
		}
		// wide spacing meant for wide type is narrowed
		for strings.Contains(s, "   ") {
			s = strings.ReplaceAll(s, "   ", "  ")
		}
		// too wide for its part and the part is tall enough: two lines
		if textWidth(s) > hi-lo && t.box.H >= 2 {
			if words := strings.Fields(s); len(words) > 1 {
				k, best := 1, 1<<30
				for j := 1; j < len(words); j++ {
					a, b := textWidth(strings.Join(words[:j], " ")), textWidth(strings.Join(words[j:], " "))
					if max(a, b) < best {
						k, best = j, max(a, b)
					}
				}
				top := max(min(row, t.box.Y+t.box.H-2), t.box.Y)
				a, b := strings.Join(words[:k], " "), strings.Join(words[k:], " ")
				if best <= hi-lo && place(t, a, col(textWidth(a)), top, lo, hi) {
					if !place(t, b, col(textWidth(b)), top+1, lo, hi) {
						c.p.Dropped++
					}
					continue
				}
			}
		}
		// never wider than its own part
		if textWidth(s) > hi-lo {
			switch {
			case t.caption:
				s = abbreviate(s, hi-lo)
			case t.named:
				s = cutName(s, hi-lo)
			default:
				s = cut(s, hi-lo)
			}
		}
		if place(t, s, col(textWidth(s)), row, lo, hi) {
			continue
		}
		// shortened, as a last resort
		at := max(min(col(textWidth(s)), hi-1), lo)
		n := 0
		for at+n < hi && !used[row*w+at+n] {
			n++
		}
		if at+n < hi {
			n-- // a space before what stopped it
		}
		if n >= 3 && row >= 0 {
			put(t, cut(s, n), at, row)
		}
		c.p.Dropped++
	}
}

// pixels draws the screen in pixels in area and returns where the text goes. ok is false when the
// screen is not a drawing, or the room or the terminal cannot show it that way; nothing is drawn
// then.
func (r *renderer) pixels(cv *canvas, area layout.Rect) (layout.Rect, bool) {
	p := r.o.Pixels
	if p == nil || r.o.ASCII || r.o.Depth < layout.Depth256 || len(r.m.Screens) == 0 {
		return layout.Rect{}, false
	}
	s := r.m.Screens[0]
	// no drawing of the screen's own: its layout is painted as it flows
	flat := s.Art == nil
	if !flat && len(r.m.Screens) != 1 {
		return layout.Rect{}, false
	}
	least := pixCols
	if flat {
		least = flowCols
	}
	room, side := area, layout.Rect{}
	scratch := newCanvas(cv.g.W, cv.g.H, false, layout.Attr{})
	if m := r.beside(area.W); m != "" {
		room, side = r.sideColumn(scratch, area, m)
		// text nobody asked to have beside does not cost the screen its painting
		if room.W < least && r.o.Textport != "left" && r.o.Textport != "right" {
			room, side = area, layout.Rect{}
		}
	}
	if room.W < least || room.H < pixRows {
		return layout.Rect{}, false
	}
	c := r.composer(p, room)
	cx := r.screenCtx(s)
	cx.minCol, cx.painted = pixColumn, true
	var f pixFrame
	if flat {
		cx.flat, cx.s = true, panelled(cx.s)
	} else if f = c.frame(s.Art); !f.ok {
		return layout.Rect{}, false
	}
	need := r.needH
	if r.o.Raised {
		need = max(need, room.H*raisedShare/100)
	}
	if side.W > 0 {
		need = 0
	}
	pw, ph := float64(room.W*sx), float64(room.H*sy)
	anchor := r.m.Textport.Anchor
	q := f.Boxes[anchor]
	vb := f.ViewBox
	switch {
	case flat:
		if !r.flowed(c, cx, side.W == 0, need) {
			return layout.Rect{}, false
		}
	case side.W == 0 && anchor != "" && len(q) == 4 && q[3] > 0 && q[1] < vb[1]+vb[3] && q[1]+q[3] > vb[1]:
		// what is of the textport's part inside the drawing
		top := math.Max(q[1], vb[1])
		q = []float64{q[0], top, q[2], math.Min(q[1]+q[3], vb[1]+vb[3]) - top}
		// across the room, and down: what is above and below the text keeps its scale, the text's
		// part takes the rest, and at least what the player's text keeps
		kx, ky := pw/vb[2], ph/vb[3]
		if ky > kx*c.ay*maxStretch {
			ky = kx * c.ay * maxStretch
		} else if kx > ky/c.ay*maxStretch {
			kx = ky / c.ay * maxStretch
		}
		above, below := q[1]-vb[1], vb[1]+vb[3]-q[1]-q[3]
		rest := (above + below) * ky
		text := math.Max(ph-rest, float64((need+1)*sy))
		squeeze := 1.0
		if rest > 0 {
			squeeze = (ph - text) / rest
		}
		// the screen keeps enough of its height to be read and used; a raised text takes the
		// rest of the way to that
		least := 0.62
		if r.o.Raised {
			least = 0.56
		}
		if squeeze < least {
			squeeze, text = least, ph-rest*least
		}
		y0 := above * ky * squeeze
		y1 := y0 + text
		b := bands{ox: (pw - vb[2]*kx) / 2, kx: kx, vx: vb[0]}
		if above > 0 {
			b.list = append(b.list, band{vb[1], q[1], 0, y0})
		}
		b.list = append(b.list, band{q[1], q[1] + q[3], y0, y1})
		if below > 0 {
			b.list = append(b.list, band{q[1] + q[3], vb[1] + vb[3], y1, y1 + below*ky*squeeze})
		}
		c.onArt(s, f, b, cx, 0)
	case side.W == 0:
		// no place for the text on the drawing: the drawing above, the text below
		h := float64((room.H - need) * sy)
		c.screen(s, frect{0, 0, pw, h}, cx, 0)
		if !c.has {
			c.text, c.has = layout.Rect{Y: room.H - need, W: room.W, H: need}, true
		}
	default:
		c.screen(s, frect{0, 0, pw, ph}, cx, 0)
	}
	if side.W == 0 {
		if !c.has || c.text.W < min(MinTextCols, area.W) || c.text.H < min(need, r.needH) || c.text.H < MinTextRows {
			return layout.Rect{}, false
		}
	} else {
		c.has = false
	}
	bg, _, ok := svgpix.Colour(s.Tokens["color.bg"])
	if !ok {
		bg = svgpix.RGB{}
		if flat {
			bg = svgpix.RGB{R: 13, G: 17, B: 22}
		}
	}
	c.emit(cv, bg)
	if s.Unavailable != "" {
		cv.text(room.X, room.Y, room.W, "("+s.Unavailable+")", cx.s.dim)
	}
	if side.W > 0 {
		sep := side.X - 1
		if side.X == area.X {
			sep = side.X + side.W
		}
		cv.fill(layout.Rect{X: sep, Y: area.Y, W: 1, H: area.H}, '│', layout.Attr{Dim: true})
		return side, true
	}
	text := c.text
	text.X, text.Y = text.X+room.X, text.Y+room.Y
	return text, true
}

// emit paints and converts what was composed, puts it on cv in the composer's room, writes the
// words over it and hands over the controls, kept inside the room.
func (c *composer) emit(cv *canvas, bg svgpix.RGB) {
	room, p := c.area, c.p
	c.render(bg, c.r.o.Depth < layout.DepthTrue)
	for y := range room.H {
		for x := range room.W {
			q := p.cells[y*room.W+x]
			cv.g.Set(room.X+x, room.Y+y, layout.Cell{R: q.R, A: layout.Attr{
				FG: layout.Color{Kind: layout.RGB, R: q.FG.R, G: q.FG.G, B: q.FG.B},
				BG: layout.Color{Kind: layout.RGB, R: q.BG.R, G: q.BG.G, B: q.BG.B}}})
		}
	}
	// controls drawn by the cell renderer are in the area's cells already
	first := len(cv.ctl)
	for _, fn := range c.after {
		fn(cv)
	}
	c.write(cv)
	drawn := append([]Control(nil), cv.ctl[first:]...)
	cv.ctl = cv.ctl[:first]
	for _, k := range c.ctl {
		// inside the screen, whatever the drawing said
		x0, y0 := max(k.Rect.X, 0), max(k.Rect.Y, 0)
		x1, y1 := min(k.Rect.X+k.Rect.W, room.W), min(k.Rect.Y+k.Rect.H, room.H)
		k.Rect = layout.Rect{}
		if x1 > x0 && y1 > y0 {
			k.Rect = layout.Rect{X: x0 + room.X, Y: y0 + room.Y, W: x1 - x0, H: y1 - y0}
		}
		cv.ctl = append(cv.ctl, k)
	}
	cv.ctl = append(cv.ctl, drawn...)
}

// flowed lays out screens that have no drawing, the text where their textport is (else below
// them) when it goes with them. false: there is no room for it that way.
func (r *renderer) flowed(c *composer, cx ctx, texted bool, need int) bool {
	var kids []*gplus.Node
	if len(r.m.Screens) == 1 {
		kids = r.m.Screens[0].Nodes
	} else {
		for i, s := range r.m.Screens {
			kids = append(kids, &gplus.Node{ID: "screen" + strconv.Itoa(i), Widget: "slot", Slot: s})
		}
	}
	if len(kids) == 0 {
		return false
	}
	room := layout.Rect{W: c.area.W, H: c.area.H}
	switch {
	case texted && holdsAny(kids) && r.o.Textport != "stacked":
		cx.textH, cx.textW = min(need, room.H), min(r.needW, room.W)
		if r.o.Raised {
			around := r.floorColumn(kids, room.W, 0, cx) - cx.textH
			cx.textH, cx.raised = max(r.needH, min(room.H*raisedShare/100, room.H-around)), true
		}
		if r.floorColumn(kids, room.W, 0, cx) > room.H {
			return false
		}
	case texted:
		room.H -= need
		c.text, c.has = layout.Rect{Y: room.H, W: room.W, H: need}, true
		if room.H < 8 {
			return false
		}
	}
	c.column(kids, ofCells(room), 0, cx)
	return true
}

// String says what the last frame did.
func (p *Pixels) String() string {
	return strconv.Itoa(p.Painted) + " cells painted, " + strconv.Itoa(p.Dropped) + " words short of room"
}

// viewscreen paints the picture a package draws for its viewscreen (a 3D view of the ships about it)
// into its room, filling it: what does not fit its shape is cut at the edges, not stretched. Until
// there is a picture the widget's fallback stands in (a dark glass with its name).
func (c *composer) viewscreen(n *gplus.Node, room frect, cx ctx) {
	at := room.pixels()
	if at.Dx() < 4 || at.Dy() < 4 {
		return
	}
	var img image.Image
	var id uint64
	if f := c.r.o.Viewscreen; f != nil {
		img, id = f(n.Hosts, at.Dx(), at.Dy())
	}
	glass := svgpix.RGB{R: 4, G: 5, B: 12}
	if img == nil || img.Bounds().Dx() < 1 || img.Bounds().Dy() < 1 {
		c.shape(room, glass, 0, 0)
		if t := propText(n, "label"); t != "" {
			q := room.cells()
			c.after = append(c.after, func(cv *canvas) {
				own := c.apart(cv)
				own.text(c.area.X+q.X, c.area.Y+q.Y+q.H/2, q.W, t, cx.s.dim)
				c.take(cv, own)
			})
		}
		return
	}
	var h maphash.Hash
	h.SetSeed(pixSeed)
	maphash.WriteComparable(&h, at)
	maphash.WriteComparable(&h, id)
	c.items = append(c.items, paintItem{itemKey{at.Inset(-1), h.Sum64()}, func(im *svgpix.Image) {
		sb := img.Bounds()
		sw, sh := float64(sb.Dx()), float64(sb.Dy())
		w, hh := float64(at.Dx()), float64(at.Dy())
		k := math.Max(w/sw, hh/sh) // the picture covers the box
		mx, my := float64(at.Min.X)+w/2, float64(at.Min.Y)+hh/2
		poly := []svgpix.Point{{X: float64(at.Min.X), Y: float64(at.Min.Y)}, {X: float64(at.Max.X), Y: float64(at.Min.Y)},
			{X: float64(at.Max.X), Y: float64(at.Max.Y)}, {X: float64(at.Min.X), Y: float64(at.Max.Y)}}
		im.Polys([][]svgpix.Point{poly}, false, glass, 1, func(x, y float64) (svgpix.RGB, float64) {
			u := sb.Min.X + int((x-mx)/k+sw/2)
			v := sb.Min.Y + int((y-my)/k+sh/2)
			if u < sb.Min.X || v < sb.Min.Y || u >= sb.Max.X || v >= sb.Max.Y {
				return glass, 1
			}
			r, g, b, _ := img.At(u, v).RGBA()
			return svgpix.RGB{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8)}, 1
		})
	}})
}
