// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"

	cmcpui "github.com/itsnotyoutoday/waypointmu/front/tui/cmcpcell"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
	"github.com/itsnotyoutoday/wpmu/internal/ui"
)

// Where the DevTools panel sits (13-ui-api.md, "Panel focus"; window mode below): docked on an
// edge with a size in columns (left, right) or rows (top, bottom), or floating over the output.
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

// dtRects places the panel on a w x h output area: the panel, the game text, and the divider
// line (its cells, empty when there is none). full: the panel covers everything.
func (c *Client) dtRects(v *dtView, w, h int) (panel, text layout.Rect, div layout.Rect, full bool) {
	l := c.dtLay
	// below about 72 columns a docked panel opens as a drawer over the output (19-window-management)
	if v.zoom || w < 72 {
		return layout.Rect{W: w, H: h}, layout.Rect{W: w, H: h}, layout.Rect{}, true
	}
	const floorCols, floorRows = 20, 3 // the output never gets narrower or shorter than this
	switch l.dock() {
	case "float":
		fw := max(min(orInt(l.FW, w/2), w), 30)
		fh := max(min(orInt(l.FH, h*2/3), h), 6)
		fx := max(min(orInt(l.FX, w-fw-2), w-fw), 0)
		fy := max(min(l.FY, h-fh), 0)
		return layout.Rect{X: fx, Y: fy, W: fw, H: fh}, layout.Rect{W: w, H: h}, layout.Rect{}, false
	case "top", "bottom":
		ph := orInt(l.Size, h*40/100)
		ph = max(min(ph, h-1-floorRows), 6)
		if l.dock() == "top" {
			return layout.Rect{W: w, H: ph}, layout.Rect{Y: ph + 1, W: w, H: h - ph - 1}, layout.Rect{Y: ph, W: w, H: 1}, false
		}
		return layout.Rect{Y: h - ph, W: w, H: ph}, layout.Rect{W: w, H: h - ph - 1}, layout.Rect{Y: h - ph - 1, W: w, H: 1}, false
	}
	// by default the output keeps at least half the width or 60 columns, whichever is smaller
	pw := orInt(l.Size, min(w*45/100, w-1-min(w/2, 60)))
	pw = max(min(pw, w-1-floorCols), 30)
	if l.dock() == "left" {
		return layout.Rect{W: pw, H: h}, layout.Rect{X: pw + 1, W: w - pw - 1, H: h}, layout.Rect{X: pw, W: 1, H: h}, false
	}
	return layout.Rect{X: w - pw, W: pw, H: h}, layout.Rect{W: w - pw - 1, H: h}, layout.Rect{X: w - pw - 1, W: 1, H: h}, false
}

func orInt(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}

// dtPanelRect is the panel's place on the screen now.
func (c *Client) dtPanelRect() layout.Rect {
	p, _, _, _ := c.dtRects(c.dtv, c.ui.W, c.ui.OutRows())
	return p
}

// devtoolsSyncSurface draws the open DevTools in its place; the game text keeps the rest (so TF's
// window, wrap and NAWS follow the narrower pane, as with any docked panel).
func (c *Client) devtoolsSyncSurface() {
	v := c.dtv
	if v == nil || !c.ui.Visual {
		return
	}
	w, h := c.ui.W, c.ui.OutRows()
	if w < 20 || h < 5 {
		return
	}
	pr, tr, div, full := c.dtRects(v, w, h)
	sub := layout.NewGrid(pr.W, pr.H)
	for i := range sub.Cells {
		sub.Cells[i].A = dtA(dtFg)
	}
	v.hits = v.hits[:0]
	c.dtDraw(v, sub, 0, pr.W)
	c.dtGlow(sub, 0, pr.W)
	v.cursor[0] += pr.X
	v.cursor[1] += pr.Y
	g := layout.NewGrid(w, h)
	var over []bool
	if full || c.dtLay.dock() == "float" {
		over = make([]bool, w*h)
	}
	for y := 0; y < pr.H; y++ {
		for x := 0; x < pr.W; x++ {
			g.Set(pr.X+x, pr.Y+y, sub.At(x, y))
			if over != nil {
				over[(pr.Y+y)*w+pr.X+x] = true
			}
		}
	}
	// the divider: the focus colour when the panel has focus, a bright outline in window mode
	ba := layout.Attr{FG: dtDim, BG: dtBg}
	if c.dtFocus {
		ba = layout.Attr{FG: dtFocusC, BG: dtBg, Bold: true}
	}
	if c.wmode != nil {
		ba = layout.Attr{FG: dtWarn, BG: dtBg, Bold: true}
	}
	bar := layout.Attr{BG: ba.FG}
	for y := div.Y; y < div.Y+div.H; y++ {
		for x := div.X; x < div.X+div.W; x++ {
			g.Set(x, y, layout.Cell{R: ' ', A: bar})
		}
	}
	if c.wmode != nil {
		outline(g, pr, layout.Attr{BG: dtWarn})
	}
	// what the mouse can do: the panel's own regions, the divider to drag, the panel to focus
	c.hits = c.hits[:0]
	c.hits = append(c.hits, hitRegion{r: pr, click: func() { c.panelFocus("devtools") }, wheel: func(d int) {
		if c.dtv != nil {
			p := c.dtv.panel
			c.dtv.sel[p] = max(c.dtv.sel[p]+d*3, 0)
			c.dtv.follow[p] = false
		}
	}})
	for _, hr := range v.hits {
		hr.r.X += pr.X
		hr.r.Y += pr.Y
		c.hits = append(c.hits, hr)
	}
	if div.W > 0 {
		c.hits = append(c.hits, hitRegion{r: div, drag: true})
	}
	c.ui.Surf = &ui.Surface{Grid: g, Text: tr, Over: over}
	c.setMouse(true)
}

// outline marks the edge of r (window mode's bright outline): its cells keep their text and take
// the outline colour as background, so no box glyph is needed.
func outline(g *layout.Grid, r layout.Rect, a layout.Attr) {
	mark := func(x, y int) {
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

// ---- window mode (/winnav mode, ^X w): shape the focused panel ----

// windowModeStatus is what the status line says while window mode is on.
const windowModeStatus = "-- WINDOW --  arrows size | l r u d dock | f float | 1-9 preset | = reset | Enter keep | Esc cancel"

type windowMode struct {
	snap dtLayout // restored exactly by Esc
}

func (c *Client) enterWindowMode() bool {
	if c.dtv == nil {
		return false
	}
	c.wmode = &windowMode{snap: c.dtLay}
	c.dtFocus = true
	c.dtv.menu = nil
	c.afterTask()
	return true
}

// windowModeKey takes every key while window mode is on: nothing reaches an input or the game.
func (c *Client) windowModeKey(raw string) bool {
	m := c.wmode
	if m == nil {
		return false
	}
	if c.dtv == nil { // the panel closed: the mode ends with it
		c.wmode = nil
		return false
	}
	defer c.afterTask()
	name, _ := cmcpui.KeyName(raw)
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
	case name == "esc":
		c.dtLay = m.snap
		c.wmode = nil
		return true
	case name == "enter":
		c.wmode = nil
		c.dtv.zoom = false
		saveDevtoolsLayout(c.cfg.HomeDir, c.dtLay)
		return true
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
	c.dtv.zoom = false
	return true // every other key is swallowed
}

// windowModeStatusRow shows the mode on the status line.
func (c *Client) windowModeStatusRow(rows [][]layout.Cell) {
	if c.wmode == nil || len(rows) == 0 {
		return
	}
	row := rows[0]
	a := layout.Attr{FG: dtBg, BG: dtWarn, Bold: true}
	x := 0
	for _, r := range windowModeStatus {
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

var _ = strconv.Itoa
