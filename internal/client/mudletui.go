// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// mudletui.go: Mudlet's windows (labels, miniconsoles, gauges, user windows; waypointmu
// lang/lua/mudlet phase 2) in wpmu's screen. A world in Mudlet mode shows them through its window
// manager (the one /js uses); wpmu draws only the Mudlet windows of the foreground world, with
// waypointmu's front/tui, as a layer over the output: cells an element paints cover the game text,
// the rest shows it. Mudlet's borders (setBorderTop, ...) shrink the text to the rectangle inside
// them, in whole cells. A left click on a label with a callback runs it; the terminal reports
// clicks while such a label is shown (%cmcp_mouse off turns that off too).

import (
	"math"
	"strings"

	"github.com/waypointmu/waypointmu/front/tui"
	"github.com/waypointmu/waypointmu/lang/lua/mudlet"
	wui "github.com/waypointmu/waypointmu/ui"
	"github.com/waypointmu/waypointmu/ui/wm"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

// mudletUI is what the last frame drew of the foreground world's Mudlet windows.
type mudletUI struct {
	world   string
	eld     *elDragState // a script's element window being dragged (wmel.go)
	targets []tui.Target
	entry   entryState // the text box of a package window the keyboard is in (entry.go)
	headW   float64
	headH   float64
}

// mudletWM is a Mudlet-mode world's window manager (created with the JS stage on first use).
func (c *Client) mudletWM(world string) *wm.WM {
	st, err := c.jsStageGet()
	if err != nil {
		return nil
	}
	return c.jsWM(st, world)
}

// mudletUIEvent hands a widget event of a Mudlet layer (owner "mudlet:<world>") to that layer.
func (c *Client) mudletUIEvent(o wui.Owner, e wui.Event) bool {
	world, ok := strings.CutPrefix(string(o), "mudlet:")
	if !ok || c.ls == nil {
		return false
	}
	if l := c.ls.mudlet[world]; l != nil {
		l.UIEvent(e)
		c.scheduleRender()
	}
	return true
}

// mudletResized tells every Mudlet layer the window size changed (sysWindowResizeEvent).
func (c *Client) mudletResized() {
	if c.ls == nil {
		return
	}
	for _, l := range c.ls.mudlet {
		l.Resized()
	}
}

// mudletSyncSurface draws the foreground world's Mudlet windows, script elements and the windows
// of packages (cairn's) into the UI's surface (after a GMCP+ screen, which wins when both exist).
func (c *Client) mudletSyncSurface() {
	c.mui.targets = nil
	if c.ui.Surf != nil || !c.ui.Visual || c.fg() == nil || c.js == nil || c.textOnly() {
		return
	}
	world := c.fg().scriptWorld()
	var l *mudlet.Layer
	if c.ls != nil {
		l = c.ls.mudlet[world]
	}
	m := c.js.wms[world]
	if m == nil || (l == nil && !hasElementWindows(m) && !hasScriptWindows(m)) {
		return // no Mudlet windows, script elements (wmel.go) or package windows
	}
	w, h := c.ui.W, c.ui.OutRows()
	if c.mui.world != world || c.mui.headW != float64(w) || c.mui.headH != float64(h) {
		c.mui.world, c.mui.headW, c.mui.headH = world, float64(w), float64(h)
		m.AttachHead(c.jsHeadInfo())
	}
	sc, err := tui.SceneFromWM(m, tuiHead)
	if err != nil {
		return
	}
	views := sc.Views[:0]
	for _, v := range sc.Views {
		if (l != nil && mudlet.IsWindowID(v.Window)) || isElementWindow(v.Window) || isScriptWindow(v.Window, v.Owner) {
			views = append(views, v)
		}
	}
	sc.Views = views
	var b [4]int
	if l != nil {
		b = l.Borders()
	}
	b = reservedBorders(b, views, float64(w)*wui.Nominal.CellW, float64(h)*wui.Nominal.CellH)
	if len(views) == 0 && b == [4]int{} {
		return
	}
	sc.Head.W, sc.Head.H = float64(w), float64(h)
	sc.NoArt = c.asciiOnly() || c.ui.Depth < 256 || c.readerOn() // no character art without UTF-8 and 256 colours
	mapTier := tui.MapTierFor(c.jsCaps())
	sc.Map = &mapTier
	buf, targets := tui.Compose(sc)
	grid := layout.NewGrid(w, h)
	over := make([]bool, w*h)
	for y := range min(h, buf.H) {
		for x := range min(w, buf.W) {
			ce := buf.At(x, y)
			if ce.Window == "" {
				continue
			}
			over[y*w+x] = true
			grid.Cells[y*w+x] = tuiCell(ce)
		}
	}
	for _, v := range views { // element windows' chrome, over their boxes (wmel.go)
		drawElementChrome(grid, over, v.Placement, v.Title)
	}
	// borders in cells (8 x 16 px each), the text inside them
	cw, ch := wui.Nominal.CellW, wui.Nominal.CellH
	top := int(math.Round(float64(b[0]) / ch))
	right := int(math.Round(float64(b[1]) / cw))
	bottom := int(math.Round(float64(b[2]) / ch))
	left := int(math.Round(float64(b[3]) / cw))
	text := layout.Rect{X: left, Y: top, W: max(w-left-right, 1), H: max(h-top-bottom, 1)}
	if l == nil {
		// a package's docked or tiled window takes its room from the game text
		for _, p := range sc.Arrange.Windows {
			if p.Window == wm.ConsoleID && !p.Hidden && p.Box.W >= 1 && p.Box.H >= 1 {
				text = rectOf(p.Box)
			}
		}
	}
	c.entryPaint(grid, world, targets)
	c.ui.Surf = &ui.Surface{Grid: grid, Text: text, Over: over, Images: c.surfaceImages(buf, mapTier.Images)}
	c.mui.targets = targets
	els := false
	for _, v := range views {
		els = els || isElementWindow(v.Window)
	}
	c.mouseWant = len(targets) > 0 || els // asked for at the end of the frame (wmhost.go); element windows drag
}

// kittyMapImage is the kitty image id of the map's picture.
const kittyMapImage = 0x77706d75

// surfaceImages are the pictures of a composed frame (a map's tiles view) for the screen, in the
// terminal's own protocol. One is shown: the first that nothing covers.
func (c *Client) surfaceImages(buf *tui.Buffer, proto string) []ui.SurfaceImage {
	for i := range buf.Images {
		im := &buf.Images[i]
		if !im.Visible(buf) {
			continue
		}
		out := ui.SurfaceImage{X: im.Rect.X, Y: im.Rect.Y, W: im.Rect.W, H: im.Rect.H, Key: proto + im.Key,
			Draw: func() string { return im.Sequence(proto, kittyMapImage) }}
		if proto == "kitty" {
			out.Drop = tui.KittyDelete(kittyMapImage)
		}
		return []ui.SurfaceImage{out}
	}
	return nil
}

// tuiCell converts a front/tui cell to one of wpmu's (a wide rune's right half is R 0).
func tuiCell(ce tui.Cell) layout.Cell {
	out := layout.Cell{R: ce.R}
	if ce.Cont {
		out.R = 0
	}
	if ce.HasFG {
		out.A.FG = layout.Color{Kind: layout.RGB, R: ce.FG.R, G: ce.FG.G, B: ce.FG.B}
	}
	if ce.HasBG {
		out.A.BG = layout.Color{Kind: layout.RGB, R: ce.BG.R, G: ce.BG.G, B: ce.BG.B}
	}
	out.A.Bold = ce.Attr&tui.Bold != 0
	out.A.Dim = ce.Attr&tui.Dim != 0
	out.A.Italic = ce.Attr&tui.Italic != 0
	out.A.Underline = ce.Attr&tui.Underline != 0
	out.A.Reverse = ce.Attr&tui.Reverse != 0
	return out
}

// mudletClick activates the Mudlet label under a left click; false when there is none.
func (c *Client) mudletClick(x, y int) bool {
	if c.js == nil {
		return false
	}
	m := c.js.wms[c.mui.world]
	if m == nil {
		return false
	}
	// the topmost target under the pointer (targets come in drawing order)
	for i := len(c.mui.targets) - 1; i >= 0; i-- {
		t := c.mui.targets[i]
		if x < t.Rect.X || y < t.Rect.Y || x >= t.Rect.X+t.Rect.W || y >= t.Rect.Y+t.Rect.H || len(t.Events) == 0 {
			continue
		}
		tree, ok := m.WindowTree(t.Window)
		if !ok {
			return false
		}
		px := float64(x-t.Rect.X)*wui.Nominal.CellW + wui.Nominal.CellW/2
		py := float64(y-t.Rect.Y)*wui.Nominal.CellH + wui.Nominal.CellH/2
		v := map[string]wui.Value{"x": px, "y": py, "globalX": float64(x) * wui.Nominal.CellW, "globalY": float64(y) * wui.Nominal.CellH,
			"button": "LeftButton"}
		if t.Widget == "input" {
			c.entryOpen(tree, t)
			return true
		}
		_ = c.js.trees.Emit(tree, t.Node, t.Events[0], v)
		c.scheduleRender()
		return true
	}
	return false
}

// reservedBorders is b (top, right, bottom, left px) widened to what main-area layers keep for
// themselves (wpmu.ui.el.reserve): at most 30% of a side, so most of the game text always shows.
func reservedBorders(b [4]int, views []wm.View, w, h float64) [4]int {
	for _, v := range views {
		if !strings.HasPrefix(v.Window, "elmain:") || v.Root == nil {
			continue
		}
		in, _ := v.Root.Props["inset"].(map[string]wui.Value)
		for i, side := range []string{"top", "right", "bottom", "left"} {
			px, _ := in[side].(float64)
			room := h
			if i%2 == 1 {
				room = w
			}
			b[i] = max(b[i], int(min(px, room*0.3)))
		}
	}
	return b
}
