// SPDX-License-Identifier: GPL-3.0-or-later

// Package cellpix turns the pixels behind one terminal cell into a block character and two
// colours. It is the one place where that is decided: a Converter takes a Block and says what to
// write, for a colour depth and for the glyphs the terminal's font has. Replace Convert to try
// another way of doing it.
package cellpix

import (
	"math"
	"math/bits"

	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/wpmu/internal/svgpix"
)

// A cell is sampled SX pixels across and SY down: square pixels in a cell twice as high as wide.
const (
	SX, SY = 4, 8
	n      = SX * SY
)

// Block is the pixels of one cell, row by row.
type Block [n]svgpix.RGB

// Tier is which glyphs may be used.
type Tier int

const (
	// Quadrant: half, quadrant, lower-eighth and left-quarter blocks. Every font a terminal is
	// likely to use has these (Apple Terminal's SF Mono and Menlo among them): the floor.
	Quadrant Tier = iota
	// Sextant adds the 2 x 3 blocks (U+1FB00).
	Sextant
	// Octant adds the 2 x 4 blocks (U+1CD00).
	Octant
)

// Options say what the terminal can show.
type Options struct {
	Tier Tier
	// Indexed: only the 256 xterm colours. The colours returned are then palette entries, and the
	// glyph is chosen by how it looks with them.
	Indexed bool
	// FontInk: the terminal takes block characters from SF Mono, whose blocks cover one em of the
	// line and not the cell (Apple Terminal). Only the Quadrant tier's characters are then used.
	FontInk bool
}

// Cell is what to write.
type Cell struct {
	R      rune
	FG, BG svgpix.RGB
}

// Converter decides a cell.
type Converter func(*Block, Options) Cell

type glyph struct {
	mask uint32 // the pixels that take the foreground
	r    rune
}

func rows(from, to int) uint32 {
	var m uint32
	for y := from; y < to; y++ {
		m |= (1<<SX - 1) << (y * SX)
	}
	return m
}

func cols(from, to int) uint32 {
	var one uint32
	for x := from; x < to; x++ {
		one |= 1 << x
	}
	var m uint32
	for y := range SY {
		m |= one << (y * SX)
	}
	return m
}

// base are the glyphs of every tier, the plainest first. A glyph with its colours swapped shows
// the opposite shape, so only one of each pair is listed.
var base = func() []glyph {
	top, left := rows(0, 4), cols(0, 2)
	out := []glyph{
		{rows(4, 8), '▄'}, {left, '▌'},
		{top & left, '▘'}, {top &^ left, '▝'}, {left &^ top, '▖'}, {^(top | left), '▗'}, {top&left | ^(top | left), '▚'},
	}
	for i, r := range []rune("▁▂▃▅▆▇") {
		k := []int{1, 2, 3, 5, 6, 7}[i]
		out = append(out, glyph{rows(SY-k, SY), r})
	}
	return append(out, glyph{cols(0, 1), '▎'}, glyph{cols(0, 3), '▊'})
}()

// fontInk are the same blocks as SF Mono draws them: from 15 % to 99 % of the cell's height
// (U+2588 spans 1584 above to 464 below the baseline of a line of 1950 + 494 units), so that the
// top of every cell shows the background and the half blocks divide at 57 %. A shape with its
// colours swapped is then not the opposite shape, so every one is listed. A cell all of one colour
// is a space.
var fontInk = func() []glyph {
	const top, em = (1950.0 - 1584) / 2444, 2048.0 / 2444
	box := func(x0, y0, x1, y1 float64) uint32 {
		var m uint32
		for y := range SY {
			cy := (float64(y) + 0.5) / SY
			for x := range SX {
				cx := (float64(x) + 0.5) / SX
				if cx >= x0 && cx < x1 && cy >= top+y0*em && cy < top+y1*em {
					m |= 1 << (y*SX + x)
				}
			}
		}
		return m
	}
	var out []glyph
	seen := map[uint32]bool{0: true}
	add := func(r rune, m uint32) {
		if !seen[m] {
			seen[m], out = true, append(out, glyph{m, r})
		}
	}
	for i, r := range []rune("▄▀▌▐█▘▝▖▗▚▞▙▟▛▜") {
		bits := []int{12, 3, 5, 10, 15, 1, 2, 4, 8, 9, 6, 13, 14, 7, 11}[i] // top left, top right, bottom left, bottom right
		var m uint32
		for q := range 4 {
			if bits&(1<<q) != 0 {
				x, y := float64(q%2)/2, float64(q/2)/2
				m |= box(x, y, x+0.5, y+0.5)
			}
		}
		add(r, m)
	}
	for i, r := range []rune("▁▂▃▅▆▇") {
		add(r, box(0, 1-float64([]int{1, 2, 3, 5, 6, 7}[i])/8, 1, 1))
	}
	add('▎', box(0, 0, 0.25, 1))
	add('▊', box(0, 0, 0.75, 1))
	return out
}()

// sextants: bit i is row i/2, column i%2 of 2 x 3.
var sextants = func() []glyph {
	bounds := [4]int{0, 3, 5, 8}
	var out []glyph
	next := rune(0x1fb00)
	for v := 1; v < 63; v++ {
		if v == 21 || v == 42 { // the left and right halves are older characters
			continue
		}
		var m uint32
		for i := range 6 {
			if v&(1<<i) != 0 {
				m |= rows(bounds[i/2], bounds[i/2+1]) & cols(2*(i%2), 2*(i%2)+2)
			}
		}
		out = append(out, glyph{m, next})
		next++
	}
	return out
}()

// octants: bit i is row i/2, column i%2 of 2 x 4. Patterns that were already characters keep
// them; the rest are in order from U+1CD00.
var octants = func() []glyph {
	old := map[int]rune{
		0x05: '▘', 0x0a: '▝', 0x50: '▖', 0xa0: '▗', 0x0f: '▀', 0x55: '▌', 0xa5: '▚', 0x5a: '▞',
		0xaa: '▐', 0xf0: '▄', 0x5f: '▛', 0xaf: '▜', 0xf5: '▙', 0xfa: '▟',
		0x03: 0x1fb82, 0xc0: '▂', 0x3f: 0x1fb85, 0xfc: '▆', 0x01: 0x1cea8, 0x02: 0x1ceab,
		0x40: 0x1cea3, 0x80: 0x1cea0, 0x14: 0x1fbe6, 0x28: 0x1fbe7,
	}
	var out []glyph
	next := rune(0x1cd00)
	for v := 1; v < 255; v++ {
		var m uint32
		for i := range 8 {
			if v&(1<<i) != 0 {
				m |= rows(2*(i/2), 2*(i/2)+2) & cols(2*(i%2), 2*(i%2)+2)
			}
		}
		r, ok := old[v]
		if !ok {
			r = next
			next++
		}
		out = append(out, glyph{m, r})
	}
	return out
}()

type sum struct{ r, g, b int }

func (s sum) mean(k int) svgpix.RGB {
	return svgpix.RGB{R: uint8((s.r + k/2) / k), G: uint8((s.g + k/2) / k), B: uint8((s.b + k/2) / k)}
}

func indexed(c svgpix.RGB) svgpix.RGB {
	x := display.Xterm256(int(display.Fast256(display.RGB{R: c.R, G: c.G, B: c.B})))
	return svgpix.RGB{R: x.R, G: x.G, B: x.B}
}

// flat is the squared spread under which a cell is one colour: about 3 levels a channel.
const flat = 3 * 3 * 3 * n

// Light is added up as light: sRGB values to linear and back.
var (
	linear [256]float32
	srgb   [4096]uint8
)

func init() {
	for i := range linear {
		v := float64(i) / 255
		if v <= 0.04045 {
			linear[i] = float32(v / 12.92)
		} else {
			linear[i] = float32(math.Pow((v+0.055)/1.055, 2.4))
		}
	}
	for i := range srgb {
		x := float64(i) / float64(len(srgb)-1)
		if x <= 0.0031308 {
			x *= 12.92
		} else {
			x = 1.055*math.Pow(x, 1/2.4) - 0.055
		}
		srgb[i] = uint8(math.Max(0, math.Min(x*255+0.5, 255)))
	}
}

// light is the colour the eye sees of the pixels of mask together.
func light(b *Block, mask uint32) svgpix.RGB {
	var r, g, bl float32
	for m := mask; m != 0; m &= m - 1 {
		p := &b[bits.TrailingZeros32(m)]
		r, g, bl = r+linear[p.R], g+linear[p.G], bl+linear[p.B]
	}
	k := float32(len(srgb)-1) / float32(bits.OnesCount32(mask))
	at := func(v float32) uint8 { return srgb[min(int(v*k+0.5), len(srgb)-1)] }
	return svgpix.RGB{R: at(r), G: at(g), B: at(bl)}
}

// Convert chooses the glyph whose two sides differ least, in squared RGB, from the pixels inside
// and outside it, and gives each side the colour of its pixels' light added together. The measured
// comparison with a solver in OKLab is in docs/GMCPPLUS-PIXELS.md.
func Convert(b *Block, o Options) Cell {
	var all sum
	squares := 0
	for _, p := range b {
		all.r, all.g, all.b = all.r+int(p.R), all.g+int(p.G), all.b+int(p.B)
		squares += int(p.R)*int(p.R) + int(p.G)*int(p.G) + int(p.B)*int(p.B)
	}
	mean := all.mean(n)
	if squares-(all.r*all.r+all.g*all.g+all.b*all.b)/n <= flat {
		if o.Indexed {
			mean = indexed(mean)
		}
		return Cell{R: ' ', FG: mean, BG: mean}
	}
	// what is left of the error for a shape with the colours f inside and g outside
	cost := func(in sum, k int, f, g svgpix.RGB) int {
		out := sum{all.r - in.r, all.g - in.g, all.b - in.b}
		part := func(s sum, k int, c svgpix.RGB) int {
			return k*(int(c.R)*int(c.R)+int(c.G)*int(c.G)+int(c.B)*int(c.B)) - 2*(s.r*int(c.R)+s.g*int(c.G)+s.b*int(c.B))
		}
		return squares + part(in, k, f) + part(out, n-k, g)
	}
	one := mean
	if o.Indexed {
		one = indexed(mean)
	}
	best := Cell{R: ' ', FG: one, BG: one}
	shape := uint32(0)
	least := cost(all, n, one, one)
	try := func(g glyph) {
		var in sum
		for m := g.mask; m != 0; m &= m - 1 {
			p := &b[bits.TrailingZeros32(m)]
			in.r, in.g, in.b = in.r+int(p.R), in.g+int(p.G), in.b+int(p.B)
		}
		k := bits.OnesCount32(g.mask)
		if k == 0 || k == n {
			return
		}
		f, bg := in.mean(k), sum{all.r - in.r, all.g - in.g, all.b - in.b}.mean(n-k)
		if o.Indexed {
			f, bg = indexed(f), indexed(bg)
		}
		// a later, finer shape has to be clearly better
		if c := cost(in, k, f, bg); c < least-least/64 {
			least, best, shape = c, Cell{R: g.r, FG: f, BG: bg}, g.mask
		}
	}
	shapes, tier := base, o.Tier
	if o.FontInk {
		shapes, tier = fontInk, Quadrant
	}
	for _, g := range shapes {
		try(g)
	}
	switch tier {
	case Sextant:
		for _, g := range sextants {
			try(g)
		}
	case Octant:
		for _, g := range octants {
			try(g)
		}
	}
	if shape != 0 {
		best.FG, best.BG = light(b, shape), light(b, ^shape)
		if o.Indexed {
			best.FG, best.BG = indexed(best.FG), indexed(best.BG)
		}
	}
	if best.FG == best.BG {
		best.R = ' '
	}
	return best
}
