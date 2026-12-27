// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"testing"

	wui "github.com/waypointmu/waypointmu/ui"
	"github.com/waypointmu/waypointmu/ui/wm"
)

// What a main-area layer reserves widens the borders, at most 30% of a side.
func TestReservedBorders(t *testing.T) {
	view := func(id string, inset map[string]wui.Value) wm.View {
		return wm.View{Placement: wm.Placement{Window: id}, Root: &wui.Node{Props: map[string]wui.Value{"inset": inset}}}
	}
	got := reservedBorders([4]int{16, 0, 0, 0}, []wm.View{
		view("elmain:pkg:a", map[string]wui.Value{"top": 8.0, "right": 5000.0}),
		view("elmain:pkg:b", map[string]wui.Value{"bottom": 32.0}),
		view("el:other", map[string]wui.Value{"left": 80.0}),
	}, 640, 400)
	if got != [4]int{16, 192, 32, 0} {
		t.Fatalf("borders %v", got)
	}
}
