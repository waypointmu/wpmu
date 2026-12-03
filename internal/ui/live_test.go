// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"strings"
	"testing"

	"github.com/itsnotyoutoday/wpmu/internal/layout"
)

// A live block is drawn again for every width: it never wraps and never overflows.
func TestLiveBlockReflows(t *testing.T) {
	s := NewScreen("", 100)
	s.SB.Rewrap(80, WrapConfig{Wrap: true})
	s.Add(PlainCells("before", layout.Attr{}), 20)
	s.Add(PlainCells("after", layout.Attr{}), 20)
	s.InsertLive(1, PlainCells("mark", layout.Attr{}), func(w int) [][]layout.Cell {
		return [][]layout.Cell{PlainCells(strings.Repeat("#", w), layout.Attr{}), PlainCells("w", layout.Attr{})}
	})
	for _, w := range []int{80, 30, 12} {
		s.rewrap(w, WrapConfig{Wrap: true})
		if s.SB.Len() != 4 {
			t.Fatalf("width %d: %d physical lines", w, s.SB.Len())
		}
		if got := len(s.SB.Phys(1)); got != w {
			t.Fatalf("width %d: the block's line is %d cells", w, got)
		}
		if StripCells(s.SB.Phys(0)) != "before" || StripCells(s.SB.Phys(3)) != "after" {
			t.Fatalf("order: %q %q", StripCells(s.SB.Phys(0)), StripCells(s.SB.Phys(3)))
		}
	}
}
