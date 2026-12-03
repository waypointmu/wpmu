// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"encoding/json"
	"os"
	"sort"
	"strings"

	cmcpui "github.com/itsnotyoutoday/waypointmu/front/tui/cmcpcell"
	"github.com/itsnotyoutoday/waypointmu/ui/wm"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
)

// Where the DevTools panel sits (19-window-management.md; window mode below): docked on an edge
// with a size in columns (left, right) or rows (top, bottom), or floating over the output. It is a
// global panel, remembered in state.json's tui.panels.devtools.
type dtLayout struct {
	Dock string `json:"dock,omitempty"` // right (default), left, top, bottom, float
	Size int    `json:"size,omitempty"` // columns or rows; 0 = the default
	FX   int    `json:"fx,omitempty"`   // the floating box
	FY   int    `json:"fy,omitempty"`
	FW   int    `json:"fw,omitempty"`
	FH   int    `json:"fh,omitempty"`
}

func (l dtLayout) dock() string {
	switch l.Dock {
	case "left", "top", "bottom", "float":
		return l.Dock
	}
	return "right"
}

func (l dtLayout) vertical() bool { d := l.dock(); return d == "top" || d == "bottom" }

func orInt(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}

// outline marks the edge of r (window mode's bright outline): its cells keep their text and take
// the outline colour as background, so no box glyph is needed.
func outline(g *layout.Grid, r layout.Rect, a layout.Attr) {
	mark := func(x, y int) {
		if x < 0 || y < 0 || x >= g.W || y >= g.H {
			return
		}
		cl := g.At(x, y)
		cl.A.BG = a.BG
		cl.A.FG = dtBg
		g.Set(x, y, cl)
	}
	for x := r.X; x < r.X+r.W; x++ {
		mark(x, r.Y)
		mark(x, r.Y+r.H-1)
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		mark(r.X, y)
		mark(r.X+r.W-1, y)
	}
}

// ---- window mode (/winnav mode, ^X w): arrange the focused panel ----

// windowModeStatus is what the status line says while window mode is on.
const windowModeStatus = "-- WINDOW --  arrows size | l r u d dock | f float | t tab | 1-9 preset | = reset | Tab next | Enter keep | Esc cancel"

type windowMode struct {
	target string      // the panel's key
	snap   dtLayout    // DevTools' place, restored exactly by Esc
	psnap  *wm.Profile // the world's profile, restored exactly by Esc
}

// arrangeable lists the host panels window mode can arrange, the ring's first.
func (c *Client) arrangeable() []string {
	hl := c.hostLayout()
	out := append([]string(nil), hl.order...)
	var rest []string
	for k := range hl.panels {
		if !containsStr(out, k) {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	return append(out, rest...)
}

// enterWindowMode starts window mode on a panel: the given one, the focused one, the last one
// focused, or the first that can be arranged.
func (c *Client) enterWindowMode(target ...string) bool {
	all := c.arrangeable()
	if len(all) == 0 {
		return false
	}
	t := ""
	if len(target) > 0 && target[0] != "" {
		t = placeKey(target[0])
		if !containsStr(all, t) {
			if k, ok := c.panelByRef(target[0]); ok {
				t = placeKey(k)
			}
		}
		if !containsStr(all, t) {
			return false
		}
	}
	if t == "" {
		if f := placeKey(c.focused()); containsStr(all, f) {
			t = f
		} else if containsStr(all, c.lastPanel) {
			t = c.lastPanel
		} else {
			t = all[0]
		}
	}
	c.wmode = &windowMode{target: t, snap: c.dtLay, psnap: c.hostProfile().Clone()}
	if t == dtKey {
		c.setFocus("devtools")
		if c.dtv != nil {
			c.dtv.menu = nil
		}
	}
	c.hintsUsed("winmode")
	c.afterTask()
	return true
}

// windowModeKey takes every key while window mode is on: nothing reaches an input or the game.
func (c *Client) windowModeKey(raw string) bool {
	m := c.wmode
	if m == nil {
		return false
	}
	if _, ok := c.hostLayout().panels[m.target]; !ok {
		c.wmode = nil // the panel closed: the mode ends with it
		return false
	}
	defer c.afterTask()
	name, _ := cmcpui.KeyName(raw)
	switch name {
	case "esc":
		c.dtLay = m.snap
		c.setWorldProfile(c.fgName(), m.psnap)
		c.wmode = nil
		return true
	case "enter":
		c.wmode = nil
		if c.dtv != nil {
			c.dtv.zoom = false
		}
		if m.target == dtKey {
			saveDevtoolsLayout(c.cfg.HomeDir, c.dtLay)
		} else {
			c.saveWorldProfile()
		}
		return true
	case "tab", "shift_tab":
		all := c.arrangeable()
		at := 0
		for i, k := range all {
			if k == m.target {
				at = i
			}
		}
		d := 1
		if name == "shift_tab" {
			d = len(all) - 1
		}
		m.target = all[(at+d)%len(all)]
		return true
	}
	if m.target == dtKey {
		c.dtWindowKey(name)
		c.dtv.zoom = false
		return true
	}
	c.profileWindowKey(m.target, name)
	return true // every other key is swallowed
}

// dtWindowKey arranges DevTools (a global panel: its place is dtLay).
func (c *Client) dtWindowKey(name string) {
	w, h := c.ui.W, c.ui.OutRows()
	l := &c.dtLay
	pr := c.dtPanelRect()
	size := func(d int) {
		if l.dock() == "float" {
			l.FW, l.FH = pr.W, pr.H
			if l.vertical() {
				return
			}
			l.FW = max(min(pr.W+d, w), 30)
			return
		}
		cur := pr.W
		if l.vertical() {
			cur = pr.H
		}
		l.Size = max(cur+d, 6)
	}
	moveFloat := func(dx, dy int) {
		l.FX, l.FY, l.FW, l.FH = max(pr.X+dx, 0), max(pr.Y+dy, 0), pr.W, pr.H
		if l.FX == 0 {
			l.FX = 1 // 0 means "the default place"
		}
	}
	switch {
	case l.dock() == "float" && (name == "left" || name == "right" || name == "up" || name == "down"):
		moveFloat(map[string]int{"left": -2, "right": 2}[name], map[string]int{"up": -1, "down": 1}[name])
	case l.dock() == "float" && strings.HasPrefix(name, "shift_"):
		l.FX, l.FY = max(pr.X, 1), pr.Y
		switch name {
		case "shift_left":
			l.FW, l.FH = max(pr.W-2, 30), pr.H
		case "shift_right":
			l.FW, l.FH = min(pr.W+2, w), pr.H
		case "shift_up":
			l.FW, l.FH = pr.W, max(pr.H-1, 6)
		case "shift_down":
			l.FW, l.FH = pr.W, min(pr.H+1, h)
		}
	case name == "left" || name == "h":
		if !l.vertical() {
			size(map[bool]int{true: -2, false: 2}[l.dock() == "left"]) // ← widens a right dock
		}
	case name == "right":
		if !l.vertical() {
			size(map[bool]int{true: 2, false: -2}[l.dock() == "left"])
		}
	case name == "up" || name == "k":
		if l.vertical() {
			size(map[bool]int{true: -1, false: 1}[l.dock() == "top"]) // ↑ grows a bottom dock
		}
	case name == "down" || name == "j":
		if l.vertical() {
			size(map[bool]int{true: 1, false: -1}[l.dock() == "top"])
		}
	case name == "l":
		l.Dock, l.Size = "left", 0
	case name == "r":
		l.Dock, l.Size = "right", 0
	case name == "u":
		l.Dock, l.Size = "top", 0
	case name == "d":
		l.Dock, l.Size = "bottom", 0
	case name == "f":
		l.Dock = "float"
	case len(name) == 1 && name[0] >= '1' && name[0] <= '9':
		pc := int(name[0]-'0') * 10
		if l.dock() == "float" {
			l.FW, l.FH = max(w*pc/100, 30), max(h*pc/100, 6)
		} else if l.vertical() {
			l.Size = max(h*pc/100, 6)
		} else {
			l.Size = max(w*pc/100, 30)
		}
	case name == "=":
		*l = dtLayout{Dock: l.Dock}
	}
}

// profileWindowKey arranges a world panel through the world's profile (pinning it).
func (c *Client) profileWindowKey(key, name string) {
	hl := c.hostLayout()
	pl := hl.res.Places[key]
	if pl == nil {
		return
	}
	p := c.hostProfile()
	edge := pl.Edge
	whole := float64(hl.w)
	if edge == "top" || edge == "bottom" {
		whole = float64(hl.h)
	}
	pin := func() {
		if _, _, _, _, ok := p.Where(key); !ok {
			if pl.Float {
				p.FloatAt(key, wm.Rect{X: pl.Box.X / float64(hl.w), Y: pl.Box.Y / float64(hl.h), W: pl.Box.W / float64(hl.w), H: pl.Box.H / float64(hl.h)}, pl.Box)
			} else {
				p.DockTo(key, edge, wm.Depth{Frac: hl.res.Depths[edge] / whole, Cells: hl.res.Depths[edge]})
			}
		}
	}
	depth := func(d float64) {
		pin()
		n := max(hl.res.Depths[edge]+d, 3)
		p.SetDepth(edge, wm.Depth{Frac: n / whole, Cells: n})
	}
	moveFloat := func(dx, dy float64) {
		pin()
		for i := range p.Floats {
			if p.Floats[i].Key == key {
				f := &p.Floats[i].Frac
				f.X = min(max(f.X+dx/float64(hl.w), 0), 1-f.W)
				f.Y = min(max(f.Y+dy/float64(hl.h), 0), 1-f.H)
			}
		}
	}
	sign := map[string]float64{"left": 1, "right": -1, "top": 1, "bottom": -1}[edge]
	switch {
	case pl.Float && (name == "left" || name == "right" || name == "up" || name == "down"):
		moveFloat(map[string]float64{"left": -2, "right": 2}[name], map[string]float64{"up": -1, "down": 1}[name])
	case name == "left" || name == "h":
		if edge == "left" || edge == "right" {
			depth(-2 * sign)
		}
	case name == "right":
		if edge == "left" || edge == "right" {
			depth(2 * sign)
		}
	case name == "up" || name == "k":
		if edge == "top" || edge == "bottom" {
			depth(-1 * sign)
		}
	case name == "down" || name == "j":
		if edge == "top" || edge == "bottom" {
			depth(1 * sign)
		}
	case name == "l", name == "r", name == "u", name == "d":
		p.DockTo(key, map[string]string{"l": "left", "r": "right", "u": "top", "d": "bottom"}[name], wm.Depth{})
	case name == "f":
		p.FloatAt(key, wm.Rect{X: 0.25, Y: 0.25, W: 0.5, H: 0.5}, wm.Rect{})
	case name == "t":
		pin()
		// join the neighbouring slot's group on the same edge
		for _, k := range c.arrangeable() {
			o := hl.res.Places[k]
			if k != key && o != nil && !o.Float && o.Edge == edge && (o.Slot == pl.Slot-1 || o.Slot == pl.Slot+1) {
				c.ensureProfiled(k)
				p.TabWith(key, k)
				break
			}
		}
	case len(name) == 1 && name[0] >= '1' && name[0] <= '9':
		pin()
		f := float64(name[0]-'0') / 10
		p.SetDepth(edge, wm.Depth{Frac: f, Cells: f * whole})
	case name == "=":
		p.Remove(key)
		delete(p.Panels, key)
	}
}

// ensureProfiled writes a panel's current place into the world's profile.
func (c *Client) ensureProfiled(key string) bool {
	p := c.hostProfile()
	if _, _, _, _, ok := p.Where(key); ok {
		return true
	}
	pl := c.hostLayout().res.Places[key]
	if pl == nil || pl.Float || pl.Edge == "" {
		return false
	}
	p.DockTo(key, pl.Edge, wm.Depth{})
	return true
}

// windowModeStatusRow shows the mode on the status line, with the panel's size.
func (c *Client) windowModeStatusRow(rows [][]layout.Cell) {
	if c.wmode == nil || len(rows) == 0 {
		return
	}
	row := rows[0]
	a := layout.Attr{FG: dtBg, BG: dtWarn, Bold: true}
	text := windowModeStatus
	if hl := c.hl; hl != nil {
		if pl := hl.res.Places[c.wmode.target]; pl != nil && !pl.Hidden {
			sz, unit := int(pl.Box.W), "c"
			if pl.Edge == "top" || pl.Edge == "bottom" {
				sz, unit = int(pl.Box.H), "r"
			}
			text = "-- WINDOW -- " + c.panelTitle(placeName(c.wmode.target)) + " ─ " + itoa(sz) + unit + " | " +
				strings.TrimPrefix(windowModeStatus, "-- WINDOW --  ")
		}
	}
	x := 0
	for _, r := range text {
		if x >= len(row) {
			break
		}
		row[x] = layout.Cell{R: r, A: a}
		x++
	}
	for ; x < len(row); x++ {
		row[x] = layout.Cell{R: ' ', A: a}
	}
}

// ---- remembered layout (the state ledger's tui section) ----

func saveDevtoolsLayout(home string, l dtLayout) {
	b, _ := json.Marshal(l)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	updateTUIPanel(home, "devtools", m)
}

func loadDevtoolsLayout(home string) dtLayout {
	var doc struct {
		TUI struct {
			Panels map[string]dtLayout `json:"panels"`
		} `json:"tui"`
	}
	b, err := os.ReadFile(tuiStatePath(home))
	if err != nil || json.Unmarshal(b, &doc) != nil {
		return dtLayout{}
	}
	return doc.TUI.Panels["devtools"]
}

// dockArg checks a /winnav dock argument.
func dockArg(s string) (string, bool) {
	switch s = strings.ToLower(strings.TrimSpace(s)); s {
	case "left", "right", "top", "bottom":
		return s, true
	}
	return "", false
}
