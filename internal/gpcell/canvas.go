// SPDX-License-Identifier: GPL-3.0-or-later

// Package gpcell draws a GMCP+ presentation (gplus.Model) in terminal cells: the client's own
// bar, immersive screens with their character art, the player's widgets in their zones, and the
// place of the player's text pane. It performs no terminal I/O.
//
// Everything a game or a package says reaches a cell through canvas.put, which keeps only
// printable characters: nothing of it can reach the terminal as a control sequence.
package gpcell

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

// Printable reports whether a rune may be put in a cell: it prints and takes a cell of its own.
// No controls (so no escape sequences), no bidirectional or other format characters, no
// combining marks.
func Printable(r rune) bool {
	return r != utf8.RuneError && unicode.IsGraphic(r) && !unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf)
}

// Clean makes a game's or a package's text safe to show as one line of the client's own.
func Clean(s string) string {
	const limit = 1000
	var b strings.Builder
	n := 0
	for _, r := range s {
		if r == '\n' || r == '\t' {
			r = ' '
		}
		if !Printable(r) {
			continue
		}
		if n++; n > limit {
			b.WriteString("...")
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

// canvas is a grid being drawn, which may be taller than the room it is shown in.
type canvas struct {
	g     *layout.Grid
	ascii bool
	ctl   []Control // rectangles in the canvas's own cells
}

func newCanvas(w, h int, ascii bool, fill layout.Attr) *canvas {
	g := layout.NewGrid(max(w, 0), max(h, 0))
	if fill != (layout.Attr{}) {
		for i := range g.Cells {
			g.Cells[i].A = fill
		}
	}
	return &canvas{g: g, ascii: ascii}
}

// put places one rune; it returns the cells used (0 when it is left out).
func (c *canvas) put(x, y, limit int, r rune, a layout.Attr) int {
	if r == '\t' {
		r = ' '
	}
	if !Printable(r) {
		return 0
	}
	if c.ascii && r > 0x7e {
		r = '?'
	}
	w := ui.RuneWidth(r)
	if w < 1 {
		return 0
	}
	if x < 0 || y < 0 || y >= c.g.H || x >= c.g.W || x >= limit {
		return w
	}
	if a.BG.Kind == layout.Default {
		a.BG = c.g.At(x, y).A.BG // what is behind shows through
	}
	if w == 2 {
		if x+1 >= limit || x+1 >= c.g.W {
			c.g.Set(x, y, layout.Cell{R: ' ', A: a})
			return 1
		}
		c.g.Set(x+1, y, layout.Cell{R: 0, A: a})
	}
	c.g.Set(x, y, layout.Cell{R: r, A: a})
	return w
}

// text writes s from x, at most w cells, cut with a mark when it does not fit. It returns the
// cells used.
func (c *canvas) text(x, y, w int, s string, a layout.Attr) int {
	if w <= 0 {
		return 0
	}
	s = Clean(s)
	cut := textWidth(s) > w
	limit := x + w
	if cut {
		limit--
	}
	at := x
	for _, r := range s {
		if at+ui.RuneWidth(r) > limit {
			break
		}
		at += c.put(at, y, limit, r, a)
	}
	if cut {
		mark := '…'
		if c.ascii {
			mark = '~'
		}
		at += c.put(at, y, x+w, mark, a)
	}
	return at - x
}

func (c *canvas) fill(r layout.Rect, ch rune, a layout.Attr) {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			c.put(x, y, r.X+r.W, ch, a)
		}
	}
}

func textWidth(s string) int {
	n := 0
	for _, r := range s {
		if Printable(r) {
			n += ui.RuneWidth(r)
		}
	}
	return n
}

// wrap breaks text into lines of at most w cells, at most limit of them.
func wrap(s string, w, limit int) []string {
	if w <= 0 {
		return nil
	}
	var out []string
	for para := range strings.SplitSeq(s, "\n") {
		para = Clean(para)
		line := ""
		for _, word := range strings.Split(para, " ") {
			switch {
			case line == "":
				line = word
			case textWidth(line)+1+textWidth(word) <= w:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
			for textWidth(line) > w { // a word longer than the line
				i, n := 0, 0
				for j, r := range line {
					if n += ui.RuneWidth(r); n > w {
						break
					}
					i = j + utf8.RuneLen(r)
				}
				if i == 0 {
					break
				}
				out = append(out, line[:i])
				line = line[i:]
			}
			if len(out) >= limit {
				return out[:limit]
			}
		}
		if out = append(out, line); len(out) >= limit {
			return out[:limit]
		}
	}
	return out
}

// blit shows src in the rectangle r of c, from row off of src, and takes over its controls:
// those scrolled out of sight keep an empty rectangle.
func (c *canvas) blit(src *canvas, r layout.Rect, off int) {
	for y := 0; y < r.H && y+off < src.g.H; y++ {
		for x := 0; x < r.W && x < src.g.W; x++ {
			c.g.Set(r.X+x, r.Y+y, src.g.At(x, y+off))
		}
	}
	for _, k := range src.ctl {
		y, h := k.Rect.Y-off, k.Rect.H
		if y < 0 {
			h, y = h+y, 0
		}
		h = min(h, r.H-y)
		if h <= 0 || k.Rect.W <= 0 {
			k.Rect = layout.Rect{}
		} else {
			k.Rect = layout.Rect{X: r.X + k.Rect.X, Y: r.Y + y, W: min(k.Rect.W, r.W-k.Rect.X), H: h}
		}
		c.ctl = append(c.ctl, k)
	}
}

// colour reads "#rgb", "#rrggbb" or a colour name; ok is false for anything else.
func colour(v any) (layout.Color, bool) {
	s, ok := v.(string)
	if !ok || s == "" || len(s) > 32 {
		return layout.Color{}, false
	}
	if len(s) == 4 && s[0] == '#' {
		s = "#" + strings.Repeat(s[1:2], 2) + strings.Repeat(s[2:3], 2) + strings.Repeat(s[3:], 2)
	}
	c, err := layout.ParseColor(s)
	if err != nil || c.Kind == layout.Default {
		return layout.Color{}, false
	}
	return c, true
}

func itoa(n int) string { return strconv.Itoa(n) }
