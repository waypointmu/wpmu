// SPDX-License-Identifier: GPL-3.0-or-later

package svgpix

import (
	"image"
	"math"
	"strings"
)

// Text is a <text> of the drawing where it would be: X and Y are the anchor on the baseline, Size
// the height of the type, all in pixels. Anchor is -1 (starts there), 0 (centred) or 1 (ends).
type Text struct {
	S          string
	X, Y, Size float64
	Anchor     int
	Bold       bool
	Colour     RGB
	Alpha      float64
}

// Options say how to paint a document.
type Options struct {
	// To takes the document's units to pixels.
	To Matrix
	// Place and Opacity go on the group the document leaves for the caller; PlaceSet says to.
	Place    string
	PlaceSet bool
	Opacity  float64
	// MinStroke is the narrowest a stroke is painted, in pixels, so that fine lines survive a
	// large reduction; a narrower one is painted fainter.
	MinStroke float64
	// Alpha fades the whole document (0 means 1).
	Alpha float64
	Text  func(Text)
	// TextOnly paints nothing: only Text is told.
	TextOnly bool
	// Image reads a raster <image> the document names; nil, or an error, leaves such pictures out.
	// The document itself never reads a file: the caller supplies the pixels.
	Image func(href string) (image.Image, error)
}

type inherited struct {
	fill, stroke               paint
	fillOpacity, strokeOpacity float64
	strokeWidth, fontSize      float64
	opacity                    float64
	evenOdd, roundCap, bold    bool
	anchor                     string
	m                          Matrix
}

func (in inherited) with(p props) inherited {
	if p.fill.kind != paintInherit {
		in.fill = p.fill
	}
	if p.stroke.kind != paintInherit {
		in.stroke = p.stroke
	}
	set := func(into *float64, v float64) {
		if v >= 0 {
			*into = v
		}
	}
	set(&in.fillOpacity, p.fillOpacity)
	set(&in.strokeOpacity, p.strokeOpacity)
	set(&in.strokeWidth, p.strokeWidth)
	set(&in.fontSize, p.fontSize)
	if p.opacity >= 0 {
		in.opacity *= unit(p.opacity)
	}
	if p.evenOdd != 0 {
		in.evenOdd = p.evenOdd > 0
	}
	if p.roundCap != 0 {
		in.roundCap = p.roundCap > 0
	}
	if p.bold != 0 {
		in.bold = p.bold > 0
	}
	if p.anchor != "" {
		in.anchor = p.anchor
	}
	return in
}

// Draw paints the document on im, within im's clip.
func (d *Doc) Draw(im *Image, o Options) {
	in := inherited{fill: paint{kind: paintColour, alpha: 1}, stroke: paint{kind: paintNone}, fillOpacity: 1, strokeOpacity: 1,
		strokeWidth: 1, fontSize: 16, opacity: 1, m: o.To}
	if o.Alpha > 0 {
		in.opacity = unit(o.Alpha)
	}
	d.walk(im, &o, d.root, in, 0)
}

func (d *Doc) walk(im *Image, o *Options, e *element, in inherited, depth int) {
	if e == nil || e.hidden || depth > maxDepth || !o.TextOnly && im.Work <= 0 {
		return
	}
	in = in.with(e.props)
	if e.transform != nil {
		in.m = in.m.Mul(*e.transform)
	}
	if e.pos && o.PlaceSet {
		if o.Place != "" {
			in.m = in.m.Mul(transform(o.Place))
		}
		in.opacity *= unit(o.Opacity)
	}
	if in.opacity <= 0.001 {
		return
	}
	if t := e.text; t != nil {
		d.text(o, t, e, in)
		return
	}
	if len(e.path) > 0 && !o.TextOnly {
		d.shape(im, o, e.path, in)
	}
	if e.img != nil && !o.TextOnly {
		d.image(im, o, e.img, in)
	}
	for _, k := range e.kids {
		d.walk(im, o, k, in, depth+1)
	}
}

// image paints a raster <image> into its box: scaled by the transform, faded by the inherited
// opacity, clipped to the image's clip, and bounded by the work budget. The caller supplies the
// pixels (Options.Image).
func (d *Doc) image(im *Image, o *Options, ig *imageEl, in inherited) {
	if o.Image == nil || ig.w <= 0 || ig.h <= 0 || in.opacity <= 0.001 {
		return
	}
	src, err := o.Image(ig.href)
	if err != nil || src == nil {
		return
	}
	inv, ok := inverse(in.m)
	if !ok {
		return
	}
	p0 := in.m.Apply(ig.x, ig.y)
	p1 := in.m.Apply(ig.x+ig.w, ig.y)
	p2 := in.m.Apply(ig.x, ig.y+ig.h)
	p3 := in.m.Apply(ig.x+ig.w, ig.y+ig.h)
	minX := math.Min(math.Min(p0.X, p1.X), math.Min(p2.X, p3.X))
	maxX := math.Max(math.Max(p0.X, p1.X), math.Max(p2.X, p3.X))
	minY := math.Min(math.Min(p0.Y, p1.Y), math.Min(p2.Y, p3.Y))
	maxY := math.Max(math.Max(p0.Y, p1.Y), math.Max(p2.Y, p3.Y))
	bx0, by0 := max(int(math.Floor(minX)), im.x0), max(int(math.Floor(minY)), im.y0)
	bx1, by1 := min(int(math.Ceil(maxX)), im.x1), min(int(math.Ceil(maxY)), im.y1)
	if bx1 <= bx0 || by1 <= by0 {
		return
	}
	sb := src.Bounds()
	fw, fh := float64(ig.w), float64(ig.h)
	for y := by0; y < by1; y++ {
		for x := bx0; x < bx1; x++ {
			if im.Work <= 0 {
				return
			}
			im.Work--
			lp := inv.Apply(float64(x)+0.5, float64(y)+0.5)
			u, v := (lp.X-ig.x)/fw, (lp.Y-ig.y)/fh
			if u < 0 || u >= 1 || v < 0 || v >= 1 {
				continue
			}
			sx := sb.Min.X + int(u*float64(sb.Dx()))
			sy := sb.Min.Y + int(v*float64(sb.Dy()))
			sx, sy = min(sx, sb.Max.X-1), min(sy, sb.Max.Y-1)
			r, g, b, _ := src.At(sx, sy).RGBA()
			blend(&im.Pix[y*im.W+x], RGB{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}, in.opacity)
		}
	}
}

func (d *Doc) text(o *Options, t *textRun, e *element, in inherited) {
	if o.Text == nil {
		return
	}
	s := strings.Join(strings.Fields(t.s), " ")
	// spaces a package put there for spacing are kept
	if raw := strings.Trim(t.s, " \t\r\n"); raw != "" && !strings.ContainsAny(raw, "\t\r\n") {
		s = raw
	}
	if s == "" {
		return
	}
	var c RGB
	alpha := in.fillOpacity * in.opacity
	switch in.fill.kind {
	case paintColour:
		c, alpha = in.fill.c, alpha*in.fill.alpha
	case paintRef:
		if g := d.gradient(in.fill.ref); g != nil {
			c = g.stops[0].c
		}
	default:
		return
	}
	if alpha < 0.05 {
		return
	}
	p := in.m.Apply(t.x, t.y)
	size := in.fontSize * math.Hypot(in.m[2], in.m[3])
	anchor := -1
	switch in.anchor {
	case "middle":
		anchor = 0
	case "end":
		anchor = 1
	}
	if p.X != p.X || p.Y != p.Y || !(size > 0) {
		return
	}
	o.Text(Text{S: s, X: p.X, Y: p.Y, Size: size, Anchor: anchor, Bold: in.bold, Colour: c, Alpha: alpha})
}

// gradient follows a reference to a gradient with stops, borrowing them through href.
func (d *Doc) gradient(id string) *gradient {
	g := d.grads[id]
	if g == nil {
		return nil
	}
	stops, ref := g.stops, g.href
	for range 8 {
		if len(stops) > 0 || ref == "" {
			break
		}
		next := d.grads[ref]
		if next == nil {
			break
		}
		stops, ref = next.stops, next.href
	}
	if len(stops) == 0 {
		return nil
	}
	out := *g
	out.stops = stops
	return &out
}

func (g *gradient) at(t float64) (RGB, float64) {
	s := g.stops
	if !(t > s[0].at) {
		return s[0].c, s[0].alpha
	}
	for i := 1; i < len(s); i++ {
		if t <= s[i].at {
			a, b := s[i-1], s[i]
			f := 1.0
			if b.at > a.at {
				f = (t - a.at) / (b.at - a.at)
			}
			mix := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*f) }
			return RGB{mix(a.c.R, b.c.R), mix(a.c.G, b.c.G), mix(a.c.B, b.c.B)}, a.alpha + (b.alpha-a.alpha)*f
		}
	}
	last := s[len(s)-1]
	return last.c, last.alpha
}

func inverse(m Matrix) (Matrix, bool) {
	det := m[0]*m[3] - m[1]*m[2]
	if !(math.Abs(det) > 1e-12) {
		return Identity, false
	}
	return Matrix{m[3] / det, -m[1] / det, -m[2] / det, m[0] / det,
		(m[2]*m[5] - m[3]*m[4]) / det, (m[1]*m[4] - m[0]*m[5]) / det}, true
}

// shader is a gradient over a shape whose own bounding box is bx, by, bw, bh.
func (g *gradient) shader(m Matrix, bx, by, bw, bh float64) Shader {
	space := m
	if !g.user {
		space = space.Mul(Matrix{bw, 0, 0, bh, bx, by})
	}
	back, ok := inverse(space.Mul(g.m))
	if !ok {
		return nil
	}
	x1, y1 := g.v[0], g.v[1]
	if g.radial {
		r := g.v[2]
		if !(r > 0) {
			return nil
		}
		return func(x, y float64) (RGB, float64) {
			p := back.Apply(x, y)
			return g.at(math.Hypot(p.X-x1, p.Y-y1) / r)
		}
	}
	dx, dy := g.v[2]-x1, g.v[3]-y1
	l := dx*dx + dy*dy
	if !(l > 0) {
		return nil
	}
	return func(x, y float64) (RGB, float64) {
		p := back.Apply(x, y)
		return g.at(((p.X-x1)*dx + (p.Y-y1)*dy) / l)
	}
}

func bounds(path []segment) (x, y, w, h float64) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, s := range path {
		n := 0
		switch s.op {
		case 'M', 'L':
			n = 2
		case 'C':
			n = 6
		}
		for i := 0; i+1 < n; i += 2 {
			x0, y0, x1, y1 = math.Min(x0, s.p[i]), math.Min(y0, s.p[i+1]), math.Max(x1, s.p[i]), math.Max(y1, s.p[i+1])
		}
	}
	return x0, y0, x1 - x0, y1 - y0
}

func (d *Doc) shape(im *Image, o *Options, path []segment, in inherited) {
	fa := in.fillOpacity * in.opacity
	sa := in.strokeOpacity * in.opacity
	filled := in.fill.kind >= paintColour && fa > 0.004 && (in.fill.kind != paintColour || in.fill.alpha > 0)
	stroked := in.stroke.kind >= paintColour && sa > 0.004 && in.strokeWidth > 0
	if !filled && !stroked {
		return
	}
	// what lies wholly outside the clip is not flattened
	bx, by, bw, bh := bounds(path)
	pad := in.strokeWidth
	cx0, cy0, cx1, cy1 := im.Bounds()
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, c := range [4][2]float64{{bx - pad, by - pad}, {bx + bw + pad, by - pad}, {bx - pad, by + bh + pad}, {bx + bw + pad, by + bh + pad}} {
		p := in.m.Apply(c[0], c[1])
		minX, minY, maxX, maxY = math.Min(minX, p.X), math.Min(minY, p.Y), math.Max(maxX, p.X), math.Max(maxY, p.Y)
	}
	slack := o.MinStroke + 1
	if maxX+slack < float64(cx0) || maxY+slack < float64(cy0) || minX-slack > float64(cx1) || minY-slack > float64(cy1) {
		return
	}
	line := flatten(path, in.m)
	paintWith := func(p paint, polys [][]Point, evenOdd bool, alpha float64) {
		switch p.kind {
		case paintColour:
			im.Polys(polys, evenOdd, p.c, alpha*p.alpha, nil)
		case paintRef:
			if g := d.gradient(p.ref); g != nil {
				if sh := g.shader(in.m, bx, by, bw, bh); sh != nil {
					im.Polys(polys, evenOdd, RGB{}, alpha, sh)
				} else {
					im.Polys(polys, evenOdd, g.stops[len(g.stops)-1].c, alpha*g.stops[len(g.stops)-1].alpha, nil)
				}
			}
		}
	}
	if filled {
		paintWith(in.fill, line.parts, in.evenOdd, fa)
	}
	if stroked {
		w := in.strokeWidth * in.m.scale()
		if w < o.MinStroke {
			// A near black line is shading or an edge, not one that has to survive: widened
			// over a small shape it paints it out. It keeps only the weight it really has.
			least := 0.55
			if in.stroke.kind == paintColour && darker(in.stroke.c, RGB{R: 32, G: 32, B: 32}) {
				least = 0
			}
			sa *= math.Max(w/o.MinStroke, least)
			w = o.MinStroke
		}
		paintWith(in.stroke, Stroke(line.parts, line.closed, w, in.roundCap), false, sa)
	}
}

// Stroke is the area a pen of width w covers along polylines, as polygons that all turn the same
// way, to be filled by the non-zero rule.
func Stroke(parts [][]Point, closed []bool, w float64, roundCap bool) [][]Point {
	var out [][]Point
	h := math.Min(w, 4096) / 2
	n := 6
	if h > 3 {
		n = 12
	}
	disc := func(c Point) {
		p := make([]Point, n)
		for i := range p {
			s, co := math.Sincos(-2 * math.Pi * float64(i) / float64(n))
			p[i] = Point{c.X + h*co, c.Y + h*s}
		}
		out = append(out, p)
	}
	for k, line := range parts {
		shut := k < len(closed) && closed[k]
		count := len(line) - 1
		if shut {
			count++
		}
		for i := range count {
			a, b := line[i], line[(i+1)%len(line)]
			dx, dy := b.X-a.X, b.Y-a.Y
			l := math.Hypot(dx, dy)
			if !(l > 1e-6) {
				continue
			}
			nx, ny := -dy/l*h, dx/l*h
			out = append(out, []Point{{a.X + nx, a.Y + ny}, {b.X + nx, b.Y + ny}, {b.X - nx, b.Y - ny}, {a.X - nx, a.Y - ny}})
			// the joint at the end of this piece, unless it is a straight curve's
			if h > 0.7 && (shut || i < count-1) {
				c := line[(i+2)%len(line)]
				ex, ey := c.X-b.X, c.Y-b.Y
				if el := math.Hypot(ex, ey); el > 1e-6 && (dx*ex+dy*ey)/(l*el) < 0.94 {
					disc(b)
				}
			}
		}
		if roundCap && !shut && len(line) > 0 {
			disc(line[0])
			disc(line[len(line)-1])
		}
		if len(out) > maxSegments {
			break
		}
	}
	return out
}

// darker reports whether a is the darker of two colours to the eye.
func darker(a, b RGB) bool {
	luma := func(c RGB) int { return 299*int(c.R) + 587*int(c.G) + 114*int(c.B) }
	return luma(a) < luma(b)
}
