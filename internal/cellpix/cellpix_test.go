// SPDX-License-Identifier: GPL-3.0-or-later

package cellpix

import (
	"testing"

	"github.com/waypointmu/wpmu/internal/svgpix"
)

func block(in func(x, y int) bool) *Block {
	var b Block
	for y := range SY {
		for x := range SX {
			if in(x, y) {
				b[y*SX+x] = svgpix.RGB{R: 255, G: 200}
			} else {
				b[y*SX+x] = svgpix.RGB{B: 90}
			}
		}
	}
	return &b
}

func check(t *testing.T, name string, b *Block, o Options, want rune) {
	t.Helper()
	c := Convert(b, o)
	if c.R != want {
		t.Errorf("%s: %q, want %q (%v on %v)", name, c.R, want, c.FG, c.BG)
	}
}

func TestShapes(t *testing.T) {
	check(t, "one colour", block(func(x, y int) bool { return false }), Options{}, ' ')
	check(t, "lower half", block(func(x, y int) bool { return y >= 4 }), Options{}, '▄')
	check(t, "left half", block(func(x, y int) bool { return x < 2 }), Options{}, '▌')
	check(t, "lower quarter", block(func(x, y int) bool { return y >= 6 }), Options{}, '▂')
	check(t, "a quadrant", block(func(x, y int) bool { return x < 2 && y < 4 }), Options{}, '▘')
	check(t, "an octant", block(func(x, y int) bool { return x < 2 && y >= 4 && y < 6 }), Options{Tier: Octant}, 0x1cd09)
	if c := Convert(block(func(x, y int) bool { return y >= 4 }), Options{Indexed: true}); c.FG != indexed(c.FG) || c.BG != indexed(c.BG) {
		t.Error("not palette colours", c.FG, c.BG)
	}
}

func TestTables(t *testing.T) {
	if len(sextants) != 60 || sextants[0].r != 0x1fb00 || sextants[59].r != 0x1fb3b {
		t.Error("sextants", len(sextants))
	}
	// 230 octants have characters of their own; the other 24 patterns are older characters
	seen, own := map[rune]bool{}, 0
	for _, g := range octants {
		if seen[g.r] || g.mask == 0 {
			t.Error("twice or empty", g.r)
		}
		seen[g.r] = true
		if g.r >= 0x1cd00 && g.r <= 0x1cde5 {
			own++
		}
	}
	if len(octants) != 254 || own != 230 || octants[3].r != 0x1cd00 {
		t.Error("octants", len(octants), own)
	}
}
