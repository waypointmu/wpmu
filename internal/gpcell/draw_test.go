// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

import (
	"fmt"
	"strings"
	"testing"

	"github.com/waypointmu/gmcpkg/gmcpplus"
	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/mudart"
	"github.com/waypointmu/wpmu/internal/layout"
)

func text(g *layout.Grid) string { return g.Text() }

func label(id, s string) *gplus.Node {
	return &gplus.Node{ID: id, Widget: "label", Props: map[string]any{"text": s}}
}

func button(id, s, key string) *gplus.Node {
	return &gplus.Node{ID: id, Widget: "button", Key: key, Events: []string{"click"}, Props: map[string]any{"text": s}}
}

func tall(prefix string, n int) []*gplus.Node {
	var out []*gplus.Node
	for i := range n {
		out = append(out, button(fmt.Sprintf("%s%d", prefix, i), fmt.Sprintf("%s button %d", prefix, i), ""))
	}
	return out
}

func widget(id, zone string, nodes []*gplus.Node) *gplus.PlacedWidget {
	return &gplus.PlacedWidget{ID: id, Name: id, Zone: zone, TitleBar: true,
		Content: &gplus.Node{ID: id, Widget: "vbox", Children: nodes}}
}

func greedy(presentation string) *gplus.Model {
	screen := &gplus.Screen{Title: "Big", ID: "big", Nodes: append(tall("s", 80), &gplus.Node{ID: "t", Widget: "textport"})}
	m := &gplus.Model{Presentation: presentation, Available: []string{"immersive", "widgets", "text"}}
	if presentation == gplus.Immersive {
		m.Screens = []*gplus.Screen{screen}
		m.Textport = gplus.Textport{Node: "t"}
	}
	if presentation != gplus.TextOnly {
		for _, zone := range []string{"left", "right", "top", "bottom", "left", "top"} {
			w := widget(zone+itoa(len(m.Widgets)), zone, tall(zone, 30))
			w.W, w.H = 500, 500 // as large as a player could ask
			m.Widgets = append(m.Widgets, w)
		}
	} else {
		for i := range 8 {
			m.Panels = append(m.Panels, gplus.PanelView{Title: "P" + itoa(i), Data: map[string]any{"a": 1.0}})
		}
	}
	return m
}

// Whatever a package or an arrangement asks for, the text keeps the player's size.
func TestTextKeepsItsSize(t *testing.T) {
	for _, size := range [][2]int{{80, 20}, {100, 28}, {160, 45}, {60, 16}, {30, 8}, {200, 12}, {45, 40}} {
		for _, p := range []string{gplus.Immersive, gplus.Widgets, gplus.TextOnly} {
			for chosen, share := range map[string]float64{"": 0.5, "large": 0.5, "balanced": 0.35, "compact": 0.25} {
				w, h := size[0], size[1]
				res := Draw(greedy(p), Options{W: w, H: h, Depth: layout.DepthTrue, Size: chosen, OffKey: "F4"})
				r := res.Text
				if r.X < 0 || r.Y < 0 || r.X+r.W > w || r.Y+r.H > h {
					t.Fatalf("%v %s: text outside: %+v", size, p, r)
				}
				// the client's bar takes at most three lines of the area
				want := min(int(float64(h-3)*share), h-3)
				if r.H < want || r.W < min(w, MinTextCols) {
					t.Errorf("%dx%d %s %q: text %dx%d, want %d rows\n%s", w, h, p, chosen, r.W, r.H, want, text(res.Grid))
				}
				for y := r.Y; y < r.Y+r.H; y++ {
					for x := r.X; x < r.X+r.W; x++ {
						if c := res.Grid.At(x, y); c.R != ' ' || res.Over[y*w+x] {
							t.Fatalf("%dx%d %s: %q over the text at %d,%d", w, h, p, c.R, x, y)
						}
					}
				}
			}
		}
	}
}

func TestHidden(t *testing.T) {
	for p, want := range map[string]string{gplus.Immersive: "Immersive View │ Widgets   │ Text Only │ Layout ▾", gplus.Widgets: "Immersive View │ Widgets   │ Text Only │ Layout ▾"} {
		for _, h := range []int{10, 20, 40} {
			res := Draw(greedy(p), Options{W: 100, H: h, Hidden: true})
			if res.Text.H != h-1 || res.Text.W != 100 {
				t.Errorf("%s height %d: text %+v", p, h, res.Text)
			}
			if got := strings.TrimSpace(res.Grid.Row(0)); got != want || len(res.Controls) != 4 {
				t.Errorf("strip: %q, %d controls", got, len(res.Controls))
			}
		}
		res := Draw(greedy(p), Options{W: 100, H: 40, Widgets: true})
		// the list is opened from the mark in both views
		shown := "Immersive View │ Widgets ▾ │ Text Only"
		if got := res.Grid.Row(0); !strings.HasPrefix(got, shown) || strings.Contains(got, "LOG") {
			t.Errorf("bar: %q", got)
		}
	}
}

// Every control is reachable: one scrolled out of sight comes into view when it has the keyboard.
func TestFocusScrollsToTheControl(t *testing.T) {
	m := greedy(gplus.Immersive)
	m.Widgets = nil
	st := NewState()
	o := Options{W: 100, H: 24, State: st, Focused: true}
	res := Draw(m, o)
	seen := 0
	for _, k := range res.Controls {
		if k.Kind != "button" {
			continue
		}
		seen++
		st.Focus = k.ID
		shown := Draw(m, o)
		found := false
		for _, x := range shown.Controls {
			found = found || x.ID == k.ID && x.Rect.W > 0 && x.Rect.H > 0
		}
		if !found {
			t.Fatalf("%s is not shown when focused", k.ID)
		}
	}
	if seen != 80 {
		t.Fatalf("%d buttons of 80 can be reached", seen)
	}
}

func TestFloatsAndTabs(t *testing.T) {
	m := &gplus.Model{Presentation: gplus.Widgets, Available: []string{"widgets", "text"}}
	a, b := widget("alpha", "left", tall("a", 1)), widget("beta", "left", tall("b", 1))
	a.Tab, b.Tab = "g", "g"
	f := widget("floating", "float", []*gplus.Node{label("l", "on top")})
	f.X, f.Y, f.W = 50, 2, 20
	m.Widgets = []*gplus.PlacedWidget{a, b, f}
	st := NewState()
	res := Draw(m, Options{W: 100, H: 30, State: st})
	s := text(res.Grid)
	if !strings.Contains(s, "alpha  ✕   beta  ✕ ") || !strings.Contains(s, "a button 0") || strings.Contains(s, "b button 0") || !strings.Contains(s, "on top") {
		t.Fatalf("tabs:\n%s", s)
	}
	over := 0
	for _, v := range res.Over {
		if v {
			over++
		}
	}
	if over != 20*4 {
		t.Fatalf("%d cells over the text, want the float's %d", over, 20*4)
	}
	st.Tab["left:g"] = "beta"
	if s := text(Draw(m, Options{W: 100, H: 30, State: st}).Grid); !strings.Contains(s, "b button 0") {
		t.Fatalf("the second tab:\n%s", s)
	}
}

// Every title has the client's  ✕ , for the mouse: it is not among the Tab stops, does not lie
// over the title, and a locked widget's is disabled.
func TestCloseBoxes(t *testing.T) {
	m := &gplus.Model{Presentation: gplus.Widgets, Available: []string{"widgets", "text"}}
	a, b := widget("alpha", "left", tall("a", 1)), widget("beta", "right", tall("b", 1))
	b.Locked = true
	m.Widgets = []*gplus.PlacedWidget{a, b}
	res := Draw(m, Options{W: 100, H: 30, State: NewState()})
	if len(res.Close) != 2 || res.Close[0].Action != "remove:alpha" || res.Close[0].Disabled || !res.Close[1].Disabled || res.Close[1].Why == "" {
		t.Fatalf("close: %+v", res.Close)
	}
	for _, k := range res.Controls {
		if k.Kind == "close" {
			t.Fatalf("a Tab stop: %+v", k)
		}
		for _, x := range res.Close {
			if k.Rect.Y == x.Rect.Y && k.Rect.X < x.Rect.X+x.Rect.W && x.Rect.X < k.Rect.X+k.Rect.W {
				t.Fatalf("%s lies over %s", k.ID, x.ID)
			}
		}
	}
	for _, x := range res.Close {
		got := ""
		for i := range x.Rect.W {
			got += string(res.Grid.At(x.Rect.X+i, x.Rect.Y).R)
		}
		if got != " ✕ " {
			t.Fatalf("at %+v: %q\n%s", x.Rect, got, text(res.Grid))
		}
	}
}

const art = `{"format":1,"viewBox":[0,0,100,100],"layers":[
 {"id":"frame","box":[0,0,100,100],"svg":""},{"id":"name","box":[0,0,50,10],"svg":""},{"id":"text","box":[0,40,100,60],"svg":""},
 {"id":"door","box":[50,10,20,10],"svg":""}],
 "cells":[{"cols":60,"rows":20,"parts":[{"layer":0,"x":0,"y":3,"lines":[[["ART\u001b[2J‮", "#ff0000", "#000000"]]]}]}]}`

func TestCharacterArt(t *testing.T) {
	doc, err := mudart.Read([]byte(art))
	if err != nil {
		t.Fatal(err)
	}
	s := &gplus.Screen{ID: "a", Art: &gplus.Drawing{Art: "a.mudart", Target: "main/art",
		Hits:  []gplus.HitInfo{{Ref: "door", Value: "door", Key: "d", Name: "Door"}},
		State: mudart.State{Hits: map[string]any{"door": map[string]any{"value": "door", "name": "Door"}}}},
		Nodes: []*gplus.Node{
			{ID: "n", Widget: "label", Anchor: "name", Props: map[string]any{"text": "ANCHORED"}},
			label("u", "UNANCHORED"),
			{ID: "t", Widget: "textport", Anchor: "text"}}}
	m := &gplus.Model{Presentation: gplus.Immersive, Screens: []*gplus.Screen{s}, Textport: gplus.Textport{Node: "t", Anchor: "text"}}
	o := Options{W: 80, H: 24, Depth: layout.DepthTrue, Art: func(string, string) *mudart.Doc { return doc }}
	res := Draw(m, o)
	out := text(res.Grid)
	if !strings.Contains(out, "ART[2J") || !strings.Contains(out, "ANCHORED") || !strings.Contains(out, "UNANCHORED") {
		t.Fatalf("art:\n%s", out)
	}
	if res.Text.W != 80 || res.Text.H < 11 {
		t.Fatalf("text %+v", res.Text)
	}
	door := false
	for _, k := range res.Controls {
		if k.Kind == "hit" && k.Letter == "d" && k.Event.Ref == "door" && k.Rect.W > 0 {
			door = true
		}
	}
	if !door {
		t.Fatalf("no control for the door: %+v", res.Controls)
	}
	// without 256 colours or UTF-8 the widgets are drawn instead
	for _, change := range []func(*Options){func(o *Options) { o.Depth = layout.Depth16 }, func(o *Options) { o.ASCII = true }, func(o *Options) { o.W = 50 }} {
		p := o
		change(&p)
		if out := text(Draw(m, p).Grid); strings.Contains(out, "ART") || !strings.Contains(out, "UNANCHORED") {
			t.Fatalf("fallback:\n%s", out)
		}
	}
}

// Nothing a game or a package says reaches a cell as a control.
func TestNoControlsInCells(t *testing.T) {
	bad := "a\x1b[2J\x1b]0;x\x07b\u009b5m‮c⁦d​e\r\nf\x00g\tπ界"
	rows := []any{map[string]any{"name": bad, bad: bad}, bad}
	nodes := []*gplus.Node{
		label("a", bad), button("b", bad, ""),
		{ID: "c", Widget: "bar", Props: map[string]any{"label": bad, "value": 1.0}},
		{ID: "d", Widget: "list", Props: map[string]any{"rows": rows, "label": bad, "title": bad}},
		{ID: "e", Widget: "table", Props: map[string]any{"rows": rows}, Columns: []gmcpplus.Column{{Key: "name", Title: bad}, {Key: bad}}},
		{ID: "f", Widget: "slider", Events: []string{"change"}, Props: map[string]any{"label": bad, "value": 1.0}},
		{ID: "g", Widget: "toggle", Props: map[string]any{"text": bad}},
		{ID: "h", Widget: "graph", Props: map[string]any{"label": bad, "value": []any{1.0, 2.0}}},
		{ID: "i", Widget: "nonsense", Name: bad},
		{ID: "j", Widget: "label", Unavailable: bad},
		{ID: "k", Widget: "drawing", Name: bad, Drawing: &gplus.Drawing{Hits: []gplus.HitInfo{{Name: bad, Value: bad, Unavailable: bad}}}},
	}
	w := widget(bad, "top", nodes)
	for _, p := range []string{gplus.Immersive, gplus.Widgets, gplus.TextOnly} {
		m := &gplus.Model{Presentation: p, Available: []string{bad}, Place: gplus.PlaceRef{Label: bad},
			Nav:     []gplus.NavItem{{Title: bad}, {Title: bad}},
			Notices: []gplus.Notice{{Name: bad}}, Widgets: []*gplus.PlacedWidget{w},
			Panels:  []gplus.PanelView{{Title: bad, Data: map[string]any{bad: bad}}, {Title: "x", Unavailable: bad}},
			Screens: []*gplus.Screen{{Title: bad, Nodes: nodes, Unavailable: bad}}}
		for _, o := range []Options{{W: 120, H: 60, Focused: true}, {W: 120, H: 60, Hidden: true}, {W: 40, H: 12, ASCII: true}} {
			st := NewState()
			o.State = st
			res := Draw(m, o)
			for _, k := range res.Controls {
				st.Focus = k.ID
				res := Draw(m, o)
				for _, c := range res.Grid.Cells {
					if c.R != 0 && !Printable(c.R) {
						t.Fatalf("%s: %q in a cell", p, c.R)
					}
				}
			}
		}
	}
}

// A screen's script raises the text: most of the screen's room, the screen's controls and the
// player's widgets stay.
func TestRaised(t *testing.T) {
	m := greedy(gplus.Immersive)
	w := widget("mine", "left", tall("w", 2))
	m.Widgets = []*gplus.PlacedWidget{w}
	rest := Draw(m, Options{W: 100, H: 40})
	up := Draw(m, Options{W: 100, H: 40, Raised: true})
	if up.Text.H <= rest.Text.H || up.Text.H < 28 {
		t.Fatalf("raised %+v, resting %+v", up.Text, rest.Text)
	}
	s := text(up.Grid)
	if !strings.Contains(s, "mine") || !strings.Contains(s, "s button 0") {
		t.Fatalf("what surrounds it:\n%s", s)
	}
	count := func(r Result) (n int) {
		for _, k := range r.Controls {
			if k.Kind == "button" {
				n++
			}
		}
		return n
	}
	if count(up) != count(rest) {
		t.Fatalf("controls lost: %d of %d", count(up), count(rest))
	}
}
