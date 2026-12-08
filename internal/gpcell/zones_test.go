// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

import (
	"testing"

	"github.com/waypointmu/waypointmu/gplus"
)

// A heading that only says the widget's title again is said once, in the title bar.
func TestWidgetHeadingSaidOnce(t *testing.T) {
	for _, tc := range []struct {
		title, head, name string
		kids              int
	}{
		{"Ship status", "SHIP STATUS", "Ship status", 1},
		{"Alert condition", "ALERT CONDITION: RED", "Alert condition: red", 1},
		{"Helm stick", "HELM", "Helm stick", 1},
		{"Contact list", "CONTACTS", "Contact list", 1},
		{"Ship status", "DAMAGE", "Ship status", 2},
	} {
		p := &gplus.PlacedWidget{Name: tc.title, TitleBar: true, Content: &gplus.Node{Widget: "vbox", Children: []*gplus.Node{
			{Widget: "label", Props: map[string]any{"text": tc.head}}, {Widget: "label", Props: map[string]any{"text": "body"}}}}}
		n, name := content(p)
		if name != tc.name || len(n.Children) != tc.kids {
			t.Errorf("%s / %s: %q with %d parts", tc.title, tc.head, name, len(n.Children))
		}
		if len(p.Content.Children) != 2 {
			t.Fatal("the model changed")
		}
	}
}

// Buttons side by side with width weights ask for no spare height.
func TestRowOfButtonsDoesNotGrow(t *testing.T) {
	row := &gplus.Node{Widget: "hbox", Children: []*gplus.Node{{Widget: "button", Props: map[string]any{"weight": 1.0}}}}
	if grows(row) {
		t.Fatal("a row of buttons grows")
	}
}
