// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package layout

import (
	"strings"
	"testing"
)

// One RGB colour drawn at each depth: true colour keeps it, 256 and 16 pick the nearest colour by
// eye (waypointmu/display's OKLab quantiser), mono keeps the attributes and drops the colour.
func TestSGRAtEachDepth(t *testing.T) {
	a := Attr{Bold: true, FG: Color{Kind: RGB, R: 255, G: 128, B: 0}}
	for _, tc := range []struct {
		d    Depth
		want string
	}{
		{DepthTrue, "\x1b[0;1;38;2;255;128;0m"},
		{Depth256, "\x1b[0;1;38;5;"},
		{Depth16, "\x1b[0;1;9"},
		{DepthMono, "\x1b[0;1m"},
	} {
		got := a.SGR(tc.d)
		if !strings.HasPrefix(got, tc.want) {
			t.Errorf("depth %d: %q, want prefix %q", tc.d, got, tc.want)
		}
	}
	// orange at 16 colours keeps its hue (bright red or yellow), never grey or white
	got16 := a.SGR(Depth16)
	if strings.Contains(got16, ";37m") || strings.Contains(got16, ";97m") || strings.Contains(got16, ";90m") {
		t.Errorf("orange lost its hue at 16 colours: %q", got16)
	}
	// a 256-colour index above 15 at 16 colours is reduced, not passed through
	if s := (Attr{FG: Color{Kind: Indexed, N: 196}}).SGR(Depth16); strings.Contains(s, "38;5") {
		t.Errorf("indexed 196 at 16 colours: %q", s)
	}
}
