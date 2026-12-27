// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

import (
	"strings"
	"testing"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/mudart"
	"github.com/waypointmu/wpmu/internal/layout"
)

// A drawing with no character art is painted where characters are drawn; one with character art
// keeps it.
func TestPaintedFallback(t *testing.T) {
	const layers = `"viewBox":[0,0,400,200],"layers":[
 {"id":"bg","box":[0,0,400,200],"svg":"<rect width=\"400\" height=\"200\" fill=\"#c1121f\"/><text x=\"20\" y=\"100\" font-size=\"20\" fill=\"#ffffff\">VIEW</text>"},
 {"id":"port","box":[200,0,200,200],"svg":""}]`
	plain := pixArt(t, `{"format":1,`+layers+`}`)
	own := pixArt(t, `{"format":1,`+layers+`,"cells":[{"cols":20,"rows":5,"parts":[{"layer":0,"x":0,"y":0,"lines":[[["OWN"]]]}]}]}`)
	for _, test := range []struct {
		name         string
		doc          *mudart.Doc
		depth        layout.Depth
		ascii        bool
		want, unwant string
	}{
		{"truecolour", plain, layout.DepthTrue, false, "VIEW", "Window"},
		{"256", plain, layout.Depth256, false, "VIEW", "Window"},
		{"its own characters", own, layout.DepthTrue, false, "OWN", "VIEW"},
		{"16", plain, layout.Depth16, false, "Window", "VIEW"},
		{"no UTF-8", plain, layout.DepthTrue, true, "Window", "VIEW"},
	} {
		n := &gplus.Node{ID: "w", Widget: "drawing", Name: "Window", Drawing: &gplus.Drawing{Art: "a", Target: "a"},
			Children: []*gplus.Node{{ID: "l", Widget: "label", Anchor: "port", Props: map[string]any{"text": "ABOARD"}}}}
		m := &gplus.Model{Presentation: gplus.Immersive, Screens: []*gplus.Screen{{ID: "s", Nodes: []*gplus.Node{n}}}}
		res := Draw(m, Options{W: 80, H: 30, Depth: test.depth, ASCII: test.ascii,
			Art: func(string, string) *mudart.Doc { return test.doc }})
		out := text(res.Grid)
		if !strings.Contains(out, test.want) || strings.Contains(out, test.unwant) {
			t.Errorf("%s:\n%s", test.name, out)
		}
		if test.want == "VIEW" && !strings.Contains(out, "ABOARD") {
			t.Errorf("%s: what is anchored on it is missing:\n%s", test.name, out)
		}
	}
}
