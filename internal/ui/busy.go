// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package ui

import (
	"strings"
	"unicode"

	"github.com/waypointmu/wpmu/internal/layout"
)

// lineCells is text from outside (a package's or a world's name is part of it) as at most width
// cells of one row: control characters are dropped, so it cannot move the cursor or start an escape
// sequence, and a wide character is never cut in half.
func lineCells(s string, width int) []layout.Cell {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	cells := PlainCells(s, layout.Attr{Dim: true})
	if len(cells) <= width {
		return cells
	}
	width = max(width, 0)
	if cells[width].R == 0 && width > 0 {
		cells[width-1].R = ' '
	}
	return cells[:width]
}
