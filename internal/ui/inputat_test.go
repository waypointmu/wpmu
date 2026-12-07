// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"strings"
	"testing"

	"github.com/waypointmu/wpmu/internal/layout"
)

type sized struct{ Terminal }

func (sized) Size() (int, int)            { return 20, 10 }
func (sized) Write(p []byte) (int, error) { return len(p), nil }

// A surface may keep the status line and the input window directly under its text.
func TestInputUnderTheText(t *testing.T) {
	u := New(sized{})
	u.ISize, u.StatH = 2, 1
	g := layout.NewGrid(20, 7)
	for x, r := range "BELOW" {
		g.Set(x, 6, layout.Cell{R: r})
	}
	u.SetStatus([][]layout.Cell{PlainCells("STATUS", layout.Attr{})})
	u.In.Insert("typed")
	u.Surf = &Surface{Grid: g, Text: layout.Rect{Y: 1, W: 20, H: 5}, InputAt: 6}
	u.Render()
	rows := strings.Split(u.ScreenText(), "\n")
	if !strings.HasPrefix(rows[6], "STATUS") || !strings.HasPrefix(rows[7], "typed") || !strings.HasPrefix(rows[9], "BELOW") || u.CursorY != 7 {
		t.Fatalf("cursor %d:\n%s", u.CursorY, strings.Join(rows, "\n"))
	}
	for shown, usual := range map[int]int{0: 0, 5: 5, 6: 7, 7: 8, 9: 6} {
		if _, y := u.AtCell(0, shown); y != usual {
			t.Errorf("row %d is %d, want %d", shown, y, usual)
		}
	}
}
