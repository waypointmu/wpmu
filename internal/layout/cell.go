// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package layout is the panel/layout system: a small template language with
// data bindings, widgets (bars, gauges, sparklines, lists), and a layout
// engine that docks panels around the main scrollback region. It performs no
// terminal I/O: everything it produces is a grid of styled cells.
package layout

import (
	"sync"

	"fmt"
	"github.com/itsnotyoutoday/waypointmu/display"
	"strconv"
	"strings"
)

// ColorKind selects how a Color is interpreted.
type ColorKind uint8

const (
	Default ColorKind = iota
	ANSI              // N = 0..15
	Indexed           // N = 0..255
	RGB
)

// Color is a terminal color.
type Color struct {
	Kind    ColorKind
	N       uint8
	R, G, B uint8
}

// Attr is a text style.
type Attr struct {
	FG, BG                                Color
	Bold, Dim, Italic, Underline, Reverse bool
}

// Cell is one styled character.
type Cell struct {
	R rune
	A Attr
	L uint32 // the link this character belongs to (an MXP/Pueblo link id), 0 = none
}

// Grid is a w x h rectangle of cells (row-major).
type Grid struct {
	W, H  int
	Cells []Cell
}

// NewGrid makes a blank grid.
func NewGrid(w, h int) *Grid {
	g := &Grid{W: w, H: h, Cells: make([]Cell, w*h)}
	for i := range g.Cells {
		g.Cells[i].R = ' '
	}
	return g
}

// At returns the cell at x,y.
func (g *Grid) At(x, y int) Cell { return g.Cells[y*g.W+x] }

// Set stores a cell if in range.
func (g *Grid) Set(x, y int, c Cell) {
	if x >= 0 && y >= 0 && x < g.W && y < g.H {
		g.Cells[y*g.W+x] = c
	}
}

// Row returns row y as plain text (trailing blanks kept).
func (g *Grid) Row(y int) string {
	var b strings.Builder
	for x := 0; x < g.W; x++ {
		b.WriteRune(g.At(x, y).R)
	}
	return b.String()
}

// Text returns all rows joined by newlines.
func (g *Grid) Text() string {
	rows := make([]string, g.H)
	for y := range rows {
		rows[y] = strings.TrimRight(g.Row(y), " ")
	}
	return strings.Join(rows, "\n")
}

var colorNames = map[string]uint8{
	"black": 0, "red": 1, "green": 2, "yellow": 3, "blue": 4, "magenta": 5, "cyan": 6, "white": 7,
	"gray": 8, "grey": 8, "brred": 9, "brgreen": 10, "bryellow": 11, "brblue": 12, "brmagenta": 13, "brcyan": 14, "brwhite": 15,
	"orange": 208,
}

// ParseColor understands names (red, brgreen, gray), "#rrggbb", "rgb:r,g,b",
// "ansi:N", "256:N" and a bare number 0-255.
func ParseColor(s string) (Color, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch {
	case s == "" || s == "default":
		return Color{}, nil
	case strings.HasPrefix(s, "#") && len(s) == 7:
		v, err := strconv.ParseUint(s[1:], 16, 32)
		if err != nil {
			return Color{}, fmt.Errorf("bad color %q", s)
		}
		return Color{Kind: RGB, R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v)}, nil
	case strings.HasPrefix(s, "rgb:"):
		p := strings.Split(s[4:], ",")
		if len(p) == 3 {
			var c Color
			c.Kind = RGB
			for i, d := range []*uint8{&c.R, &c.G, &c.B} {
				n, err := strconv.Atoi(strings.TrimSpace(p[i]))
				if err != nil || n < 0 || n > 255 {
					return Color{}, fmt.Errorf("bad color %q", s)
				}
				*d = uint8(n)
			}
			return c, nil
		}
	case strings.HasPrefix(s, "ansi:"), strings.HasPrefix(s, "256:"):
		n, err := strconv.Atoi(s[strings.IndexByte(s, ':')+1:])
		if err == nil && n >= 0 && n < 256 {
			if strings.HasPrefix(s, "ansi:") && n < 16 {
				return Color{Kind: ANSI, N: uint8(n)}, nil
			}
			return Color{Kind: Indexed, N: uint8(n)}, nil
		}
	}
	if n, ok := colorNames[s]; ok {
		if n < 16 {
			return Color{Kind: ANSI, N: n}, nil
		}
		return Color{Kind: Indexed, N: n}, nil
	}
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n < 256 {
		return Color{Kind: Indexed, N: uint8(n)}, nil
	}
	return Color{}, fmt.Errorf("unknown color %q", s)
}

// Depth is a terminal's color capability. The values are the number of colours, the same as
// waypointmu/display's Depth constants.
type Depth int

const (
	DepthMono Depth = display.DepthMono // NO_COLOR or /set color_depth=mono: attributes only
	Depth16   Depth = display.Depth16
	Depth256  Depth = display.Depth256
	DepthTrue Depth = display.Depth24
)

// quant reduces colours for 256- and 16-colour terminals: OKLab nearest (waypointmu/display), with
// the terminal's own 0-15 when it reported them. Shared by every renderer, so it is locked.
var quant = struct {
	sync.Mutex
	q *display.Quantizer
}{q: display.NewQuantizer(nil)}

// SetPalette16 tells the quantiser the terminal's real colours 0-15 (from the OSC 4 probe), or nil
// for the standard palette.
func SetPalette16(p *[16]display.RGB) {
	q := display.NewQuantizer(p)
	quant.Lock()
	quant.q = q
	quant.Unlock()
}

// Quantize reduces a color to what the terminal can show.
func (c Color) Quantize(d Depth) Color {
	if d <= DepthMono {
		return Color{}
	}
	switch c.Kind {
	case RGB:
		if d >= DepthTrue {
			return c
		}
		rgb := display.RGB{R: c.R, G: c.G, B: c.B}
		quant.Lock()
		defer quant.Unlock()
		if d >= Depth256 {
			return Color{Kind: Indexed, N: quant.q.To256(rgb)}
		}
		return Color{Kind: ANSI, N: quant.q.To16(rgb)}
	case Indexed:
		if d >= Depth256 || c.N < 16 {
			return c
		}
		quant.Lock()
		defer quant.Unlock()
		return Color{Kind: ANSI, N: quant.q.To16(display.Xterm256(int(c.N)))}
	}
	return c
}

// SGR returns the escape sequence selecting a (always starting from reset).
func (a Attr) SGR(d Depth) string {
	p := []string{"0"}
	if a.Bold {
		p = append(p, "1")
	}
	if a.Dim {
		p = append(p, "2")
	}
	if a.Italic {
		p = append(p, "3")
	}
	if a.Underline {
		p = append(p, "4")
	}
	if a.Reverse {
		p = append(p, "7")
	}
	p = append(p, colorSGR(a.FG.Quantize(d), false)...)
	p = append(p, colorSGR(a.BG.Quantize(d), true)...)
	return "\x1b[" + strings.Join(p, ";") + "m"
}

func colorSGR(c Color, bg bool) []string {
	base := 30
	if bg {
		base = 40
	}
	switch c.Kind {
	case ANSI:
		if c.N < 8 {
			return []string{strconv.Itoa(base + int(c.N))}
		}
		return []string{strconv.Itoa(base + 60 + int(c.N-8))}
	case Indexed:
		return []string{strconv.Itoa(base + 8), "5", strconv.Itoa(int(c.N))}
	case RGB:
		return []string{strconv.Itoa(base + 8), "2", strconv.Itoa(int(c.R)), strconv.Itoa(int(c.G)), strconv.Itoa(int(c.B))}
	}
	return nil
}
