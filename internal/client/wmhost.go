// SPDX-License-Identifier: GPL-3.0-or-later

package client

// wmhost.go: the panels wpmu draws itself (DevTools, gtf /panel layouts) placed by one model, the
// window manager's resolver (waypointmu ui/wm, docs/design/19-window-management.md): edges with
// slots and tab groups, floats, the hard floor, small-head collapses. One resolution per frame
// gives every panel's box, the world's text area, the focus ring and the mouse's hit regions.
//
// GMCP+ screens and the Mudlet layer stay content of the centre (19 §1.1): they own the output
// area while no host panel is open, exactly as before.

import (
	"strings"

	"github.com/waypointmu/waypointmu/ui/wm"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

// dtKey is DevTools' panel key; the ring and /winnav call it "devtools".
const dtKey = "client/devtools"

// gtfKey is a gtf /panel's key.
func gtfKey(name string) string { return "user/panel:" + name }

// placeName is how /winnav and the status line name a key: "devtools" for DevTools.
func placeName(key string) string {
	if key == dtKey {
		return "devtools"
	}
	return key
}

// placeKey is the reverse of placeName.
func placeKey(name string) string {
	if strings.EqualFold(name, "devtools") {
		return dtKey
	}
	return name
}

// hostPanel is one panel the terminal draws.
type hostPanel struct {
	key   string
	title string
	focus wm.FocusKind
	prop  wm.Proposal
	z     int
	gtf   *layout.Panel // a gtf /panel; nil for DevTools
}

// hostLayer is the last frame's resolution.
type hostLayer struct {
	res    wm.Resolved
	w, h   int // the area resolved (the output rows above the hint bar)
	panels map[string]hostPanel
	order  []string // the ring after the world, in reading order
	bar    bool     // the hint bar has a row this frame
}

// hostPanels lists the panels to place on a w x h area.
func (c *Client) hostPanels(w, h int, withGTF bool) []hostPanel {
	var out []hostPanel
	if v := c.dtv; v != nil {
		hp := hostPanel{key: dtKey, title: "DevTools", focus: wm.FocusInput, z: 1 << 20}
		l := c.dtLay
		switch l.dock() {
		case "float":
			fw := max(min(orInt(l.FW, w/2), w), 30)
			fh := max(min(orInt(l.FH, h*2/3), h), 6)
			fx := max(min(orInt(l.FX, w-fw-2), w-fw), 0)
			fy := max(min(l.FY, h-fh), 0)
			hp.prop = wm.Proposal{Surface: wm.Float, Float: &wm.Rect{X: float64(fx), Y: float64(fy), W: float64(fw), H: float64(fh)}}
		case "top", "bottom":
			ph := orInt(l.Size, h*40/100)
			ph = max(min(ph, h-1-3), 6)
			hp.prop = wm.Proposal{Edge: l.dock(), Size: float64(ph + 1), Min: 4}
		default:
			// by default the output keeps at least half the width or 60 columns, whichever is smaller
			pw := orInt(l.Size, min(w*45/100, w-1-min(w/2, 60)))
			pw = max(min(pw, w-1-20), 30)
			hp.prop = wm.Proposal{Edge: l.dock(), Size: float64(pw + 1), Min: 4}
		}
		out = append(out, hp)
	}
	if withGTF {
		if l := c.panels.current(c); l != nil {
			for i, p := range l.Panels() {
				if p.Hidden || w < p.MinWidth {
					continue
				}
				d := l.Depth(p, w, h, c.panels)
				if d < l.MinDepth(p) {
					continue
				}
				out = append(out, hostPanel{key: gtfKey(p.Name), title: orStr(p.Title, p.Name), focus: wm.FocusNone,
					prop: wm.Proposal{Edge: p.Dock.String(), Size: float64(d), Min: float64(l.MinDepth(p))}, z: i + 1, gtf: p})
			}
		}
	}
	return out
}

// hostProfile is the foreground world's terminal profile (panel-layouts/<world>.json, "tui").
func (c *Client) hostProfile() *wm.Profile { return c.profileFor(c.fgName()) }

// profileFor is a world's terminal profile, loaded on first use.
func (c *Client) profileFor(world string) *wm.Profile {
	if c.wprof == nil {
		c.wprof = map[string]*wm.Profile{}
	}
	p := c.wprof[world]
	if p == nil {
		p = c.loadWorldProfile(world)
		c.wprof[world] = p
	}
	return p
}

// hostResolve places the host panels on a w x h area.
func (c *Client) hostResolve(w, h int, panels []hostPanel) wm.Resolved {
	var in []wm.PanelInput
	for _, p := range panels {
		in = append(in, wm.PanelInput{Key: p.key, Owner: "client", Kind: wm.Engine, Focus: p.focus, Proposal: p.prop, Z: p.z})
	}
	prof := c.hostProfile()
	if c.dtv != nil {
		// DevTools is a global panel: its place is its own (state.json tui.panels.devtools)
		prof = prof.Clone()
		prof.Remove(dtKey)
	}
	c.resolvingFocus = true
	focused := placeKey(c.focused())
	c.resolvingFocus = false
	return wm.Resolve(wm.Head{W: float64(w), H: float64(h), Front: "tui"}, prof, in,
		wm.ResolveOptions{Budget: c.wmBudget(), Focused: focused})
}

// wmBudget is the game budget and floors from the settings (decision 8).
func (c *Client) wmBudget() wm.Budget {
	pc := func(name string) float64 {
		s := strings.TrimSuffix(strings.TrimSpace(c.in.Var(name)), "%")
		if n := atoi(s, 0); n > 0 && n < 100 {
			return float64(n) / 100
		}
		return 0
	}
	return wm.Budget{GameW: pc("ui_game_width"), GameH: pc("ui_game_height"),
		FloorCols: float64(atoi(c.in.Var("ui_game_floor_cols"), 0)), FloorRows: float64(atoi(c.in.Var("ui_game_floor_rows"), 0))}
}

// hostLayout resolves (and caches for the frame) the layer on the current screen.
func (c *Client) hostLayout() *hostLayer {
	w, h := c.ui.W, c.ui.OutRows()
	withGTF := c.withGTF()
	ps := c.hostPanels(w, h, withGTF)
	bar := c.hintBarWanted(len(ps))
	if bar {
		h--
		ps = c.hostPanels(w, h, withGTF) // the proposals for the area above the bar
	}
	hl := &hostLayer{w: w, h: h, panels: map[string]hostPanel{}, bar: bar}
	for _, p := range ps {
		hl.panels[p.key] = p
	}
	hl.res = c.hostResolve(w, h, ps)
	for _, rp := range wm.Ring(hl.res)[1:] {
		hl.order = append(hl.order, rp.Key)
	}
	return hl
}

// withGTF reports whether the /panel layout is part of the host layer: not under a drawn screen or
// the Mudlet layer; a GMCP+ screen is laid out beside it.
func (c *Client) withGTF() bool { return c.ui.Surf == nil || c.surfOwn || c.gp.active }

// rectOf turns a resolver box into cells.
func rectOf(r wm.Rect) layout.Rect {
	return layout.Rect{X: int(r.X), Y: int(r.Y), W: int(r.W), H: int(r.H)}
}

// dtRects places DevTools on a w x h output area: the panel, the game text, and the divider (its
// cells, empty when there is none). full: the panel covers everything (zoom, a drawer).
func (c *Client) dtRects(v *dtView, w, h int) (panel, text layout.Rect, div layout.Rect, full bool) {
	if v == nil {
		return layout.Rect{}, layout.Rect{W: w, H: h}, layout.Rect{}, false
	}
	if v.zoom {
		return layout.Rect{W: w, H: h}, layout.Rect{W: w, H: h}, layout.Rect{}, true
	}
	ps := c.hostPanels(w, h, c.withGTF())
	res := c.hostResolve(w, h, ps)
	pl := res.Places[dtKey]
	text = rectOf(res.Centre)
	if pl == nil || pl.Hidden {
		return layout.Rect{}, text, layout.Rect{}, false
	}
	b := rectOf(pl.Box)
	switch {
	case pl.Drawer:
		return b, layout.Rect{W: w, H: h}, layout.Rect{}, true
	case pl.Float:
		return b, layout.Rect{W: w, H: h}, layout.Rect{}, false
	}
	return splitDivider(b, pl.Edge, pl.Tabs), text, dividerOf(b, pl.Edge), false
}

// dividerOf is the line between a docked panel and the output: its box's inner edge.
func dividerOf(b layout.Rect, edge string) layout.Rect {
	switch edge {
	case "left":
		return layout.Rect{X: b.X + b.W - 1, Y: b.Y, W: 1, H: b.H}
	case "top":
		return layout.Rect{X: b.X, Y: b.Y + b.H - 1, W: b.W, H: 1}
	case "bottom":
		return layout.Rect{X: b.X, Y: b.Y, W: b.W, H: 1}
	}
	return layout.Rect{X: b.X, Y: b.Y, W: 1, H: b.H}
}

// splitDivider is a docked panel's box without its divider (and without its tab strip, when its
// slot holds several panels).
func splitDivider(b layout.Rect, edge string, tabs []string) layout.Rect {
	switch edge {
	case "left":
		b.W--
	case "top":
		b.H--
	case "bottom":
		b.Y++
		b.H--
	default:
		b.X++
		b.W--
	}
	if len(tabs) > 1 && b.H > 2 {
		b.Y++
		b.H--
	}
	return b
}

// hostSyncSurface draws the host panels (after a drawn screen and the Mudlet layer: while a host
// panel is open it owns the output area) and the hint bar. A GMCP+ screen, already laid out in the
// room the panels leave (gpArea), stays under them.
func (c *Client) hostSyncSurface() {
	c.hits = c.hits[:0]
	c.surfOwn = false
	if !c.ui.Visual {
		c.hl = nil
		c.setMouse(c.mouseWant)
		return
	}
	w := c.ui.W
	if w < 20 || c.ui.OutRows() < 5 {
		c.hl = nil
		c.setMouse(c.mouseWant)
		return
	}
	pre := c.ui.Surf // a GMCP+ screen or the Mudlet layer, drawn this frame
	hl := c.hostLayout()
	c.hl = hl
	if len(hl.panels) == 0 && !hl.bar && c.gpDrag == nil {
		c.edges = c.edges[:0]
		c.addPopupHits()
		c.setMouse(c.mouseWant || c.popupOpen())
		c.setMotion(c.snapHasBare() || c.snap.pills)
		return
	}
	full := c.ui.OutRows()
	g := layout.NewGrid(w, full)
	over := make([]bool, w*full)
	text := rectOf(hl.res.Centre)
	under := c.gp.active && pre != nil
	if (len(hl.panels) == 0 || under) && pre != nil {
		// the screen below stays as it was drawn, above the hint bar
		if pre.Grid != nil && pre.Grid.W == w && pre.Grid.H == full {
			g = pre.Grid
			if len(pre.Over) == w*full {
				over = pre.Over
			}
		}
		text = pre.Text
		if text.Y+text.H > hl.h {
			text.H = max(hl.h-text.Y, 1)
		}
	}
	inputAt := 0
	if len(hl.panels) == 0 && pre != nil && pre.InputAt >= text.Y+text.H && pre.InputAt <= hl.h {
		inputAt = pre.InputAt
	}
	anyOver := false
	for _, key := range c.drawOrder(hl) {
		pl := hl.res.Places[key]
		hp := hl.panels[key]
		box := rectOf(pl.Box)
		if pl.Float || pl.Drawer {
			anyOver = true
		}
		c.drawHostPanel(g, over, hp, pl, box)
	}
	if anyOver && !under || c.dtv != nil && c.dtv.zoom {
		text = layout.Rect{W: w, H: hl.h}
	}
	if c.dtv != nil && c.dtv.zoom {
		c.drawDevtools(g, over, layout.Rect{W: w, H: hl.h}, layout.Rect{}, true)
	}
	c.addResizeHits(hl)
	c.drawDragFeedback(g, over)
	c.drawGpDragFeedback(g, over)
	if hl.bar {
		c.drawHintBar(g, over, hl.h)
	}
	c.addPopupHits()
	c.ui.Surf = &ui.Surface{Grid: g, Text: text, Over: over, InputAt: inputAt}
	c.surfOwn = true
	c.setMouse(true)
	c.setMotion(len(hl.panels) > 0 || c.snapHasBare() || c.snap.pills)
}

// popupOpen reports whether the emoji picker or the shortcode list is on screen.
func (c *Client) popupOpen() bool {
	return c.emo.picker != nil || c.emo.sug != nil || c.pmenu != nil || c.dlg != nil
}

// drawOrder is docks first, then floats by z (floats draw over docks).
func (c *Client) drawOrder(hl *hostLayer) []string {
	var docks, floats []string
	for _, k := range hl.res.Order {
		pl := hl.res.Places[k]
		if pl.Hidden {
			continue
		}
		if pl.Float || pl.Drawer {
			floats = append(floats, k)
		} else {
			docks = append(docks, k)
		}
	}
	// panels with focus none are not in the ring but still drawn
	for k, pl := range hl.res.Places {
		if pl.Hidden || containsStr(hl.res.Order, k) {
			continue
		}
		if pl.Float {
			floats = append(floats, k)
		} else {
			docks = append(docks, k)
		}
	}
	return append(docks, floats...)
}

func containsStr(s []string, x string) bool {
	for _, y := range s {
		if y == x {
			return true
		}
	}
	return false
}

// drawHostPanel draws one panel into its box.
func (c *Client) drawHostPanel(g *layout.Grid, over []bool, hp hostPanel, pl *wm.Place, box layout.Rect) {
	inner := box
	var div layout.Rect
	if !pl.Float && !pl.Drawer && hp.gtf == nil {
		inner, div = splitDivider(box, pl.Edge, pl.Tabs), dividerOf(box, pl.Edge)
	} else if len(pl.Tabs) > 1 && inner.H > 2 && !pl.Float {
		inner.Y++
		inner.H--
	}
	if len(pl.Tabs) > 1 {
		c.drawTabStrip(g, over, pl, layout.Rect{X: inner.X, Y: inner.Y - 1, W: inner.W, H: 1})
	}
	switch {
	case hp.key == dtKey:
		if c.dtv != nil && !c.dtv.zoom {
			c.drawDevtools(g, over, inner, div, pl.Float || pl.Drawer)
		}
	case hp.gtf != nil:
		if l := c.panels.current(c); l != nil {
			pg := l.Render(hp.gtf, inner.W, inner.H, c.panels)
			for y := 0; y < pg.H && y < inner.H; y++ {
				for x := 0; x < pg.W && x < inner.W; x++ {
					g.Set(inner.X+x, inner.Y+y, pg.At(x, y))
					over[(inner.Y+y)*g.W+inner.X+x] = pl.Float || pl.Drawer
				}
			}
			// the wheel over the panel scrolls its content when it does not fit (clicks fall through)
			p := hp.gtf
			c.hits = append(c.hits, hitRegion{r: inner, wheel: func(d int) {
				if p.Scroll(d * wheelLines) {
					c.scheduleRender()
				}
			}})
		}
	}
	if c.wmode != nil && c.wmode.target == hp.key {
		outline(g, box, layout.Attr{BG: dtWarn})
	}
}

// drawTabStrip draws a slot's tabs: "Chat │ •Tells │ Map", the shown one bold.
func (c *Client) drawTabStrip(g *layout.Grid, over []bool, pl *wm.Place, r layout.Rect) {
	if r.Y < 0 || r.W <= 0 {
		return
	}
	bar := layout.Attr{FG: dtDim, BG: dtBar}
	dtFill(g, r.X, r.X+r.W, r.Y, bar)
	x := r.X + 1
	for i, k := range pl.Tabs {
		if i > 0 {
			x = dtPut(g, x, r.Y, r.X+r.W, " │ ", bar)
		}
		label := c.panelTitle(placeName(k))
		if c.attnOn(k) {
			label = "•" + label
		}
		a := bar
		if k == pl.Key {
			a = layout.Attr{FG: dtFg, BG: dtBar, Bold: true}
		}
		x0 := x
		x = dtPut(g, x, r.Y, r.X+r.W, label, a)
		key := k
		c.hits = append(c.hits, hitRegion{r: layout.Rect{X: x0, Y: r.Y, W: x - x0, H: 1}, click: func() { c.showTab(key) }})
	}
	_ = over
}

// drawDevtools draws the DevTools view in its place, with the divider beside it.
func (c *Client) drawDevtools(g *layout.Grid, over []bool, pr, div layout.Rect, covering bool) {
	v := c.dtv
	if pr.W <= 0 || pr.H <= 0 {
		return
	}
	sub := layout.NewGrid(pr.W, pr.H)
	for i := range sub.Cells {
		sub.Cells[i].A = dtA(dtFg)
	}
	v.hits = v.hits[:0]
	c.dtDraw(v, sub, 0, pr.W)
	c.dtGlow(sub, 0, pr.W)
	v.cursor[0] += pr.X
	v.cursor[1] += pr.Y
	for y := 0; y < pr.H; y++ {
		for x := 0; x < pr.W; x++ {
			g.Set(pr.X+x, pr.Y+y, sub.At(x, y))
			if covering {
				over[(pr.Y+y)*g.W+pr.X+x] = true
			}
		}
	}
	// the divider: the focus colour when the panel has focus, a bright outline in window mode, the
	// accent while the mouse is over it
	ba := layout.Attr{FG: dtDim, BG: dtBg}
	if c.dtFocus {
		ba = layout.Attr{FG: dtFocusC, BG: dtBg, Bold: true}
	}
	if c.wmode != nil || c.hover.on && c.hover.key == dtKey {
		ba = layout.Attr{FG: dtWarn, BG: dtBg, Bold: true}
	}
	bar := layout.Attr{BG: ba.FG}
	for y := div.Y; y < div.Y+div.H; y++ {
		for x := div.X; x < div.X+div.W; x++ {
			g.Set(x, y, layout.Cell{R: ' ', A: bar})
		}
	}
	// what the mouse can do: the panel's own regions and the panel to focus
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
}

// devtoolsSyncSurface is kept for the callers that still name it: the host layer draws DevTools.
func (c *Client) devtoolsSyncSurface() { c.hostSyncSurface() }

// dtPanelRect is DevTools' place on the screen now.
func (c *Client) dtPanelRect() layout.Rect {
	h := c.ui.OutRows()
	if c.hl != nil && c.hl.bar {
		h--
	}
	p, _, _, _ := c.dtRects(c.dtv, c.ui.W, h)
	return p
}

// showTab makes a panel the shown tab of its slot.
func (c *Client) showTab(key string) {
	p := c.hostProfile()
	if !p.ShowTab(key) {
		return
	}
	c.saveWorldProfile()
	c.afterTask()
}
