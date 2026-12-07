// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

import (
	"strings"
	"testing"

	"github.com/waypointmu/waypointmu/gplus"
)

func nodeOf(id, widget string, props map[string]any, kids ...*gplus.Node) *gplus.Node {
	return &gplus.Node{ID: id, Widget: widget, Props: props, Children: kids}
}

// chrome is the shape of a look's frame: a header, a column of views beside a slot, the textport
// and a status row.
func chrome() *gplus.Model {
	console := &gplus.Screen{ID: "console", Nodes: tall("c", 30)}
	s := &gplus.Screen{ID: "chrome", Title: "Bridge", Nodes: []*gplus.Node{nodeOf("v", "vbox", nil,
		nodeOf("h", "label", map[string]any{"text": "HEADER", "size": "1c"}),
		nodeOf("mid", "hbox", map[string]any{"weight": 1.0},
			nodeOf("nav", "vbox", map[string]any{"size": "15c"}, button("n", "NAV", "")),
			&gplus.Node{ID: "slot", Widget: "slot", Props: map[string]any{"weight": 1.0}, Slot: console}),
		nodeOf("t", "textport", map[string]any{"weight": 1.0}),
		nodeOf("s", "label", map[string]any{"text": "STATUSROW", "size": "1c"}))}}
	return &gplus.Model{Presentation: gplus.Immersive, Screens: []*gplus.Screen{s}, Textport: gplus.Textport{Node: "t"}}
}

func rowOf(res Result, s string) int {
	for y := range res.Grid.H {
		if strings.Contains(res.Grid.Row(y), s) {
			return y
		}
	}
	return -1
}

// "auto": the text is where the screen places its textport, at every width.
func TestTextWhereTheScreenPutsIt(t *testing.T) {
	for _, size := range [][2]int{{80, 20}, {100, 28}, {150, 40}, {220, 51}} {
		w, h := size[0], size[1]
		res := Draw(chrome(), Options{W: w, H: h, Textport: "auto", LogKey: "F3", OffKey: "F4"})
		r := res.Text
		header, nav, status := rowOf(res, "HEADER"), rowOf(res, "NAV"), rowOf(res, "STATUSROW")
		if r.X != 0 || r.W != w || !(header >= 0 && header < nav && nav < r.Y && status == r.Y+r.H) || res.InputAt != status {
			t.Errorf("%dx%d: text %+v input %d header %d nav %d status %d\n%s", w, h, r, res.InputAt, header, nav, status, text(res.Grid))
		}
		if r.H < (h-3)/2 {
			t.Errorf("%dx%d: text only %d rows", w, h, r.H)
		}
		if !strings.Contains(text(res.Grid), "c button 0") {
			t.Errorf("%dx%d: the slot is not drawn\n%s", w, h, text(res.Grid))
		}
	}
	// the columns beside each other scroll on their own: focusing the foot of one leaves the other
	st := NewState()
	o := Options{W: 100, H: 28, State: st, Focused: true}
	st.Focus = "s:c29"
	if res := Draw(chrome(), o); rowOf(res, "NAV") < 0 || rowOf(res, "c button 29") < 0 || rowOf(res, "HEADER") < 0 {
		t.Errorf("scrolled together:\n%s", text(res.Grid))
	}
	// the player's own placement overrides it
	for mode, ok := range map[string]func(Result) bool{
		"left":    func(r Result) bool { return r.Text.X == 0 && r.Text.W < 150 },
		"right":   func(r Result) bool { return r.Text.X > 0 && r.Text.X+r.Text.W == 150 },
		"stacked": func(r Result) bool { return r.Text.W == 150 && r.Text.Y+r.Text.H == 40 },
	} {
		if res := Draw(chrome(), Options{W: 150, H: 40, Textport: mode}); !ok(res) || res.InputAt != 0 {
			t.Errorf("%s: %+v", mode, res.Text)
		}
	}
	// raised: most of the room, still in its place
	rest, up := Draw(chrome(), Options{W: 100, H: 40}), Draw(chrome(), Options{W: 100, H: 40, Raised: true})
	if up.Text.H < 28 || up.Text.H <= rest.Text.H || rowOf(up, "STATUSROW") != up.Text.Y+up.Text.H {
		t.Errorf("raised %+v, resting %+v\n%s", up.Text, rest.Text, text(up.Grid))
	}
}

// A textport inside the columns of an hbox or the cells of a grid, as deep as it is.
func TestNestedTextport(t *testing.T) {
	side := nodeOf("a", "vbox", nil, tall("a", 12)...)
	tp := nodeOf("t", "textport", nil)
	for name, root := range map[string]*gplus.Node{
		"hbox": nodeOf("v", "vbox", nil, label("h", "HEADER"),
			nodeOf("x", "hbox", map[string]any{"weight": 1.0}, side, nodeOf("w", "vbox", nil, label("o", "OVER"), tp))),
		"grid": nodeOf("v", "vbox", nil, label("h", "HEADER"),
			nodeOf("g", "grid", map[string]any{"cols": 2.0}, side, tp)),
	} {
		m := &gplus.Model{Presentation: gplus.Immersive, Textport: gplus.Textport{Node: "t"},
			Screens: []*gplus.Screen{{ID: "s", Nodes: []*gplus.Node{root}}}}
		for _, w := range []int{80, 150, 220} {
			res := Draw(m, Options{W: w, H: 40})
			r := res.Text
			if res.Collapsed || r.H < 18 || r.W < min(80, w*65/100) || !strings.Contains(text(res.Grid), "a button 0") {
				t.Errorf("%s %d: %+v\n%s", name, w, r, text(res.Grid))
			}
			// side by side where both fit, and nothing moves the input then
			if name == "hbox" && w >= 150 && (r.X == 0 || res.InputAt != 0) {
				t.Errorf("%s %d: not beside: %+v %d", name, w, r, res.InputAt)
			}
		}
	}
}
