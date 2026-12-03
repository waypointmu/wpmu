// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/itsnotyoutoday/gtfparser"
	cmcpui "github.com/itsnotyoutoday/waypointmu/front/tui/cmcpcell"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
)

// The keys of panel focus that never depend on a library (13-ui-api.md, "Panel focus"):
//
//   - Esc Esc (two within half a second) always gives the focus back to the world. The first Esc
//     goes where a lone Esc always went (TF's Esc-as-meta prefix included); the second is ours.
//   - Ctrl-O and the Ctrl-X chords have built-in defaults (the same as cairn-tf's
//     cairn-kbbind.tf), used when TF binds nothing to the sequence: a TF binding always wins.
//   - A Ctrl-X chord neither TF nor the defaults know is dropped: no control byte is ever typed
//     into an input line.

// escWindow is how long a lone Esc waits for a second one.
const escWindow = 500 * time.Millisecond

// panelFallbacks are the built-in panel keys (raw bytes) and the /winnav words they run.
var panelFallbacks = map[string]string{
	"\x0f": "next", "\x18o": "next", "\x18O": "prev", "\x18n": "next", "\x18p": "prev", "\x180": "close",
	"\x18\x18": "world", "\x18x": "world", "\x18w": "mode",
	"\x18/": "numbers", "\x18?": "numbers", "\x18f": "focus toggle", "\x18z": "zoom", "\x18m": "menu",
	"\x18-": "resize -4", "\x18+": "resize +4", "\x18=": "resize +4",
	"\x18\x1b[A": "up", "\x18\x1b[B": "down", "\x18\x1b[C": "right", "\x18\x1b[D": "left",
	"\x18\x1bOA": "up", "\x18\x1bOB": "down", "\x18\x1bOC": "right", "\x18\x1bOD": "left",
	"\x18t": "tab next", "\x18T": "tab prev", "\x18a": "attention",
	"\x18e": "/emoji pick", "\x181": "goto 1", "\x182": "goto 2", "\x183": "goto 3", "\x184": "goto 4", "\x185": "goto 5",
	"\x186": "goto 6", "\x187": "goto 7", "\x188": "goto 8", "\x189": "goto 9",
}

// tfBound reports whether TF binds seq exactly, and whether it binds something longer that
// starts with it.
func (c *Client) tfBound(seq string) (exact, longer bool) {
	for _, b := range c.in.Bindings() {
		switch {
		case b.Seq == seq:
			exact = true
		case strings.HasPrefix(b.Seq, seq):
			longer = true
		}
	}
	return
}

// escapeKey takes Esc Esc: two Escapes within half a second. The first goes where a lone Esc
// always goes (TF's Esc-as-meta prefix, a CMCP screen, a panel's menu); the second is taken here.
// It reports whether s was used.
func (c *Client) escapeKey(s string) bool {
	if s == "\x1b\x1b" {
		c.escHeld = false
		c.escapeHome()
		return true
	}
	if s != "\x1b" {
		c.escHeld = false
		return false
	}
	now := c.cfg.Now()
	if c.escHeld && now.Sub(c.escAt) <= escWindow {
		c.escHeld = false
		c.escapeHome()
		return true
	}
	c.escAt, c.escHeld = now, true
	return false
}

// escapeHome is Esc Esc: close a menu, stop typing a filter, give the focus to the world.
func (c *Client) escapeHome() {
	if v := c.dtv; v != nil {
		v.menu, v.filterEdit = nil, false
	}
	c.badges = false
	c.panelFocus("world")
	c.afterTask()
}

// onKeysTF hands keys to TF's keyboard handling (bindings, the input line).
func (c *Client) onKeysTF(s string) {
	c.in.KeyPressed(s)
	if c.in.PendingKeys() != "" {
		if c.keyTimer != nil {
			c.keyTimer.Stop()
		}
		c.keyTimer = time.AfterFunc(250*time.Millisecond, func() {
			c.run.Post(func(*gtfparser.Interp) { c.in.FlushKeys(); c.afterTask() })
		})
	}
}

// panelKey runs Ctrl-O and the Ctrl-X chords. It reports whether s was used.
func (c *Client) panelKey(s string) bool {
	if i := strings.IndexByte(s, 0x18); i > 0 && !c.ctlX {
		// a ^X inside a run of keys (a paste, fast typing): the keys before it, then the chord
		c.onKeys(s[:i])
		c.onKeys(s[i:])
		return true
	}
	if c.ctlX {
		c.ctlX = false
		return c.chordThen("\x18" + s)
	}
	if s == "\x18" {
		if exact, _ := c.tfBound(s); exact || c.in.PendingKeys() != "" {
			c.onKeysTF(s)
			c.afterTask()
			return true
		}
		c.ctlX = true      // wait for the key that completes the chord
		c.scheduleRender() // the hint bar shows the ^X keys
		return true
	}
	if strings.HasPrefix(s, "\x18") && len(s) > 1 {
		return c.chordThen(s)
	}
	if s == "\x0f" {
		if exact, longer := c.tfBound(s); exact || longer {
			c.onKeysTF(s) // TF's binding (cairn-kbbind.tf's, or the user's) wins
			c.afterTask()
			return true
		}
		c.runWinnav(panelFallbacks[s])
		return true
	}
	return false
}

// chordThen runs the chord at the start of s (^X and the one key after it) and hands the rest on.
func (c *Client) chordThen(s string) bool {
	n := 1
	switch {
	case len(s) < 2:
	case s[1] == 0x1b && len(s) >= 4 && (s[2] == '[' || s[2] == 'O'):
		n = 4 // ^X and an arrow (Esc [ A)
		for n < len(s) && n < 8 && (s[n-1] < 0x40 || s[n-1] > 0x7e) {
			n++ // a longer CSI key such as Esc [ 1 ; 5 A
		}
	default:
		_, w := utf8.DecodeRuneInString(s[1:])
		n = 1 + w
	}
	c.chord(s[:n])
	if rest := s[n:]; rest != "" {
		c.onKeys(rest)
	}
	return true
}

// chord runs a complete Ctrl-X sequence: TF's binding when it has one (or one that continues
// it), else the built-in default, else nothing (the bytes are dropped).
func (c *Client) chord(seq string) bool {
	if exact, longer := c.tfBound(seq); exact || longer {
		c.onKeysTF(seq)
		c.afterTask()
		return true
	}
	if act, ok := panelFallbacks[seq]; ok {
		c.runWinnav(act)
		return true
	}
	c.afterTask() // an unknown chord: dropped, never typed
	return true
}

func (c *Client) runWinnav(act string) {
	if strings.HasPrefix(act, "/") {
		c.in.Exec(act) // a command of its own (^X e: the emoji picker)
	} else if act == "menu" {
		c.openPanelMenu()
	} else {
		c.cmdWinnav(c.in, act)
	}
	c.afterTask()
}

// ---- the console's input line ----

// dtEditor is a one-line editor inside a panel, with history.
type dtEditor struct {
	text []rune
	pos  int
	hist []string
	hpos int // -1 = not browsing
}

func (e *dtEditor) String() string { return string(e.text) }
func (e *dtEditor) set(s string)   { e.text, e.pos, e.hpos = []rune(s), utf8.RuneCountInString(s), -1 }
func (e *dtEditor) insert(s string) {
	r := []rune(s)
	e.text = append(e.text[:e.pos], append(r, e.text[e.pos:]...)...)
	e.pos += len(r)
}

// key edits the line; it reports whether the key was an editing key.
func (e *dtEditor) key(name string) bool {
	switch name {
	case "left", "ctrl_b":
		e.pos = max(e.pos-1, 0)
	case "right", "ctrl_f":
		e.pos = min(e.pos+1, len(e.text))
	case "home", "ctrl_a":
		e.pos = 0
	case "end", "ctrl_e":
		e.pos = len(e.text)
	case "ctrl_h", "\x7f", "backspace":
		if e.pos > 0 {
			e.text = append(e.text[:e.pos-1], e.text[e.pos:]...)
			e.pos--
		}
	case "ctrl_d", "delete":
		if e.pos < len(e.text) {
			e.text = append(e.text[:e.pos], e.text[e.pos+1:]...)
		}
	case "ctrl_u":
		e.text, e.pos = e.text[e.pos:], 0
	case "ctrl_k":
		e.text = e.text[:e.pos]
	case "ctrl_w":
		i := e.pos
		for i > 0 && e.text[i-1] == ' ' {
			i--
		}
		for i > 0 && e.text[i-1] != ' ' {
			i--
		}
		e.text, e.pos = append(e.text[:i], e.text[e.pos:]...), i
	case "up":
		if len(e.hist) == 0 {
			return true
		}
		if e.hpos < 0 {
			e.hpos = len(e.hist)
		}
		e.hpos = max(e.hpos-1, 0)
		e.text, e.pos = []rune(e.hist[e.hpos]), len([]rune(e.hist[e.hpos]))
	case "down":
		if e.hpos < 0 {
			return true
		}
		e.hpos++
		if e.hpos >= len(e.hist) {
			e.text, e.pos, e.hpos = nil, 0, -1
		} else {
			e.text, e.pos = []rune(e.hist[e.hpos]), len([]rune(e.hist[e.hpos]))
		}
	default:
		return false
	}
	return true
}

// take ends the line: it is returned and kept in the history.
func (e *dtEditor) take() string {
	s := string(e.text)
	if t := strings.TrimSpace(s); t != "" && (len(e.hist) == 0 || e.hist[len(e.hist)-1] != s) {
		e.hist = append(e.hist, s)
		if len(e.hist) > 200 {
			e.hist = e.hist[1:]
		}
	}
	e.text, e.pos, e.hpos = nil, 0, -1
	return s
}

// draw writes the line from x, scrolled so the cursor shows; it returns the cursor's column.
func (e *dtEditor) draw(g *layout.Grid, x, y, maxX int, a layout.Attr) int {
	room := maxX - x - 1
	start := 0
	if room > 0 && e.pos > room {
		start = e.pos - room
	}
	cx := x
	for i := start; i <= len(e.text); i++ {
		if i == e.pos {
			cx = x
		}
		if i == len(e.text) || x >= maxX {
			break
		}
		x = dtPut(g, x, y, maxX, string(e.text[i]), a)
	}
	return min(cx, maxX-1)
}

// ---- keys inside the panel ----

// devtoolsInput takes every key while the DevTools panel has focus: nothing reaches the world's
// input line. Panel keys (Ctrl-O, Ctrl-X ...) still work; a line starting with / is a TF command.
func (c *Client) devtoolsInput(s string) bool {
	if c.dtv == nil || !c.dtFocus {
		return false
	}
	if c.panelKey(s) {
		return true
	}
	if !c.devtoolsKey(s) {
		// a paste or several keys at once: typed into the panel's line, line by line
		c.devtoolsPaste(s)
	}
	c.afterTask()
	return true
}

func (c *Client) devtoolsPaste(s string) {
	v := c.dtv
	for len(s) > 0 && c.dtv == v && c.dtFocus {
		i := strings.IndexAny(s, "\r\n")
		part := s
		if i >= 0 {
			part = s[:i]
		}
		if clean := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, part); clean != "" && c.dtTyping(v) {
			v.ed.insert(clean)
		}
		if i < 0 {
			return
		}
		c.devtoolsKey("\r")
		s = s[i+1:]
	}
}

// dtTyping reports whether the focused panel takes typed text now.
func (c *Client) dtTyping(v *dtView) bool {
	return v.menu == nil && (v.panel == dtConsole || v.filterEdit)
}

// devtoolsKey handles one key in the focused panel; false means s was not one key.
func (c *Client) devtoolsKey(raw string) bool {
	v := c.dtv
	name, ok := cmcpui.KeyName(raw)
	if !ok {
		switch raw {
		case "\x1b[3~":
			name = "delete"
		default:
			return false
		}
	}
	if name == "ctrl_?" || raw == "\x7f" {
		name = "backspace"
	}
	v.note = ""
	if v.menu != nil {
		c.menuKey(name)
		return true
	}
	p := v.panel
	rows := c.dtRows(v, c.dtRowWidth(v))
	move := func(d int) {
		v.follow[p] = false
		v.sel[p] = max(min(v.sel[p]+d, len(rows)-1), 0)
		if v.sel[p] == len(rows)-1 {
			v.follow[p] = true
		}
	}
	toggle := func(open int) { // 1 open, 0 close, -1 flip
		if sel := v.sel[p]; sel < len(rows) && rows[sel].path != "" {
			path := rows[sel].path
			v.open[path] = open == 1 || (open < 0 && !v.open[path])
			v.follow[p] = false
		}
	}
	page := max(c.ui.OutRows()-5, 1)
	switch name {
	case "esc":
		switch {
		case v.filterEdit:
			v.filterEdit = false
			v.ed.set("")
		default:
			c.panelFocus("world")
		}
		return true
	case "tab":
		v.panel, v.filterEdit = (v.panel+1)%dtPanels, false
		return true
	case "shift_tab":
		v.panel, v.filterEdit = (v.panel+dtPanels-1)%dtPanels, false
		return true
	case "pgup":
		move(-page)
		return true
	case "pgdn":
		move(page)
		return true
	case "ctrl_up", "alt_up", "shift_up":
		move(-1)
		return true
	case "ctrl_down", "alt_down", "shift_down":
		move(1)
		return true
	}
	if c.dtTyping(v) {
		switch name {
		case "enter":
			line := v.ed.take()
			if v.filterEdit {
				v.filter[p], v.filterEdit = strings.TrimSpace(line), false
				v.follow[p] = true
				return true
			}
			if strings.TrimSpace(line) == "" {
				toggle(-1)
				return true
			}
			c.consoleLine(v, line)
			return true
		case "right", "left":
			if len(v.ed.text) == 0 {
				toggle(map[string]int{"right": 1, "left": 0}[name])
				return true
			}
		}
		if v.ed.key(name) {
			return true
		}
		if utf8.RuneCountInString(name) == 1 && !strings.HasPrefix(name, "ctrl_") {
			v.ed.insert(name)
		}
		return true // any other key: dropped, never typed into the world's line
	}
	// Network, Events and the others: single keys
	switch name {
	case "up":
		move(-1)
	case "down":
		move(1)
	case "home":
		move(-len(rows))
	case "end":
		move(len(rows))
	case "right":
		toggle(1)
	case "left":
		toggle(0)
	case "enter":
		toggle(-1)
	case "/":
		if p == dtNet || p == dtEvents {
			v.filterEdit = true
			v.ed.set(v.filter[p])
		}
	case " ":
		v.paused = !v.paused
		if !v.paused {
			for _, m := range v.held {
				v.apply(m)
			}
			v.held = nil
		}
	case "c":
		c.dtClear(v)
	case "x":
		c.dtExport(v)
	case "w":
		c.dtNextWorld(v)
	}
	return true
}

// consoleLine runs a line typed in the Console: a /command goes to TF as if typed in the world
// (so /quit, /winnav and /devtools always work: Lua and JS never start a line with /), a :word
// sets the console, anything else is evaluated in the chosen language.
func (c *Client) consoleLine(v *dtView, line string) {
	v.follow[dtConsole] = true
	if strings.HasPrefix(strings.TrimSpace(line), "/") {
		c.tfLine(strings.TrimSpace(line))
		return
	}
	if c.dtConsoleCommand(v, line) {
		return
	}
	c.devtoolsEval(v.lang, v.world, line, nil)
}

// tfLine runs a line as if typed on the world's input line.
func (c *Client) tfLine(line string) {
	old, at := c.in.Input().Text(), 0
	c.in.Input().Set(line, len(line))
	c.in.KeyPressed("\r")
	if c.in.Input().Text() == "" && old != "" {
		c.in.Input().Set(old, at) // the world's half-typed line comes back
	}
}

func (c *Client) dtClear(v *dtView) {
	switch v.panel {
	case dtNet:
		c.dt.Clear("net")
	case dtEvents:
		c.dt.Clear("events")
	case dtConsole:
		c.dt.Clear("console")
	}
}

func (c *Client) dtExport(v *dtView) {
	path, err := c.devtoolsExport("", v.world)
	if err != nil {
		v.note = "export: " + err.Error()
	} else {
		v.note = "saved " + path
	}
}

// ---- the panel menu (^X m) ----

type dtMenuItem struct {
	label string
	run   func()
}

type dtMenu struct {
	items []dtMenuItem
	sel   int
}

// openPanelMenu opens the focused panel's menu: its tabs and actions, DOS style.
func (c *Client) openPanelMenu() {
	v := c.dtv
	if v == nil {
		return
	}
	c.dtFocus = true
	m := &dtMenu{}
	for i, t := range dtTabs {
		m.items = append(m.items, dtMenuItem{t, func() { v.panel, v.filterEdit = i, false }})
	}
	pause := "Pause"
	if v.paused {
		pause = "Resume"
	}
	m.items = append(m.items,
		dtMenuItem{},
		dtMenuItem{"Clear", func() { c.dtClear(v) }},
		dtMenuItem{pause, func() { v.paused = !v.paused }},
		dtMenuItem{"Filter...", func() { v.filterEdit = true; v.ed.set(v.filter[v.panel]) }},
		dtMenuItem{"Export capture", func() { c.dtExport(v) }},
		dtMenuItem{"Wider", func() { c.cmdWinnav(c.in, "resize +4") }},
		dtMenuItem{"Narrower", func() { c.cmdWinnav(c.in, "resize -4") }},
		dtMenuItem{"Zoom", func() { v.zoom = !v.zoom }},
		dtMenuItem{"Arrange (window mode)", func() { c.enterWindowMode() }},
		dtMenuItem{"Back to the world", func() { c.panelFocus("world") }},
		dtMenuItem{"Close", func() { c.devtoolsClose() }},
	)
	m.sel = v.panel
	v.menu = m
}

func (c *Client) menuKey(name string) {
	v := c.dtv
	m := v.menu
	step := func(d int) {
		for range m.items {
			m.sel = (m.sel + d + len(m.items)) % len(m.items)
			if m.items[m.sel].label != "" {
				return
			}
		}
	}
	switch name {
	case "up":
		step(-1)
	case "down", "tab":
		step(1)
	case "esc":
		v.menu = nil
	case "enter", " ":
		v.menu = nil
		if run := m.items[m.sel].run; run != nil {
			run()
		}
	}
}

func (m *dtMenu) draw(g *layout.Grid, x0, x1 int) {
	w := 4
	for _, it := range m.items {
		w = max(w, cellWidth(it.label)+4)
	}
	x := x0 + 1
	box := layout.Attr{FG: dtFg, BG: dtBar}
	sel := layout.Attr{FG: dtBg, BG: dtFocusC, Bold: true}
	y := 1
	dtPut(g, x, y, x1, "┌"+strings.Repeat("─", w-2)+"┐", box)
	for i, it := range m.items {
		y++
		if y >= g.H-1 {
			break
		}
		if it.label == "" {
			dtPut(g, x, y, x1, "├"+strings.Repeat("─", w-2)+"┤", box)
			continue
		}
		a := box
		if i == m.sel {
			a = sel
		}
		dtPut(g, x, y, x1, "│", box)
		dtPut(g, x+1, y, x1, " "+it.label+strings.Repeat(" ", w-3-cellWidth(it.label)), a)
		dtPut(g, x+w-1, y, x1, "│", box)
	}
	if y+1 < g.H {
		dtPut(g, x, y+1, x1, "└"+strings.Repeat("─", w-2)+"┘", box)
	}
}

// ---- size ----

// resizePanel applies /winnav resize: +n or -n columns (rows for a top or bottom dock), N% of
// the screen, or N.
func (c *Client) resizePanel(arg string) bool {
	v := c.dtv
	if v == nil {
		return false
	}
	pr := c.dtPanelRect()
	cur, whole := pr.W, c.ui.W
	if c.dtLay.vertical() {
		cur, whole = pr.H, c.ui.OutRows()
	}
	arg = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(arg), "cols"))
	n := cur
	switch {
	case strings.HasSuffix(arg, "%"):
		pc, err := strconv.Atoi(strings.TrimSuffix(arg, "%"))
		if err != nil {
			return false
		}
		n = whole * pc / 100
	case strings.HasPrefix(arg, "+") || strings.HasPrefix(arg, "-"):
		d, err := strconv.Atoi(arg)
		if err != nil {
			return false
		}
		n = cur + d
	default:
		d, err := strconv.Atoi(arg)
		if err != nil {
			return false
		}
		n = d
	}
	if c.dtLay.dock() == "float" {
		c.dtLay.FW = max(n, 30)
	} else {
		c.dtLay.Size = max(n, 6)
	}
	v.zoom = false
	saveDevtoolsLayout(c.cfg.HomeDir, c.dtLay)
	c.afterTask()
	return true
}

// tuiStatePath is the state ledger (~/.wpmu/state.json); panel layouts live in its "tui" section.
func tuiStatePath(home string) string { return filepath.Join(dataDirFor(home), "state.json") }

// updateTUIPanel stores a panel's layout under tui.panels.<id>, leaving the rest of the file as
// it is.
func updateTUIPanel(home, id string, fields map[string]any) {
	p := tuiStatePath(home)
	doc := map[string]any{}
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, &doc)
	}
	tuiSec, _ := doc["tui"].(map[string]any)
	if tuiSec == nil {
		tuiSec = map[string]any{}
	}
	panels, _ := tuiSec["panels"].(map[string]any)
	if panels == nil {
		panels = map[string]any{}
	}
	panels[id], tuiSec["panels"], doc["tui"] = fields, panels, tuiSec
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	tmp := p + ".tmp"
	if os.WriteFile(tmp, append(b, '\n'), 0o600) == nil {
		_ = os.Rename(tmp, p)
	}
}
