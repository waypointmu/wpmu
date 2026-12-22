// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"sort"
	"strings"

	"github.com/waypointmu/waypointmu/ui/wm"
	"github.com/waypointmu/wpmu/internal/keyname"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

// The panel menu (^X m, /winnav menu [panel]; 19-window-management.md section 7.2): a DOS-style
// menu bar on the top row over everything. Its first menu is the panel's own (DevTools: its tabs
// and actions), then Panel, Arrange, Layout and View, which work on any panel: DevTools, a gtf
// /panel, a display-only panel picked from the numbers. Letters pick a menu (or an item in the
// open one), arrows move, Enter runs, Esc closes.

type dtMenuItem struct {
	label string
	run   func()
}

// pmMenu is one menu of the bar.
type pmMenu struct {
	title string
	items []dtMenuItem
}

// panelMenu is the open menu bar.
type panelMenu struct {
	target string // the panel's key ("" when no panel is open: Layout and View only)
	menus  []pmMenu
	cur    int           // the open menu
	sel    int           // its selected item
	drawn  []layout.Rect // the bar and the open menu, as last drawn
}

// over reports whether a cell is on the bar or the open menu.
func (m *panelMenu) over(x, y int) bool {
	for _, r := range m.drawn {
		if inRect(r, x, y) {
			return true
		}
	}
	return false
}

// menuTarget is the panel the menu works on: the focused one, else the last focused, else the
// first that can be arranged.
func (c *Client) menuTarget(ref string) string {
	all := c.arrangeable()
	if ref != "" {
		if p, ok := c.panelByRef(ref); ok && p != "world" {
			return placeKey(p)
		}
		return ""
	}
	if f := c.focused(); f != "world" {
		return placeKey(f)
	}
	if containsStr(all, c.lastPanel) {
		return c.lastPanel
	}
	if len(all) > 0 {
		return all[0]
	}
	return ""
}

// openPanelMenu opens the menu bar on the focused panel (or the one given).
func (c *Client) openPanelMenu(ref ...string) bool {
	if c.readerOn() {
		return false // panels are not drawn for a reader (readerplus.go)
	}
	r := ""
	if len(ref) > 0 {
		r = strings.TrimSpace(ref[0])
	}
	t := c.menuTarget(r)
	if r != "" && t == "" {
		return false
	}
	m := &panelMenu{target: t}
	run := func(cmd string) func() { return func() { c.cmdWinnav(c.in, cmd) } }
	name := placeName(t)
	if t == dtKey && c.dtv != nil {
		v := c.dtv
		c.dtFocus = true
		own := pmMenu{title: "DevTools"}
		for i, tab := range dtTabs {
			own.items = append(own.items, dtMenuItem{tab, func() { v.panel, v.filterEdit = i, false }})
		}
		pause := "Pause"
		if v.paused {
			pause = "Resume"
		}
		own.items = append(own.items,
			dtMenuItem{},
			dtMenuItem{"Clear", func() { c.dtClear(v) }},
			dtMenuItem{pause, func() { v.paused = !v.paused }},
			dtMenuItem{"Filter...", func() { v.filterEdit = true; v.ed.set(v.filter[v.panel]) }},
			dtMenuItem{"Export capture", func() { c.dtExport(v) }},
		)
		m.menus = append(m.menus, own)
		m.sel = v.panel
	}
	if t != "" {
		panel := pmMenu{title: "Panel", items: []dtMenuItem{
			{"Next", run("next")},
			{"Previous", run("prev")},
			{"Go to... (numbers)", func() { c.showBadges() }},
			{"Back to the world", run("world")},
			{},
			{"Hide", run("hide " + name)},
			{"Close", run("close " + name)},
		}}
		if t == dtKey {
			panel.items = append(panel.items, dtMenuItem{"Zoom", run("zoom")})
		}
		m.menus = append(m.menus, panel, pmMenu{title: "Arrange", items: []dtMenuItem{
			{"Window mode", func() { c.enterWindowMode(name) }},
			{},
			{"Dock left", run("dock left " + name)},
			{"Dock right", run("dock right " + name)},
			{"Dock top", run("dock top " + name)},
			{"Dock bottom", run("dock bottom " + name)},
			{"Float", run("float " + name)},
			{"Untab", run("untab " + name)},
			{},
			{"Grow", run("resize +4 " + name)},
			{"Shrink", run("resize -4 " + name)},
			{"Reset size and place", run("reset " + name)},
		}})
	}
	m.menus = append(m.menus, pmMenu{title: "Layout", items: []dtMenuItem{
		{"Save", run("layout save")},
		{"List saved layouts", run("layout list")},
		{"Reset world layout", run("layout reset")},
		{"Reset global panels", run("layout reset -g")},
		{"Export", run("layout export")},
	}})
	view := pmMenu{title: "View", items: []dtMenuItem{
		{"Focus mode", run("focus toggle")},
		{"Window hints", func() { c.in.Exec("/hints toggle") }},
		{"Panel numbers", func() { c.showBadges() }},
		{"List panels", run("list")},
	}}
	if hidden := c.hiddenPanels(); len(hidden) > 0 {
		view.items = append(view.items, dtMenuItem{})
		for _, k := range hidden {
			view.items = append(view.items, dtMenuItem{"Show " + c.panelTitle(placeName(k)), run("show " + placeName(k))})
		}
	}
	if fm := c.fgWM(); fm != nil {
		if n := len(fm.Attention().All()); n > 0 {
			view.items = append(view.items, dtMenuItem{}, dtMenuItem{"Attention (" + itoa(n) + ")", run("attention")})
		}
	}
	m.menus = append(m.menus, view)
	if t != dtKey {
		m.sel = 0
	}
	c.pmenu = m
	c.badges = false
	c.afterTask()
	return true
}

// hiddenPanels lists the keys of the world's hidden and pending panels.
func (c *Client) hiddenPanels() []string {
	var out []string
	for k, pp := range c.hostProfile().Panels {
		if pp.Hidden && k != dtKey {
			out = append(out, k)
		}
	}
	if m := c.fgWM(); m != nil {
		for _, pi := range m.Panels("engine", tuiHead) {
			if pi.State != wm.StateShown && !containsStr(out, pi.Key) {
				out = append(out, pi.Key)
			}
		}
	}
	sort.Strings(out)
	return out
}

func (m *pmMenu) step(sel, d int) int {
	if len(m.items) == 0 {
		return 0
	}
	for range m.items {
		sel = (sel + d + len(m.items)) % len(m.items)
		if m.items[sel].label != "" {
			return sel
		}
	}
	return sel
}

// panelMenuKey takes every key while the menu is open.
func (c *Client) panelMenuKey(raw string) bool {
	m := c.pmenu
	if m == nil {
		return false
	}
	if raw == "\x1b\x1b" {
		c.pmenu = nil
		c.escapeKey(raw)
		return true
	}
	name, ok := keyname.Of(raw)
	if !ok {
		c.afterTask()
		return true // a key the menu does not know is dropped
	}
	cur := &m.menus[m.cur]
	switch name {
	case "esc":
		c.pmenu = nil
		c.escapeKey(raw) // a second Esc soon after still goes back to the world
	case "up":
		m.sel = cur.step(m.sel, -1)
	case "down", "tab":
		m.sel = cur.step(m.sel, 1)
	case "left", "right":
		d := 1
		if name == "left" {
			d = -1
		}
		m.cur = (m.cur + d + len(m.menus)) % len(m.menus)
		m.sel = m.menus[m.cur].step(-1, 1)
	case "enter", " ":
		c.runMenuItem(cur, m.sel)
	default:
		if len([]rune(name)) == 1 {
			c.menuLetter(strings.ToLower(name))
		}
	}
	c.afterTask()
	return true
}

func (c *Client) runMenuItem(menu *pmMenu, i int) {
	c.pmenu = nil
	if i >= 0 && i < len(menu.items) {
		if run := menu.items[i].run; run != nil {
			run()
		}
	}
	c.afterTask()
}

// menuLetter is a typed letter: a menu of the bar by its first letter (other than the open one),
// else an item of the open menu by its first letter (run at once when only one starts with it).
func (c *Client) menuLetter(l string) {
	m := c.pmenu
	for i, mm := range m.menus {
		if i != m.cur && strings.HasPrefix(strings.ToLower(mm.title), l) {
			m.cur, m.sel = i, mm.step(-1, 1)
			return
		}
	}
	cur := &m.menus[m.cur]
	var hits []int
	for i, it := range cur.items {
		if it.label != "" && strings.HasPrefix(strings.ToLower(it.label), l) {
			hits = append(hits, i)
		}
	}
	switch len(hits) {
	case 0:
	case 1:
		c.runMenuItem(cur, hits[0])
	default:
		next := hits[0]
		for _, h := range hits {
			if h > m.sel {
				next = h
				break
			}
		}
		m.sel = next
	}
}

// drawPanelMenu draws the bar on the top row and the open menu under its title, over everything,
// and makes both clickable.
func (c *Client) drawPanelMenu() {
	m := c.pmenu
	if m == nil || !c.ui.Visual {
		return
	}
	w, h := c.ui.W, c.ui.OutRows()
	if w < 20 || h < 4 {
		return
	}
	sf := c.overlaySurface(w, h)
	bar := layout.Attr{FG: dtFg, BG: dtBar}
	hot := layout.Attr{FG: dtFocusC, BG: dtBar, Bold: true}
	sel := layout.Attr{FG: dtBg, BG: dtFocusC, Bold: true}
	if c.ui.Depth < 256 {
		bar, hot, sel = layout.Attr{Reverse: true}, layout.Attr{Reverse: true, Bold: true, Underline: true}, layout.Attr{Bold: true}
	}
	put := func(x, y int, s string, a layout.Attr) int {
		x = dtPut(sf.Grid, x, y, w, s, a)
		return x
	}
	mark := func(x0, x1, y int) {
		for x := max(x0, 0); x < min(x1, w); x++ {
			sf.Over[y*w+x] = true
		}
	}
	m.drawn = []layout.Rect{{W: w, H: 1}}
	dtFill(sf.Grid, 0, w, 0, bar)
	mark(0, w, 0)
	x, openX := 1, 1
	for i, mm := range m.menus {
		a, ah := bar, hot
		if i == m.cur {
			a, ah, openX = sel, sel, x
		}
		x0 := x
		x = put(x, 0, " ", a)
		r := []rune(mm.title)
		x = put(x, 0, string(r[0]), ah)
		x = put(x, 0, string(r[1:])+" ", a)
		idx := i
		c.hits = append(c.hits, hitRegion{r: layout.Rect{X: x0, Y: 0, W: x - x0, H: 1}, click: func() {
			if c.pmenu != nil {
				c.pmenu.cur, c.pmenu.sel = idx, c.pmenu.menus[idx].step(-1, 1)
				c.afterTask()
			}
		}})
		x++
	}
	if t := m.target; t != "" && x+4 < w {
		title := "[" + c.panelTitle(placeName(t)) + "]"
		if tx := w - 1 - cellWidth(title); tx > x {
			put(tx, 0, title, bar)
		}
	}
	cur := &m.menus[m.cur]
	bw := 6
	for _, it := range cur.items {
		bw = max(bw, cellWidth(it.label)+4)
	}
	bx := min(openX, max(w-bw, 0))
	y := 1
	put(bx, y, "┌"+strings.Repeat("─", bw-2)+"┐", bar)
	mark(bx, bx+bw, y)
	for i, it := range cur.items {
		y++
		if y >= h-1 {
			break
		}
		mark(bx, bx+bw, y)
		if it.label == "" {
			put(bx, y, "├"+strings.Repeat("─", bw-2)+"┤", bar)
			continue
		}
		a := bar
		if i == m.sel {
			a = sel
		}
		put(bx, y, "│", bar)
		put(bx+1, y, " "+it.label+strings.Repeat(" ", bw-3-cellWidth(it.label)), a)
		put(bx+bw-1, y, "│", bar)
		idx := i
		c.hits = append(c.hits, hitRegion{r: layout.Rect{X: bx + 1, Y: y, W: bw - 2, H: 1}, click: func() {
			if mm := c.pmenu; mm != nil {
				c.runMenuItem(&mm.menus[mm.cur], idx)
			}
		}})
	}
	m.drawn = append(m.drawn, layout.Rect{X: bx, Y: 1, W: bw, H: y + 1})
	if y+1 < h {
		put(bx, y+1, "└"+strings.Repeat("─", bw-2)+"┘", bar)
		mark(bx, bx+bw, y+1)
	}
}

// overlaySurface is the frame's surface for things drawn over everything (the numbers, the menu),
// made when nothing else drew one.
func (c *Client) overlaySurface(w, h int) *ui.Surface {
	sf := c.ui.Surf
	if sf == nil || sf.Grid == nil || sf.Grid.W != w || sf.Grid.H != h {
		sf = &ui.Surface{Grid: layout.NewGrid(w, h), Text: layout.Rect{W: w, H: h}}
		c.ui.Surf = sf
	}
	sf.InputAt = 0 // what is drawn over the screen is not cut in two by the input window
	if len(sf.Over) != w*h {
		sf.Over = make([]bool, w*h)
	}
	return sf
}
