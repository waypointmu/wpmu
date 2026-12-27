// SPDX-License-Identifier: GPL-3.0-or-later

package client

// panelchrome.go: what the terminal draws around a panel. A title bar is the panel's name (tabs
// where panels share a box) and, at its right end, the window buttons and "…": collapse, float or
// dock, zoom, the menu, close. Where the names would not read in full beside them, collapse, float
// and zoom give way to the menu, as in the graphical client. Where a panel came from and every
// control are in the menu "…" opens (also /winnav menu [panel]). A panel of a package
// or script is marked ◇; the mark is drawn by wpmu from who owns the window, never from the title.

import (
	"slices"
	"strings"
	"unicode"

	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/keyname"
	"github.com/waypointmu/wpmu/internal/layout"
)

const (
	pkgMark      = "◇"
	pkgMarkASCII = "*"
)

// panelName is a package window's title as the bar shows it: without the "[package <id>] " the
// cairn library puts before it, and without anything that would draw as wpmu's own marks or
// frame.
func panelName(title, origin, id string) string {
	t := title
	if origin != "" {
		t = strings.TrimPrefix(t, "[package "+origin+"] ")
	}
	t = strings.TrimPrefix(t, "[package] ")
	t = strings.Map(func(r rune) rune {
		switch {
		case r == '…' || r == '⋯' || r == '✕' || r == '◇' || r == '│' || r == '─' || r == '▸' || r == '•':
			return -1
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, t)
	if t = strings.TrimSpace(t); t == "" {
		t = id
	}
	return t
}

// barTab is one panel named in a title bar.
type barTab struct {
	key, name string
	short     string // its short key (a game's widget)
	pkg       bool
}

// barPart is something clickable in a title bar: a tab (key), a window button (verb) or the menu
// button.
type barPart struct {
	menu bool
	verb string
	key  string
	r    layout.Rect
}

// barState is what the buttons of a bar say and which there are.
type barState struct {
	collapsed, floating bool
	held                bool // locked or pinned: no float and no close
}

// barButtons are the window buttons: the ones the menu can stand in for first (before the menu
// button), and close (after it).
func barButtons(st barState, ascii bool) (spare []barPart, labels []string, shut string) {
	fold, float, zoom, dock := " ▾ ", " ⧉ ", " ⤢ ", " ⤓ "
	if ascii {
		fold, float, zoom, dock = "[-]", "[^]", "[z]", "[v]"
	}
	if st.collapsed {
		fold = " ▸ "
		if ascii {
			fold = "[+]"
		}
	}
	verb := "float"
	if st.floating {
		float, verb = dock, "dock"
	}
	spare, labels = []barPart{{verb: "collapse"}}, []string{fold}
	if !st.held {
		spare, labels, shut = append(spare, barPart{verb: verb}), append(labels, float), gpcell.CloseMark(ascii)
	}
	return append(spare, barPart{verb: "zoom"}), append(labels, zoom), shut
}

// drawPanelBar draws the bar of a box over row at.Y and returns what can be clicked. Tabs that do
// not fit are counted ("+2") and listed in the menu.
func drawPanelBar(g *layout.Grid, at layout.Rect, tabs []barTab, active string, st barState, focused, ascii bool, depth layout.Depth) []barPart {
	collapsed := st.collapsed
	if len(tabs) == 0 || at.W <= 0 || at.Y < 0 || at.Y >= g.H {
		return nil
	}
	line, more := '─', "⋯"
	if ascii {
		line, more = '-', "..."
	}
	rule := layout.Attr{Dim: true}
	on, off := gpcell.Chip(depth, gpcell.ChipFront), gpcell.Chip(depth, gpcell.ChipQuiet)
	if focused {
		on = gpcell.Chip(depth, gpcell.ChipOn)
		rule = layout.Attr{}
		if depth >= 256 {
			rule = layout.Attr{FG: snapYellow}
		}
	}
	end := min(at.X+at.W, g.W)
	// with colours the bar is a tinted strip and each tab a filled shape standing on it
	tinted := !ascii && depth >= 256
	if tinted {
		line = ' '
		rule = layout.Attr{BG: layout.Color{Kind: layout.RGB, R: 24, G: 26, B: 36}}
		if focused {
			rule.BG = layout.Color{Kind: layout.RGB, R: 52, G: 44, B: 14}
		}
	}
	for x := at.X; x < end; x++ {
		g.Set(x, at.Y, layout.Cell{R: line, A: rule})
	}
	name := func(t barTab) string {
		s := t.name
		if t.pkg {
			mark := pkgMark
			if ascii {
				mark = pkgMarkASCII
			}
			s = mark + " " + s
		}
		if t.short != "" {
			s += " " + strings.ToUpper(t.short)
		}
		if collapsed && t.key == active {
			mark := "▸ "
			if ascii {
				mark = "> "
			}
			s = mark + s
		}
		// without colour the tab in front of several is told by brackets
		if ascii && len(tabs) > 1 && t.key == active {
			return "[" + s + "]"
		}
		return " " + s + " "
	}
	var out []barPart
	button := " " + more + " "
	bn := len([]rune(button))
	spare, labels, shut := barButtons(st, ascii)
	sn := len([]rune(shut))
	if at.W < bn+sn+6 {
		shut, sn = "", 0
	}
	full := 0
	for i, t := range tabs {
		full += len([]rune(name(t)))
		if i > 0 {
			full++
		}
	}
	// all of the spare buttons or none: they show only while every name still reads in full
	sw := 0
	for _, l := range labels {
		sw += len([]rune(l))
	}
	if full+sw+bn+sn+1 > at.W {
		spare, sw = nil, 0
	}
	room := at.W - bn - sn - sw - 1
	// the tabs from the first that keeps the active one in the row
	cur := max(slices.IndexFunc(tabs, func(t barTab) bool { return t.key == active }), 0)
	width := func(from, to int) int {
		n := 0
		for i := from; i <= to; i++ {
			n += len([]rune(name(tabs[i])))
			if i > from {
				n++
			}
		}
		if left := len(tabs) - (to - from + 1); left > 0 {
			n += 4
		}
		return n
	}
	from, to := cur, cur
	for from > 0 && width(from-1, to) <= room {
		from--
	}
	for to < len(tabs)-1 && width(from, to+1) <= room {
		to++
	}
	x, limit := at.X, at.X+max(room, 0)
	put := func(s string, a layout.Attr) int {
		x0 := x
		for _, r := range s {
			if x >= limit || x >= g.W {
				break
			}
			g.Set(x, at.Y, layout.Cell{R: r, A: a})
			x++
		}
		return x - x0
	}
	for i := from; i <= to; i++ {
		t := tabs[i]
		if i > from {
			put(string(line), rule) // the bar shows between two tabs
		}
		a := off
		if t.key == active {
			a = on
		}
		x0 := x
		s := name(t)
		if n := len([]rune(s)); x+n > limit && limit-x > 2 {
			s = string([]rune(s)[:limit-x-1]) + "~"
		}
		w := put(s, a)
		if tinted && w > 2 {
			// half blocks round the ends off
			edge := layout.Attr{FG: a.BG, BG: rule.BG}
			g.Set(x0, at.Y, layout.Cell{R: '▐', A: edge})
			g.Set(x0+w-1, at.Y, layout.Cell{R: '▌', A: edge})
		}
		out = append(out, barPart{key: t.key, r: layout.Rect{X: x0, Y: at.Y, W: w, H: 1}})
	}
	if left := len(tabs) - (to - from + 1); left > 0 {
		x0 := x
		w := put(" +"+itoa(left)+" ", off)
		out = append(out, barPart{menu: true, key: active, r: layout.Rect{X: x0, Y: at.Y, W: w, H: 1}})
	}
	if at.W > bn+2 {
		x, limit = end-bn-sn-sw-1, end
		add := func(s string, p barPart) {
			x0 := x
			a := gpcell.Chip(depth, gpcell.ChipIdle)
			if p.verb == "close" && focused {
				a = gpcell.Chip(depth, gpcell.ChipDanger)
			}
			w := put(s, a)
			p.key, p.r = active, layout.Rect{X: x0, Y: at.Y, W: w, H: 1}
			out = append(out, p)
		}
		for i, p := range spare {
			add(labels[i], p)
		}
		add(button, barPart{menu: true})
		if shut != "" {
			add(shut, barPart{verb: "close"})
		}
	}
	return out
}

// shortKey is the start of a signing key.
func shortKey(k string) string {
	if r := []rune(k); len(r) > 16 {
		return string(r[:16]) + "…"
	}
	return k
}

// ---- the panel menu ----

type snapMenuItem struct {
	label string
	run   func() // nil: a line of information
}

// snapMenu is the open menu of a panel (key "" : the panels that are not on the screen).
type snapMenu struct {
	world, key string
	items      []snapMenuItem
	sel        int
	at         layout.Rect // the panel it belongs to
	r          layout.Rect // as last drawn
	top        int         // the first item shown
}

// snapOpenMenu opens the menu of a panel; key "" lists the hidden panels.
func (c *Client) snapOpenMenu(key string) bool {
	if c.fg() == nil || !c.ui.Visual {
		return false
	}
	world := c.fg().scriptWorld()
	m := &snapMenu{world: world, key: key, at: layout.Rect{X: c.ui.W, Y: c.ui.OutRows()}}
	info := func(s string) { m.items = append(m.items, snapMenuItem{label: s}) }
	add := func(s string, run func()) { m.items = append(m.items, snapMenuItem{s, run}) }
	a := c.snapNow()
	if w, ok := c.snapWidget(key); ok {
		m.at.X, m.at.Y = c.ui.W/2, 0
		for _, s := range c.snap.shown {
			if slices.Contains(s.tabs, key) {
				m.at = s.rect
			}
		}
		info(w.title)
		switch {
		case w.origin != "":
			info("From package " + w.origin)
			if r, ok := c.pkgManager().Get(world, w.origin); ok {
				if r.Version != "" {
					info("Version " + r.Version)
				}
				if r.Signer != "" {
					info("Signed, key " + shortKey(r.Signer))
				} else {
					info("Not signed")
				}
			}
		case w.pkg:
			info("From a script of yours")
		default:
			info("Offered by the game")
		}
		for _, s := range c.snap.shown {
			if !slices.Contains(s.tabs, key) || len(s.tabs) < 2 {
				continue
			}
			for _, k := range s.tabs {
				if o, ok := c.snapWidget(k); ok && k != key {
					add("Tab: "+o.title, func() { c.snapDo("front", k) })
				}
			}
		}
		zoom, fold, float := "Zoom", "Collapse", "Float"
		if c.snap.zoom == key {
			zoom = "Unzoom"
		}
		if slices.Contains(a.Collapsed, key) {
			fold = "Expand"
		}
		if _, ok := a.Floats[key]; ok {
			float = "Dock"
		}
		add(zoom, func() { c.snapDo("zoom", key) })
		add(fold, func() { c.snapDo("collapse", key) })
		add(float, func() { c.snapDo("float", key) })
		add("Move or resize", func() { c.snapStartMode(key) })
		bar := "Hide title bar"
		if c.snapBare(a, key) {
			bar = "Show title bar"
		}
		add(bar, func() { c.snapSetBare(key, !c.snapBare(c.snapNow(), key)) })
		add("Close", func() { c.snapDo("close", key) })
	}
	for _, w := range c.snapHidden() {
		add("Show "+w.title, func() { c.snapShow(w.key) })
	}
	add("Arrange all panels…", func() { c.snapEditOpen() })
	if r := c.pkgLayouts().Load(world); r != nil && r.Player {
		add("Use the package's layout", func() {
			if err := c.pkgLayouts().Use(world); err != nil {
				c.echoLine("% " + err.Error())
			}
		})
	}
	m.sel = slices.IndexFunc(m.items, func(i snapMenuItem) bool { return i.run != nil })
	c.snap.menu, c.snap.mode, c.snap.drag = m, nil, nil
	c.mouseWant = true
	c.afterTask()
	return true
}

// snapHidden are the panels that are not on the screen: closed, or with no room for them. Panels
// behind another tab are not hidden.
func (c *Client) snapHidden() []snapWidget {
	if c.snap.zoom != "" {
		return nil
	}
	var out []snapWidget
	for _, w := range c.snap.widgets {
		if !slices.ContainsFunc(c.snap.shown, func(s snapShown) bool { return slices.Contains(s.tabs, w.key) }) {
			out = append(out, w)
		}
	}
	return out
}

// snapShow brings a hidden panel to the screen: reopened and in front, and over the others when
// its place has no room.
func (c *Client) snapShow(key string) {
	c.snapDo("show", key)
	c.Render()
	if !slices.ContainsFunc(c.snap.shown, func(s snapShown) bool { return slices.Contains(s.tabs, key) }) {
		c.snapDo("zoom", key)
		return
	}
	c.setFocus(key)
}

func (c *Client) snapMenuClose() {
	c.snap.menu = nil
	c.afterTask()
}

func (c *Client) snapMenuRun(i int) {
	m := c.snap.menu
	if m == nil || i < 0 || i >= len(m.items) || m.items[i].run == nil {
		return
	}
	c.snap.menu = nil
	m.items[i].run()
	c.afterTask()
}

// snapMenuKey takes every key while the menu is open.
func (c *Client) snapMenuKey(raw string) {
	m := c.snap.menu
	step := func(d int) {
		for n := 1; n <= len(m.items); n++ {
			i := ((m.sel+d*n)%len(m.items) + len(m.items)) % len(m.items)
			if m.items[i].run != nil {
				m.sel = i
				return
			}
		}
	}
	name, _ := keyname.Of(raw)
	switch {
	case raw == "\x1b" || name == "esc":
		c.snapMenuClose()
		return
	case raw == "\x1b[A" || raw == "\x1bOA" || raw == "\x1b[Z":
		step(-1)
	case raw == "\x1b[B" || raw == "\x1bOB" || raw == "\t":
		step(1)
	case raw == "\r" || raw == "\n":
		c.snapMenuRun(m.sel)
		return
	}
	c.afterTask()
}

// snapMenuClick is a press while the menu is open: an item runs, anywhere else closes it.
func (c *Client) snapMenuClick(x, y int) {
	m := c.snap.menu
	if !inRect(m.r, x, y) {
		c.snapMenuClose()
		return
	}
	c.snapMenuRun(m.top + y - m.r.Y - 1)
}

// snapDrawMenu draws the menu under its panel's button, inside the screen.
func (c *Client) snapDrawMenu(g *layout.Grid, over []bool) {
	m := c.snap.menu
	w := 0
	for _, i := range m.items {
		w = max(w, len([]rune(i.label)))
	}
	w = min(w+4, g.W)
	h := min(len(m.items)+2, g.H)
	rows := h - 2
	if w < 6 || rows < 1 {
		m.r = layout.Rect{}
		return
	}
	if m.sel < m.top {
		m.top = m.sel
	}
	if m.sel >= m.top+rows {
		m.top = m.sel - rows + 1
	}
	x := max(min(m.at.X+m.at.W-w, g.W-w), 0)
	y := max(min(m.at.Y+1, g.H-h), 0)
	m.r = layout.Rect{X: x, Y: y, W: w, H: h}
	hl, vl, tl, tr, bl, br := '─', '│', '╭', '╮', '╰', '╯'
	if c.asciiOnly() {
		hl, vl, tl, tr, bl, br = '-', '|', '+', '+', '+', '+'
	}
	set := func(px, py int, r rune, a layout.Attr) {
		if px >= 0 && py >= 0 && px < g.W && py < g.H {
			g.Set(px, py, layout.Cell{R: r, A: a})
			over[py*g.W+px] = true
		}
	}
	fill, info, pick := layout.Attr{}, layout.Attr{Dim: true}, layout.Attr{Reverse: true, Bold: true}
	if c.ui.Depth >= 256 {
		fill = gpcell.Chip(c.ui.Depth, gpcell.ChipIdle)
		fill.Bold = false
		info, pick = gpcell.Chip(c.ui.Depth, gpcell.ChipQuiet), gpcell.Chip(c.ui.Depth, gpcell.ChipOn)
		info.BG = fill.BG
	}
	for py := 0; py < h; py++ {
		for px := 0; px < w; px++ {
			r := ' '
			switch {
			case py == 0 && px == 0:
				r = tl
			case py == 0 && px == w-1:
				r = tr
			case py == h-1 && px == 0:
				r = bl
			case py == h-1 && px == w-1:
				r = br
			case py == 0 || py == h-1:
				r = hl
			case px == 0 || px == w-1:
				r = vl
			}
			set(x+px, y+py, r, fill)
		}
	}
	for row := 0; row < rows && m.top+row < len(m.items); row++ {
		it := m.items[m.top+row]
		a := fill
		a.Bold = true
		if it.run == nil {
			a = info
		}
		label := []rune(" " + it.label)
		if m.top+row == m.sel {
			a = pick
		}
		for px := 1; px < w-1; px++ {
			r := ' '
			if px-1 < len(label) {
				r = label[px-1]
			}
			set(x+px, y+1+row, r, a)
		}
	}
}
