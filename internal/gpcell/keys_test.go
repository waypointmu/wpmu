// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

import (
	"strings"
	"testing"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/wpmu/internal/layout"
)

func TestKeysInTitles(t *testing.T) {
	keys := map[string]string{"helm": "a1", "map": "a2", "log": "a12"}
	helm := &gplus.PlacedWidget{ID: "helm", Name: "Helm stick", TitleBar: true}
	tabs := []*gplus.PlacedWidget{
		{ID: "helm", Name: "Helm stick", Tab: "t", TitleBar: true},
		{ID: "map", Name: "Map", Tab: "t", TitleBar: true},
		{ID: "log", Name: "Captain's long log", Tab: "t", TitleBar: true},
	}
	line := func(w int, keys map[string]string, list ...*gplus.PlacedWidget) string {
		r := &renderer{o: Options{State: NewState(), Keys: keys}, m: &gplus.Model{}}
		cv := newCanvas(w, 1, false, layout.Attr{})
		r.widget(cv, box{group: "g", widgets: list}, layout.Rect{W: w, H: 1})
		var b strings.Builder
		for x := range w {
			if c := cv.g.At(x, 0); c.R != 0 {
				b.WriteRune(c.R)
			} else {
				b.WriteByte(' ')
			}
		}
		return b.String()
	}
	for _, x := range []struct {
		w    int
		want string
	}{{20, "Helm stick     A1[x]"}, {12, "Helm … A1[x]"}, {6, " A1[x]"}, {5, "A1[x]"}} {
		if got := line(x.w, keys, helm); got != x.want {
			t.Errorf("%d: %q, want %q", x.w, got, x.want)
		}
	}
	if got := line(20, nil, helm); got != "Helm stick       [x]" {
		t.Errorf("hints off: %q", got)
	}
	for _, w := range []int{60, 34, 30} {
		got := line(w, keys, tabs...)
		for _, k := range []string{"A1[x]", "A2[x]", "A12[x]"} {
			if !strings.Contains(got, k) {
				t.Errorf("tabs at %d: %q lacks %s", w, got, k)
			}
		}
	}
}
