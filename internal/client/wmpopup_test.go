// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
)

// The emoji picker is clickable: a category tab switches, an emoji is inserted (19 §2.6, owner:
// the picker and the shortcode list were not clickable).
func TestEmojiPickerClicks(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/visual on")
		in.Input().Set("say ", -1)
		in.Exec("/emoji pick")
	})
	waitScreen(t, c, scr, "Emoji")
	c.Do(func(*gtfparser.Interp) { c.onKeys("tada") })
	waitScreen(t, c, scr, ":tada:")
	c.Flush()
	var g pickGeom
	var mouse bool
	c.Do(func(*gtfparser.Interp) { g, _ = c.pickerGeom(); mouse = c.mouseOn })
	if !mouse {
		t.Fatal("the mouse is asked for while the picker is open")
	}
	// the first emoji of the grid
	x, y := g.x+2, g.y+gridTop
	c.Do(func(*gtfparser.Interp) { c.onKeys(sgr(0, x, y, "M")); c.onKeys(sgr(0, x, y, "m")) })
	if got := inputText(c); got != "say 🎉" {
		t.Fatalf("clicked: %q", got)
	}
	// a category tab
	c.Do(func(in *gtfparser.Interp) { in.Exec("/emoji pick") })
	c.Flush()
	c.Do(func(*gtfparser.Interp) { g, _ = c.pickerGeom() })
	var cat int
	for i := 0; i < 30 && cat == 0; i++ {
		c.Do(func(*gtfparser.Interp) { c.onKeys(sgr(0, g.x+2+i, g.y+2, "M")); c.onKeys(sgr(0, g.x+2+i, g.y+2, "m")) })
		c.Do(func(*gtfparser.Interp) {
			if c.emo.picker != nil {
				cat = c.emo.picker.cat
			}
		})
	}
	if cat == 0 {
		t.Fatal("no category tab answered a click")
	}
}
