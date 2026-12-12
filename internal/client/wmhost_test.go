// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/ui/wm"
	"github.com/waypointmu/wpmu/internal/layout"
)

func sgr(b, x, y int, end string) string { return fmt.Sprintf("\x1b[<%d;%d;%d%s", b, x+1, y+1, end) }

// Mouse resize (19 §2.7): hovering a divider lights it; dragging resizes live within the floor;
// Esc cancels and restores; a release keeps and saves; a double-click resets.
func TestMouseResizeDividerFloorCancelPersist(t *testing.T) {
	c, _, _ := devtoolsClientWith(t, false)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/devtools net") })
	c.Flush()
	var div layout.Rect
	var before dtLayout
	var e edgeHit
	var ok bool
	c.Do(func(*gtfparser.Interp) {
		_, _, div, _ = c.dtRects(c.dtv, c.ui.W, c.hl.h)
		before = c.dtLay
		e, ok = c.edgeAt(div.X, div.Y+3)
	})
	if !ok || e.kind != "divider" || e.key != dtKey || e.sides != "right" {
		t.Fatalf("hit test on the divider: %+v %v (divider %+v)", e, ok, div)
	}
	// hover highlights (motion with no button)
	c.Do(func(*gtfparser.Interp) { c.onKeys(sgr(35, div.X, div.Y+3, "M")) })
	var hover hoverState
	c.Do(func(*gtfparser.Interp) { hover = c.hover })
	if !hover.on || hover.key != dtKey {
		t.Fatalf("hover: %+v", hover)
	}
	// drag far left: the world keeps its hard floor
	c.Do(func(*gtfparser.Interp) {
		c.onKeys(sgr(0, div.X, div.Y+3, "M"))
		c.onKeys(sgr(32, 1, div.Y+3, "M"))
	})
	c.Flush()
	var text layout.Rect
	var size string
	c.Do(func(*gtfparser.Interp) {
		_, text, _, _ = c.dtRects(c.dtv, c.ui.W, c.hl.h)
		if c.drag != nil {
			size = c.drag.sizeText
		}
	})
	if text.W < 20 {
		t.Fatalf("the world's floor during a drag: %+v", text)
	}
	if !strings.Contains(size, "cols ·") {
		t.Fatalf("the size in the hint bar: %q", size)
	}
	// Esc cancels and restores exactly
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b") })
	var after dtLayout
	var dragging bool
	c.Do(func(*gtfparser.Interp) { after, dragging = c.dtLay, c.drag != nil })
	if after != before || dragging {
		t.Fatalf("cancel: %+v want %+v (dragging %v)", after, before, dragging)
	}
	// drag and release: kept and saved
	lastDividerClick.key = ""
	c.Do(func(*gtfparser.Interp) {
		c.onKeys(sgr(0, div.X, div.Y+3, "M"))
		c.onKeys(sgr(32, div.X-6, div.Y+3, "M"))
		c.onKeys(sgr(0, div.X-6, div.Y+3, "m"))
	})
	saved := loadDevtoolsLayout(func() (h string) { c.Do(func(*gtfparser.Interp) { h = c.cfg.HomeDir }); return }())
	if saved.Size == 0 || saved.Size == before.Size {
		t.Fatalf("persisted: %+v", saved)
	}
	// a double-click on the divider resets the size
	c.Flush()
	c.Do(func(*gtfparser.Interp) {
		_, _, div, _ = c.dtRects(c.dtv, c.ui.W, c.hl.h)
		c.onKeys(sgr(0, div.X, div.Y+3, "M"))
		c.onKeys(sgr(0, div.X, div.Y+3, "m"))
		c.onKeys(sgr(0, div.X, div.Y+3, "M"))
		c.onKeys(sgr(0, div.X, div.Y+3, "m"))
	})
	c.Do(func(*gtfparser.Interp) { after = c.dtLay })
	if after.Size != 0 {
		t.Fatalf("double-click reset: %+v", after)
	}
}

// Floats: corners win the hit test over edges; dragging a corner resizes, the title moves.
func TestMouseFloatCornersAndTitle(t *testing.T) {
	c, _, _ := devtoolsClientWith(t, false)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/devtools net"); in.Exec("/winnav float") })
	c.Flush()
	var b layout.Rect
	c.Do(func(*gtfparser.Interp) { b = c.dtPanelRect() })
	for _, tc := range []struct {
		x, y  int
		sides string
		kind  string
	}{
		{b.X, b.Y, "tl", "edge"}, {b.X + b.W - 1, b.Y + b.H - 1, "br", "edge"}, {b.X, b.Y + 2, "l", "edge"},
		{b.X + b.W - 1, b.Y + 2, "r", "edge"}, {b.X + 3, b.Y + b.H - 1, "b", "edge"},
	} {
		var e edgeHit
		var ok bool
		c.Do(func(*gtfparser.Interp) { e, ok = c.edgeAt(tc.x, tc.y) })
		if !ok || e.sides != tc.sides || e.kind != tc.kind {
			t.Fatalf("at %d,%d: %+v %v, want %s", tc.x, tc.y, e, ok, tc.sides)
		}
	}
	c.Do(func(*gtfparser.Interp) {
		c.onKeys(sgr(0, b.X+b.W-1, b.Y+b.H-1, "M"))
		c.onKeys(sgr(32, b.X+b.W+3, b.Y+b.H+1, "M"))
		c.onKeys(sgr(0, b.X+b.W+3, b.Y+b.H+1, "m"))
	})
	c.Flush()
	var nb layout.Rect
	c.Do(func(*gtfparser.Interp) { nb = c.dtPanelRect() })
	if nb.W <= b.W || nb.H <= b.H {
		t.Fatalf("corner drag: %+v -> %+v", b, nb)
	}
}

// gtf /panel layouts are placed by the window manager: two bottom panels share the edge as slots,
// window mode docks one elsewhere and the world's profile keeps it.
func TestGTFPanelsOnTheWindowManager(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/panel -dock=bottom -h=3 a = alpha")
		in.Exec("/panel -dock=right -w=20 b = beta")
	})
	waitScreen(t, c, scr, "alpha")
	var res wm.Resolved
	var rows int
	c.Do(func(*gtfparser.Interp) { hl := c.hostLayout(); res, rows = hl.res, hl.h })
	a, b := res.Places[gtfKey("a")], res.Places[gtfKey("b")]
	if a == nil || b == nil || a.Edge != "bottom" || b.Edge != "right" || b.Box.H != float64(rows) {
		t.Fatalf("places: %+v %+v", a, b)
	}
	winnav := func(cmd string) (ok bool) {
		c.Do(func(in *gtfparser.Interp) { ok = c.cmdWinnav(in, cmd).Truth() })
		return
	}
	if !winnav("mode a") {
		t.Fatal("window mode on a gtf panel")
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("u"); c.onKeys("\r") })
	c.Do(func(*gtfparser.Interp) { res = c.hostLayout().res })
	if p := res.Places[gtfKey("a")]; p.Edge != "top" {
		t.Fatalf("re-docked: %+v", p)
	}
	var home string
	c.Do(func(*gtfparser.Interp) { home = c.cfg.HomeDir })
	path := wm.LayoutPath(dataDirFor(home), "_none")
	if e, _, _, _, ok := wm.LoadProfile(path, wm.DefaultProfile, "tui").Where(gtfKey("a")); !ok || e != "top" {
		b, _ := os.ReadFile(path)
		t.Fatalf("saved in panel-layouts: %s", b)
	}
	// hide and show
	if !winnav("close a") {
		t.Fatal("close hides a world panel")
	}
	c.Do(func(*gtfparser.Interp) { res = c.hostLayout().res })
	if p := res.Places[gtfKey("a")]; !p.Hidden || p.Reason != "user" {
		t.Fatalf("hidden: %+v", p)
	}
	if !winnav("show user/panel:a") {
		t.Fatal("show")
	}
	c.Do(func(*gtfparser.Interp) { res = c.hostLayout().res })
	if p := res.Places[gtfKey("a")]; p.Hidden {
		t.Fatalf("shown again: %+v", p)
	}
}

// /hints: off and on persist in state.json; the ^X prefix shows its keys in the bar.
func TestHintsCommandAndBar(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/devtools") })
	waitScreen(t, c, scr, "^X n to switch to it") // the one-time hint first
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x18n"); c.onKeys("\x18p") })
	waitScreen(t, c, scr, "^X n/p switch") // used: the general hint
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x18") })
	waitScreen(t, c, scr, "^X: n")
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b") }) // an unknown chord: dropped
	c.Do(func(in *gtfparser.Interp) { in.Exec("/hints off") })
	var home string
	c.Do(func(*gtfparser.Interp) { home = c.cfg.HomeDir })
	b, _ := os.ReadFile(tuiStatePath(home))
	if !strings.Contains(string(b), `"mode": "off"`) {
		t.Fatalf("state.json: %s", b)
	}
	c.Flush()
	if strings.Contains(scr.Text(), "n/p switch") {
		t.Fatal("/hints off hides the bar")
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec("/hints on"); in.Exec("/hints off emoji") })
	var on bool
	c.Do(func(*gtfparser.Interp) { on = c.hintsService().CategoryOn("emoji") })
	if on {
		t.Fatal("a category off")
	}
}

// A docked panel's title dropped near an edge docks there; with Ctrl held it floats where it is let go.
func TestMouseTitleDropDocksUnlessCtrl(t *testing.T) {
	c, _, _ := devtoolsClientWith(t, false)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/devtools net") })
	c.Flush()
	drag := func(mod int) string {
		var b layout.Rect
		c.Do(func(*gtfparser.Interp) { b = c.dtPanelRect() })
		c.Do(func(*gtfparser.Interp) {
			c.onKeys(sgr(0, b.X+3, b.Y, "M"))
			c.onKeys(sgr(32|mod, b.X-2, b.Y+3, "M"))
			c.onKeys(sgr(32|mod, 1, b.Y+4, "M"))
			c.onKeys(sgr(0, 1, b.Y+4, "m"))
		})
		c.Flush()
		dock := ""
		c.Do(func(*gtfparser.Interp) { dock = c.dtLay.Dock })
		return dock
	}
	if d := drag(0); d != "left" {
		t.Fatalf("dropped on the left edge: docked %q", d)
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec("/winnav right") })
	c.Flush()
	if d := drag(16); d != "float" {
		t.Fatalf("dropped on the left edge with Ctrl: docked %q", d)
	}
}
