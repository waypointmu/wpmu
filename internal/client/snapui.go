// SPDX-License-Identifier: GPL-3.0-or-later

package client

// snapui.go: package widgets in the terminal. Every window a package opens beside the game text is
// a widget in the client's arrangement (snaptree.go): it has the GMCP+ widgets' title bar
// (panelchrome.go) with collapse, float, zoom and close, it is a place in the focus ring, and it
// is moved and resized with the mouse, with ^X w, or with /snapregions. Where widgets are is the
// player's: a window's own dock and size are not used.

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/waypointmu/waypointmu/front/tui"
	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/wm"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/keyname"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

// snapSyncSurface draws the foreground world's widgets and gives the game text what they leave.
func (c *Client) snapSyncSurface() {
	c.snap.drawn = false
	if c.ui.Surf != nil || !c.ui.Visual || c.fg() == nil {
		return
	}
	world := c.fg().scriptWorld()
	if c.snap.world != world {
		c.snap = snapState{world: world}
	}
	c.adoptArrangement(world)
	widgets := c.snapCollect()
	c.snap.widgets = widgets
	c.checkPkgLayout(world, widgets)
	// the game's view switch has its row over the widgets (gpview.go)
	arranged := c.gpArranged(c.fg())
	if len(widgets) == 0 && c.snap.edit == nil && !arranged {
		c.snap.menu = nil
		c.snap.shown = c.snap.shown[:0]
		return
	}
	if m := c.fgWM(); m != nil {
		if w, h := c.ui.W, c.ui.OutRows(); c.mui.world != world || c.mui.headW != float64(w) || c.mui.headH != float64(h) {
			c.mui.world, c.mui.headW, c.mui.headH = world, float64(w), float64(h)
			m.AttachHead(c.jsHeadInfo())
		}
	}
	w, h := c.ui.W, c.ui.OutRows()
	if w < 20 || h < 5 {
		return
	}
	top := 0
	if arranged {
		top = c.gpViewBar(c.fg(), w).Grid.H
	}
	c.snap.top = top
	grid, over := layout.NewGrid(w, h-top), make([]bool, w*(h-top))
	text := c.snapDraw(widgets, grid, over)
	if top > 0 {
		grid, over = c.gpViewRow(grid, over)
		text.Y += top
		for i := range c.snap.images {
			c.snap.images[i].Y += top
		}
	}
	c.snap.drawn = true
	c.ui.Surf = &ui.Surface{Grid: grid, Text: text, Over: over, Images: c.snap.images}
	c.mouseWant = true
}

func (c *Client) snapDrawn() bool { return c.snap.drawn }

// snapWidget is one widget that can be arranged, whoever supplies it.
type snapWidget struct {
	key, id, title, role string
	zone                 string // where its source suggests it starts: an edge, or ""
	cols                 int    // the width in cells it asks for, 0 for none
	pkg                  bool   // a package's or script's window: its bar says so
	bare                 bool   // it asks for no title bar (the player's choice wins)
	origin               string // the package's id, "" for none
	src                  widgetSource
}

// widgetSource supplies widgets to the arrangement and draws what is inside them. Placement,
// title bars, the mouse, /widget and /snapregion know widgets only through this.
type widgetSource interface {
	// widgets lists what the source has to show in the foreground world now.
	widgets(c *Client) []snapWidget
	// draw paints one widget into r of g, border included (the title bar is drawn over its top
	// row afterwards), and returns what in it can be clicked.
	draw(c *Client, w snapWidget, r layout.Rect, focused bool, g *layout.Grid) []snapHit
	// moved tells the source which named region (or "float") the player put the widget in, for a
	// source that keeps its own list; remove takes the widget away when the source has a way of
	// its own to, and reports whether it did. Otherwise the arrangement closes it.
	moved(c *Client, w snapWidget, zone string)
	remove(c *Client, w snapWidget) (bool, error)
}

// snapHit is something clickable inside a widget.
type snapHit struct {
	r     layout.Rect
	click func()
	owner string // the widget whose box it is in
}

func snapRank(w snapWidget) int {
	switch strings.ToLower(w.role) {
	case "map", "mapper":
		return 0
	case "vitals", "status":
		return 1
	case "chat":
		return 3
	}
	return 2
}

// snapShown is one widget box of the last frame: a region with its tabs, or a float.
type snapShown struct {
	region    string   // "" for a float
	tabs      []string // widget keys present
	active    string
	rect      layout.Rect
	float     bool
	collapsed bool
	parts     []barPart
}

// snapState is the terminal's side of the arrangement.
type snapState struct {
	world     string
	drawn     bool
	widgets   []snapWidget
	area      layout.Rect
	arr       *snapArr   // what the last frame drew
	solved    snapSolved // and where
	shown     []snapShown
	zoom      string
	hits      []snapHit
	images    []ui.SurfaceImage // a map drawn as a picture, on a terminal that shows them
	undo      []json.RawMessage
	mode      *snapMode
	edit      *snapEdit
	drag      *snapDrag
	button    layout.Rect // the status line's Layout button
	menu      *snapMenu   // a panel's menu
	hidden    int         // panels not on the screen, as the button says
	top       int         // rows above the arrangement (the view switch); its cells start there
	hover     string      // the widget whose title row the pointer is on
	viewFocus string      // the view switch's control that has the keyboard
	// where the pointer is, in the arrangement's cells, while it is followed (motion reports);
	// lit is the package control under it, pills whether any is drawn.
	px, py, lit int
	pointed     bool
	pills       bool
}

// snapMode is ^X w on a widget.
type snapMode struct {
	key   string
	was   json.RawMessage
	world string
}

// snapEdit is the region editor.
type snapEdit struct {
	arr  *snapArr
	sel  string
	bar  []snapButton
	drag *snapDrag
}

type snapButton struct {
	verb string
	r    layout.Rect
}

// snapDrag is a press on a title bar, a border or a float's corner, until the release.
type snapDrag struct {
	kind   string // move | split | corner | swap
	key    string
	verb   string // a button or tab under the press: it is a click if nothing moved
	x0, y0 int
	moved  bool
	split  snapSplitter
	from   layout.Rect
	work   *snapArr // the arrangement as the drag has it
	was    *snapArr
	drop   snapDrop
}

type snapDrop struct {
	kind, target, edge string
	r                  layout.Rect
	label              string
}

var snapYellow = layout.Color{Kind: layout.RGB, R: 240, G: 200, B: 40}

// snapSources are where widgets come from: packages' own windows, and what a GMCP+ game offers.
var snapSources = []widgetSource{pkgWidgets{}, gpWidgets{}}

// snapCollect lists the foreground world's widgets from every source, in default order.
func (c *Client) snapCollect() []snapWidget {
	if c.fg() == nil || !c.ui.Visual {
		return nil
	}
	if c.ls != nil && c.ls.mudlet[c.fg().scriptWorld()] != nil {
		return nil // a Mudlet-mode world's windows are the package's own to place
	}
	var out []snapWidget
	for _, src := range snapSources {
		for _, w := range src.widgets(c) {
			if pp := c.hostProfile().Panels[w.key]; pp != nil && pp.Hidden {
				continue
			}
			w.src = src
			out = append(out, w)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := snapRank(out[i]), snapRank(out[j]); a != b {
			return a < b
		}
		return out[i].key < out[j].key
	})
	return out
}

// pkgWidgets are the windows packages and scripts open beside the text (JS and Lua).
type pkgWidgets struct{}

func (pkgWidgets) widgets(c *Client) []snapWidget {
	m := c.fgWM()
	if m == nil {
		return nil
	}
	var out []snapWidget
	for _, win := range m.Windows("") {
		if !isScriptWindow(win.Spec.ID, win.Owner) || win.Hidden || win.Minimised || win.Hosted() || win.Tree == "" {
			continue
		}
		switch win.Spec.Surface {
		case "", wm.Dock, wm.Float, wm.Tile:
		default:
			continue
		}
		zone := win.Spec.Dock
		if r := c.userWidgets().RegionFor(string(win.Owner)); r != "" {
			zone = r
		}
		if zone == "right" {
			zone = "" // the default anyway
		}
		cols := 0
		if v, ok := strings.CutSuffix(win.Spec.Size.W, "c"); ok {
			cols = min(atoi(v, 0), 200)
		}
		origin, _ := strings.CutPrefix(string(win.Owner), "pkg:")
		if origin == string(win.Owner) || strings.Contains(origin, "~") {
			origin = "" // a script of the player's own
		}
		title := panelName(win.Spec.Title, origin, win.Spec.ID)
		if c.showPackageName(origin) {
			title += " (" + origin[strings.LastIndex(origin, "/")+1:] + ")"
		}
		out = append(out, snapWidget{key: m.PanelKey(win), id: win.Spec.ID, title: title,
			role: win.Spec.Role, zone: zone, cols: cols, pkg: true, origin: origin, bare: c.windowUntitled(m, win.Spec)})
	}
	return out
}

func (pkgWidgets) draw(c *Client, w snapWidget, r layout.Rect, focused bool, g *layout.Grid) []snapHit {
	m := c.fgWM()
	if m == nil {
		return nil
	}
	sc, err := tui.SceneFromWM(m, tuiHead)
	if err != nil {
		return nil
	}
	win, ok := m.WindowTree(w.id)
	if !ok {
		return nil
	}
	t, ok := c.js.trees.Tree(win)
	if !ok || t.Root == nil {
		return nil
	}
	sc.Head.W, sc.Head.H = float64(g.W), float64(g.H)
	sc.NoArt = c.asciiOnly() || c.ui.Depth < 256 || c.readerOn()
	tier := tui.MapTierFor(c.jsCaps())
	sc.Map = &tier
	sc.Frame = nil
	sc.Pointed, sc.PointerX, sc.PointerY = c.snap.pointed, c.snap.px, c.snap.py
	sc.Arrange.Focus = ""
	if focused {
		sc.Arrange.Focus = w.id
	}
	sc.Views = []wm.View{{Root: wm.ApplyVariants(sc.Head, t.Root), Placement: wm.Placement{Window: w.id, Surface: wm.Dock, Spec: wm.WindowSpec{ID: w.id},
		Box: wm.Rect{X: float64(r.X), Y: float64(r.Y), W: float64(r.W), H: float64(r.H)}}}}
	buf, targets := tui.Compose(sc)
	for y := r.Y; y < r.Y+r.H && y < buf.H; y++ {
		for x := r.X; x < r.X+r.W && x < buf.W; x++ {
			g.Set(x, y, tuiCell(buf.At(x, y)))
		}
	}
	c.entryPaint(g, c.fg().scriptWorld(), targets)
	if len(c.snap.images) == 0 && c.snap.edit == nil && c.snap.drag == nil {
		c.snap.images = c.surfaceImages(buf, tier.Images)
	}
	var hits []snapHit
	for _, tg := range targets {
		if len(tg.Events) == 0 {
			continue
		}
		c.snap.pills = c.snap.pills || !sc.NoArt
		hits = append(hits, snapHit{r: layout.Rect{X: tg.Rect.X, Y: tg.Rect.Y, W: tg.Rect.W, H: tg.Rect.H}, click: func() {
			c.mui.world, c.mui.targets = c.fg().scriptWorld(), []tui.Target{tg}
			c.mudletClick(tg.Rect.X, tg.Rect.Y)
		}})
	}
	return hits
}

// gpWidgets are the widgets a GMCP+ game offers and the player has added, while they are shown on
// their own (a full screen of the game's lays its own parts out).
type gpWidgets struct{}

func (gpWidgets) widgets(c *Client) []snapWidget {
	s := c.fg()
	if !c.gpArranged(s) || c.gpModel(s.gpv).Presentation == gplus.TextOnly {
		return nil
	}
	var out []snapWidget
	for _, p := range c.gpModel(s.gpv).Widgets {
		zone := p.Zone
		if zone == gplus.ZoneFloat || zone == gplus.ZoneRight {
			zone = ""
		}
		out = append(out, snapWidget{key: p.ID, id: p.ID, title: p.Name, zone: zone, bare: !p.TitleBar})
	}
	return out
}

func (gpWidgets) draw(c *Client, w snapWidget, r layout.Rect, focused bool, g *layout.Grid) []snapHit {
	s := c.fg()
	v := s.gpv
	in := 1 // the frame: none round a widget with no title bar
	if c.snapBare(c.snapNow(), w.key) {
		in = 0
	}
	res := gpcell.WidgetBody(c.gpModel(v), w.id, gpcell.Options{W: max(r.W-2*in, 1), H: max(r.H-2*in, 1), Depth: c.ui.Depth, ASCII: c.asciiOnly(), State: v.state, Viewscreen: c.gpViewscreen(s, v), Art: v.drawing, Image: v.image, Pixels: c.gpPixels(v), Motion: c.gpMotion(), Clock: v.clock})
	a := layout.Attr{Dim: true}
	h, vv, bl, br := '─', '│', '╰', '╯'
	if c.asciiOnly() {
		h, vv, bl, br = '-', '|', '+', '+'
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			cl := layout.Cell{R: ' '}
			switch {
			case in == 0:
				if cx, cy := x-r.X, y-r.Y; res.Grid != nil && cx < res.Grid.W && cy < res.Grid.H {
					cl = res.Grid.At(cx, cy)
				}
			case y == r.Y+r.H-1 && x == r.X:
				cl = layout.Cell{R: bl, A: a}
			case y == r.Y+r.H-1 && x == r.X+r.W-1:
				cl = layout.Cell{R: br, A: a}
			case y == r.Y+r.H-1:
				cl = layout.Cell{R: h, A: a}
			case x == r.X || x == r.X+r.W-1:
				cl = layout.Cell{R: vv, A: a}
			default:
				if cx, cy := x-r.X-1, y-r.Y-1; res.Grid != nil && cx >= 0 && cy >= 0 && cx < res.Grid.W && cy < res.Grid.H {
					cl = res.Grid.At(cx, cy)
				}
			}
			g.Set(x, y, cl)
		}
	}
	var hits []snapHit
	for _, k := range res.Controls {
		if k.Rect.W <= 0 || k.Rect.H <= 0 || k.Kind == "title" || k.Kind == "close" {
			continue
		}
		hits = append(hits, snapHit{r: layout.Rect{X: r.X + in + k.Rect.X, Y: r.Y + in + k.Rect.Y, W: k.Rect.W, H: k.Rect.H}, click: func() { c.gpActivate(s, k) }})
	}
	return hits
}

// gpArranged reports whether s's GMCP+ presentation has no screen, so the arrangement shows it:
// the game's widgets and the player's own, or in the text view the player's own alone.
func (c *Client) gpArranged(s *Session) bool {
	if s == nil || s.gpv == nil || s.gpv.off || len(s.gpv.world.Packages()) == 0 {
		return false
	}
	m := c.gpModel(s.gpv)
	if len(m.Screens) > 0 {
		return false
	}
	if m.Presentation != gplus.TextOnly && len(m.Widgets) > 0 {
		return true
	}
	return len((pkgWidgets{}).widgets(c)) > 0
}

// snapStored is the world's saved arrangement, nil when the player has not arranged anything.
func (c *Client) snapStored() *snapArr {
	raw := c.hostProfile().Widgets
	if len(raw) == 0 {
		return nil
	}
	a, err := decodeSnapArr(raw)
	if err != nil {
		return nil
	}
	_, keys := c.snapAliases()
	a.rename(keys)
	a.spread(c.snapKeys())
	return a
}

// snapAliases are the two names of each package window: its key here, and "win:<id>", which the
// graphical client and a package's own layout use. The arrangement is kept with the second.
func (c *Client) snapAliases() (byKey, byWin map[string]string) {
	byKey, byWin = map[string]string{}, map[string]string{}
	seen := map[string]int{}
	for _, w := range c.snap.widgets {
		if w.pkg {
			seen[w.id]++
		}
	}
	for _, w := range c.snap.widgets {
		if w.pkg && seen[w.id] == 1 { // two packages with one window id keep their full keys
			byKey[w.key], byWin["win:"+w.id] = "win:"+w.id, w.key
		}
	}
	return byKey, byWin
}

// snapDefault is where widgets go before anyone has arranged them: stacked on the right edge,
// more than four of them along the top as well; a narrow terminal has them on top or not at all.
func snapDefault(cols int, keys []string) *snapArr {
	a := snapStart(cols)
	switch {
	case cols < 60:
		return newSnapArr(textNode())
	case cols < 100:
		return snapNarrow(a, keys)
	}
	return a
}

// snapNarrow is an arrangement for a terminal with no room beside the text: everything along the top.
func snapNarrow(a *snapArr, keys []string) *snapArr {
	n := newSnapArr(textNode())
	n.Closed, n.Collapsed, n.Input, n.Locked = a.Closed, a.Collapsed, a.Input, a.Locked
	var open []string
	for _, k := range keys {
		if !slices.Contains(n.Closed, k) {
			open = append(open, k)
		}
	}
	cols := min(len(open), 3)
	if cols == 0 {
		return n
	}
	var kids []*snapNode
	var sizes []float64
	for i := 0; i < cols; i++ {
		id, name := "top", "Top"
		if i > 0 {
			id, name = fmt.Sprintf("top-%d", i+1), fmt.Sprintf("Top %d", i+1)
		}
		kids = append(kids, regionNode(id, name))
		sizes = append(sizes, 1/float64(cols))
	}
	for i, k := range open {
		kids[i%cols].Tabs = append(kids[i%cols].Tabs, k)
	}
	n.Root = splitNode("col", []float64{0.55, 0.45}, splitNode("row", sizes, kids...).normalize(), textNode())
	return n
}

func (c *Client) snapKeys() []string {
	var out []string
	for _, w := range c.snap.widgets {
		out = append(out, w.key)
	}
	return out
}

// snapNow is the arrangement to change: what is on the screen, with every widget placed.
func (c *Client) snapNow() *snapArr {
	a := c.snapStored()
	if a == nil {
		a = snapDefault(c.ui.W, c.snapKeys())
	}
	c.snapPlace(a)
	return a
}

func (c *Client) snapSave(a *snapArr) {
	b, err := json.Marshal(a)
	if err != nil {
		return
	}
	if kept, err := decodeSnapArr(b); err == nil { // a copy: a stays in this screen's names
		byKey, _ := c.snapAliases()
		kept.rename(byKey)
		if b, err = json.Marshal(kept); err != nil {
			return
		}
	}
	defer c.arrangementChanged(c.snap.world)
	// /widget undo goes back to what there was before
	c.snap.undo = append(c.snap.undo, slices.Clone(c.hostProfile().Widgets))
	if len(c.snap.undo) > 30 {
		c.snap.undo = c.snap.undo[1:]
	}
	c.hostProfile().Widgets = b
	c.saveWorldProfile()
	c.afterTask()
}

func (c *Client) snapWidget(key string) (snapWidget, bool) {
	for _, w := range c.snap.widgets {
		if w.key == key {
			return w, true
		}
	}
	return snapWidget{}, false
}

// snapRef finds a widget by key, window id or title.
func (c *Client) snapRef(ref string) (snapWidget, bool) {
	for _, w := range c.snap.widgets {
		if strings.EqualFold(w.key, ref) || strings.EqualFold(w.id, ref) || strings.EqualFold(w.title, ref) ||
			strings.EqualFold(strings.ReplaceAll(w.title, " ", "-"), ref) {
			return w, true
		}
	}
	return snapWidget{}, false
}

// snapRing are the widgets on the screen as places of the focus ring.
func (c *Client) snapRing() []wm.RingPlace {
	if c.ui == nil || !c.ui.Visual || c.fg() == nil || c.snap.world != c.fg().scriptWorld() {
		return nil
	}
	var out []wm.RingPlace
	for _, s := range c.snap.shown {
		r := s.rect
		out = append(out, wm.RingPlace{Key: s.active, Cycle: true, Box: wm.Rect{X: float64(r.X), Y: float64(r.Y), W: float64(r.W), H: float64(r.H)}})
	}
	return out
}

func (c *Client) snapFocused() string {
	if c.wfocus == "" || c.wfocus == "world" {
		return ""
	}
	for _, p := range c.snapRing() {
		if p.Key == c.wfocus {
			return p.Key
		}
	}
	return ""
}

// ---- drawing ----

// snapDisplay is the arrangement a frame of w columns shows.
func (c *Client) snapDisplay(w int) *snapArr {
	if e := c.snap.edit; e != nil {
		return e.arr
	}
	if d := c.snap.drag; d != nil && d.work != nil {
		return d.work
	}
	a := c.snapStored()
	if a == nil {
		a = snapDefault(w, c.snapKeys())
	} else if w < 60 {
		return newSnapArr(textNode())
	} else if w < 100 {
		a = snapNarrow(a, c.snapKeys())
	}
	c.snapPlace(a)
	return a
}

// snapPlace puts the widgets nobody has placed yet where their source suggests, else in the
// emptiest region.
func (c *Client) snapPlace(a *snapArr) {
	// before anyone has arranged anything, the right edge is as wide as a widget asks in cells
	if c.snapStored() == nil && a.Root.Kind == "split" && a.Root.Dir == "row" {
		for _, w := range c.snap.widgets {
			if rs := a.group("right"); w.cols > 0 && len(rs) > 0 && c.ui.W > 0 {
				p := float64(min(w.cols+2, c.ui.W*3/5)) / float64(c.ui.W)
				if p > a.Root.Sizes[len(a.Root.Sizes)-1] {
					a.sizeGroup(rs, p)
				}
			}
		}
	}
	a.cols, a.rows = c.ui.W, c.ui.H
	for _, w := range c.snap.widgets {
		if w.zone == "" || len(a.Root.regions()) == 0 || a.regionOf(w.key) != nil || slices.Contains(a.Closed, w.key) {
			continue
		}
		if _, fl := a.Floats[w.key]; fl {
			continue
		}
		if snapZoneOK(w.zone) {
			a.moveTo(w.key, w.zone, -1)
		}
	}
	a.place(c.snapKeys())
}

// snapDrawFit draws a box's panel. A docked one whose content ends well above the bottom of its
// place is closed there, so that no tall empty frame is left.
func (c *Client) snapDrawFit(w snapWidget, s snapShown, focus string, grid *layout.Grid, over []bool) []snapHit {
	r := s.rect
	images := len(c.snap.images)
	hits := w.src.draw(c, w, r, s.active == focus, grid)
	if c.snapBare(c.snapNow(), s.active) || s.float || c.snap.zoom != "" || c.snap.edit != nil || c.snap.drag != nil || len(c.snap.images) != images || r.H < 6 || r.W < 4 {
		return hits
	}
	last := r.Y
	for y := r.Y + 1; y < r.Y+r.H-1; y++ {
		for x := r.X + 1; x < r.X+r.W-1; x++ {
			if ch := grid.At(x, y).R; ch != ' ' && ch != 0 {
				last = y
				break
			}
		}
	}
	fit := max(last-r.Y+2, 4)
	if fit >= r.H-2 {
		return hits
	}
	clear := func(from int) {
		for y := from; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				grid.Set(x, y, layout.Cell{R: ' '})
			}
		}
	}
	clear(r.Y)
	short := r
	short.H = fit
	return w.src.draw(c, w, short, s.active == focus, grid)
}

// snapDraw draws the widgets of a frame into grid and returns where the game text goes.
func (c *Client) snapDraw(widgets []snapWidget, grid *layout.Grid, over []bool) layout.Rect {
	st := &c.snap
	if world := c.fg().scriptWorld(); st.world != world {
		*st = snapState{world: world}
	}
	st.widgets = widgets
	area := layout.Rect{W: grid.W, H: grid.H}
	a := c.snapDisplay(grid.W)
	st.arr, st.area = a, area
	present := func(tabs []string) []string {
		var out []string
		for _, t := range tabs {
			if _, ok := c.snapWidget(t); ok && !slices.Contains(a.Closed, t) {
				out = append(out, t)
			}
		}
		return out
	}
	activeOf := func(r *snapNode, tabs []string) string {
		if slices.Contains(tabs, r.Active) {
			return r.Active
		}
		return tabs[0]
	}
	editing := st.edit != nil
	dragging := st.drag != nil && st.drag.kind == "move" && st.drag.moved
	lay := area
	if editing {
		lay.H = max(area.H-2, 3)
	}
	st.solved = a.Root.solve(lay, func(n *snapNode) int {
		if n.Kind == "text" || editing || dragging && a.Mode == "snap" {
			return 0
		}
		tabs := present(n.Tabs)
		if len(tabs) == 0 {
			return -1
		}
		if slices.Contains(a.Collapsed, activeOf(n, tabs)) {
			return 1
		}
		return 0
	})
	st.shown = st.shown[:0]
	for _, r := range a.Root.regions() {
		tabs := present(r.Tabs)
		rc, ok := st.solved.rects[r.ID]
		if len(tabs) == 0 || !ok || rc.W < 4 || rc.H < 1 {
			continue
		}
		act := activeOf(r, tabs)
		col := slices.Contains(a.Collapsed, act)
		if col {
			rc.H = 1
		}
		st.shown = append(st.shown, snapShown{region: r.ID, tabs: tabs, active: act, rect: rc, collapsed: col})
	}
	var floats []string
	for k := range a.Floats {
		floats = append(floats, k)
	}
	sort.Strings(floats)
	for _, k := range floats {
		if len(present([]string{k})) == 0 {
			continue
		}
		b := a.Floats[k]
		rc := layout.Rect{W: min(max(int(b.W*float64(area.W)), 16), area.W), H: min(max(int(b.H*float64(area.H)), 4), area.H)}
		rc.X = min(max(int(b.X*float64(area.W)), 0), area.W-rc.W)
		rc.Y = min(max(int(b.Y*float64(area.H)), 0), area.H-rc.H)
		col := slices.Contains(a.Collapsed, k)
		if col {
			rc.H = 1
		}
		st.shown = append(st.shown, snapShown{tabs: []string{k}, active: k, rect: rc, float: true, collapsed: col})
	}
	text := area
	if rc, ok := st.solved.rects["text"]; ok {
		text = rc
	}
	if st.zoom != "" {
		i := slices.IndexFunc(st.shown, func(s snapShown) bool { return slices.Contains(s.tabs, st.zoom) })
		if i < 0 || editing {
			st.zoom = ""
		} else {
			z := st.shown[i]
			z.rect, z.active, z.collapsed, z.float = area, st.zoom, false, true
			st.shown = []snapShown{z}
		}
	}

	focus := c.snapFocused()
	st.hits, st.pills = st.hits[:0], false
	st.images = nil
	compose := func(float bool) {
		for _, s := range st.shown {
			if s.float != float || s.collapsed || s.rect.H < 3 {
				continue
			}
			w, _ := c.snapWidget(s.active)
			for y := s.rect.Y; y < s.rect.Y+s.rect.H; y++ {
				for x := s.rect.X; x < s.rect.X+s.rect.W; x++ {
					over[y*grid.W+x] = true
					grid.Cells[y*grid.W+x] = layout.Cell{R: ' '}
				}
			}
			for _, h := range c.snapDrawFit(w, s, focus, grid, over) {
				h.owner = s.active
				st.hits = append(st.hits, h)
			}
		}
	}
	ascii := c.asciiOnly()
	var shortKeys map[string]string
	if c.gpKeysShown() && c.fg().gpv != nil {
		shortKeys = c.gpWidgetKeys(c.fg())
	}
	bars := func(float bool) {
		for i := range st.shown {
			s := &st.shown[i]
			if s.float != float {
				continue
			}
			s.parts = nil
			// no title bar: it shows over the top row while pointed at or focused
			if len(s.tabs) == 1 && !s.collapsed && c.snapBare(a, s.active) && s.active != focus && s.active != st.hover {
				continue
			}
			var tabs []barTab
			for _, k := range s.tabs {
				w, _ := c.snapWidget(k)
				tabs = append(tabs, barTab{key: k, name: w.title, short: shortKeys[k], pkg: w.pkg})
			}
			state := barState{collapsed: s.collapsed, floating: s.float && st.zoom == "", held: a.Locked || slices.Contains(a.Pinned, s.active)}
			s.parts = drawPanelBar(grid, layout.Rect{X: s.rect.X, Y: s.rect.Y, W: s.rect.W, H: 1}, tabs, s.active, state, s.active == focus, ascii, c.ui.Depth)
			for x := s.rect.X; x < s.rect.X+s.rect.W; x++ {
				over[s.rect.Y*grid.W+x] = true
			}
		}
	}
	if st.zoom == "" {
		compose(false)
		bars(false)
	}
	compose(true)
	bars(true)
	if st.menu != nil && !editing {
		c.snapDrawMenu(grid, over)
	}
	if editing {
		c.snapDrawEditor(grid, over)
	}
	if dragging {
		c.snapDrawDrop(grid, over)
	}
	return text
}

func snapDotted(g *layout.Grid, over []bool, r layout.Rect, a layout.Attr, ascii bool) {
	h, v, tl, tr, bl, br := '┄', '┆', '┌', '┐', '└', '┘'
	if ascii {
		h, v, tl, tr, bl, br = '.', ':', '+', '+', '+', '+'
	}
	set := func(x, y int, ch rune) {
		if x >= 0 && y >= 0 && x < g.W && y < g.H {
			g.Set(x, y, layout.Cell{R: ch, A: a})
			over[y*g.W+x] = true
		}
	}
	x1, y1 := r.X+r.W-1, r.Y+r.H-1
	for x := r.X + 1; x < x1; x++ {
		set(x, r.Y, h)
		set(x, y1, h)
	}
	for y := r.Y + 1; y < y1; y++ {
		set(r.X, y, v)
		set(x1, y, v)
	}
	set(r.X, r.Y, tl)
	set(x1, r.Y, tr)
	set(r.X, y1, bl)
	set(x1, y1, br)
}

func snapText(g *layout.Grid, over []bool, x, y, maxX int, s string, a layout.Attr) int {
	for _, ch := range s {
		if x >= maxX || x >= g.W || y < 0 || y >= g.H {
			break
		}
		if x >= 0 {
			g.Set(x, y, layout.Cell{R: ch, A: a})
			over[y*g.W+x] = true
		}
		x++
	}
	return x
}

func (c *Client) snapDrawDrop(g *layout.Grid, over []bool) {
	a := layout.Attr{FG: snapYellow, Bold: true}
	d := c.snap.drag
	if d.work == nil && c.snap.arr.Mode == "snap" {
		for _, r := range c.snap.arr.Root.regions() {
			if rc, ok := c.snap.solved.rects[r.ID]; ok {
				snapDotted(g, over, rc, layout.Attr{FG: snapYellow, Dim: true}, c.asciiOnly())
			}
		}
	}
	if d.drop.kind == "" {
		return
	}
	snapDotted(g, over, d.drop.r, a, c.asciiOnly())
	lx := d.drop.r.X + max((d.drop.r.W-len(d.drop.label)-2)/2, 1)
	snapText(g, over, lx, d.drop.r.Y+d.drop.r.H/2, d.drop.r.X+d.drop.r.W-1, " "+d.drop.label+" ", layout.Attr{FG: layout.Color{Kind: layout.RGB}, BG: snapYellow, Bold: true})
}

// ---- the region editor ----

func (c *Client) snapEditOpen() bool {
	if c.fg() == nil || !c.ui.Visual {
		return false
	}
	if c.snap.world != c.fg().scriptWorld() {
		c.snap = snapState{world: c.fg().scriptWorld()}
	}
	a := c.snapNow()
	if len(a.Root.regions()) == 0 {
		a.insertBeside("text", "right", a.newRegion(), 0.32)
		a.place(c.snapKeys())
	}
	c.snap.mode, c.snap.drag, c.snap.zoom = nil, nil, ""
	c.snap.edit = &snapEdit{arr: a, sel: a.Root.regions()[0].ID}
	c.mudletWM(c.fg().scriptWorld())
	c.afterTask()
	return true
}

func (c *Client) snapDrawEditor(g *layout.Grid, over []bool) {
	e := c.snap.edit
	ascii := c.asciiOnly()
	area := c.snap.area
	for _, l := range e.arr.Root.leaves() {
		rc, ok := c.snap.solved.rects[l.leafKey()]
		if !ok || rc.W < 2 || rc.H < 2 {
			continue
		}
		for y := rc.Y; y < rc.Y+rc.H; y++ {
			for x := rc.X; x < rc.X+rc.W; x++ {
				g.Set(x, y, layout.Cell{R: ' '})
				over[y*g.W+x] = true
			}
		}
		a := layout.Attr{FG: snapYellow}
		if l.leafKey() == e.sel {
			a.Bold = true
		}
		snapDotted(g, over, rc, a, ascii)
		name := "Game text"
		if l.Kind == "region" {
			name = l.Name
		}
		head := " " + name + " "
		ha := layout.Attr{FG: snapYellow, Bold: true}
		if l.leafKey() == e.sel {
			ha = layout.Attr{FG: layout.Color{Kind: layout.RGB}, BG: snapYellow, Bold: true}
			head = " ▶ " + name + " "
			if ascii {
				head = " > " + name + " "
			}
		}
		right := rc.X + rc.W - 1
		snapText(g, over, rc.X+2, rc.Y, right, head, ha)
		y := rc.Y + 2
		snapText(g, over, rc.X+2, y, right, fmt.Sprintf("%d × %d", rc.W, rc.H), layout.Attr{Dim: true})
		for _, t := range l.Tabs {
			if w, ok := c.snapWidget(t); ok && y+1 < rc.Y+rc.H-1 {
				y++
				snapText(g, over, rc.X+2, y, right, "• "+w.title, layout.Attr{FG: snapYellow})
			}
		}
	}
	lock := "Lock"
	if e.arr.Locked {
		lock = "Unlock"
	}
	mode := "Snap"
	if e.arr.Mode == "free" {
		mode = "Free"
	}
	e.bar = e.bar[:0]
	y := area.H - 2
	for yy := y; yy < area.H; yy++ {
		for x := 0; x < g.W; x++ {
			g.Set(x, yy, layout.Cell{R: ' ', A: layout.Attr{BG: layout.Color{Kind: layout.RGB, R: 40, G: 36, B: 10}}})
			over[yy*g.W+x] = true
		}
	}
	bg := layout.Color{Kind: layout.RGB, R: 40, G: 36, B: 10}
	x := 1
	for _, b := range [][2]string{{"splith", "Split ─"}, {"splitv", "Split │"}, {"delete", "Delete"}, {"new", "New"}, {"mode", mode}, {"lock", lock}, {"reset", "Reset"}, {"keep", "Keep"}, {"cancel", "Cancel"}} {
		label := "[" + b[1] + "]"
		a := layout.Attr{FG: snapYellow, BG: bg, Bold: true}
		if !c.asciiOnly() {
			label, a = " "+b[1]+" ", gpcell.Chip(c.ui.Depth, gpcell.ChipIdle)
		}
		n := len([]rune(label))
		if x+n > g.W {
			break
		}
		snapText(g, over, x, y, g.W, label, a)
		e.bar = append(e.bar, snapButton{verb: b[0], r: layout.Rect{X: x, Y: y, W: n, H: 1}})
		x += n + 1
	}
	snapText(g, over, 1, y+1, g.W, "Tab pick · arrows size · Shift+arrows move · h v split · d delete · n new · g snap/free · l lock · r reset · Enter keep · Esc cancel", layout.Attr{FG: layout.Color{Kind: layout.RGB, R: 200, G: 190, B: 140}, BG: bg})
}

// snapResize moves the border of leaf key in direction dx, dy by that many cells.
func (c *Client) snapResize(a *snapArr, key string, dx, dy int) bool {
	dir, d := "row", dx
	if dy != 0 {
		dir, d = "col", dy
	}
	sol := a.Root.solve(c.snap.area, func(n *snapNode) int {
		if n.Kind == "text" || c.snap.edit != nil {
			return 0
		}
		if slices.ContainsFunc(n.Tabs, func(t string) bool { _, ok := c.snapWidget(t); return ok && !slices.Contains(a.Closed, t) }) {
			return 0
		}
		return -1
	})
	rc, ok := sol.rects[key]
	if !ok {
		return false
	}
	// the border in the arrow's direction, else the opposite one
	var first, second *snapSplitter
	for i := range sol.splitters {
		s := &sol.splitters[i]
		if s.node.Dir != dir {
			continue
		}
		touchA, touchB := rectInside(rc, s.a), rectInside(rc, s.b)
		switch {
		case d > 0 && touchA || d < 0 && touchB:
			first = s
		case d > 0 && touchB || d < 0 && touchA:
			second = s
		}
	}
	if first == nil {
		first = second
	}
	if first == nil {
		return false
	}
	snapMoveSplitter(*first, d)
	return true
}

func rectInside(in, out layout.Rect) bool {
	return in.X >= out.X && in.Y >= out.Y && in.X+in.W <= out.X+out.W && in.Y+in.H <= out.Y+out.H
}

// snapMoveSplitter gives d cells from the kid after a border to the one before it.
func snapMoveSplitter(s snapSplitter, d int) {
	row := s.node.Dir == "row"
	la, lb, floor := s.a.H, s.b.H, 3
	if row {
		la, lb, floor = s.a.W, s.b.W, 12
	}
	if la+lb < 2*floor {
		return
	}
	na := min(max(la+d, floor), la+lb-floor)
	for k := range s.node.Sizes {
		if k < len(s.eff) {
			s.node.Sizes[k] = s.eff[k]
		}
	}
	both := s.node.Sizes[s.i] + s.node.Sizes[s.j]
	s.node.Sizes[s.i] = both * float64(na) / float64(la+lb)
	s.node.Sizes[s.j] = both - s.node.Sizes[s.i]
}

func (c *Client) snapEditDo(verb string) {
	e := c.snap.edit
	a := e.arr
	sel := a.region(e.sel)
	switch verb {
	case "splith", "splitv":
		edge := "bottom"
		if verb == "splitv" {
			edge = "right"
		}
		r := a.newRegion()
		a.insertBeside(e.sel, edge, r, 0.5)
		e.sel = r.ID
	case "new":
		r := a.newRegion()
		a.insertBeside("text", "right", r, 0.3)
		e.sel = r.ID
	case "delete":
		if sel == nil {
			return
		}
		tabs := sel.Tabs
		sel.Tabs = nil
		root := a.Root.without(func(l *snapNode) bool { return l == sel })
		a.Root = root
		if rs := a.Root.regions(); len(rs) > 0 {
			rs[0].Tabs = append(rs[0].Tabs, tabs...)
			e.sel = rs[0].ID
		} else {
			e.sel = "text"
		}
	case "mode":
		a.Mode = map[string]string{"snap": "free", "free": "snap"}[a.Mode]
	case "lock":
		a.Locked = !a.Locked
	case "reset":
		n := snapDefault(c.ui.W, c.snapKeys())
		n.place(c.snapKeys())
		e.arr, e.sel = n, "text"
		if rs := n.Root.regions(); len(rs) > 0 {
			e.sel = rs[0].ID
		}
	case "keep":
		c.snapNameRegions(a)
		c.snap.edit = nil
		c.snapSave(a)
	case "cancel":
		c.snap.edit = nil
	}
	c.afterTask()
}

// snapSwap exchanges what two regions hold.
func snapSwap(a, b *snapNode) {
	a.Tabs, b.Tabs = b.Tabs, a.Tabs
	a.Active, b.Active = b.Active, a.Active
}

// snapKey takes the keys of the region editor and of ^X w on a widget. It reports whether it used
// the key.
func (c *Client) snapKey(raw string) bool {
	st := &c.snap
	if st.menu != nil {
		c.snapMenuKey(raw)
		return true
	}
	if st.drag != nil && raw == "\x1b" {
		st.drag = nil
		c.afterTask()
		return true
	}
	if st.edit == nil && st.mode == nil {
		return false
	}
	name, _ := keyname.Of(raw)
	shift, arrow := false, ""
	switch raw {
	case "\x1b[1;2A":
		shift, arrow = true, "up"
	case "\x1b[1;2B":
		shift, arrow = true, "down"
	case "\x1b[1;2C":
		shift, arrow = true, "right"
	case "\x1b[1;2D":
		shift, arrow = true, "left"
	case "\x1b[A", "\x1bOA":
		arrow = "up"
	case "\x1b[B", "\x1bOB":
		arrow = "down"
	case "\x1b[C", "\x1bOC":
		arrow = "right"
	case "\x1b[D", "\x1bOD":
		arrow = "left"
	}
	d := map[string][2]int{"left": {-2, 0}, "right": {2, 0}, "up": {0, -1}, "down": {0, 1}}[arrow]
	defer c.afterTask()
	if e := st.edit; e != nil {
		leaves := e.arr.Root.leaves()
		at := slices.IndexFunc(leaves, func(l *snapNode) bool { return l.leafKey() == e.sel })
		switch {
		case name == "esc" || raw == "\x1b":
			c.snapEditDo("cancel")
		case raw == "\r" || raw == "\n":
			c.snapEditDo("keep")
		case raw == "\t":
			e.sel = leaves[(at+1)%len(leaves)].leafKey()
		case raw == "\x1b[Z":
			e.sel = leaves[(at+len(leaves)-1)%len(leaves)].leafKey()
		case arrow != "" && shift:
			// move: what the region holds changes places with its neighbour
			if sel := e.arr.region(e.sel); sel != nil {
				if o := e.arr.region(c.snapNeighbour(e.sel, arrow)); o != nil {
					snapSwap(sel, o)
					e.sel = o.ID
				}
			}
		case arrow != "":
			c.snapResize(e.arr, e.sel, d[0], d[1])
		default:
			verb := map[string]string{"h": "splith", "s": "splith", "v": "splitv", "d": "delete", "\x7f": "delete", "\x1b[3~": "delete", "n": "new", "g": "mode", "l": "lock", "r": "reset"}[raw]
			if verb != "" {
				c.snapEditDo(verb)
			}
		}
		return true
	}
	m := st.mode
	if _, ok := c.snapWidget(m.key); !ok {
		st.mode = nil
		return false
	}
	a := c.snapNow()
	b, floating := a.Floats[m.key]
	edge := map[string]string{"l": "left", "r": "right", "u": "top", "d": "bottom"}[raw]
	switch {
	case name == "esc" || raw == "\x1b":
		c.hostProfile().Widgets = m.was
		c.saveWorldProfile()
		st.mode = nil
		return true
	case raw == "\r" || raw == "\n":
		st.mode = nil
		return true
	case raw == "\t":
		if keys := c.snapRing(); len(keys) > 0 {
			i := slices.IndexFunc(keys, func(p wm.RingPlace) bool { return p.Key == m.key })
			m.key = keys[(i+1)%len(keys)].Key
			c.setFocus(m.key)
		}
		return true
	case arrow != "" && floating:
		fw, fh := float64(st.area.W), float64(st.area.H)
		if shift {
			b.W = min(max(b.W+float64(d[0])/fw, 16/fw), 1)
			b.H = min(max(b.H+float64(d[1])/fh, 4/fh), 1)
		} else {
			b.X = min(max(b.X+float64(d[0])/fw, 0), 1-b.W)
			b.Y = min(max(b.Y+float64(d[1])/fh, 0), 1-b.H)
		}
		a.Floats[m.key] = b
	case arrow != "" && shift:
		if r := a.regionOf(m.key); r != nil {
			if o := a.region(c.snapNeighbour(r.ID, arrow)); o != nil {
				a.dropInto(m.key, o.ID)
			}
		}
	case arrow != "":
		if r := a.regionOf(m.key); r != nil {
			c.snapResize(a, r.ID, d[0], d[1])
		}
	case edge != "":
		a.moveTo(m.key, edge, -1)
		c.snapMoved(a, m.key)
	case raw == "f":
		c.snapFloat(a, m.key)
		c.snapMoved(a, m.key)
	case raw == "t":
		// tab onto the next region that shows something
		for _, s := range st.shown {
			if !s.float && !slices.Contains(s.tabs, m.key) {
				a.dropInto(m.key, s.region)
				break
			}
		}
	case raw == "=":
		c.hostProfile().Widgets = nil
		c.saveWorldProfile()
		return true
	default:
		return true // every other key is swallowed
	}
	c.snapSave(a)
	return true
}

// snapNeighbour is the region next to leaf key on the screen, in a direction.
func (c *Client) snapNeighbour(key, dir string) string {
	from, ok := c.snap.solved.rects[key]
	if !ok {
		return ""
	}
	best, bd := "", 1<<30
	for k, r := range c.snap.solved.rects {
		if k == key || k == "text" {
			continue
		}
		dx, dy := (2*r.X+r.W)-(2*from.X+from.W), (2*r.Y+r.H)-(2*from.Y+from.H)
		okDir := dir == "left" && r.X+r.W <= from.X || dir == "right" && r.X >= from.X+from.W ||
			dir == "up" && r.Y+r.H <= from.Y || dir == "down" && r.Y >= from.Y+from.H
		if !okDir {
			continue
		}
		if dist := dx*dx + 4*dy*dy; dist < bd || dist == bd && k < best {
			best, bd = k, dist
		}
	}
	return best
}

func (c *Client) snapFloat(a *snapArr, key string) {
	if _, ok := a.Floats[key]; ok {
		delete(a.Floats, key)
		a.place(c.snapKeys())
		return
	}
	a.detach(key, "")
	a.Floats[key] = snapBox{X: 0.22, Y: 0.18, W: 0.44, H: 0.6}
}

// snapStartMode is window mode on a widget.
func (c *Client) snapStartMode(key string) bool {
	if _, ok := c.snapWidget(key); !ok {
		return false
	}
	c.snap.mode = &snapMode{key: key, was: slices.Clone(c.hostProfile().Widgets)}
	c.setFocus(key)
	c.afterTask()
	return true
}

// snapDo is one of a title bar's buttons, on a widget.
func (c *Client) snapDo(verb, key string) bool {
	a := c.snapNow()
	switch verb {
	case "collapse":
		if i := slices.Index(a.Collapsed, key); i >= 0 {
			a.Collapsed = slices.Delete(a.Collapsed, i, i+1)
		} else {
			a.Collapsed = append(a.Collapsed, key)
		}
	case "zoom":
		if c.snap.zoom == key {
			c.snap.zoom = ""
		} else {
			c.snap.zoom = key
			c.setFocus(key)
		}
		c.afterTask()
		return true
	case "float", "dock":
		c.snap.zoom = ""
		c.snapFloat(a, key)
		c.snapMoved(a, key)
	case "close":
		w, _ := c.snapWidget(key)
		if slices.Contains(a.Pinned, key) {
			c.echoLine("% " + w.title + " is locked: /widget unlock " + w.title + " first.")
			c.afterTask()
			return false
		}
		if done, err := w.src.remove(c, w); done {
			c.gpError(c.fg(), err)
			if c.wfocus == key {
				c.setFocus("world")
			}
			c.snap.undo = append(c.snap.undo, nil) // the source has the undo
			c.afterTask()
			return err == nil
		}
		if !slices.Contains(a.Closed, key) {
			a.Closed = append(a.Closed, key)
		}
		if c.snap.zoom == key {
			c.snap.zoom = ""
		}
		if c.wfocus == key {
			c.setFocus("world")
		}
		c.echoLine("% Removed " + w.title + ". /widget undo puts it back.")
	case "show":
		a.Closed = slices.DeleteFunc(a.Closed, func(x string) bool { return x == key })
		if _, fl := a.Floats[key]; !fl && a.regionOf(key) == nil {
			if len(a.Root.regions()) == 0 {
				a.insertBeside("text", "right", a.newRegion(), 0.32)
			}
			a.place(c.snapKeys())
		}
		if r := a.regionOf(key); r != nil {
			r.Active = key
		}
	case "front":
		if r := a.regionOf(key); r != nil {
			r.Active = key
		}
		c.setFocus(key)
	default:
		return false
	}
	c.snapSave(a)
	return true
}

// snapWinnav is /winnav on a widget. handled is false when the command is not about one.
func (c *Client) snapWinnav(verb, rest string) (handled, ok bool) {
	if len(c.snap.widgets) == 0 || c.fg() == nil || c.snap.world != c.fg().scriptWorld() {
		return false, false
	}
	target := func(ref string) (string, bool) {
		if ref != "" {
			w, ok := c.snapRef(ref)
			return w.key, ok
		}
		k := c.snapFocused()
		return k, k != ""
	}
	switch verb {
	case "close", "hide":
		if k, found := target(rest); found {
			return true, c.snapDo("close", k)
		}
	case "show", "open":
		if w, found := c.snapRef(strings.TrimSpace(strings.TrimSuffix(rest, "-f"))); found {
			return true, c.snapDo("show", w.key)
		}
	case "zoom":
		if k, found := target(rest); found {
			return true, c.snapDo("zoom", k)
		}
	case "float":
		if k, found := target(rest); found {
			return true, c.snapDo("float", k)
		}
	case "reset":
		if _, found := target(rest); found {
			c.hostProfile().Widgets = nil
			c.saveWorldProfile()
			c.afterTask()
			return true, true
		}
	case "mode", "menu":
		k, found := target(rest)
		if !found && rest == "" && len(c.hostLayout().panels) == 0 {
			if ring := c.snapRing(); len(ring) > 0 {
				k, found = ring[0].Key, true
			}
		}
		if found {
			if verb == "menu" {
				return true, c.snapOpenMenu(k)
			}
			return true, c.snapStartMode(k)
		}
	case "dock":
		edge, ref, _ := strings.Cut(rest, " ")
		if k, found := target(strings.TrimSpace(ref)); found {
			if e, eok := dockArg(edge); eok {
				a := c.snapNow()
				a.moveTo(k, e, -1)
				c.snapMoved(a, k)
				c.snapSave(a)
				return true, true
			}
			return true, false
		}
	case "tab":
		with, ref, _ := strings.Cut(rest, " ")
		k, found := target(strings.TrimSpace(ref))
		if !found {
			return false, false
		}
		a := c.snapNow()
		if with == "next" || with == "prev" {
			r := a.regionOf(k)
			if r == nil || len(r.Tabs) < 2 {
				return true, false
			}
			i := slices.Index(r.Tabs, k)
			step := 1
			if with == "prev" {
				step = len(r.Tabs) - 1
			}
			return true, c.snapDo("front", r.Tabs[(i+step)%len(r.Tabs)])
		}
		if o, ook := c.snapRef(with); ook {
			if r := a.regionOf(o.key); r != nil && a.dropInto(k, r.ID) {
				c.snapSave(a)
				return true, true
			}
		}
		return true, false
	case "resize":
		arg, ref, _ := strings.Cut(rest, " ")
		if k, found := target(strings.TrimSpace(ref)); found {
			a := c.snapNow()
			r := a.regionOf(k)
			if r == nil {
				return true, false
			}
			cur := c.snap.solved.rects[r.ID].W
			n, aok := sizeArg(arg, cur, c.snap.area.W)
			if !aok {
				return true, false
			}
			// wider grows it whichever side of the text it is on
			d := n - cur
			if t, tok := c.snap.solved.rects["text"]; tok && c.snap.solved.rects[r.ID].X > t.X {
				d = -d
			}
			ok := c.snapResize(a, r.ID, d, 0)
			if !ok {
				ok = c.snapResize(a, r.ID, 0, (n-cur)/2)
			}
			if ok {
				c.snapSave(a)
			}
			return true, ok
		}
	}
	return false, false
}

// ---- the mouse ----

func (c *Client) snapMouse(b, x, y int, release bool) bool {
	st := &c.snap
	if c.fg() == nil || !c.ui.Visual {
		return false
	}
	motion := b&32 != 0
	// the view switch's row, then the arrangement's own cells
	raw := y
	if st.top > 0 && c.snapDrawn() {
		if y -= st.top; y < 0 && st.drag == nil {
			st.hover, st.pointed = "", false
			return c.gpViewClick(b, x, raw, release)
		}
	}
	if motion && b&3 == 3 {
		c.snapHover(x, y)
		return false
	}
	if d := st.drag; d != nil {
		switch {
		case release:
			c.snapDragEnd(x, y)
			return true
		case motion:
			c.snapDragTo(b, x, y)
			return true
		}
	}
	if release || motion || b&64 != 0 || b&3 != 0 {
		return st.edit != nil && b&64 == 0
	}
	if st.menu != nil {
		c.snapMenuClick(x, y)
		return true
	}
	if st.button.W > 0 && inRect(st.button, x, raw) {
		if st.edit != nil {
			c.snapEditDo("cancel")
			return true
		}
		if st.hidden > 0 {
			return c.snapOpenMenu("")
		}
		return c.snapEditOpen()
	}
	if len(st.shown) == 0 && st.edit == nil || st.world != c.fg().scriptWorld() || !c.snapDrawn() {
		return false
	}
	if e := st.edit; e != nil {
		for _, bt := range e.bar {
			if inRect(bt.r, x, y) {
				c.snapEditDo(bt.verb)
				return true
			}
		}
		if s, ok := c.snapSplitterAt(x, y, true); ok {
			st.drag = &snapDrag{kind: "split", x0: x, y0: y, split: s, work: nil}
			return true
		}
		for k, r := range st.solved.rects {
			if inRect(r, x, y) {
				e.sel = k
				if k != "text" {
					st.drag = &snapDrag{kind: "swap", key: k, x0: x, y0: y}
				}
				c.afterTask()
				break
			}
		}
		return true
	}
	locked := st.arr != nil && st.arr.Locked
	for i := len(st.shown) - 1; i >= 0; i-- {
		s := st.shown[i]
		if !inRect(s.rect, x, y) {
			continue
		}
		c.setFocus(s.active)
		c.afterTask()
		if y == s.rect.Y && len(s.parts) > 0 {
			verb, key := "", s.active
			for _, p := range s.parts {
				if inRect(p.r, x, y) {
					verb, key = "front", p.key
					if p.menu {
						return c.snapOpenMenu(p.key)
					}
					if p.verb != "" {
						c.snapDo(p.verb, p.key)
						return true
					}
				}
			}
			if locked || st.zoom != "" || slices.Contains(st.arr.Pinned, key) {
				if verb == "front" {
					c.snapDo(verb, key)
				}
				return true
			}
			st.drag = &snapDrag{kind: "move", key: key, verb: verb, x0: x, y0: y, from: s.rect}
			return true
		}
		if !locked && st.zoom == "" {
			if s.float && !s.collapsed && (x >= s.rect.X+s.rect.W-2 && y == s.rect.Y+s.rect.H-1) {
				st.drag = &snapDrag{kind: "corner", key: s.active, x0: x, y0: y, from: s.rect}
				return true
			}
			if !s.float {
				if sp, ok := c.snapSplitterAt(x, y, false); ok {
					st.drag = &snapDrag{kind: "split", x0: x, y0: y, split: sp}
					return true
				}
			}
		}
		// the body: the widget's own buttons and links. They come in drawing order, a whole box
		// before what is in it, so the last one under the pointer is the one meant
		for _, h := range slices.Backward(st.hits) {
			if h.owner == s.active && inRect(h.r, x, y) && h.click != nil {
				h.click()
				c.scheduleRender()
				break
			}
		}
		return true
	}
	if !locked && st.zoom == "" {
		if sp, ok := c.snapSplitterAt(x, y, false); ok {
			st.drag = &snapDrag{kind: "split", x0: x, y0: y, split: sp}
			return true
		}
	}
	if c.snapFocused() != "" && y < st.area.H {
		c.setFocus("world")
		c.afterTask()
	}
	return false
}

// snapSplitterAt is the border at a cell: the last column or row of one side, the first column of
// the other (the first row of the lower side is a title bar).
func (c *Client) snapSplitterAt(x, y int, editing bool) (snapSplitter, bool) {
	sp := c.snap.solved.splitters
	for i := len(sp) - 1; i >= 0; i-- {
		s := sp[i]
		if s.node.Dir == "row" {
			edge := s.a.X + s.a.W
			if (x == edge-1 || x == edge) && y >= s.a.Y && y < s.a.Y+s.a.H {
				return s, true
			}
		} else {
			edge := s.a.Y + s.a.H
			if (y == edge-1 || editing && y == edge) && x >= s.a.X && x < s.a.X+s.a.W {
				return s, true
			}
		}
	}
	return snapSplitter{}, false
}

func (c *Client) snapDragTo(b, x, y int) {
	st := &c.snap
	d := st.drag
	if !d.moved && x == d.x0 && y == d.y0 {
		return
	}
	d.moved = true
	defer c.scheduleRender()
	switch d.kind {
	case "split":
		var a *snapArr
		if st.edit != nil {
			a = st.edit.arr
		} else {
			if d.work == nil {
				d.work = st.arr.clone()
			}
			a = d.work
		}
		// the border under the press, found again in the tree being changed
		at := func() (int, int) { return d.x0, d.y0 }
		px, py := at()
		if s, ok := c.snapSplitterAt(px, py, st.edit != nil); ok {
			n := a.sameSplit(st.arr.Root, s.node)
			if n != nil {
				s.node = n
				delta := y - d.y0
				if s.node.Dir == "row" {
					delta = x - d.x0
				}
				if delta != 0 {
					snapMoveSplitter(s, delta)
					d.x0, d.y0 = x, y
					c.ui.Surf = nil
					c.Render()
				}
			}
		}
	case "corner":
		if d.work == nil {
			d.work = st.arr.clone()
		}
		bx := d.work.Floats[d.key]
		bx.W = float64(min(max(x-d.from.X+1, 16), st.area.W-d.from.X)) / float64(st.area.W)
		bx.H = float64(min(max(y-d.from.Y+1, 4), st.area.H-d.from.Y)) / float64(st.area.H)
		bx.X, bx.Y = float64(d.from.X)/float64(st.area.W), float64(d.from.Y)/float64(st.area.H)
		d.work.Floats[d.key] = bx
	case "move":
		d.drop = c.snapDropAt(d, b, x, y)
	}
}

// sameSplit finds in a's tree the node that stands where n stands in root.
func (a *snapArr) sameSplit(root, n *snapNode) *snapNode {
	if root == n {
		return a.Root
	}
	var walk func(x, y *snapNode) *snapNode
	walk = func(x, y *snapNode) *snapNode {
		if x == n {
			return y
		}
		if x.Kind != "split" || y.Kind != "split" || len(x.Kids) != len(y.Kids) {
			return nil
		}
		for i := range x.Kids {
			if r := walk(x.Kids[i], y.Kids[i]); r != nil {
				return r
			}
		}
		return nil
	}
	return walk(root, a.Root)
}

// snapDropAt is where a dragged title bar would land.
func (c *Client) snapDropAt(d *snapDrag, b, x, y int) snapDrop {
	st := &c.snap
	area := st.area
	me, _ := c.snapWidget(d.key)
	float := func() snapDrop {
		w, h := min(max(area.W*2/5, 24), area.W), min(max(area.H/2, 8), area.H)
		r := layout.Rect{X: min(max(x-w/2, 0), area.W-w), Y: min(max(y, 0), area.H-h), W: w, H: h}
		return snapDrop{kind: "float", r: r, label: "float here"}
	}
	if b&(8|16) != 0 {
		return float()
	}
	if _, floating := st.arr.Floats[d.key]; floating {
		// a float moves; over another widget's title bar it becomes a tab there
		for _, s := range st.shown {
			if !s.float && y == s.rect.Y && inRect(s.rect, x, y) {
				w, _ := c.snapWidget(s.active)
				return snapDrop{kind: "into", target: s.region, r: s.rect, label: "tab with " + w.title}
			}
		}
		r := d.from
		r.X = min(max(d.from.X+x-d.x0, 0), area.W-r.W)
		r.Y = min(max(d.from.Y+y-d.y0, 0), area.H-r.H)
		return snapDrop{kind: "float", r: r, label: "move here"}
	}
	for k, rc := range st.solved.rects {
		if !inRect(rc, x, y) {
			continue
		}
		if k == "text" {
			mx, my := max(rc.W/4, 6), max(rc.H/4, 3)
			switch {
			case x < rc.X+mx:
				return snapDrop{kind: "beside", target: k, edge: "left", r: layout.Rect{X: rc.X, Y: rc.Y, W: rc.W / 3, H: rc.H}, label: "left of the text"}
			case x >= rc.X+rc.W-mx:
				return snapDrop{kind: "beside", target: k, edge: "right", r: layout.Rect{X: rc.X + rc.W - rc.W/3, Y: rc.Y, W: rc.W / 3, H: rc.H}, label: "right of the text"}
			case y < rc.Y+my:
				return snapDrop{kind: "beside", target: k, edge: "top", r: layout.Rect{X: rc.X, Y: rc.Y, W: rc.W, H: rc.H / 3}, label: "above the text"}
			case y >= rc.Y+rc.H-my:
				return snapDrop{kind: "beside", target: k, edge: "bottom", r: layout.Rect{X: rc.X, Y: rc.Y + rc.H - rc.H/3, W: rc.W, H: rc.H / 3}, label: "below the text"}
			}
			return float()
		}
		reg := st.arr.region(k)
		if reg == nil {
			continue
		}
		other := ""
		for _, s := range st.shown {
			if s.region == k {
				other = s.active
			}
		}
		alone := other == d.key && len(reg.Tabs) == 1
		if alone {
			return snapDrop{}
		}
		if st.arr.Mode == "free" && y != rc.Y {
			mx, my := max(rc.W/4, 4), max(rc.H/3, 2)
			switch {
			case x < rc.X+mx:
				return snapDrop{kind: "beside", target: k, edge: "left", r: layout.Rect{X: rc.X, Y: rc.Y, W: rc.W / 2, H: rc.H}, label: "left of it"}
			case x >= rc.X+rc.W-mx:
				return snapDrop{kind: "beside", target: k, edge: "right", r: layout.Rect{X: rc.X + rc.W - rc.W/2, Y: rc.Y, W: rc.W / 2, H: rc.H}, label: "right of it"}
			case y >= rc.Y+rc.H-my:
				return snapDrop{kind: "beside", target: k, edge: "bottom", r: layout.Rect{X: rc.X, Y: rc.Y + rc.H - rc.H/2, W: rc.W, H: rc.H / 2}, label: "below it"}
			}
		}
		label := "move to " + reg.Name
		if w, ok := c.snapWidget(other); ok && other != d.key {
			label = "tab with " + w.title
		} else if other == d.key {
			return snapDrop{}
		}
		return snapDrop{kind: "into", target: k, r: rc, label: label}
	}
	_ = me
	return snapDrop{}
}

func (c *Client) snapDragEnd(x, y int) {
	st := &c.snap
	d := st.drag
	st.drag = nil
	defer c.afterTask()
	if !d.moved {
		if d.verb != "" {
			c.snapDo(d.verb, d.key)
		}
		return
	}
	switch d.kind {
	case "split", "corner":
		if d.work != nil {
			c.snapSave(d.work)
		}
	case "swap":
		if e := st.edit; e != nil {
			for k, r := range st.solved.rects {
				if inRect(r, x, y) && k != "text" && k != d.key {
					snapSwap(e.arr.region(d.key), e.arr.region(k))
					e.sel = k
				}
			}
		}
	case "move":
		a := c.snapNow()
		switch d.drop.kind {
		case "into":
			a.dropInto(d.key, d.drop.target)
		case "beside":
			if d.drop.target == "text" {
				a.moveTo(d.key, d.drop.edge, -1)
			} else {
				a.dropBeside(d.key, d.drop.target, d.drop.edge)
			}
		case "float":
			r, ar := d.drop.r, st.area
			a.detach(d.key, "")
			a.Floats[d.key] = snapBox{X: float64(r.X) / float64(ar.W), Y: float64(r.Y) / float64(ar.H), W: float64(r.W) / float64(ar.W), H: float64(r.H) / float64(ar.H)}
		default:
			return
		}
		c.snapMoved(a, d.key)
		c.snapSave(a)
	}
}

// ---- the status line ----

// snapStatus puts the Layout button at the right end of the status line and, while a widget has
// the focus, what can be done with it.
func (c *Client) snapStatus(rows [][]layout.Cell) {
	st := &c.snap
	st.button = layout.Rect{}
	if len(rows) == 0 || !c.ui.Visual || !st.drawn || c.fg() == nil || st.world != c.fg().scriptWorld() || len(st.widgets) == 0 && st.edit == nil {
		return
	}
	row := rows[0]
	label := " ▦ Layout "
	if c.asciiOnly() {
		label = " # Layout "
	}
	if st.hidden = len(c.snapHidden()); st.hidden > 0 && st.edit == nil {
		label = strings.Replace(label, "Layout", itoa(st.hidden)+" hidden", 1)
	}
	n := len([]rune(label))
	x := len(row) - n - 7 // left of the clock
	if x < 0 {
		return
	}
	a := layout.Attr{FG: layout.Color{Kind: layout.RGB}, BG: snapYellow, Bold: true}
	if c.ui.Depth < 256 {
		a = layout.Attr{Reverse: true, Bold: true}
	}
	for i, r := range []rune(label) {
		row[x+i] = layout.Cell{R: r, A: a}
	}
	y := c.ui.OutRows()
	if sf := c.ui.Surf; sf != nil && sf.InputAt > 0 {
		y = sf.InputAt
	}
	st.button = layout.Rect{X: x, Y: y, W: n, H: 1}
	hint := ""
	switch {
	case st.edit != nil:
		hint = "-- REGIONS --  Enter keep · Esc cancel"
	case st.mode != nil:
		hint = "-- WINDOW --  ←→↑↓ size · Shift+←→↑↓ move · l r u d dock · f float · t tab · = reset · Enter keep · Esc cancel"
	case c.snapFocused() != "":
		hint = "^X w size/move · ^X z zoom · ^X 0 close · ^X m menu · drag borders"
	}
	if hint != "" {
		hx := 2
		for _, r := range hint {
			if hx >= x-1 {
				break
			}
			row[hx] = layout.Cell{R: r, A: layout.Attr{Bold: true}}
			hx++
		}
	}
}

func (pkgWidgets) moved(*Client, snapWidget, string)        {}
func (pkgWidgets) remove(*Client, snapWidget) (bool, error) { return false, nil }

func (gpWidgets) moved(c *Client, w snapWidget, zone string) {
	switch zone {
	case gplus.ZoneLeft, gplus.ZoneRight, gplus.ZoneTop, gplus.ZoneBottom, gplus.ZoneFloat:
		c.gpError(c.fg(), c.fg().gpv.world.Move(w.id, zone, 0, 0, -1))
		c.fg().gpv.dirty = true
	}
}

func (gpWidgets) remove(c *Client, w snapWidget) (bool, error) {
	return true, c.gpRemove(c.fg(), w.id, true)
}

// snapMoved tells a widget's source where it is now.
func (c *Client) snapMoved(a *snapArr, key string) {
	w, ok := c.snapWidget(key)
	if !ok {
		return
	}
	if _, fl := a.Floats[key]; fl {
		w.src.moved(c, w, "float")
		return
	}
	for _, d := range snapZoneDefs {
		if slices.Contains(a.group(d.Name), a.regionOf(key)) && a.regionOf(key) != nil {
			w.src.moved(c, w, d.Name)
			return
		}
	}
}

// snapNameRegions makes the regions drawn in the editor the player's own: each is named, written
// to ~/.wpmu/snapregions.json with its edge and size, and so a place for /widget move.
func (c *Client) snapNameRegions(a *snapArr) {
	if c.snapLoadZones() != nil {
		return
	}
	area := c.snap.area
	sol := a.Root.solve(area, func(*snapNode) int { return 0 })
	text, added := sol.rects["text"], false
	for _, r := range a.Root.regions() {
		if !strings.HasPrefix(r.ID, "region-") || r.Auto {
			continue
		}
		rc := sol.rects[r.ID]
		d := regionDef{Edge: "right", Size: float64(rc.W * 100 / max(area.W, 1))}
		switch {
		case rc.X+rc.W <= text.X:
			d.Edge = "left"
		case rc.X >= text.X+text.W:
		case rc.Y+rc.H <= text.Y:
			d.Edge, d.Size = "top", float64(rc.H*100/max(area.H, 1))
		case rc.Y >= text.Y+text.H:
			d.Edge, d.Size = "bottom", float64(rc.H*100/max(area.H, 1))
		}
		for i := 1; ; i++ {
			d.Name = fmt.Sprintf("region%d", i)
			if _, taken := snapZone(d.Name); !taken {
				break
			}
		}
		r.ID, r.Name = d.Name, d.Name
		snapZoneDefs = append(snapZoneDefs, d)
		added = true
		c.echoLine("% New region " + d.Name + " (" + d.Edge + "), kept in ~/.wpmu/snapregions.json. /widget move NAME " + d.Name)
	}
	if added {
		if err := c.snapSaveZones(); err != nil {
			c.echoLine("% /snapregion: " + err.Error())
		}
	}
}
