// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

import (
	"image"
	"strings"
	"testing"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/mudart"
	"github.com/waypointmu/wpmu/internal/layout"
)

func pixArt(t testing.TB, src string) *mudart.Doc {
	d, err := mudart.Read([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// a screen with a bar across the top, a button part, a turning arm in its own box and a textport
func pixModel(t testing.TB) (*gplus.Model, Options) {
	frame := pixArt(t, `{"format":1,"viewBox":[0,0,1600,900],"layers":[
 {"id":"bg","box":[0,0,1600,900],"svg":"<rect width=\"1600\" height=\"900\" fill=\"#102030\"/>"},
 {"id":"top","box":[0,0,1600,100],"svg":"<rect width=\"1600\" height=\"100\" fill=\"#c1121f\"/><text x=\"40\" y=\"70\" font-size=\"50\" fill=\"#ffffff\">BRIDGE</text>"},
 {"id":"go","box":[40,150,400,100],"svg":""},
 {"id":"dial","box":[1200,150,300,300],"svg":""},
 {"id":"text","box":[220,500,1360,370],"svg":""}]}`)
	go_ := pixArt(t, `{"format":1,"viewBox":[0,0,400,100],"layers":[
 {"id":"hit","box":[0,0,400,100],"svg":"<rect width=\"400\" height=\"100\" fill=\"#d4b45a\"/><text x=\"200\" y=\"62\" font-size=\"34\" text-anchor=\"middle\" fill=\"#101010\">ENGAGE</text>"}]}`)
	dial := pixArt(t, `{"format":1,"viewBox":[0,0,300,300],"layers":[
 {"id":"face","box":[0,0,300,300],"svg":"<circle cx=\"150\" cy=\"150\" r=\"140\" fill=\"#06100e\"/>"},
 {"id":"arm","box":[148,10,4,140],"svg":"<line x1=\"150\" y1=\"150\" x2=\"150\" y2=\"10\" stroke=\"#00ff00\" stroke-width=\"8\"/>","origin":[150,150]}],
 "animations":[{"id":"turn","target":"arm","slot":"rotate","keys":[[0,0],[4000,360]],"repeat":true,"start":"load"}]}`)
	docs := map[string]*mudart.Doc{"frame": frame, "go": go_, "dial": dial}
	part := func(art, anchor string, hits map[string]any) *gplus.Node {
		return &gplus.Node{ID: art, Widget: "drawing", Anchor: anchor,
			Drawing: &gplus.Drawing{Art: art, Target: art, State: mudart.State{Hits: hits}}}
	}
	s := &gplus.Screen{ID: "s", Art: &gplus.Drawing{Art: "frame", Target: "frame"}, Tokens: map[string]string{"color.bg": "#000000"},
		Nodes: []*gplus.Node{part("go", "go", map[string]any{"hit": map[string]any{"name": "Engage"}}), part("dial", "dial", nil),
			{ID: "t", Widget: "textport", Anchor: "text"}}}
	m := &gplus.Model{Presentation: gplus.Immersive, Screens: []*gplus.Screen{s}, Textport: gplus.Textport{Node: "t", Anchor: "text"}}
	return m, Options{W: 160, H: 48, Depth: layout.DepthTrue, Motion: true, Pixels: &Pixels{},
		Art: func(_, name string) *mudart.Doc { return docs[name] }}
}

func TestPixels(t *testing.T) {
	m, o := pixModel(t)
	res := Draw(m, o)
	s := text(res.Grid)
	if !strings.Contains(s, "BRIDGE") || !strings.Contains(s, "ENGAGE") || !res.Animating {
		t.Fatalf("%v\n%s", res.Animating, s)
	}
	// the text keeps its size, inside the screen, and nothing of the screen is in it
	if res.Text.H < 20 || res.Text.W < 100 || res.Text.X < 20 {
		t.Fatalf("%+v", res.Text)
	}
	// the painted button can be clicked where its word is
	var hit *Control
	for i := range res.Controls {
		if res.Controls[i].Label == "Engage" {
			hit = &res.Controls[i]
		}
	}
	if hit == nil {
		t.Fatal("no control", res.Controls)
	}
	line := strings.Split(s, "\n")
	found := false
	for y := hit.Rect.Y; y < hit.Rect.Y+hit.Rect.H; y++ {
		found = found || strings.Contains(line[y], "ENGAGE")
	}
	if !found || hit.Rect.W < 20 {
		t.Fatalf("%+v", hit.Rect)
	}
	// the top bar is its own colour
	if c := res.Grid.At(res.Grid.W/2, hit.Rect.Y-4).A.BG; c.R < 150 || c.G > 60 {
		t.Error("bar", c)
	}
	all := o.Pixels.Painted
	// the same again paints nothing; the turning arm paints its own box and no more
	Draw(m, o)
	if o.Pixels.Painted != 0 {
		t.Error("painted again", o.Pixels.Painted)
	}
	o.Clock = 1000
	turned := Draw(m, o)
	if o.Pixels.Painted == 0 || o.Pixels.Painted > all/8 {
		t.Error("the arm painted", o.Pixels.Painted, "of", all)
	}
	if turned.Grid.Text() == "" {
		t.Error("nothing")
	}
	// 256 colours: palette colours only, still in pixels
	o.Depth, o.Pixels = layout.Depth256, &Pixels{}
	if !strings.Contains(text(Draw(m, o).Grid), "BRIDGE") || o.Pixels.Painted == 0 {
		t.Error("not in 256 colours")
	}
	// too small to read, or no colour for it: the other layouts
	for _, small := range []Options{{W: 100, H: 48, Depth: layout.DepthTrue}, {W: 160, H: 26, Depth: layout.DepthTrue}, {W: 160, H: 48, Depth: layout.Depth16}} {
		small.Art, small.Pixels = o.Art, &Pixels{}
		Draw(m, small)
		if small.Pixels.Painted != 0 {
			t.Errorf("%dx%d depth %v drawn in pixels", small.W, small.H, small.Depth)
		}
	}
}

// A raised text takes more of the screen, which stays above it.
func TestPixelsRaised(t *testing.T) {
	m, o := pixModel(t)
	before := Draw(m, o).Text.H
	o.Raised = true
	res := Draw(m, o)
	if res.Text.H <= before || !strings.Contains(text(res.Grid), "ENGAGE") {
		t.Fatal(before, res.Text.H)
	}
}

func BenchmarkPixels(b *testing.B) {
	for _, size := range [][2]int{{239, 61}, {150, 42}} {
		m, o := pixModel(b)
		o.W, o.H = size[0], size[1]
		name := itoa(size[0]) + "x" + itoa(size[1])
		b.Run(name+"/all", func(b *testing.B) {
			for range b.N {
				o.Pixels.last = nil
				Draw(m, o)
			}
		})
		b.Run(name+"/turning", func(b *testing.B) {
			for i := range b.N {
				o.Clock = int64(i) * 125
				Draw(m, o)
			}
		})
	}
}

// Whatever a package says about places, drawing ends and stays inside the screen.
func TestPixelsHostilePlaces(t *testing.T) {
	for _, box := range []string{"[-1e9,-1e9,1e9,1e9]", "[1e9,1e9,5,5]", "[0,0,0,0]", "[-5000,100,10,1e9]", "[100,-1e9,1e9,1]"} {
		doc := pixArt(t, `{"format":1,"viewBox":[0,0,1600,900],"layers":[
 {"id":"bg","box":[0,0,1600,900],"svg":"<text x=\"1e9\" y=\"-1e9\">far</text><text x=\"800\" y=\"450\" font-size=\"1e9\">huge</text>"},
 {"id":"text","box":[220,500,1360,370],"svg":""},{"id":"a","box":`+box+`,"svg":""},{"id":"t2","box":`+box+`,"svg":""}]}`)
		s := &gplus.Screen{ID: "s", Art: &gplus.Drawing{Art: "f", Target: "f", State: mudart.State{Hits: map[string]any{"a": map[string]any{}}}},
			Nodes: []*gplus.Node{
				{ID: "b", Widget: "button", Anchor: "a", Events: []string{"click"}, Props: map[string]any{"text": "B"}},
				{ID: "l", Widget: "list", Anchor: "a", Props: map[string]any{"rows": []any{"x"}, "title": "T"}},
				{ID: "t", Widget: "textport", Anchor: "text"}}}
		for _, anchor := range []string{"text", "t2"} {
			m := &gplus.Model{Presentation: gplus.Immersive, Screens: []*gplus.Screen{s}, Textport: gplus.Textport{Anchor: anchor}}
			res := Draw(m, Options{W: 160, H: 48, Depth: layout.DepthTrue, Pixels: &Pixels{}, Art: func(string, string) *mudart.Doc { return doc }})
			for _, k := range res.Controls {
				if k.Rect.X < 0 || k.Rect.Y < 0 || k.Rect.X+k.Rect.W > 160 || k.Rect.Y+k.Rect.H > 48 {
					t.Error(box, "control outside", k.ID, k.Rect)
				}
			}
		}
	}
}

// A viewscreen anchored on a drawing that is itself anchored on the screen's art is painted with the
// picture its package gave, in the place of the drawing's "viewport" layer.
func TestPixelsViewscreen(t *testing.T) {
	frame := pixArt(t, `{"format":1,"viewBox":[0,0,1600,900],"layers":[
 {"id":"bg","box":[0,0,1600,900],"svg":"<rect width=\"1600\" height=\"900\" fill=\"#102030\"/>"},
 {"id":"win","box":[200,100,800,450],"svg":""}]}`)
	win := pixArt(t, `{"format":1,"viewBox":[0,0,800,450],"layers":[
 {"id":"glass","box":[0,0,800,450],"svg":"<rect width=\"800\" height=\"450\" fill=\"#303030\"/>"},
 {"id":"viewport","box":[100,50,600,350],"svg":""}]}`)
	docs := map[string]*mudart.Doc{"frame": frame, "win": win}
	vs := &gplus.Node{ID: "vs", Widget: "viewscreen", Anchor: "viewport", Hosts: []string{"p"}}
	part := &gplus.Node{ID: "win", Widget: "drawing", Anchor: "win", Drawing: &gplus.Drawing{Art: "win", Target: "win"}, Children: []*gplus.Node{vs}}
	s := &gplus.Screen{ID: "s", Art: &gplus.Drawing{Art: "frame", Target: "frame"}, Tokens: map[string]string{"color.bg": "#000000"},
		Nodes: []*gplus.Node{part}}
	m := &gplus.Model{Presentation: gplus.Immersive, Screens: []*gplus.Screen{s}}
	img := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+3] = 255, 255 // opaque red
	}
	var asked [][]string
	o := Options{W: 160, H: 48, Depth: layout.DepthTrue, Pixels: &Pixels{}, Art: func(_, name string) *mudart.Doc { return docs[name] },
		Viewscreen: func(hosts []string, w, h int) (image.Image, uint64) { asked = append(asked, hosts); return img, 1 }}
	res := Draw(m, o)
	if len(asked) == 0 || asked[0][0] != "p" {
		t.Fatal("the viewscreen was not asked for its picture", asked)
	}
	red := 0
	for y := 0; y < res.Grid.H; y++ {
		for x := 0; x < res.Grid.W; x++ {
			a := res.Grid.At(x, y).A
			if c := a.BG; c.R > 200 && c.G < 40 && c.B < 40 {
				red++
			} else if c := a.FG; c.R > 200 && c.G < 40 && c.B < 40 {
				red++
			}
		}
	}
	if red < 200 {
		t.Fatalf("the picture was not painted: %d red cells", red)
	}
	// with no picture yet the glass is dark, not the room's colour
	o.Viewscreen = func([]string, int, int) (image.Image, uint64) { return nil, 0 }
	res = Draw(m, o)
	if c := res.Grid.At(res.Grid.W/2, res.Grid.H/2).A.BG; c.R > 30 {
		t.Error("glass", c)
	}
}
