// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package ui

import "github.com/itsnotyoutoday/wpmu/internal/layout"

// Overlay is a small panel drawn over everything else (the emoji picker): its grid at X, Y, and the
// cursor at CurX, CurY inside it while it has the keyboard (CurX < 0: the input line keeps it).
type Overlay struct {
	X, Y       int
	Grid       *layout.Grid
	CurX, CurY int
}

// paintOverlay draws u.Overlay on g and returns the cursor position it wants, if any.
func (u *UI) paintOverlay(g *grid) (cx, cy int, ok bool) {
	o := u.Overlay
	if o == nil || o.Grid == nil {
		return 0, 0, false
	}
	for y := 0; y < o.Grid.H; y++ {
		for x := 0; x < o.Grid.W; x++ {
			g.put(o.X+x, o.Y+y, o.Grid.At(x, y))
		}
	}
	if o.CurX < 0 {
		return 0, 0, false
	}
	return o.X + o.CurX, o.Y + o.CurY, true
}
