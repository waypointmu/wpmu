// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/ui"
	"github.com/itsnotyoutoday/waypointmu/ui/wm"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
)

// Native Lua has wpmu.ui.el over the world's window manager (lua.Runtime.SetWM); a floating
// element window drags through the window manager's hit-testing.
func TestLuaElementWindowAndDrag(t *testing.T) {
	c, _, _ := luaClient(t)
	var out string
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/lua local ok, err = wpmu.ui.el.create("adjustable", "adj", {x = "10c", y = "3c", width = "20c", height = "6c", label = "Adj"}); wpmu.echo("created " .. tostring(ok) .. " " .. tostring(err))`)
	})
	var pl wm.Placement
	var found bool
	c.Do(func(*gtfparser.Interp) {
		m := c.js.wms["w"]
		if m == nil {
			out = "no window manager"
			return
		}
		a, err := m.Arrange(tuiHead)
		if err != nil {
			out = err.Error()
			return
		}
		for _, p := range a.Windows {
			if isElementWindow(p.Window) {
				pl, found = p, true
			}
		}
	})
	if !found {
		t.Fatalf("no element window (%s)", out)
	}
	if pl.Surface != wm.Float {
		t.Skipf("the adjustable is %s, not a float: nothing to drag", pl.Surface)
	}
	x, y := int(pl.Box.X)+3, int(pl.Box.Y) // its title row
	c.Do(func(*gtfparser.Interp) {
		c.fg = c.sessionOf("w")
		if !c.elMouse(0, x, y, false) {
			t.Errorf("a press on the title did not start a drag (box %+v)", pl.Box)
			return
		}
		c.elMouse(32, x+4, y+2, false)
		c.elMouse(0, x+4, y+2, true)
	})
	var moved wm.Placement
	c.Do(func(*gtfparser.Interp) {
		a, _ := c.js.wms["w"].Arrange(tuiHead)
		for _, p := range a.Windows {
			if p.Window == pl.Window {
				moved = p
			}
		}
	})
	if moved.Box.X != pl.Box.X+4 || moved.Box.Y != pl.Box.Y+2 {
		t.Fatalf("box %+v after a drag of (4, 2) from %+v", moved.Box, pl.Box)
	}
}

// Chrome: title and edges by default, edges only, the title only, nothing.
func TestDrawElementChrome(t *testing.T) {
	for chrome, want := range map[string]string{"": "┌ T ", "border": "┌───", "title": " T  ", "none": "...."} {
		g := layout.NewGrid(6, 4)
		for i := range g.Cells {
			g.Cells[i].R = '.'
		}
		over := make([]bool, 24)
		p := wm.Placement{Window: "el:x", Surface: wm.Float, Box: wm.Rect{W: 6, H: 4}, Spec: wm.WindowSpec{Chrome: chrome}}
		drawElementChrome(g, over, p, "T")
		var row []rune
		for x := 0; x < 4; x++ {
			row = append(row, g.At(x, 0).R)
		}
		if string(row) != want {
			t.Errorf("chrome %q: top row %q, want %q", chrome, string(row), want)
		}
	}
}

// Saved element layouts persist as files (wm.Options.Layouts).
func TestLayoutStoreRoundTrip(t *testing.T) {
	s := layoutStore{dir: t.TempDir()}
	if _, ok, err := s.LoadLayout(ui.Owner("pkg:a/b"), "default"); ok || err != nil {
		t.Fatalf("empty store: %v %v", ok, err)
	}
	if err := s.SaveLayout(ui.Owner("pkg:a/b"), "default", []byte(`{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	b, ok, err := s.LoadLayout(ui.Owner("pkg:a/b"), "default")
	if !ok || err != nil || string(b) != `{"v":1}` {
		t.Fatalf("%q %v %v", b, ok, err)
	}
}
