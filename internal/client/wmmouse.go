// SPDX-License-Identifier: GPL-3.0-or-later

package client

// wmmouse.go: resizing and moving panels with the mouse (19-window-management.md §2.7, owner
// addition): every resizable edge (dock dividers, the line between slots on one side, a float's
// edges and corners) highlights under the pointer and drags; a float's title moves it; a docked
// panel's title re-docks it onto an edge or into a float. Double-clicking a divider resets the
// edge's size; Esc during a drag restores the layout from before it. The result is saved like a
// keyboard resize. Hover needs motion reports (1003), asked for only while panels are on screen.
// Also here: clicks in the emoji picker and the shortcode list.

import (
	"fmt"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/ui/wm"
	"github.com/waypointmu/wpmu/internal/layout"
)

// edgeHit is one grabbable thing: a dock divider, a slot boundary, a float edge or corner, a title.
type edgeHit struct {
	key   string      // the panel
	kind  string      // divider | slot | edge | title
	sides string      // floats: any of l r t b ("tl" a corner); docks: the dock's edge
	r     layout.Rect // the cells it covers
	slot  int         // slot: the boundary after this slot
}

// hoverState is the edge under the pointer.
type hoverState struct {
	on  bool
	key string
	hit edgeHit
}

// dragState is a resize or move in progress.
type dragState struct {
	hit      edgeHit
	x0, y0   int
	box      layout.Rect // the panel's box when the drag began
	lay      dtLayout    // DevTools' place before the drag (Esc restores it)
	prof     *wm.Profile // the world's profile before the drag
	drop     string      // a title drag on a dock: left | right | top | bottom | float | ""
	sizeText string      // "38 cols · 42%" for the hint bar
	moved    bool
	// noDock: Ctrl or Alt was held at the last move: a docked panel is not docked to an edge, it floats
	// where it is let go
	noDock bool
	px, py int // the pointer at the last move
}

// lastDividerClick is for double-clicks on a divider.
var lastDividerClick struct {
	at  time.Time
	key string
}

// addResizeHits records this frame's grabbable edges (corners first: they win the hit test).
func (c *Client) addResizeHits(hl *hostLayer) {
	c.edges = c.edges[:0]
	if hl == nil {
		return
	}
	var corners, edges, titles []edgeHit
	for _, key := range c.drawOrder(hl) {
		pl := hl.res.Places[key]
		b := rectOf(pl.Box)
		switch {
		case pl.Drawer:
		case pl.Float:
			x1, y1 := b.X+b.W-1, b.Y+b.H-1
			corners = append(corners,
				edgeHit{key: key, kind: "edge", sides: "tl", r: layout.Rect{X: b.X, Y: b.Y, W: 1, H: 1}},
				edgeHit{key: key, kind: "edge", sides: "tr", r: layout.Rect{X: x1, Y: b.Y, W: 1, H: 1}},
				edgeHit{key: key, kind: "edge", sides: "bl", r: layout.Rect{X: b.X, Y: y1, W: 1, H: 1}},
				edgeHit{key: key, kind: "edge", sides: "br", r: layout.Rect{X: x1, Y: y1, W: 1, H: 1}})
			edges = append(edges,
				edgeHit{key: key, kind: "edge", sides: "l", r: layout.Rect{X: b.X, Y: b.Y + 1, W: 1, H: b.H - 2}},
				edgeHit{key: key, kind: "edge", sides: "r", r: layout.Rect{X: x1, Y: b.Y + 1, W: 1, H: b.H - 2}},
				edgeHit{key: key, kind: "edge", sides: "b", r: layout.Rect{X: b.X + 1, Y: y1, W: b.W - 2, H: 1}})
			titles = append(titles, edgeHit{key: key, kind: "title", r: layout.Rect{X: b.X + 1, Y: b.Y, W: b.W - 2, H: 1}})
		default:
			edges = append(edges, edgeHit{key: key, kind: "divider", sides: pl.Edge, r: dividerOf(b, pl.Edge)})
			// the boundary with the next slot on the same side
			for _, k2 := range hl.res.Order {
				o := hl.res.Places[k2]
				if o != nil && !o.Hidden && !o.Float && o.Edge == pl.Edge && o.Slot == pl.Slot+1 {
					var r layout.Rect
					if pl.Edge == "left" || pl.Edge == "right" {
						r = layout.Rect{X: b.X, Y: b.Y + b.H - 1, W: b.W, H: 1}
					} else {
						r = layout.Rect{X: b.X + b.W - 1, Y: b.Y, W: 1, H: b.H}
					}
					edges = append(edges, edgeHit{key: key, kind: "slot", sides: pl.Edge, r: r, slot: pl.Slot})
				}
			}
			in := splitDivider(b, pl.Edge, nil)
			titles = append(titles, edgeHit{key: key, kind: "title", sides: pl.Edge, r: layout.Rect{X: in.X, Y: in.Y, W: max(in.W-8, 1), H: 1}})
		}
	}
	c.edges = append(append(append(c.edges, corners...), edges...), titles...)
}

// edgeAt is the grabbable thing at x, y: a corner beats an edge, an edge beats a title.
func (c *Client) edgeAt(x, y int) (edgeHit, bool) {
	for _, e := range c.edges {
		if inRect(e.r, x, y) {
			return e, true
		}
	}
	return edgeHit{}, false
}

// pointerFor is the OSC 22 shape for a hit.
func pointerFor(e edgeHit) string {
	switch e.kind {
	case "title":
		return "move"
	case "divider":
		if e.sides == "top" || e.sides == "bottom" {
			return "ns-resize"
		}
		return "ew-resize"
	case "slot":
		if e.sides == "top" || e.sides == "bottom" {
			return "ew-resize"
		}
		return "ns-resize"
	}
	switch e.sides {
	case "tl", "br":
		return "nwse-resize"
	case "tr", "bl":
		return "nesw-resize"
	case "t", "b":
		return "ns-resize"
	}
	return "ew-resize"
}

// pointerShapes reports whether the terminal takes OSC 22 pointer shapes.
func (c *Client) pointerShapes() bool {
	t := strings.ToLower(c.terminalName())
	for _, n := range []string{"kitty", "foot", "wezterm", "xterm"} {
		if strings.Contains(t, n) {
			return true
		}
	}
	return false
}

// setPointer sets the pointer shape ("" = the terminal's default).
func (c *Client) setPointer(shape string) {
	if shape == c.pointerShape || c.cfg.Term == nil || !c.pointerShapes() {
		return
	}
	c.pointerShape = shape
	if shape == "" {
		shape = "default"
	}
	fmt.Fprint(c.cfg.Term, "\x1b]22;"+shape+"\x1b\\")
}

// setMotion asks for motion reports (any-event, 1003) while panels or popups are on screen.
func (c *Client) setMotion(on bool) {
	on = on && c.mouseOn
	if on == c.motionOn || c.cfg.Term == nil {
		return
	}
	c.motionOn = on
	if _, ok := c.cfg.Term.(interface{ SetMouse(bool) }); ok {
		return // a console: it reports motion itself
	}
	if on {
		fmt.Fprint(c.cfg.Term, "\x1b[?1003h")
	} else {
		fmt.Fprint(c.cfg.Term, "\x1b[?1003l")
		c.setPointer("")
	}
}

// wmMouse handles a report for the window system before anything else: hover, the start, motion
// and end of a drag. It reports whether the report was used.
func (c *Client) wmMouse(b, x, y int, release bool) bool {
	motion := b&32 != 0
	if d := c.drag; d != nil {
		if release {
			c.dragEnd(x, y)
			return true
		}
		if motion {
			d.noDock, d.px, d.py = b&(8|16) != 0, x, y // Alt (8) or Ctrl (16)
			c.dragTo(x, y)
			return true
		}
	}
	if release {
		return false
	}
	if c.hl != nil && c.ui.Visual {
		// the edges as the layout is now (a drag or a key may have changed it since the last frame)
		c.hl = c.hostLayout()
		c.addResizeHits(c.hl)
	}
	if motion && b&3 == 3 { // no button: hover
		e, ok := c.edgeAt(x, y)
		was := c.hover
		c.hover = hoverState{on: ok, key: e.key, hit: e}
		if ok {
			c.setPointer(pointerFor(e))
		} else {
			c.setPointer("")
		}
		if was.on != c.hover.on || was.hit != c.hover.hit {
			c.scheduleRender()
		}
		return true
	}
	if motion || b&64 != 0 || b&3 != 0 {
		return false
	}
	e, ok := c.edgeAt(x, y)
	if !ok {
		return false
	}
	if e.kind == "divider" {
		now := time.Now()
		if lastDividerClick.key == e.key && now.Sub(lastDividerClick.at) < 400*time.Millisecond {
			lastDividerClick.key = ""
			c.resetDepth(e)
			return true
		}
		lastDividerClick.at, lastDividerClick.key = now, e.key
	}
	if e.kind == "title" && e.key == dtKey && !c.dtTitleGrab(x) {
		return false // DevTools' title buttons and tabs are clicks
	}
	pl := c.hl.res.Places[e.key]
	c.drag = &dragState{hit: e, x0: x, y0: y, box: rectOf(pl.Box), lay: c.dtLay, prof: c.hostProfile().Clone()}
	return true
}

// dtTitleGrab reports whether a press on DevTools' title row at x is a grab (not its buttons).
func (c *Client) dtTitleGrab(x int) bool {
	if c.dtv == nil {
		return false
	}
	for _, h := range c.dtv.hits {
		if h.r.Y == 0 && x >= h.r.X+c.dtPanelRect().X && x < h.r.X+h.r.W+c.dtPanelRect().X {
			return false
		}
	}
	return true
}

// dragCancel is Esc during a drag: the layout from before it comes back exactly.
func (c *Client) dragCancel() bool {
	d := c.drag
	if d == nil {
		return false
	}
	c.dtLay = d.lay
	c.setWorldProfile(c.fgName(), d.prof)
	c.drag = nil
	c.afterTask()
	return true
}

// dragTo applies a drag's motion live.
func (c *Client) dragTo(x, y int) {
	d := c.drag
	hl := c.hl
	if hl == nil {
		return
	}
	d.moved = true
	e := d.hit
	w, h := hl.w, hl.h
	switch e.kind {
	case "divider":
		var n, whole int
		switch e.sides {
		case "left":
			n, whole = x+1, w
		case "right":
			n, whole = w-x, w
		case "top":
			n, whole = y+1, h
		default:
			n, whole = h-y, h
		}
		c.setDepth(e.key, e.sides, n, whole)
		d.sizeText = c.sizeText(e.key, e.sides)
	case "slot":
		c.setSlotSplit(e, x, y)
	case "edge":
		c.resizeFloat(e, d, x, y)
		d.sizeText = fmt.Sprintf("%d × %d", c.floatBox(e.key).W, c.floatBox(e.key).H)
	case "title":
		pl := hl.res.Places[e.key]
		if pl != nil && pl.Float {
			c.moveFloat(e.key, d.box.X+x-d.x0, d.box.Y+y-d.y0, d.box.W, d.box.H)
			return
		}
		d.drop = dropTarget(x, y, w, h)
		d.sizeText = "drop: " + orStr(d.drop, "cancel")
		if d.drop != "" && d.drop != "float" {
			d.sizeText += " (Ctrl: no docking)"
		}
		if d.noDock {
			d.drop, d.sizeText = "float", "drop: float (no docking)"
		}
	}
	c.scheduleRender()
}

// dropTarget is where a dragged title would land: an edge within 3 cells of it (or a quarter of
// the way in), the middle for a float.
func dropTarget(x, y, w, h int) string {
	switch {
	case x < max(3, w/8):
		return "left"
	case x >= w-max(3, w/8):
		return "right"
	case y < max(2, h/6):
		return "top"
	case y >= h-max(2, h/6):
		return "bottom"
	case x > w/3 && x < w*2/3 && y > h/3 && y < h*2/3:
		return "float"
	}
	return ""
}

// dragEnd finishes a drag: a title drop re-docks or floats; any change is saved.
func (c *Client) dragEnd(x, y int) {
	d := c.drag
	c.drag = nil
	if d == nil || !d.moved {
		c.afterTask()
		return
	}
	if d.hit.kind == "title" && d.drop != "" {
		key := d.hit.key
		if key == dtKey {
			if d.drop == "float" {
				c.dtLay.Dock = "float"
				if d.noDock && c.dtLay.FW > 0 {
					c.dtLay.FX, c.dtLay.FY = max(d.px-c.dtLay.FW/2, 1), max(d.py-1, 0)
				}
			} else {
				c.dtLay.Dock, c.dtLay.Size = d.drop, 0
			}
		} else if d.drop == "float" {
			box := wm.Rect{X: 0.25, Y: 0.25, W: 0.5, H: 0.5}
			if d.noDock && c.hl != nil && c.hl.w > 0 && c.hl.h > 0 {
				// where it was let go, not the middle
				box.X = min(max(float64(d.px)/float64(c.hl.w)-box.W/2, 0), 1-box.W)
				box.Y = min(max(float64(d.py)/float64(c.hl.h)-box.H/2, 0), 1-box.H)
			}
			c.hostProfile().FloatAt(key, box, wm.Rect{})
		} else {
			c.hostProfile().DockTo(key, d.drop, wm.Depth{})
		}
	}
	saveDevtoolsLayout(c.cfg.HomeDir, c.dtLay)
	c.saveWorldProfile()
	c.afterTask()
}

// setDepth sets a dock's depth from a drag, within the floors (the resolver keeps the hard floor
// and, for game panels, the budget; here the panel's own minimum).
func (c *Client) setDepth(key, edge string, n, whole int) {
	n = max(n, 4)
	if key == dtKey {
		c.dtLay.Size = n - 1 // its divider is part of the box
		return
	}
	c.ensureProfiled(key)
	c.hostProfile().SetDepth(edge, wm.Depth{Frac: float64(n) / float64(whole), Cells: float64(n)})
	c.hostProfile().Prefs(key).Pinned = true
}

// resetDepth is a double-click on a divider: the edge's default size again.
func (c *Client) resetDepth(e edgeHit) {
	if e.key == dtKey {
		c.dtLay.Size = 0
		saveDevtoolsLayout(c.cfg.HomeDir, c.dtLay)
	} else if p := c.hostProfile(); p.Edges[e.sides] != nil {
		p.Edges[e.sides].Depth = wm.Depth{}
		c.saveWorldProfile()
	}
	c.afterTask()
}

// sizeText is the size shown in the hint bar while dragging: "38 cols · 42%".
func (c *Client) sizeText(key, edge string) string {
	hl := c.hostLayout()
	pl := hl.res.Places[key]
	if pl == nil {
		return ""
	}
	if edge == "top" || edge == "bottom" {
		return fmt.Sprintf("%d rows · %d%%", int(pl.Box.H), int(pl.Box.H)*100/max(hl.h, 1))
	}
	return fmt.Sprintf("%d cols · %d%%", int(pl.Box.W), int(pl.Box.W)*100/max(hl.w, 1))
}

// setSlotSplit moves the boundary between two slots on one side.
func (c *Client) setSlotSplit(e edgeHit, x, y int) {
	hl := c.hl
	pl := hl.res.Places[e.key]
	if pl == nil {
		return
	}
	c.ensureProfiled(e.key)
	p := c.hostProfile()
	el := p.Edges[pl.Edge]
	if el == nil || e.slot+1 >= len(el.Slots) {
		// profile the neighbour too
		for _, k := range hl.res.Order {
			if o := hl.res.Places[k]; o != nil && o.Edge == pl.Edge && o.Slot == e.slot+1 {
				c.ensureProfiled(k)
			}
		}
		el = p.Edges[pl.Edge]
		if el == nil || e.slot+1 >= len(el.Slots) {
			return
		}
	}
	b := rectOf(pl.Box)
	a, z := &el.Slots[e.slot], &el.Slots[e.slot+1]
	tot := max(a.Fr, 0.0001) + max(z.Fr, 0.0001)
	var along, first float64
	if pl.Edge == "left" || pl.Edge == "right" {
		along, first = float64(hl.h), float64(y-b.Y+1)
	} else {
		along, first = float64(hl.w), float64(x-b.X+1)
	}
	span := float64(b.H)
	if pl.Edge == "top" || pl.Edge == "bottom" {
		span = float64(b.W)
	}
	_ = along
	// the two slots share their current combined length; first is the new length of slot a
	combined := span * tot / max(a.Fr, 0.0001)
	first = min(max(first, 3), combined-3)
	a.Fr, z.Fr = tot*first/combined, tot*(combined-first)/combined
}

// floatBox is a float's box now.
func (c *Client) floatBox(key string) layout.Rect {
	if c.hl == nil {
		return layout.Rect{}
	}
	if pl := c.hl.res.Places[key]; pl != nil {
		return rectOf(pl.Box)
	}
	return layout.Rect{}
}

// resizeFloat drags a float's edge or corner.
func (c *Client) resizeFloat(e edgeHit, d *dragState, x, y int) {
	b := d.box
	dx, dy := x-d.x0, y-d.y0
	if strings.Contains(e.sides, "l") {
		b.X, b.W = b.X+dx, b.W-dx
	}
	if strings.Contains(e.sides, "r") {
		b.W += dx
	}
	if strings.Contains(e.sides, "t") {
		b.Y, b.H = b.Y+dy, b.H-dy
	}
	if strings.Contains(e.sides, "b") {
		b.H += dy
	}
	b.W, b.H = max(b.W, 12), max(b.H, 4)
	c.moveFloat(e.key, b.X, b.Y, b.W, b.H)
}

// moveFloat places a float at a box (cells).
func (c *Client) moveFloat(key string, x, y, w, h int) {
	hl := c.hl
	x = min(max(x, 0), max(hl.w-w, 0))
	y = min(max(y, 0), max(hl.h-h, 0))
	if key == dtKey {
		c.dtLay.Dock, c.dtLay.FX, c.dtLay.FY, c.dtLay.FW, c.dtLay.FH = "float", max(x, 1), y, w, h
		return
	}
	fw, fh := float64(hl.w), float64(hl.h)
	c.hostProfile().FloatAt(key, wm.Rect{X: float64(x) / fw, Y: float64(y) / fh, W: float64(w) / fw, H: float64(h) / fh},
		wm.Rect{X: float64(x), Y: float64(y), W: float64(w), H: float64(h)})
}

// drawDragFeedback highlights the hovered edge and, during a title drag, the drop target.
func (c *Client) drawDragFeedback(g *layout.Grid, over []bool) {
	accent := layout.Attr{BG: dtWarn}
	if c.hover.on && c.drag == nil {
		r := c.hover.hit.r
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				if x >= 0 && y >= 0 && x < g.W && y < g.H {
					cl := g.At(x, y)
					cl.A.BG = accent.BG
					g.Set(x, y, cl)
					over[y*g.W+x] = true
				}
			}
		}
	}
	d := c.drag
	if d == nil || d.drop == "" || c.hl == nil {
		return
	}
	w, h := c.hl.w, c.hl.h
	var r layout.Rect
	switch d.drop {
	case "left":
		r = layout.Rect{W: w / 4, H: h}
	case "right":
		r = layout.Rect{X: w - w/4, W: w / 4, H: h}
	case "top":
		r = layout.Rect{W: w, H: h / 4}
	case "bottom":
		r = layout.Rect{Y: h - h/4, W: w, H: h / 4}
	case "float":
		r = layout.Rect{X: w / 4, Y: h / 4, W: w / 2, H: h / 2}
	}
	// a dashed ghost outline where it will land
	for x := r.X; x < r.X+r.W; x++ {
		for _, y := range []int{r.Y, r.Y + r.H - 1} {
			if x < g.W && y < g.H && y >= 0 {
				g.Set(x, y, layout.Cell{R: '┄', A: layout.Attr{FG: dtWarn, BG: dtBg, Bold: true}})
				over[y*g.W+x] = true
			}
		}
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		for _, x := range []int{r.X, r.X + r.W - 1} {
			if x < g.W && y < g.H && x >= 0 {
				g.Set(x, y, layout.Cell{R: '┆', A: layout.Attr{FG: dtWarn, BG: dtBg, Bold: true}})
				over[y*g.W+x] = true
			}
		}
	}
}

// ---- popups: the emoji picker and the shortcode list (not clickable before) ----

// addPopupHits makes the emoji picker's tabs and grid, and the shortcode list's rows, clickable.
func (c *Client) addPopupHits() {
	if d := c.dlg; d != nil && (d.sizeW != c.ui.W || d.sizeH != c.ui.OutRows()) {
		c.dlgRefresh() // the screen was resized: lay the dialog out again
	}
	if p := c.emo.picker; p != nil {
		g, ok := c.pickerGeom()
		if !ok {
			return
		}
		// the categories (row 2), drawn from the first that fits as pickerDraw does
		first := 0
		for {
			width := 0
			for i := first; i <= p.cat && i < len(pickerCats); i++ {
				width += len(pickerCats[i].label) + 3
			}
			if width <= g.w-4 || first >= p.cat {
				break
			}
			first++
		}
		x := 2
		if first > 0 {
			x++
		}
		for i := first; i < len(pickerCats); i++ {
			lw := len(pickerCats[i].label) + 2
			if x+lw > g.w-3 {
				break
			}
			cat := i
			c.hits = append(c.hits, hitRegion{r: layout.Rect{X: g.x + x, Y: g.y + 2, W: lw, H: 1}, click: func() {
				if p := c.emo.picker; p != nil {
					p.query, p.cat, p.sel, p.top = "", cat, 0, 0
					c.pickerRefresh()
				}
			}})
			x += lw + 1
		}
		per := g.cols
		if p.auto != nil {
			per = 1
		}
		for r := 0; r < g.rows; r++ {
			for col := 0; col < per; col++ {
				i := (p.top+r)*per + col
				if i >= len(p.list) {
					break
				}
				rect := layout.Rect{X: g.x + 2 + col*cellW, Y: g.y + gridTop + r, W: cellW, H: 1}
				if p.auto != nil {
					rect = layout.Rect{X: g.x + 2, Y: g.y + gridTop + r, W: g.w - 4, H: 1}
				}
				idx := i
				c.hits = append(c.hits, hitRegion{r: rect, click: func() { c.pickerClick(idx) }, wheel: func(d int) {
					if p := c.emo.picker; p != nil {
						p.top = max(p.top+d, 0)
						c.pickerRefresh()
					}
				}})
			}
		}
		return
	}
	if sg := c.emo.sug; sg != nil && c.ui.OverlayAt.W > 0 {
		o := c.ui.OverlayAt
		for i := range sg.list {
			idx := i
			c.hits = append(c.hits, hitRegion{r: layout.Rect{X: o.X + 1, Y: o.Y + 1 + i, W: o.W - 2, H: 1}, click: func() {
				if sg := c.emo.sug; sg != nil && idx < len(sg.list) {
					sg.sel = idx
					c.suggestInsert(sg)
				}
			}})
		}
	}
}

// pickerClick is a click on an emoji: it is inserted and the picker closes, as Enter does.
func (c *Client) pickerClick(i int) {
	p := c.emo.picker
	if p == nil || p.why != "" || i >= len(p.list) {
		return
	}
	c.pickerInsert(p.list[i].Char)
	c.closeEmojiPicker()
}
