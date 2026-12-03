// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/devtools"
	cmcpui "github.com/itsnotyoutoday/waypointmu/front/tui/cmcpcell"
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
	note   string // a one-off message in the hint row
	zoom   bool   // the panel covers the whole output area for now (^X z)
}

// dtRow is one line of a panel.
type dtRow struct {
	text  string
	attr  layout.Attr
	path  string // toggles open/closed with Enter; "" = not expandable
	open  bool
	depth int
}

func (c *Client) devtoolsOpen(panel int) {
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
		c.dtFocus = true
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
	c.dtFocus = true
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

// dtPanelWidth is the docked panel's width for a screen w columns wide; 0 means the panel takes
// the whole output area (zoomed, or a screen too narrow to split).
func (c *Client) dtPanelWidth(v *dtView, w int) int {
	if v.zoom || w < 72 {
		return 0
	}
	return max(min(w*45/100, 110), 34)
}

// devtoolsSyncSurface draws the open DevTools as a panel docked on the right of the world's
// output; the game text keeps the left part (so TF's window, wrap and NAWS follow the narrower
// pane, as with any docked panel). Zoomed it covers the output area.
func (c *Client) devtoolsSyncSurface() {
	v := c.dtv
	if v == nil || !c.ui.Visual {
		return
	}
	w, h := c.ui.W, c.ui.OutRows()
	if w < 20 || h < 5 {
		return
	}
	g := layout.NewGrid(w, h)
	pw := c.dtPanelWidth(v, w)
	if pw == 0 {
		over := make([]bool, w*h)
		for i := range over {
			over[i] = true
			g.Cells[i].A = dtA(dtFg)
		}
		c.dtDraw(v, g, 0, w)
		c.dtGlow(g, 0, w)
		c.ui.Surf = &ui.Surface{Grid: g, Text: layout.Rect{W: w, H: h}, Over: over}
	} else {
		x0 := w - pw
		for y := 0; y < h; y++ {
			for x := x0 - 1; x < w; x++ {
				g.Set(x, y, layout.Cell{R: ' ', A: dtA(dtFg)})
			}
		}
		// the border between the world and the panel: accent when the panel has focus
		ba := layout.Attr{FG: dtDim, BG: dtBg}
		if c.dtFocus {
			ba = layout.Attr{FG: dtFocusC, BG: dtBg, Bold: true}
		}
		for y := 0; y < h; y++ {
			g.Set(x0-1, y, layout.Cell{R: '│', A: ba})
		}
		c.dtDraw(v, g, x0, w)
		c.dtGlow(g, x0, w)
		c.ui.Surf = &ui.Surface{Grid: g, Text: layout.Rect{W: x0 - 1, H: h}}
	}
	c.setMouse(true)
}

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
func (v *dtView) focusText() string { return "DevTools › " + dtTabs[v.panel] }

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
	x := dtPut(g, x0, 0, x1, mark+v.focusText()+" ", title)
	state := "● rec"
	if v.paused {
		state = "❚❚ paused"
	} else if !c.dt.Active() {
		state = "○ off"
	}
	right := state + " " + orStr(v.world, "(no world)") + " "
	if v.zoom {
		right = "zoomed  " + right
	}
	dtPut(g, max(x1-cellWidth(right), x+1), 0, x1, right, title)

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
		x = dtPut(g, x, 1, x1, " "+t+" ", a)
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
			x = dtPut(g, x, 2, x1, " "+strings.ToUpper(l)+" ", a) + 1
		}
		x = dtPut(g, x+1, 2, x1, "World "+orStr(v.world, "(none)"), tool)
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

	// content
	rows := c.dtRows(v, w-2)
	area := h - 4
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
		}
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

	// last row: the keys
	keys := layout.Attr{FG: dtDim, BG: dtBar}
	dtFill(g, x0, x1, h-1, keys)
	hint := v.note
	if hint == "" {
		switch {
		case !focused:
			hint = "^O focus here · ^X 0 close · /help devtools"
		case v.panel == dtConsole:
			hint = "Enter run · :lua :js :tf :world name · ↑↓ → ← rows · Tab panel · Esc world"
		case v.panel == dtNet:
			hint = "type+Enter filter · Space pause · c clear · x export · ↑↓ → · Tab · Esc"
		case v.panel == dtEvents:
			hint = "type+Enter filter · Space pause · c clear · ↑↓ → · Tab · Esc"
		default:
			hint = "Tab next panel · ^X z zoom · Esc world"
		}
	}
	dtPut(g, x0+1, h-1, x1, hint, keys)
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

// devtoolsKey handles one key while the DevTools panel has focus. It reports whether the key was
// taken; keys it leaves go to TF (its bindings, ^O and ^X among them) and the input line.
func (c *Client) devtoolsKey(raw string) bool {
	v := c.dtv
	if v == nil || !c.dtFocus || c.in.PendingKeys() != "" {
		return false // a key sequence TF is collecting (^X ...) stays TF's
	}
	name, ok := cmcpui.KeyName(raw)
	if !ok {
		return false
	}
	v.note = ""
	p := v.panel
	empty := c.in.Input().Text() == ""
	rows := c.dtRows(v, c.dtRowWidth(v))
	move := func(d int) {
		v.follow[p] = false
		v.sel[p] = max(min(v.sel[p]+d, len(rows)-1), 0)
		if v.sel[p] == len(rows)-1 {
			v.follow[p] = true
		}
	}
	page := max(c.ui.OutRows()-4, 1)
	switch name {
	case "esc":
		c.panelFocus("world")
		return true
	case "tab":
		v.panel = (v.panel + 1) % dtPanels
	case "shift_tab":
		v.panel = (v.panel + dtPanels - 1) % dtPanels
	case "up":
		move(-1)
	case "down":
		move(1)
	case "pgup":
		move(-page)
	case "pgdn":
		move(page)
	case "home", "end":
		if !empty {
			return false
		}
		if name == "home" {
			move(-len(rows))
		} else {
			move(len(rows))
		}
	case "right", "left":
		if !empty {
			return false
		}
		if sel := v.sel[p]; sel < len(rows) && rows[sel].path != "" {
			v.open[rows[sel].path] = name == "right"
			v.follow[p] = false
		}
	case "enter":
		text := c.in.Input().Text()
		if text == "" {
			if sel := v.sel[p]; sel < len(rows) && rows[sel].path != "" {
				v.open[rows[sel].path] = !v.open[rows[sel].path]
				v.follow[p] = false
			}
			break
		}
		c.in.Input().Set("", 0)
		v.follow[p] = true
		if p == dtConsole {
			if !c.dtConsoleCommand(v, text) {
				c.devtoolsEval(v.lang, v.world, text, nil)
			}
		} else {
			v.filter[p] = strings.TrimSpace(text)
		}
	default:
		// single keys, in the panels that take no typed lines, while the input line is empty
		if !empty || p == dtConsole {
			return false
		}
		switch name {
		case " ":
			v.paused = !v.paused
			if !v.paused {
				for _, m := range v.held {
					v.apply(m)
				}
				v.held = nil
			}
		case "c":
			switch p {
			case dtNet:
				c.dt.Clear("net")
			case dtEvents:
				c.dt.Clear("events")
			}
		case "x":
			if p == dtNet {
				path, err := c.devtoolsExport("", v.world)
				if err != nil {
					v.note = "export: " + err.Error()
				} else {
					v.note = "saved " + path
				}
			}
		case "w":
			c.dtNextWorld(v)
		case "/":
			v.note = "type the filter, then Enter (Enter on an empty line opens a row)"
		default:
			return false
		}
	}
	c.afterTask()
	return true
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

func (c *Client) dtRowWidth(v *dtView) int {
	if pw := c.dtPanelWidth(v, c.ui.W); pw > 0 {
		return pw - 2
	}
	return c.ui.W - 2
}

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

// devtoolsInput takes typed input while the DevTools panel has focus: its keys, and the input
// line, whose Enter is DevTools' (a Console line is evaluated, elsewhere it is the filter), so
// nothing typed there reaches the game. Other keys (^O, ^X ..., editing) go to TF as usual.
func (c *Client) devtoolsInput(s string) bool {
	if c.dtv == nil || !c.dtFocus {
		return false
	}
	if c.devtoolsKey(s) {
		return true
	}
	for len(s) > 0 && c.dtv != nil && c.dtFocus {
		i := strings.IndexAny(s, "\r\n")
		if i < 0 {
			c.in.KeyPressed(s)
			s = ""
			break
		}
		if i > 0 {
			c.in.KeyPressed(s[:i])
		}
		c.devtoolsKey(s[i : i+1])
		s = s[i+1:]
	}
	if s != "" {
		c.onKeys(s) // the focus moved part way: the rest is the world's
	}
	return true
}

// devtoolsClick focuses what was clicked: the panel, or the world beside it.
func (c *Client) devtoolsClick(x, y int) {
	v := c.dtv
	if v == nil || y >= c.ui.OutRows() {
		return
	}
	pw := c.dtPanelWidth(v, c.ui.W)
	if pw == 0 || x >= c.ui.W-pw-1 {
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
