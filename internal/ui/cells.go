// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import "github.com/waypointmu/wpmu/internal/layout"

// Cells is the screen as it is composed now: W*H cells row by row (R == 0 continues a wide
// character) and where the cursor is. For remote inspection and tests.
func (u *UI) Cells() (cells []layout.Cell, w, h, cx, cy int) {
	g, cx, cy := u.compose()
	return append([]layout.Cell(nil), g.cells...), g.w, g.h, cx, cy
}
