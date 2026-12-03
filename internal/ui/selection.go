// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"strings"

	"github.com/itsnotyoutoday/wpmu/internal/layout"
)

// Selection is a stretch of the screen selected with the mouse, confined to one region (the
// world's output or one panel): from From to To in reading order, inclusive.
type Selection struct {
	On       bool
	Region   layout.Rect
	From, To [2]int // x, y
}

func (s Selection) ordered() (a, b [2]int) {
	a, b = s.From, s.To
	if b[1] < a[1] || (b[1] == a[1] && b[0] < a[0]) {
		a, b = b, a
	}
	return a, b
}

// spans reports the columns selected on row y (inclusive), or false.
func (s Selection) spans(y int) (x0, x1 int, ok bool) {
	if !s.On || y < s.Region.Y || y >= s.Region.Y+s.Region.H {
		return 0, 0, false
	}
	a, b := s.ordered()
	if y < a[1] || y > b[1] {
		return 0, 0, false
	}
	x0, x1 = s.Region.X, s.Region.X+s.Region.W-1
	if y == a[1] {
		x0 = max(a[0], x0)
	}
	if y == b[1] {
		x1 = min(b[0], x1)
	}
	return x0, x1, x0 <= x1
}

func (s Selection) paint(g *grid) {
	if !s.On {
		return
	}
	for y := 0; y < g.h; y++ {
		x0, x1, ok := s.spans(y)
		if !ok {
			continue
		}
		for x := x0; x <= x1 && x < g.w; x++ {
			c := g.cells[y*g.w+x]
			c.A.Reverse = !c.A.Reverse
			g.cells[y*g.w+x] = c
		}
	}
}

// RowText is row y of the screen as last drawn, between columns x0 and x1 (inclusive).
func (u *UI) RowText(y, x0, x1 int) string {
	g := u.last
	if g == nil || y < 0 || y >= g.h {
		return ""
	}
	var b strings.Builder
	for x := max(x0, 0); x <= x1 && x < g.w; x++ {
		if r := g.cells[y*g.w+x].R; r != 0 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// SelectionText is the selected text: colours dropped, trailing spaces trimmed, and the rows of
// one wrapped output line joined back into it.
func (u *UI) SelectionText() string {
	s := u.Sel
	if !s.On || u.last == nil {
		return ""
	}
	a, b := s.ordered()
	var out strings.Builder
	prevOwner := -2
	for y := a[1]; y <= b[1]; y++ {
		x0, x1, ok := s.spans(y)
		if !ok {
			continue
		}
		t := strings.TrimRight(u.RowText(y, x0, x1), " ")
		owner := -1
		if y < len(u.rowOwner) && s.Region.X == 0 {
			owner = u.rowOwner[y]
		}
		if y > a[1] {
			if owner < 0 || owner != prevOwner {
				out.WriteByte('\n')
			}
		}
		out.WriteString(t)
		prevOwner = owner
	}
	return out.String()
}

// RegionOwner is the output row's logical line (-1 when none), for selecting a whole line.
func (u *UI) RegionOwner(y int) int {
	if y < 0 || y >= len(u.rowOwner) {
		return -1
	}
	return u.rowOwner[y]
}
