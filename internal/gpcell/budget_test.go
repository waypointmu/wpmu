// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/mudart"
	"github.com/waypointmu/wpmu/internal/layout"
)

// deep is a screen that costs much when a part is measured or composed more than once: drawings
// that move, in the characters and the vectors of a large drawing, deep in rows and columns.
func deep(t testing.TB, depth, drawings int) (*gplus.Model, Options) {
	var layers, parts []string
	for i := range 150 {
		layers = append(layers, fmt.Sprintf(`{"id":"l%d","box":[%d,%d,40,20],"svg":"<rect x=\"%d\" y=\"%d\" width=\"40\" height=\"20\" fill=\"#306090\"/>"}`,
			i, i%25*16, i/25*30, i%25*16, i/25*30))
		parts = append(parts, fmt.Sprintf(`{"layer":%d,"x":%d,"y":%d,"lines":[[["████","#306090","",0]]]}`, i, i%25*2, i/25*2))
	}
	doc := pixArt(t, `{"format":1,"viewBox":[0,0,400,200],"layers":[`+strings.Join(layers, ",")+`],
 "cells":[{"cols":60,"rows":15,"parts":[`+strings.Join(parts, ",")+`]}],
 "animations":[{"id":"turn","target":"l0","slot":"rotate","keys":[[0,0],[4000,360]],"repeat":true,"start":"load"}]}`)
	var kids []*gplus.Node
	for i := range drawings {
		kids = append(kids, &gplus.Node{ID: fmt.Sprint("d", i), Widget: "drawing", Props: map[string]any{"weight": 1.0},
			Drawing: &gplus.Drawing{Art: "a", Target: fmt.Sprint("d", i), State: mudart.State{States: []any{fmt.Sprint("s", i)}}}},
			button(fmt.Sprint("b", i), "Press", ""))
	}
	n := &gplus.Node{ID: "in", Widget: "vbox", Children: kids}
	for i := range depth {
		kind := []string{"vbox", "hbox", "stack"}[i%3]
		n = &gplus.Node{ID: fmt.Sprint("c", i), Widget: kind, Props: map[string]any{"weight": 1.0},
			Children: []*gplus.Node{n, label(fmt.Sprint("t", i), "words")}}
	}
	m := &gplus.Model{Presentation: gplus.Immersive,
		Screens: []*gplus.Screen{{ID: "s", Nodes: []*gplus.Node{n, {ID: "text", Widget: "textport"}}}}}
	return m, Options{Depth: layout.DepthTrue, Motion: true, Art: func(string, string) *mudart.Doc { return doc }}
}

// No screen holds the client up, at the sizes players have, in pixels or characters.
func TestFramesStayInTime(t *testing.T) {
	for _, size := range [][2]int{{120, 34}, {150, 44}, {239, 63}} {
		for _, pixels := range []bool{true, false} {
			m, o := deep(t, 20, 16)
			o.W, o.H, o.State = size[0], size[1], NewState()
			if pixels {
				o.Pixels = &Pixels{}
			}
			worst := time.Duration(0)
			for i := range 5 {
				o.Clock = int64(1000 + 125*i)
				start := time.Now()
				Draw(m, o)
				worst = max(worst, time.Since(start))
			}
			t.Logf("%dx%d pixels=%v: %s", size[0], size[1], pixels, worst)
			// the budget, twice, and what one step may run over; generous for a loaded machine
			if worst > time.Second {
				t.Errorf("%dx%d pixels=%v: a frame took %s", size[0], size[1], pixels, worst)
			}
		}
	}
}

// Past its budget a frame leaves drawings out and says so; with time it has them all.
func TestBudget(t *testing.T) {
	m, o := deep(t, 4, 6)
	o.W, o.H, o.State, o.Motion = 150, 44, NewState(), false
	o.Budget = time.Nanosecond
	start := time.Now()
	res := Draw(m, o)
	if !res.Degraded || res.Grid == nil || res.Text.H < MinTextRows {
		t.Fatalf("degraded %v, text %+v", res.Degraded, res.Text)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatal("took", d)
	}
	o.Budget, o.State = time.Minute, NewState()
	if res := Draw(m, o); res.Degraded {
		t.Fatal("degraded with a minute to draw")
	}
}

// A drawing is composed once for what it shows, whatever model it comes in.
func TestDrawingsAreKept(t *testing.T) {
	m, o := deep(t, 6, 4)
	o.W, o.H, o.State, o.Motion = 150, 44, NewState(), false
	Draw(m, o)
	cache := o.State.cache
	first := len(cache.now) + len(cache.old)
	again, _ := deep(t, 6, 4)
	o2 := o
	Draw(again, o2)
	// the same art and states: nothing new, though every pointer of the model is
	if n := len(cache.now) + len(cache.old); first == 0 || n != first {
		t.Fatalf("%d drawings kept, then %d", first, n)
	}
}

// A screen that has no drawing of its own is painted where there is room.
func TestPaintedWithoutScreenArt(t *testing.T) {
	m := &gplus.Model{Presentation: gplus.Immersive, Screens: []*gplus.Screen{{ID: "s", Nodes: []*gplus.Node{
		{ID: "r", Widget: "hbox", Children: []*gplus.Node{button("a", "Engage", ""),
			{ID: "h", Widget: "bar", Props: map[string]any{"label": "Hull", "value": 50.0, "max": 100.0, "weight": 1.0}}}},
		{ID: "text", Widget: "textport"}}}}}
	for _, size := range [][2]int{{120, 34}, {150, 44}, {239, 63}} {
		o := Options{W: size[0], H: size[1], Depth: layout.DepthTrue, Pixels: &Pixels{}, State: NewState()}
		res := Draw(m, o)
		s := text(res.Grid)
		if o.Pixels.Painted == 0 || !strings.Contains(s, "Engage") || !strings.Contains(s, "Hull") || !strings.Contains(s, "50/100") {
			t.Fatalf("%v: %s\n%s", size, o.Pixels, s)
		}
		if res.Text.H < MinTextRows || len(res.Controls) == 0 {
			t.Fatalf("%v: text %+v, %d controls", size, res.Text, len(res.Controls))
		}
	}
}
