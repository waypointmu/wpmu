// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
)

// ^X m on any panel (19 §7.2): a gtf /panel gets the Panel, Arrange, Layout and View menus; letters
// pick a menu, Enter runs, Esc closes. Display-only panels get number badges after the ring's, and
// their number opens their menu. The PANEL_* hooks reach TF.
func TestPanelMenuBadgesAndHooks(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/def -hPANEL_CLOSE pc = /set pc_seen=%{*}")
		in.Exec("/def -hPANEL_OPEN po = /set po_seen=%{*}")
		in.Exec("/panel -dock=bottom -h=3 a = alpha")
	})
	waitScreen(t, c, scr, "alpha")

	// the numbers: the world is 1, the display-only panel 2
	var label string
	var found bool
	c.Do(func(*gtfparser.Interp) {
		c.showBadges()
		label, found = c.displayBadge("2")
	})
	if !found || label != gtfKey("a") {
		t.Fatalf("display-only badge: %q %v", label, found)
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("2") })
	var m *panelMenu
	c.Do(func(*gtfparser.Interp) { m = c.pmenu })
	if m == nil || m.target != gtfKey("a") {
		t.Fatalf("the badge opens the panel's menu: %+v", m)
	}
	titles := []string{}
	for _, mm := range m.menus {
		titles = append(titles, mm.title)
	}
	if len(titles) != 4 || titles[0] != "Panel" || titles[1] != "Arrange" {
		t.Fatalf("menus: %v", titles)
	}
	waitScreen(t, c, scr, "Arrange")
	// A: the Arrange menu; d (Dock ...) steps through the docks; Enter runs Dock left... then
	// Esc closes without running; P then h runs Hide
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b") })
	c.Do(func(*gtfparser.Interp) { m = c.pmenu })
	if m != nil {
		t.Fatal("Esc closes the menu")
	}
	var ok bool
	c.Do(func(in *gtfparser.Interp) { ok = c.cmdWinnav(in, "menu a").Truth() })
	if !ok {
		t.Fatal("/winnav menu a")
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("h") }) // Hide is the only item starting with h
	var res, seen string
	c.Do(func(in *gtfparser.Interp) {
		if p := c.hostLayout().res.Places[gtfKey("a")]; p != nil && p.Hidden {
			res = "hidden"
		}
		seen = in.Var("pc_seen")
	})
	if res != "hidden" || seen != gtfKey("a")+" user" {
		t.Fatalf("Hide from the menu: %q, PANEL_CLOSE %q", res, seen)
	}
	c.Do(func(in *gtfparser.Interp) { c.cmdWinnav(in, "show a"); seen = in.Var("po_seen") })
	if seen != gtfKey("a")+" user" {
		t.Fatalf("PANEL_OPEN %q", seen)
	}

	// with nothing focused but the world and no panel at all, the menu still has Layout and View
	c.Do(func(in *gtfparser.Interp) { in.Exec("/panel -del a") })
	c.Do(func(in *gtfparser.Interp) {
		ok = c.cmdWinnav(in, "menu").Truth()
		m = c.pmenu
	})
	if !ok || m == nil || m.menus[0].title != "Layout" {
		t.Fatalf("menu without panels: %v %+v", ok, m)
	}
}

// PANEL_FOCUS names the panel and the place the focus came from.
func TestPanelFocusHook(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/def -hPANEL_FOCUS pf = /set pf_seen=%{*}")
		c.devtoolsOpen(dtConsole, false)
	})
	waitScreen(t, c, scr, "DevTools")
	var seen string
	c.Do(func(in *gtfparser.Interp) { c.cmdWinnav(in, "goto devtools"); seen = in.Var("pf_seen") })
	if seen != dtKey+" world" {
		t.Fatalf("PANEL_FOCUS %q", seen)
	}
}
