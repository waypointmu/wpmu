// SPDX-License-Identifier: GPL-3.0-or-later

// Package svgpix paints the small subset of SVG that compiled package art uses into an RGB pixel
// buffer: shapes and paths, fills and strokes, solid and gradient paint, opacity and transforms.
// <text> is not painted; it is handed to the caller, which writes it in the terminal's own
// characters.
//
// The SVG comes from a package and is not trusted. The document never reads a file: the only
// references it follows are "#id" to a gradient of the same document, and a raster <image> is
// painted only from pixels the caller supplies (Options.Image). There is no script, style sheet or
// foreign content, and size, element count, nesting, path length and the work of painting are all
// bounded.
//
// The package uses only the standard library. The scan conversion is the usual signed-area
// accumulation (as in golang.org/x/image/vector), written here because the art asks for the
// even-odd rule, which that package does not have.
package svgpix

import "math"

// RGB is an opaque colour.
type RGB struct{ R, G, B uint8 }

// Image is what is painted on. Pixels outside the clip are never touched.
type Image struct {
	W, H int
	Pix  []RGB

	x0, y0, x1, y1 int // the clip
	// Work is what may still be painted, in pixels; a drawing that asks for more is cut short.
	Work int

	acc []float32
}

// NewImage makes a black image.
func NewImage(w, h int) *Image {
	w, h = max(min(w, 4096), 1), max(min(h, 4096), 1)
	im := &Image{W: w, H: h, Pix: make([]RGB, w*h)}
	im.Clip(0, 0, w, h)
	im.Refill()
	return im
}

// Refill renews the work budget, before each frame.
func (im *Image) Refill() { im.Work = 24 * im.W * im.H }

// Clip limits painting to [x0,x1) x [y0,y1).
func (im *Image) Clip(x0, y0, x1, y1 int) {
	im.x0, im.y0 = max(x0, 0), max(y0, 0)
	im.x1, im.y1 = min(x1, im.W), min(y1, im.H)
}

// Bounds is the clip in force.
func (im *Image) Bounds() (x0, y0, x1, y1 int) { return im.x0, im.y0, im.x1, im.y1 }

// Fill paints the whole clip with one colour.
func (im *Image) Fill(c RGB) {
	for y := im.y0; y < im.y1; y++ {
		row := im.Pix[y*im.W+im.x0 : y*im.W+max(im.x1, im.x0)]
		for i := range row {
			row[i] = c
		}
	}
}

func blend(d *RGB, c RGB, a float64) {
	if a >= 0.997 {
		*d = c
		return
	}
	k := int(a*256 + 0.5)
	d.R = uint8((int(c.R)*k + int(d.R)*(256-k)) >> 8)
	d.G = uint8((int(c.G)*k + int(d.G)*(256-k)) >> 8)
	d.B = uint8((int(c.B)*k + int(d.B)*(256-k)) >> 8)
}

// Point is a place in pixels.
type Point struct{ X, Y float64 }

// Shader gives the colour and opacity at the centre of a pixel.
type Shader func(x, y float64) (RGB, float64)

// Polys fills closed polygons together, by the non-zero rule or the even-odd one.
func (im *Image) Polys(polys [][]Point, evenOdd bool, c RGB, alpha float64, shade Shader) {
	if alpha <= 0 && shade == nil {
		return
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range polys {
		for _, q := range p {
			if q.X != q.X || q.Y != q.Y {
				return
			}
			minX, minY, maxX, maxY = math.Min(minX, q.X), math.Min(minY, q.Y), math.Max(maxX, q.X), math.Max(maxY, q.Y)
		}
	}
	if !(maxX > float64(im.x0) && maxY > float64(im.y0) && minX < float64(im.x1) && minY < float64(im.y1)) {
		return
	}
	bx0, by0 := max(int(math.Floor(math.Max(minX, -1))), im.x0), max(int(math.Floor(math.Max(minY, -1))), im.y0)
	bx1, by1 := min(int(math.Ceil(math.Min(maxX, 8192))), im.x1), min(int(math.Ceil(math.Min(maxY, 8192))), im.y1)
	w, h := bx1-bx0, by1-by0
	if w <= 0 || h <= 0 || im.Work <= 0 {
		return
	}
	im.Work -= w * h
	stride := w + 2
	if cap(im.acc) < stride*h {
		im.acc = make([]float32, stride*h)
	}
	acc := im.acc[:stride*h]
	clear(acc)
	for _, p := range polys {
		if len(p) < 3 {
			continue
		}
		prev := p[len(p)-1]
		for _, q := range p {
			// an edge costs the rows it crosses
			im.Work -= 1 + int(math.Min(math.Abs(q.Y-prev.Y), float64(h)))
			if im.Work < -w*h {
				return
			}
			edge(acc, stride, w, h, prev.X-float64(bx0), prev.Y-float64(by0), q.X-float64(bx0), q.Y-float64(by0))
			prev = q
		}
	}
	for y := range h {
		sum := float32(0)
		row := acc[y*stride : y*stride+w]
		dst := im.Pix[(by0+y)*im.W+bx0 : (by0+y)*im.W+bx1]
		for x, v := range row {
			sum += v
			cov := float64(sum)
			if cov < 0 {
				cov = -cov
			}
			if evenOdd {
				if cov = math.Mod(cov, 2); cov > 1 {
					cov = 2 - cov
				}
			} else if cov > 1 {
				cov = 1
			}
			if cov < 0.004 {
				continue
			}
			if shade != nil {
				col, a := shade(float64(bx0+x)+0.5, float64(by0+y)+0.5)
				blend(&dst[x], col, cov*a*alpha)
			} else {
				blend(&dst[x], c, cov*alpha)
			}
		}
	}
}

// edge adds a line's signed area to the accumulation buffer, clipped to [0,w] x [0,h]; what is
// left of the box still counts for the pixels in it.
func edge(acc []float32, stride, w, h int, x0, y0, x1, y1 float64) {
	if y0 == y1 {
		return
	}
	dir := 1.0
	if y0 > y1 {
		x0, y0, x1, y1, dir = x1, y1, x0, y0, -1
	}
	if y1 <= 0 || y0 >= float64(h) {
		return
	}
	dxdy := (x1 - x0) / (y1 - y0)
	if y0 < 0 {
		x0, y0 = x0-y0*dxdy, 0
	}
	if y1 > float64(h) {
		x1, y1 = x1-(y1-float64(h))*dxdy, float64(h)
	}
	// split where it crosses the sides, then hold each piece inside
	W := float64(w)
	cuts := [4]float64{y0, y1, y1, y1}
	n := 1
	for _, side := range [2]float64{0, W} {
		if (x0-side)*(x1-side) < 0 {
			y := y0 + (side-x0)/dxdy
			if y > y0 && y < y1 {
				cuts[n] = y
				n++
			}
		}
	}
	cuts[n] = y1
	if n == 3 && cuts[1] > cuts[2] {
		cuts[1], cuts[2] = cuts[2], cuts[1]
	}
	at := func(y float64) float64 { return math.Max(0, math.Min(x0+(y-y0)*dxdy, W)) }
	for i := range n {
		piece(acc, stride, at(cuts[i]), cuts[i], at(cuts[i+1]), cuts[i+1], dir)
	}
}

// piece is a line going down, inside the box.
func piece(acc []float32, stride int, x0, y0, x1, y1, dir float64) {
	if y1-y0 < 1e-9 {
		return
	}
	dxdy := (x1 - x0) / (y1 - y0)
	x := x0
	for y := int(y0); y < int(math.Ceil(y1)); y++ {
		row := acc[y*stride:][:stride]
		dy := math.Min(float64(y+1), y1) - math.Max(float64(y), y0)
		next := x + dxdy*dy
		d := dy * dir
		a, b := x, next
		if a > b {
			a, b = b, a
		}
		a, b = math.Max(a, 0), math.Max(b, 0)
		ai := int(a)
		bi := int(math.Ceil(b))
		if bi <= ai+1 {
			mid := 0.5*(x+next) - float64(ai)
			row[ai] += float32(d - d*mid)
			row[ai+1] += float32(d * mid)
		} else {
			s := 1 / (b - a)
			af := a - float64(ai)
			a0 := 0.5 * s * (1 - af) * (1 - af)
			bf := b - float64(bi) + 1
			am := 0.5 * s * bf * bf
			row[ai] += float32(d * a0)
			if bi == ai+2 {
				row[ai+1] += float32(d * (1 - a0 - am))
			} else {
				a1 := s * (1.5 - af)
				row[ai+1] += float32(d * (a1 - a0))
				for i := ai + 2; i < bi-1; i++ {
					row[i] += float32(d * s)
				}
				a2 := a1 + float64(bi-ai-3)*s
				row[bi-1] += float32(d * (1 - a2 - am))
			}
			row[bi] += float32(d * am)
		}
		x = next
	}
}
