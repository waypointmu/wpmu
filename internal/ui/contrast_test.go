// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/waypointmu/wpmu/internal/layout"
)

func TestContrast(t *testing.T) {
	dark := layout.Color{Kind: layout.RGB, R: 30, G: 30, B: 30}
	u := &UI{Contrast: layout.Contrast{Min: 4.5, BG: dark}}
	black := layout.Color{Kind: layout.ANSI, N: 0}
	white := layout.Color{Kind: layout.ANSI, N: 7}
	cell := func(r rune, a layout.Attr) []layout.Cell { return []layout.Cell{{R: r, A: a}} }

	// Evennia's |x: bold black
	in := cell('a', layout.Attr{FG: black, Bold: true})
	out := u.readable(in)
	if got := out[0].A.FG; got.Kind != layout.RGB || u.Contrast.Ratio(got, dark) < 4.5 {
		t.Fatalf("bold black: %+v", got)
	}
	if in[0].A.FG != black {
		t.Fatal("the stored line changed")
	}
	// the hue stays
	navy := layout.Color{Kind: layout.RGB, B: 120}
	got := u.readable(cell('a', layout.Attr{FG: navy}))[0].A.FG
	if got.B <= got.R || got.B <= got.G || u.Contrast.Ratio(got, dark) < 4.5 {
		t.Fatalf("navy: %+v", got)
	}
	for name, a := range map[string]layout.Attr{
		"passes":                 {FG: white},
		"dark on light":          {FG: black, BG: white},
		"hidden on purpose":      {FG: black, BG: black},
		"reversed":               {FG: black, Reverse: true},
		"the terminal's default": {},
	} {
		if got := u.readable(cell('a', a))[0].A.FG; got != a.FG {
			t.Errorf("%s: changed to %+v", name, got)
		}
	}
	if got := u.readable(cell('▀', layout.Attr{FG: black}))[0].A.FG; got != black {
		t.Error("block art changed")
	}
	// a light terminal darkens instead
	light := layout.Color{Kind: layout.RGB, R: 255, G: 255, B: 255}
	u.Contrast.BG = light
	got = u.readable(cell('a', layout.Attr{FG: layout.Color{Kind: layout.RGB, R: 255, G: 255}}))[0].A.FG
	if u.Contrast.Ratio(got, light) < 4.5 {
		t.Fatalf("yellow on white: %+v", got)
	}
	u.Contrast.Min = 0
	if got := u.readable(in)[0].A.FG; got != black {
		t.Error("off still changes")
	}
}
