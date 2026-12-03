// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"
	"testing"

	"github.com/itsnotyoutoday/waypointmu/display"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
)

func artText(lines [][]layout.Cell) string {
	var b strings.Builder
	for _, l := range lines {
		for _, c := range l {
			b.WriteRune(c.R)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestStartupArtVariants(t *testing.T) {
	for _, tc := range []struct {
		name  string
		depth int
		utf8  bool
		kind  layout.ColorKind
	}{
		{"truecolor", display.Depth24, true, layout.RGB},
		{"256", display.Depth256, true, layout.Indexed},
		{"16", display.Depth16, true, layout.ANSI},
	} {
		lines := startupArtLines(tc.depth, tc.utf8, 80)
		if n := len(lines); n < 12 || n > 17 {
			t.Fatalf("%s: %d lines, want 12 to 16 and a blank", tc.name, n)
		}
		seen := false
		for _, l := range lines {
			if len(l) > 80 {
				t.Fatalf("%s: a line of %d cells on an 80-column terminal", tc.name, len(l))
			}
			for _, c := range l {
				if c.A.FG.Kind != layout.Default && c.A.FG.Kind != tc.kind {
					t.Fatalf("%s: colour kind %v", tc.name, c.A.FG.Kind)
				}
				seen = seen || c.A.FG.Kind == tc.kind
			}
		}
		if !seen || !strings.ContainsAny(artText(lines), "▀▄█") || !strings.Contains(artText(lines), "W A Y P O I N T") {
			t.Fatalf("%s: art missing:\n%s", tc.name, artText(lines))
		}
	}
}

func TestStartupArtPlainAndNarrow(t *testing.T) {
	for _, tc := range []struct {
		depth int
		utf8  bool
	}{{display.DepthMono, true}, {display.Depth24, false}} {
		txt := artText(startupArtLines(tc.depth, tc.utf8, 80))
		if strings.ContainsAny(txt, "▀▄█") || !strings.Contains(txt, "@") || !strings.Contains(txt, "W A Y P O I N T") {
			t.Fatalf("depth %d utf8 %v: want plain ASCII:\n%s", tc.depth, tc.utf8, txt)
		}
		for _, r := range txt {
			if r > 127 {
				t.Fatalf("non-ASCII %q in the plain art", r)
			}
		}
	}
	if l := startupArtLines(display.Depth24, true, 5); l != nil && len(l[0]) > 5 {
		t.Fatalf("a 5-column line of %d cells", len(l[0]))
	}
	// at most 60 columns, centred
	for _, l := range startupArtLines(display.Depth24, true, 60) {
		if len(l) > 60 {
			t.Fatalf("line of %d cells", len(l))
		}
	}
}

// The mark is the application's trademark: at every width it fits, and the wordmark is whole.
func TestStartupArtFitsEveryWidth(t *testing.T) {
	for _, depth := range []int{display.Depth24, display.Depth256, display.Depth16, display.DepthMono} {
		for _, w := range []int{10, 20, 30, 40, 52, 60, 80, 120, 200} {
			lines := startupArtLines(depth, true, w)
			if len(lines) == 0 {
				t.Fatalf("depth %d width %d: nothing drawn", depth, w)
			}
			for _, l := range lines {
				if len(l) > w {
					t.Fatalf("depth %d width %d: a line of %d cells:\n%s", depth, w, len(l), artText(lines))
				}
			}
			txt := artText(lines)
			whole := (strings.Contains(txt, "W A Y P O I N T") && strings.Contains(txt, "M U   C L I E N T")) ||
				(strings.Contains(txt, "WAYPOINT") && strings.Contains(txt, "MU CLIENT")) || strings.Contains(txt, "WaypointMU")
			if !whole {
				t.Fatalf("depth %d width %d: the wordmark is not whole:\n%s", depth, w, txt)
			}
			if w >= 40 && depth > display.DepthMono && !strings.ContainsAny(txt, "▀▄█") {
				t.Fatalf("depth %d width %d: no mark:\n%s", depth, w, txt)
			}
		}
	}
}
