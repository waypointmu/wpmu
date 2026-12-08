// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

// keys.go draws a widget's short key (Options.Keys) in its title, just left of the [x]. On a
// narrow title the name is cut and the key and [x] stay.

import (
	"strings"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/wpmu/internal/layout"
)

// keyOf is the key as a title shows it; "": none.
func (r *renderer) keyOf(p *gplus.PlacedWidget) string { return strings.ToUpper(r.o.Keys[p.ID]) }

// keyedClose draws a key and the [x] after it at x.
func keyedClose(cv *canvas, p *gplus.PlacedWidget, key string, x, y int, under bool) {
	cv.text(x, y, len(key), key, layout.Attr{Dim: p.Locked, Underline: under})
	closeBox(cv, p, x+len(key), y, under)
}

// tabLimits is how many cells each tab's name may take so that every tab of a box w wide keeps
// its key and [x]: short names keep their length and the long ones share what is left. nil: no
// keys, or the names all fit.
func (r *renderer) tabLimits(b box, w int) []int {
	if len(r.o.Keys) == 0 {
		return nil
	}
	want := make([]int, len(b.widgets))
	room, total := w-(len(b.widgets)-1), 0
	for i, t := range b.widgets {
		want[i] = textWidth(" " + Clean(t.Name) + " ")
		total += want[i]
		room -= len(r.keyOf(t)) + closeWidth
	}
	if total <= room {
		return nil
	}
	out := make([]int, len(want))
	for left, open := room, len(want); open > 0; open-- {
		best := -1 // the shortest name not yet given its cells
		for i := range want {
			if out[i] == 0 && (best < 0 || want[i] < want[best]) {
				best = i
			}
		}
		out[best] = max(min(want[best], left/open), 1)
		left -= out[best]
	}
	return out
}
