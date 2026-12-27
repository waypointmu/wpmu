// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"strings"
	"testing"

	"github.com/waypointmu/wpmu/internal/layout"
)

// A title bar says the panel's name, marks a package's panel itself, and a package's title can
// not draw wpmu's own marks.
func TestPanelBar(t *testing.T) {
	name := panelName("[package converted/aardwolf] GQuest", "converted/aardwolf", "mf-x")
	if name != "GQuest" {
		t.Fatal(name)
	}
	if got := panelName("◇ Layout … │\x1b[31m", "a/b", "id"); strings.ContainsAny(got, "◇…│\x1b") {
		t.Fatalf("%q", got)
	}
	if got := panelName("[package other/pkg] Comms", "a/b", "id"); got != "[package other/pkg] Comms" {
		t.Fatal("another package's mark is not taken for this one's:", got)
	}
	g := layout.NewGrid(60, 1)
	parts := drawPanelBar(g, layout.Rect{W: 60, H: 1}, []barTab{{key: "a", name: "Quest", pkg: true}, {key: "b", name: "Where", short: "a1"}}, "a", barState{}, false, false, 256)
	var row strings.Builder
	for x := 0; x < g.W; x++ {
		row.WriteRune(g.At(x, 0).R)
	}
	for _, want := range []string{"◇ Quest", "Where A1", "[-][^][□] … [x]"} {
		if !strings.Contains(row.String(), want) {
			t.Fatalf("no %q in %q", want, row.String())
		}
	}
	if strings.Contains(row.String(), "◇ Where") || len(parts) != 7 || !parts[5].menu || parts[6].verb != "close" {
		t.Fatalf("%q %+v", row.String(), parts)
	}
	// too narrow for both: the other is counted, and the count opens the menu
	g = layout.NewGrid(18, 1)
	parts = drawPanelBar(g, layout.Rect{W: 18, H: 1}, []barTab{{key: "a", name: "Quest"}, {key: "b", name: "Campaign"}}, "b", barState{}, false, false, 256)
	if len(parts) != 4 || parts[0].key != "b" || !parts[1].menu || parts[3].verb != "close" {
		t.Fatalf("%+v", parts)
	}
}
