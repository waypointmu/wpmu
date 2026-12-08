// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

import (
	"strings"
	"testing"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/mudart"
	"github.com/waypointmu/wpmu/internal/layout"
)

func TestShortening(t *testing.T) {
	for _, c := range []struct {
		got, want string
	}{
		{abbreviate("SHIELDS UP", 7), "SHLD UP"},
		{abbreviate("PHOTON 1", 7), "PHOTN 1"},
		{abbreviate("Pattern buffer", 7), "Pat buf"},
		{abbreviate("LOCK", 3), "LCK"},
		{cutName("Starboard Phaser", 11), "Sta… Phaser"},
		{cutName("Shield Generator", 10), "Shield Ge…"},
		{cut("DEFLECTOR GRID", 20), "DEFLECTOR GRID"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

// words in columns are a table; words at their own places are names on a picture
func TestColumnarWords(t *testing.T) {
	at := func(key string, x, y float64) word {
		return word{s: "name", row: true, part: "n", key: key, x: x, y: y, size: sy}
	}
	if !columnar([]word{at("a", 4, 8), at("b", 4, 16), at("c", 4, 24)}) {
		t.Error("a column of names is not a table")
	}
	if columnar([]word{at("a", 4, 8), at("b", 40, 16), at("c", 90, 24)}) {
		t.Error("scattered names are a table")
	}
	// two rows on one line of cells: no room as a picture
	list := []word{at("a", 0, 8), at("b", 0, 9), at("c", 0, 24)}
	if settle(tableRows(list), layout.Rect{W: 20, H: 4}) {
		t.Error("rows on one line were accepted")
	}
}

// A table drawn as a picture with fewer lines than rows is written in characters: every row can
// be reached, none is silently left out.
func TestPixelsTableScrolls(t *testing.T) {
	bars := pixArt(t, `{"format":1,"viewBox":[0,0,200,800],"layers":[
 {"id":"row","box":[0,0,200,20],"svg":"<rect width=\"200\" height=\"18\" fill=\"#203040\"/>","repeat":true},
 {"id":"n","box":[4,2,26,12],"svg":"<text x=\"4\" y=\"12\" font-size=\"12\" fill=\"#ffffff\">{{text}}</text>","slots":{"text":"name"},"parent":"row","repeat":true},
 {"id":"v","box":[170,2,26,12],"svg":"<text x=\"196\" y=\"12\" font-size=\"12\" text-anchor=\"end\" fill=\"#ffffff\">{{text}}</text>","slots":{"text":"v"},"parent":"row","repeat":true}]}`)
	var rows []any
	for i := range 40 {
		rows = append(rows, map[string]any{"key": "k" + itoa(i), "self": map[string]any{"y": 20 * i}, "parts": []any{
			map[string]any{"ref": "n", "attrs": map[string]any{"text": "System " + itoa(i)}},
			map[string]any{"ref": "v", "attrs": map[string]any{"text": "100%"}}}})
	}
	s := &gplus.Screen{ID: "s", Tokens: map[string]string{"color.bg": "#000000"}, Nodes: []*gplus.Node{
		{ID: "bars", Widget: "drawing", Drawing: &gplus.Drawing{Art: "b", Target: "bars", State: mudart.State{Rows: map[string]any{"row": rows}}}},
	}}
	m := &gplus.Model{Presentation: gplus.Immersive, Screens: []*gplus.Screen{s}}
	o := Options{W: 120, H: 33, Depth: layout.DepthTrue, Pixels: &Pixels{}, State: NewState(), Focused: true,
		Art: func(string, string) *mudart.Doc { return bars }}
	res := Draw(m, o)
	var list *Control
	for i := range res.Controls {
		if res.Controls[i].Kind == "rows" {
			list = &res.Controls[i]
		}
	}
	if list == nil || len(list.Rows) != 40 || !strings.Contains(text(res.Grid), "System 0 ") {
		t.Fatalf("%+v\n%s", res.Controls, text(res.Grid))
	}
	o.State.Focus, o.State.Cursor[list.ID] = list.ID, 39
	if got := text(Draw(m, o).Grid); !strings.Contains(got, "System 39") {
		t.Fatalf("the last row cannot be reached\n%s", got)
	}
}
