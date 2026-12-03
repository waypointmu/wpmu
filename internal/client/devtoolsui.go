// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/devtools"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
	"github.com/itsnotyoutoday/wpmu/internal/ui"
)

// The DevTools panels, in tab order.
const (
	dtConsole = iota
	dtNet
	dtEvents
	dtElements
	dtSources
	dtStorage
	dtPerf
	dtPanels
)

var dtTabs = [dtPanels]string{"Console", "Network", "Events", "Elements", "Sources", "Storage", "Performance"}

func panelByName(n string) int {
	switch n {
	case "net", "network":
		return dtNet
	case "events":
		return dtEvents
	case "elements":
		return dtElements
	case "sources":
		return dtSources
	case "storage":
		return dtStorage
	case "perf", "performance":
		return dtPerf
	}
	return dtConsole
}

// dtKeep bounds what the view copies from the hub.
const dtKeep = 5000

// dtView is the open DevTools workspace.
type dtView struct {
	panel  int
	detach func()
	feed   *dtFeed

	net      []devtools.Frame
	events   []devtools.EventEntry
	logs     []devtools.LogEntry
	sessions []devtools.SessionInfo
	dropped  uint64

	lang   string
	world  string
	filter [dtPanels]string
	paused bool // Network and Events stop following new entries (the hub keeps recording)
	held   []devtools.Msg

	sel    [dtPanels]int // selected row
	top    [dtPanels]int // first row shown
	follow [dtPanels]bool
	open   map[string]bool
	hits   []hitRegion // what the mouse can click, as last drawn (in panel coordinates)
	note   string      // a one-off message in the hint row
	zoom   bool        // the panel covers the whole output area for now (^X z)

	ed         dtEditor // the console's own input line, or the filter being typed
	filterEdit bool     // Network/Events: the filter is being typed (/)
	menu       *dtMenu  // the panel menu (^X m), when open
	cursor     [2]int   // where the terminal cursor goes while the panel has focus
}

// dtRow is one line of a panel.
type dtRow struct {
	text  string
	attr  layout.Attr
	path  string // toggles open/closed with Enter; "" = not expandable
	open  bool
	depth int
}

// devtoolsOpen shows the panel; it takes the focus only when focus is set (/devtools -f): the
// world keeps it otherwise (^X n moves in).
func (c *Client) devtoolsOpen(panel int, focus bool) {
	h := c.devtoolsHub()
	for _, l := range devtoolsLangs() {
		h.RegisterEval(l, func(session, code string) devtools.Result {
			// not used by wpmu's own view (it evaluates on its loop, devtoolsEval); a remote view
			// would come through here
			return devtools.Result{Error: &devtools.ScriptError{Message: "evaluate from the wpmu console"}}
		})
	}
	if c.dtv != nil {
		c.dtv.panel = panel
		c.dtFocus = c.dtFocus || focus
		c.afterTask()
		return
	}
	v := &dtView{panel: panel, open: map[string]bool{}, lang: "lua", feed: &dtFeed{}}
	if c.fg != nil {
		v.world = c.fg.World.Name
	}
	for i := range v.follow {
		v.follow[i] = true
	}
	s := h.Snapshot("")
	v.net, v.events, v.logs, v.sessions, v.dropped = s.Net, s.Events, s.Logs, s.Sessions, s.Dropped
	v.detach = h.Attach(func(m devtools.Msg) {
		f := v.feed
		f.mu.Lock()
		f.pending = append(f.pending, m)
		post := !f.posted
		f.posted = true
		f.mu.Unlock()
		if post {
			c.Post(func(*gtfparser.Interp) {
				f.mu.Lock()
				msgs := f.pending
				f.pending, f.posted = nil, false
				f.mu.Unlock()
				if c.dtv == v {
					v.take(msgs)
					c.afterTask()
				}
			})
		}
	})
	c.dtv = v
	c.dtFocus = c.dtFocus || focus
	c.dtLay = loadDevtoolsLayout(c.cfg.HomeDir)
	if !focus {
		c.firstUseOn("devtools") // the one-time hint: ^X n to switch to it
	}
	c.firePanelHook("PANEL_OPEN", dtKey+" user")
	c.cairnNote()
	c.afterTask()
}

func (c *Client) devtoolsClose() {
	if c.dtv == nil {
		return
	}
	c.dtv.detach()
	c.dtv = nil
	c.dtFocus = false
	if c.wfocus == "devtools" {
		c.wfocus = "world"
	}
	if c.wmode != nil && c.wmode.target == dtKey {
		c.wmode = nil // window mode ends with the panel
	}
	c.firePanelHook("PANEL_CLOSE", dtKey+" user")
	c.afterTask()
}

// take applies messages from the hub to the view.
func (v *dtView) take(msgs []devtools.Msg) {
	for _, m := range msgs {
		switch m.T {
		case "net", "event":
			if v.paused {
				v.held = append(v.held, m)
				continue
			}
			v.apply(m)
		case "log":
			v.logs = appendKeep(v.logs, *m.Log)
		case "clear":
			if m.Panel == "" || m.Panel == "net" {
				v.net, v.dropped = nil, 0
			}
			if m.Panel == "" || m.Panel == "events" {
				v.events = nil
			}
			if m.Panel == "" || m.Panel == "console" {
				v.logs = nil
			}
		}
	}
}

func (v *dtView) apply(m devtools.Msg) {
	switch m.T {
	case "net":
		v.net = appendKeep(v.net, *m.Net)
	case "event":
		v.events = appendKeep(v.events, *m.Event)
	}
}

func appendKeep[T any](s []T, x T) []T {
	s = append(s, x)
	if len(s) > dtKeep {
		s = s[len(s)-dtKeep:]
	}
	return s
}

// Colours: the WaypointMU glass theme in cells.
var (
	dtBg     = layout.Color{Kind: layout.RGB, R: 0x12, G: 0x16, B: 0x1e}
	dtBar    = layout.Color{Kind: layout.RGB, R: 0x1c, G: 0x24, B: 0x33}
	dtFg     = layout.Color{Kind: layout.RGB, R: 0xd6, G: 0xde, B: 0xeb}
	dtDim    = layout.Color{Kind: layout.RGB, R: 0x7d, G: 0x8a, B: 0xa0}
	dtAccent = layout.Color{Kind: layout.RGB, R: 0x5c, G: 0xc8, B: 0xff}
	dtIn     = layout.Color{Kind: layout.RGB, R: 0x8f, G: 0xd6, B: 0x9a}
	dtOut    = layout.Color{Kind: layout.RGB, R: 0xf0, G: 0xb8, B: 0x6e}
	dtErr    = layout.Color{Kind: layout.RGB, R: 0xff, G: 0x72, B: 0x72}
	dtWarn   = layout.Color{Kind: layout.RGB, R: 0xff, G: 0xd2, B: 0x5c}
	dtSel    = layout.Color{Kind: layout.RGB, R: 0x26, G: 0x3d, B: 0x5c}
	dtNeg    = layout.Color{Kind: layout.RGB, R: 0xc3, G: 0x9b, B: 0xff}
	// the focus accent (green) and focus mode's tint of the focused panel
	dtFocusC = layout.Color{Kind: layout.RGB, R: 0x4c, G: 0xd9, B: 0x8a}
	dtGlow   = layout.Color{Kind: layout.RGB, R: 0x13, G: 0x24, B: 0x1c}
	dtGlow8  = layout.Color{Kind: layout.Indexed, N: 22}
)

func dtA(c layout.Color) layout.Attr { return layout.Attr{FG: c, BG: dtBg} }

// dtGlow tints the focused panel's background in focus mode: a faint green in 24-bit colour, the
// nearest dim shade in 256 colours, nothing below that (the title and border mark it there).
func (c *Client) dtGlow(g *layout.Grid, x0, x1 int) {
	if !c.dtFocus || !c.focusMode() || c.ui.Depth < 256 {
		return
	}
	tint := dtGlow
	if c.ui.Depth < layout.DepthTrue {
		tint = dtGlow8
	}
	for y := 0; y < g.H; y++ {
		for x := x0; x < x1; x++ {
			if cl := g.At(x, y); cl.A.BG == dtBg {
				cl.A.BG = tint
				g.Set(x, y, cl)
			}
		}
	}
}

// dtPut writes s at x,y clipped to maxX; it returns the next column.
func dtPut(g *layout.Grid, x, y, maxX int, s string, a layout.Attr) int {
	for _, r := range s {
		r = safeGlyph(r)
		wd := ui.RuneWidth(r)
		if wd <= 0 {
			continue
		}
		if x+wd > maxX {
			break
		}
		g.Set(x, y, layout.Cell{R: r, A: a})
		if wd == 2 {
			g.Set(x+1, y, layout.Cell{R: 0, A: a})
		}
		x += wd
	}
	return x
}

func dtFill(g *layout.Grid, x0, x1, y int, a layout.Attr) {
	for x := x0; x < x1; x++ {
		g.Set(x, y, layout.Cell{R: ' ', A: a})
	}
}

// dtShortTabs are the tab names when the panel is narrow.
var dtShortTabs = [dtPanels]string{"Console", "Net", "Events", "Elem", "Src", "Store", "Perf"}

// dtFocusText is what the status line and the panel title say about the focus: "DevTools ›
// Network".
func (v *dtView) focusText() string { return "DevTools > " + dtTabs[v.panel] }

func (c *Client) dtDraw(v *dtView, g *layout.Grid, x0, x1 int) {
	h := g.H
	w := x1 - x0
	focused := c.dtFocus
	// row 0: the title, in the accent colour when focused (reverse video marks it where there is
	// no colour), with the recording state on the right
	title := layout.Attr{FG: dtDim, BG: dtBar}
	if focused {
		title = layout.Attr{FG: dtBg, BG: dtFocusC, Bold: true}
		if c.ui.Depth < 256 {
			title = layout.Attr{Reverse: true, Bold: true}
		}
	}
	dtFill(g, x0, x1, 0, title)
	mark := "  "
	if focused {
		mark = "▶ "
	}
	// the title's close and zoom buttons, clickable
	btn := "[z] [x]"
	dtPut(g, x1-len(btn)-1, 0, x1, btn, title)
	v.hit(layout.Rect{X: x1 - len(btn) - 1, Y: 0, W: 3, H: 1}, func() { v.zoom = !v.zoom })
	v.hit(layout.Rect{X: x1 - 4, Y: 0, W: 3, H: 1}, func() { c.devtoolsClose() })
	x1t := x1 - len(btn) - 2
	x := dtPut(g, x0, 0, x1t, mark+v.focusText()+" ", title)
	state := "● rec"
	if v.paused {
		state = "❚❚ paused"
	} else if !c.dt.Active() {
		state = "○ off"
	}
	right := state + " " + orStr(v.world, "(no world)") + " "
	if t := c.terminalName(); t != "" && w >= 70 {
		right = "term " + t + "  " + right
	}
	if v.zoom {
		right = "zoomed  " + right
	}
	dtPut(g, max(x1t-cellWidth(right), x+1), 0, x1t, right, title)

	// row 1: the tabs
	bar := layout.Attr{FG: dtDim, BG: dtBar}
	dtFill(g, x0, x1, 1, bar)
	names := dtTabs
	if w < 78 {
		names = dtShortTabs
	}
	x = x0
	for i, t := range names {
		a := bar
		if i == v.panel {
			a = layout.Attr{FG: dtFg, BG: dtSel, Bold: true}
			if !focused {
				a = layout.Attr{FG: dtFg, BG: dtBar, Bold: true, Underline: true}
			}
		}
		nx := dtPut(g, x, 1, x1, " "+t+" ", a)
		v.hit(layout.Rect{X: x, Y: 1, W: nx - x, H: 1}, func() { v.panel, v.filterEdit = i, false })
		x = nx
	}

	// row 2: the panel's toolbar
	tool := layout.Attr{FG: dtDim, BG: dtBg}
	dtFill(g, x0, x1, 2, tool)
	switch v.panel {
	case dtConsole:
		x := dtPut(g, x0+1, 2, x1, "Language ", tool)
		for _, l := range devtoolsLangs() {
			a := tool
			if l == v.lang {
				a = layout.Attr{FG: dtBg, BG: dtIn, Bold: true}
			}
			nx := dtPut(g, x, 2, x1, " "+strings.ToUpper(l)+" ", a)
			v.hit(layout.Rect{X: x, Y: 2, W: nx - x, H: 1}, func() { v.lang = l })
			x = nx + 1
		}
		wx := x + 1
		x = dtPut(g, wx, 2, x1, "World "+orStr(v.world, "(none)"), tool)
		v.hit(layout.Rect{X: wx, Y: 2, W: x - wx, H: 1}, func() { c.dtNextWorld(v) })
		if v.filter[v.panel] != "" {
			dtPut(g, x+2, 2, x1, "Filter "+v.filter[v.panel], tool)
		}
	case dtNet, dtEvents:
		x := dtPut(g, x0+1, 2, x1, "Filter "+orStr(v.filter[v.panel], "(none)"), tool)
		if v.panel == dtNet {
			dtPut(g, x+3, 2, x1, c.dtOptionsLine(v), tool)
		}
	default:
		dtPut(g, x0+1, 2, x1, "Coming in a later phase", tool)
	}

	// the filter being typed (Network, Events)
	if v.filterEdit && focused {
		dtFill(g, x0, x1, 2, tool)
		x := dtPut(g, x0+1, 2, x1, "Filter: ", layout.Attr{FG: dtFocusC, BG: dtBg, Bold: true})
		cx := v.ed.draw(g, x, 2, x1, layout.Attr{FG: dtFg, BG: dtBg})
		v.cursor = [2]int{cx, 2}
	}

	// content
	rows := c.dtRows(v, w-2)
	area := h - 4
	inputRow := -1
	if v.panel == dtConsole {
		area--
		inputRow = h - 2
	}
	n := len(rows)
	p := v.panel
	if v.follow[p] {
		v.sel[p] = n - 1
	}
	v.sel[p] = max(min(v.sel[p], n-1), 0)
	if v.sel[p] < v.top[p] {
		v.top[p] = v.sel[p]
	}
	if v.sel[p] >= v.top[p]+area {
		v.top[p] = v.sel[p] - area + 1
	}
	v.top[p] = max(min(v.top[p], n-area), 0)
	for i := 0; i < area; i++ {
		y := 3 + i
		k := v.top[p] + i
		if k >= n {
			break
		}
		r := rows[k]
		a := r.attr
		if a.BG.Kind == layout.Default {
			a.BG = dtBg
		}
		if k == v.sel[p] && focused && p <= dtEvents {
			a.BG = dtSel
			dtFill(g, x0, x1, y, layout.Attr{FG: dtFg, BG: dtSel})
			if p != dtConsole && !v.filterEdit {
				v.cursor = [2]int{x0, y} // the cursor sits on the selected row
			}
		}
		row := k
		v.hit(layout.Rect{X: x0, Y: y, W: x1 - x0, H: 1}, func() {
			if v.sel[p] == row && rows[row].path != "" {
				v.open[rows[row].path] = !v.open[rows[row].path] // a second click opens or closes
			}
			v.sel[p], v.follow[p] = row, false
		})
		x := x0 + 1 + 2*r.depth
		if r.path != "" {
			m := "▸ "
			if r.open {
				m = "▾ "
			}
			x = dtPut(g, x, y, x1, m, layout.Attr{FG: dtDim, BG: a.BG})
		} else if p <= dtEvents {
			x += 2
		}
		dtPut(g, x, y, x1, r.text, a)
	}
	if n > area && area > 0 {
		pos := fmt.Sprintf(" %d/%d ", v.sel[p]+1, n)
		dtPut(g, x1-cellWidth(pos), 2, x1, pos, tool)
	}

	// the console's own input line, with its cursor while the panel has the focus
	if inputRow > 0 {
		pa := layout.Attr{FG: dtDim, BG: dtBg}
		if focused {
			pa = layout.Attr{FG: dtFocusC, BG: dtBg, Bold: true}
		}
		dtFill(g, x0, x1, inputRow, layout.Attr{FG: dtFg, BG: dtBg})
		x := dtPut(g, x0, inputRow, x1, v.lang+"@"+orStr(v.world, "-")+"> ", pa)
		cx := v.ed.draw(g, x, inputRow, x1, layout.Attr{FG: dtFg, BG: dtBg})
		v.cursor = [2]int{cx, inputRow}
	}

	// last row: the keys
	keys := layout.Attr{FG: dtDim, BG: dtBar}
	dtFill(g, x0, x1, h-1, keys)
	hint := v.note
	if hint == "" {
		switch {
		case !focused:
			hint = "^O focus here · ^X 0 close · /help devtools"
		case v.panel == dtConsole:
			hint = "Esc Esc world · ^X m menu · ^X -/+ size · Enter run · :lua :js :tf · /cmd is TF"
		case v.panel == dtNet:
			hint = "Esc Esc world · ^X m menu · ^X -/+ size · / filter · Space pause · c clear · x export"
		case v.panel == dtEvents:
			hint = "Esc Esc world · ^X m menu · ^X -/+ size · / filter · Space pause · c clear"
		default:
			hint = "Esc Esc world · ^X m menu · ^X -/+ size · Tab next panel"
		}
	}
	dtPut(g, x0+1, h-1, x1, hint, keys)
	if v.menu != nil && focused {
		v.menu.draw(g, x0, x1)
		for i, it := range v.menu.items { // each item clickable (drawn from row 2, see draw)
			if it.label == "" || 2+i >= g.H-1 {
				continue
			}
			v.hit(layout.Rect{X: x0 + 1, Y: 2 + i, W: x1 - x0 - 2, H: 1}, func() {
				v.menu = nil
				if it.run != nil {
					it.run()
				}
			})
		}
	}
}

func cellWidth(s string) int {
	n := 0
	for _, r := range s {
		n += max(ui.RuneWidth(r), 0)
	}
	return n
}

func (c *Client) dtOptionsLine(v *dtView) string {
	for _, s := range v.sessions {
		if s.Name != v.world {
			continue
		}
		var on []string
		for _, o := range s.Options {
			side := ""
			switch {
			case o.Us && o.Them:
				side = "both"
			case o.Us:
				side = "us"
			default:
				side = "them"
			}
			on = append(on, o.OptName+"("+side+")")
		}
		if len(on) == 0 {
			return "Options: none"
		}
		return "Options: " + strings.Join(on, " ")
	}
	return ""
}

func dtTime(ms int64) string {
	return time.UnixMilli(ms).Format("04:05.000")
}

// dtRows builds the selected panel's rows.
func (c *Client) dtRows(v *dtView, width int) []dtRow {
	switch v.panel {
	case dtConsole:
		return v.consoleRows()
	case dtNet:
		return v.netRows()
	case dtEvents:
		return v.eventRows()
	}
	return placeholderRows(v.panel, width)
}

func placeholderRows(p, width int) []dtRow {
	var lines []string
	switch p {
	case dtElements:
		lines = []string{"Elements: the window tree, like a page's elements.", "",
			"Coming: every window manager, screen, window and element of a world as a tree; its live",
			"properties and bindings; which package or script owns it; the selected node outlined on the",
			"game screen (F2 peeks)."}
	case dtSources:
		lines = []string{"Sources: what is loaded and in what order.", "",
			"Coming: each world's packages in their resolved load order, their files, and every trigger,",
			"alias, timer and key with how often it fired and when it last did; switch them on and off here.",
			"Error locations in the Console will open here."}
	case dtStorage:
		lines = []string{"Storage: what packages keep.", "",
			"Coming: each package's key/value store, localStorage and database tables, to read, edit and",
			"delete."}
	case dtPerf:
		lines = []string{"Performance: where the time goes.", "",
			"Coming: time per trigger and per script call, calls stopped for running too long, screen",
			"updates held back, and the memory each world's Lua and JavaScript use."}
	}
	// the lines of a paragraph are joined and wrapped to the panel
	var paras []string
	cur := ""
	for _, l := range lines {
		if l == "" {
			paras = append(paras, cur, "")
			cur = ""
			continue
		}
		cur = strings.TrimSpace(cur + " " + l)
	}
	paras = append(paras, cur)
	var out []dtRow
	for i, para := range paras {
		a := dtA(dtDim)
		if i == 0 {
			a = layout.Attr{FG: dtFg, BG: dtBg, Bold: true}
		}
		for _, l := range wrapWords(para, max(width, 20)) {
			out = append(out, dtRow{text: l, attr: a})
		}
	}
	return out
}

func levelAttr(level string) (string, layout.Attr) {
	switch level {
	case devtools.LevelError:
		return "✖ ", dtA(dtErr)
	case devtools.LevelWarn:
		return "▲ ", dtA(dtWarn)
	case devtools.LevelDebug:
		return "· ", dtA(dtDim)
	}
	return "ℹ ", dtA(dtFg)
}

func (v *dtView) consoleRows() []dtRow {
	var rows []dtRow
	f := strings.ToLower(v.filter[dtConsole])
	for _, l := range v.logs {
		if f != "" && !strings.Contains(strings.ToLower(l.Level+" "+l.Source+" "+l.Owner+" "+l.Text), f) {
			continue
		}
		if r := l.Result; r != nil {
			rows = append(rows, dtRow{text: "› [" + r.Lang + "] " + devtools.Printable(r.Code), attr: dtA(dtAccent)})
			if r.Error != nil {
				rows = append(rows, dtRow{text: "✖ " + r.Error.Message, attr: dtA(dtErr), depth: 1})
				for _, s := range r.Error.Stack {
					rows = append(rows, dtRow{text: "at " + stackText(s), attr: dtA(dtDim), depth: 2})
				}
				continue
			}
			if len(r.Values) == 0 {
				rows = append(rows, dtRow{text: "(no value)", attr: dtA(dtDim), depth: 1})
			}
			for i, val := range r.Values {
				rows = append(rows, v.treeRows(val, fmt.Sprintf("L%d/%d", l.Seq, i), 1)...)
			}
			continue
		}
		icon, a := levelAttr(l.Level)
		who := l.Source
		if l.Owner != "" && l.Owner != "console" {
			who += " " + l.Owner
		}
		rows = append(rows, dtRow{text: icon + dtTime(l.T) + " " + who + ": " + l.Text, attr: a})
		for _, s := range l.Stack {
			rows = append(rows, dtRow{text: "at " + stackText(s), attr: dtA(dtDim), depth: 2})
		}
	}
	return rows
}

// childRows lists a tree's rows without its root (shown already, as the row that opened it).
func (v *dtView) childRows(val devtools.Value, path string, depth int) []dtRow {
	if len(val.Children) == 0 {
		return []dtRow{{text: val.Text, attr: dtA(valueColor(val.Type)), depth: depth}}
	}
	was := v.open[path]
	v.open[path] = true
	rows := v.treeRows(val, path, depth-1)
	v.open[path] = was
	return rows[1:]
}

// treeRows lists a value tree's visible rows.
func (v *dtView) treeRows(val devtools.Value, path string, depth int) []dtRow {
	var rows []dtRow
	for _, tl := range devtools.Flatten(val, "", path, v.open) {
		r := dtRow{text: rowText(tl), attr: dtA(valueColor(tl.Value.Type)), depth: depth + tl.Depth, open: tl.Open}
		if !tl.Leaf {
			r.path = tl.Path
		}
		rows = append(rows, r)
	}
	return rows
}

func valueColor(t string) layout.Color {
	switch t {
	case "string":
		return dtOut
	case "number", "boolean":
		return dtNeg
	case "nil", "more":
		return dtDim
	case "function":
		return dtAccent
	case "error":
		return dtErr
	}
	return dtFg
}

func (v *dtView) netRows() []dtRow {
	var rows []dtRow
	if v.dropped > 0 {
		rows = append(rows, dtRow{text: fmt.Sprintf("(%d older entries dropped)", v.dropped), attr: dtA(dtDim)})
	}
	for _, f := range v.net {
		if v.world != "" && f.Session != v.world {
			continue
		}
		if !devtools.Matches(f, v.filter[dtNet]) {
			continue
		}
		arrow, col := "←", dtIn
		if f.Dir == "out" {
			arrow, col = "→", dtOut
		}
		switch f.Kind {
		case devtools.KindNeg, devtools.KindCmd:
			col = dtNeg
		case devtools.KindNote, devtools.KindMCCP:
			col = dtDim
		}
		text := dtTime(f.T) + " " + arrow + " " + devtools.Summary(f)
		if f.Wire > 0 {
			text += fmt.Sprintf("  [%d B on the wire]", f.Wire)
		}
		path := fmt.Sprintf("N%d", f.Seq)
		expandable := len(f.Raw) > 0 || f.Value != nil
		r := dtRow{text: text, attr: dtA(col)}
		if expandable {
			r.path, r.open = path, v.open[path]
		}
		rows = append(rows, r)
		if !r.open {
			continue
		}
		if f.Value != nil {
			rows = append(rows, v.childRows(devtools.FromAny(f.Value), path+"/v", 1)...)
		}
		for _, hx := range devtools.HexDump(f.Raw) {
			rows = append(rows, dtRow{text: hx, attr: dtA(dtDim), depth: 1})
		}
	}
	return rows
}

func (v *dtView) eventRows() []dtRow {
	var rows []dtRow
	f := strings.ToLower(v.filter[dtEvents])
	for _, e := range v.events {
		if v.world != "" && e.Session != "" && e.Session != v.world {
			continue
		}
		var args []string
		for _, a := range e.Args {
			args = append(args, a.Text)
		}
		text := dtTime(e.T) + " " + e.Source + " " + e.Name + "  " + strings.Join(args, ", ")
		if f != "" && !strings.Contains(strings.ToLower(text), f) {
			continue
		}
		path := fmt.Sprintf("E%d", e.Seq)
		r := dtRow{text: text, attr: dtA(dtFg), path: path, open: v.open[path]}
		if len(e.Args) == 0 {
			r.path = ""
		}
		rows = append(rows, r)
		if r.open {
			for i, a := range e.Args {
				rows = append(rows, v.treeRows(a, fmt.Sprintf("%s/%d", path, i), 1)...)
			}
		}
	}
	return rows
}

// dtConsoleCommand runs a Console line that starts with ':' (:lua, :js, :tf, :world name,
// :clear); it reports whether the line was one.
func (c *Client) dtConsoleCommand(v *dtView, text string) bool {
	cmd, arg, _ := strings.Cut(strings.TrimSpace(text), " ")
	if !strings.HasPrefix(cmd, ":") || len(cmd) < 2 {
		return false
	}
	switch strings.ToLower(cmd[1:]) {
	case "lua", "js", "tf":
		l := strings.ToLower(cmd[1:])
		for _, have := range devtoolsLangs() {
			if have == l {
				v.lang = l
				return true
			}
		}
		v.note = "this wpmu does not run " + l
	case "world":
		if arg = strings.TrimSpace(arg); arg == "" {
			c.dtNextWorld(v)
		} else {
			v.world = arg
		}
	case "clear":
		c.dt.Clear("console")
	default:
		return false
	}
	return true
}

func (c *Client) dtRowWidth(v *dtView) int { return c.dtPanelRect().W - 2 }

func (c *Client) dtNextWorld(v *dtView) {
	var names []string
	for _, s := range c.order {
		names = append(names, s.World.Name)
	}
	for _, s := range v.sessions {
		names = append(names, s.Name)
	}
	sort.Strings(names)
	names = dedupe(names)
	if len(names) == 0 {
		return
	}
	for i, n := range names {
		if n == v.world {
			v.world = names[(i+1)%len(names)]
			return
		}
	}
	v.world = names[0]
}

func dedupe(s []string) []string {
	out := s[:0]
	for i, x := range s {
		if i == 0 || x != s[i-1] {
			out = append(out, x)
		}
	}
	return out
}

// devtoolsClick focuses what was clicked: the panel, or the world beside it.
func (c *Client) devtoolsClick(x, y int) {
	v := c.dtv
	if v == nil || y >= c.ui.OutRows() {
		return
	}
	if r := c.dtPanelRect(); x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
		c.panelFocus("devtools")
	} else {
		c.panelFocus("world")
	}
}

// wrapWords breaks s into lines of at most width columns at spaces.
func wrapWords(s string, width int) []string {
	if s == "" {
		return []string{""}
	}
	var out []string
	line := ""
	for _, w := range strings.Fields(s) {
		if line != "" && cellWidth(line)+1+cellWidth(w) > width {
			out = append(out, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	return append(out, line)
}

// hit registers a clickable region of the panel (panel coordinates) for this frame.
func (v *dtView) hit(r layout.Rect, fn func()) { v.hits = append(v.hits, hitRegion{r: r, click: fn}) }

// safeGlyph keeps the panel's own chrome to characters every terminal draws one cell wide:
// symbols that terminals may draw as emoji or as wide East Asian characters are swapped for
// plain ones (a cell drawn wider than counted pushes the rest of the row onto the next one).
func safeGlyph(r rune) rune {
	switch r {
	case '▶':
		return '>'
	case '●':
		return '*'
	case '○':
		return 'o'
	case '❚':
		return '|'
	case '▸':
		return '+'
	case '▾':
		return '-'
	case '✖':
		return 'x'
	case '▲':
		return '!'
	case 'ℹ':
		return 'i'
	case '…':
		return '~'
	case '·':
		return '|'
	case '←':
		return '<'
	case '→':
		return '>'
	case '↑':
		return '^'
	case '↓':
		return 'v'
	case '›':
		return '>'
	}
	return r
}
