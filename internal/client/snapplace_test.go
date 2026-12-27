// SPDX-License-Identifier: GPL-3.0-or-later

package client

import "testing"

// Each widget has a box of its own while there is room, also in a layout saved with them tabbed.
func TestSnapOwnBoxes(t *testing.T) {
	keys := []string{"a", "b", "c", "d", "e", "f"}
	tabbed := func(a *snapArr) int {
		n := 0
		for _, r := range a.Root.regions() {
			n += max(len(r.Tabs)-1, 0)
		}
		return n
	}
	a := snapDefault(239, keys)
	a.cols, a.rows = 239, 65
	a.place(keys)
	if tabbed(a) != 0 {
		t.Fatalf("tabbed on a wide screen")
	}
	old := snapStart(239)
	old.Fit = 0
	old.region("top").Tabs = []string{"a", "b"}
	old.region("right-top").Tabs = []string{"c", "d"}
	old.spread(keys)
	old.cols, old.rows = 239, 65
	old.place(keys)
	if tabbed(old) != 0 {
		t.Fatalf("a saved arrangement keeps its tabs")
	}
	small := snapStart(100)
	small.cols, small.rows = 100, 24
	small.place(keys)
	if tabbed(small) == 0 {
		t.Fatalf("no room, yet no tabs")
	}
}
