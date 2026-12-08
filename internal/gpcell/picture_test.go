// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

import (
	"strings"
	"testing"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/mudart"
	"github.com/waypointmu/wpmu/internal/layout"
)

// A room of another width repeats or leaves out what is the same as its neighbours.
func TestSeams(t *testing.T) {
	diff := []int{3, 0, 0, 0, 3}
	for want, n := range map[int]int{9: 9, 3: 3, 5: 5, 1: 1} {
		m := seams(diff, want)
		if len(m) != n {
			t.Fatal(want, m)
		}
		if want >= 3 && (m[0] != 0 || m[len(m)-1] != 4) {
			t.Fatal("an edge was lost", want, m)
		}
	}
}

func inner() *mudart.Doc {
	d, err := mudart.Read([]byte(`{"format":1,"viewBox":[0,0,80,40],"layers":[
 {"id":"plate","box":[0,0,80,40],"svg":"<rect/>","slots":{"fill":"#102030"}},
 {"id":"bar","box":[0,0,40,4],"svg":"<rect/>","slots":{"width":40,"fill":"#ff0000"}},
 {"id":"word","box":[0,8,80,4],"svg":"<text text-anchor=\"middle\">{{text}}</text>","slots":{"text":"AB"}},
 {"id":"arm","box":[39,0,2,40],"svg":"<line/>"},{"id":"go","box":[0,20,80,20],"svg":""}],
 "animations":[{"id":"turn","target":"arm","slot":"rotate","keys":[[0,0],[4000,360]],"repeat":true,"start":"load"}],
 "cells":[{"cols":80,"rows":20,"parts":[
  {"layer":0,"x":0,"y":0,"lines":[[["` + strings.Repeat("█", 80) + `","{{fill}}",null]]]},
  {"layer":1,"x":0,"y":0,"lines":[[["` + strings.Repeat("█", 40) + `","{{fill}}",null]]]},
  {"layer":2,"x":39,"y":2,"lines":[[["{{text}}","#ffffff",null,2]]]},
  {"layer":3,"x":40,"y":0,"lines":[[["⡇","#00ff00",null]],[["⡇","#00ff00",null]],[["⡇","#00ff00",null]],[["⡇","#00ff00",null]],[["⡇","#00ff00",null]],[["⡇","#00ff00",null]],[["⡇","#00ff00",null]],[["⡇","#00ff00",null]],[["⡇","#00ff00",null]],[["⡇","#00ff00",null]]]}
 ]}]}`))
	if err != nil {
		panic(err)
	}
	return d
}

// A slot's screen is drawn on its own drawing inside the outer one; a part's changed width and
// its words longer than the sample show; a turning part moves unless motion is off.
func TestNestedArtAndLiveParts(t *testing.T) {
	doc := inner()
	in := &gplus.Screen{ID: "in", Art: &gplus.Drawing{Art: "in", Target: "in/art", State: mudart.State{
		Parts: map[string]any{"bar": map[string]any{"width": 20.0}, "word": map[string]any{"text": "ALERT CONDITION"}}}},
		Nodes: []*gplus.Node{{ID: "go", Widget: "button", Anchor: "go", Events: []string{"click"}, Props: map[string]any{"text": "ENGAGE"}}}}
	out := &gplus.Screen{ID: "out", Art: &gplus.Drawing{Art: "in", Target: "out/art"},
		Nodes: []*gplus.Node{{ID: "s", Widget: "slot", Anchor: "plate", Slot: in}}}
	m := &gplus.Model{Presentation: gplus.Immersive, Screens: []*gplus.Screen{out}}
	o := Options{W: 100, H: 40, Depth: layout.DepthTrue, Motion: true, Art: func(string, string) *mudart.Doc { return doc }}
	res := Draw(m, o)
	s := text(res.Grid)
	if !strings.Contains(s, "ALERT CONDITION") || !strings.Contains(s, "ENGAGE") || !res.Animating {
		t.Fatalf("%v\n%s", res.Animating, s)
	}
	later := o
	later.Clock = 1000
	if text(Draw(m, later).Grid) == s {
		t.Fatal("nothing turned")
	}
	later.Motion = false
	if Draw(m, later).Animating {
		t.Fatal("moves with motion off")
	}
}

// A column's size is its width, not its height.
func TestColumnSizeIsAWidth(t *testing.T) {
	r := &renderer{o: Options{State: NewState()}}
	row := &gplus.Node{Widget: "hbox", Children: []*gplus.Node{
		{Widget: "vbox", Props: map[string]any{"size": "30c"}, Children: []*gplus.Node{label("a", "one")}},
		{Widget: "vbox", Children: []*gplus.Node{label("b", "two"), label("c", "three")}}}}
	if nat, _ := r.measure(row, 80, ctx{}); nat != 2 {
		t.Fatal("rows:", nat)
	}
}

// A mark that stands for a thing is not lost with the columns left out.
func TestPointsSurviveShrinking(t *testing.T) {
	g := mudart.CellGrid{Cols: 10, Rows: 2, Parts: []mudart.CellPart{{X: 3, Y: 1, Lines: [][]any{{[]any{"●", "#ff0000", "", 0}}}}}}
	p := compose(g, []float64{0, 0, 10, 2}, 0)
	cv := newCanvas(4, 2, false, layout.Attr{})
	p.fit(4, 2).paint(cv, 0, 0)
	if !strings.Contains(text(cv.g), "●") {
		t.Fatalf("lost:\n%s", text(cv.g))
	}
}
