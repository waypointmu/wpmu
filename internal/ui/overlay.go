// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package ui

import (
	"strings"

	"github.com/itsnotyoutoday/wpmu/internal/layout"
)

// Overlay is a small panel drawn over everything else (the emoji picker, the shortcode
// suggestions): its grid at X, Y, and the cursor at CurX, CurY inside it while it has the keyboard
// (CurX < 0: the input line keeps the cursor).
//
// With AtInput the overlay sits just above the input window instead, its left edge Back columns
// before the input cursor (a suggestion list anchored at the word being typed); X and Y are then
// worked out at each render.
type Overlay struct {
	X, Y       int
	Grid       *layout.Grid
	CurX, CurY int
	AtInput    bool
	Back       int
}

// paintOverlay draws u.Overlay on g and returns the cursor position it wants, if any. inputTop is
// the first row of the input window and cx the input cursor's column.
func (u *UI) paintOverlay(g *grid, inputTop, cx int) (ox, oy int, ok bool) {
	o := u.Overlay
	if o == nil || o.Grid == nil {
		return 0, 0, false
	}
	x, y := o.X, o.Y
	if o.AtInput {
		x = min(max(cx-o.Back, 0), max(u.W-o.Grid.W, 0))
		y = max(inputTop-o.Grid.H, 0)
	}
	u.OverlayAt = layout.Rect{X: x, Y: y, W: o.Grid.W, H: o.Grid.H}
	for gy := 0; gy < o.Grid.H; gy++ {
		for gx := 0; gx < o.Grid.W; gx++ {
			g.put(x+gx, y+gy, o.Grid.At(gx, gy))
		}
	}
	if o.CurX < 0 {
		return 0, 0, false
	}
	return x + o.CurX, y + o.CurY, true
}

// ScreenText is the composed screen as text, one line per row, a wide character written once (a
// terminal that measures it as two columns shows the rows aligned). For tests and dumps.
func (u *UI) ScreenText() string {
	g, _, _ := u.compose()
	var b strings.Builder
	for y := 0; y < g.h; y++ {
		var row strings.Builder
		for x := 0; x < g.w; x++ {
			if r := g.cells[y*g.w+x].R; r != 0 {
				row.WriteRune(r)
			}
		}
		b.WriteString(strings.TrimRight(row.String(), " "))
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

// GridText is a layout grid as text, one line per row, a wide character written once.
func GridText(g *layout.Grid) string {
	var b strings.Builder
	for y := 0; y < g.H; y++ {
		var row strings.Builder
		for x := 0; x < g.W; x++ {
			if r := g.At(x, y).R; r != 0 {
				row.WriteRune(r)
			}
		}
		b.WriteString(strings.TrimRight(row.String(), " "))
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}
