// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package ui

import (
	"strings"
	"testing"

	"github.com/waypointmu/wpmu/internal/layout"
)

func TestSurfaceImages(t *testing.T) {
	term := &recTerm{w: 40, h: 12}
	u := New(term)
	draws := 0
	show := func(key string, images bool) string {
		g := layout.NewGrid(40, u.OutRows())
		for i := range g.Cells {
			g.Cells[i].R = '#'
		}
		u.Surf = &Surface{Grid: g, Text: layout.Rect{W: 40, H: 2}}
		if images {
			u.Surf.Images = []SurfaceImage{{X: 4, Y: 3, W: 10, H: 3, Key: key, Drop: "<drop>",
				Draw: func() string { draws++; return "<draw " + key + ">" }}}
		}
		term.out.Reset()
		u.Render()
		return term.out.String()
	}
	if out := show("a", true); !strings.Contains(out, "\x1b[4;5H<draw a>") {
		t.Fatalf("first frame: %q", out)
	}
	if out := show("a", true); strings.Contains(out, "<draw") || strings.Contains(out, "#") || draws != 1 {
		t.Fatalf("an unchanged frame: %q", out)
	}
	if out := show("b", true); !strings.Contains(out, "<drop>") || !strings.Contains(out, "<draw b>") {
		t.Fatalf("a changed picture: %q", out)
	}
	if out := show("", false); !strings.Contains(out, "<drop>") || !strings.Contains(out, "##########") {
		t.Fatalf("a picture taken away: %q", out)
	}
	show("c", true)
	u.Redraw()
	if out := show("c", true); strings.Index(out, "<drop>") > strings.Index(out, "\x1b[2J") || !strings.Contains(out, "<draw c>") {
		t.Fatalf("a full redraw: %q", out)
	}
}

type recTerm struct {
	Terminal
	w, h int
	out  strings.Builder
}

func (t *recTerm) Size() (int, int)            { return t.w, t.h }
func (t *recTerm) Write(p []byte) (int, error) { return t.out.Write(p) }
