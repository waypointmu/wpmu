// SPDX-License-Identifier: GPL-3.0-or-later

// Package cellpix turns the pixels behind one terminal cell into a block character and two
// colours. It is the one place where that is decided: a Converter takes a Block and says what to
// write, for a colour depth and for the glyphs the terminal's font has. Replace Convert to try
// another way of doing it.
package cellpix

import (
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

// Convert chooses the glyph and the two colours that differ least, in squared RGB, from the
// pixels: for each shape the best colours are the means of the pixels inside and outside it.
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
			least, best = c, Cell{R: g.r, FG: f, BG: bg}
		}
	}
	for _, g := range base {
		try(g)
	}
	switch o.Tier {
	case Sextant:
		for _, g := range sextants {
			try(g)
		}
	case Octant:
		for _, g := range octants {
			try(g)
		}
	}
	if best.FG == best.BG {
		best.R = ' '
	}
	return best
}
