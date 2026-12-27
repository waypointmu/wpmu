// SPDX-License-Identifier: GPL-3.0-or-later

package client

// dialog.go: a modal form box over the output, drawn like the emoji picker (the panel standard's
// focused border, boxPut, an Overlay) and used by the world dialogs (worlddlg.go). A dialog is a
// column of fields: text and password fields, checkboxes, choices (Left/Right cycle them), a list,
// and a row of buttons. It has the keyboard while open: Tab and Shift+Tab (and Up and Down outside a
// list) move between fields, Enter presses the focused button (in a field: the first button; in a
// list: the list's action), Space toggles, Esc cancels. The mouse clicks fields, rows and buttons
// (a double click on a row runs the list's action) and the wheel scrolls a list. A dialog can open
// another over it (parent): closing the top one returns to the one below.

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

type fieldKind int

const (
	fText fieldKind = iota
	fPassword
	fCheck
	fChoice
	fList
	fButton
	fBody // read-only text that scrolls (consentdlg.go)
)

type dlgField struct {
	kind    fieldKind
	label   string
	hint    string // a text field's placeholder
	text    []rune
	cur     int
	on      bool
	choices []string
	ci      int
	rows    []string // a list's rows
	header  string   // a list's column header, drawn dim above its rows
	sel     int
	top     int
	height  int                        // a list's rows on screen
	act     func()                     // a button; a list's Enter and double click
	desc    func(choice string) string // a choice's description, shown dim on the rows under it
	changed func()                     // a choice was changed by the user
	lines   []bodyLine                 // fBody's text, wrapped when it is drawn (top, height: what shows)
	total   int                        // fBody's rows once wrapped
	at      layout.Rect
}

func (f *dlgField) value() string { return string(f.text) }

func (f *dlgField) set(s string) { f.text = []rune(s); f.cur = len(f.text) }

func (f *dlgField) choiceChanged() {
	if f.changed != nil {
		f.changed()
	}
}

func (f *dlgField) choice() string {
	if f.ci < len(f.choices) {
		return f.choices[f.ci]
	}
	return ""
}

type dialog struct {
	title   string
	fields  []*dlgField
	focus   int
	note    string // the status line: an error, or what just happened
	noteErr bool
	width   int               // wanted width (0: 64)
	letters func(r rune) bool // keys the dialog takes when the focus is not in a text field
	onEsc   func()            // Esc (nil: close)
	parent  *dialog           // the dialog below this one
	box     layout.Rect       // where it was drawn
	lastAt  time.Time         // the last click on a list row, for a double click
	lastRow int
	sizeW   int // the screen size it was laid out for
	sizeH   int
	tabs    []string            // a tab row under the top border (relayadminui.go)
	tab     int                 // the tab shown
	tabAt   []layout.Rect       // where the tabs were drawn
	onTab   func(i int)         // a tab was clicked
	onKey   func(k string) bool // keys the dialog's owner takes first
	before  func()              // run before every draw
	guard   bool                // only the player's own keys and clicks act on it
	stack   bool                // the buttons one under another, not in a row
	noteMin int                 // rows kept for the note, so the box does not move as it changes
	keys    string              // the key hint in the bottom border ("": the usual one)
	armed   func() bool         // false: this key or click came too soon to count (consentdlg.go)
	single  bool                // several keys read at once (a paste, type-ahead) do nothing
	dropped func(s string)      // they were thrown away
}

// choiceDescRows are the rows a choice's description takes under it.
const choiceDescRows = 2

func (d *dialog) focused() *dlgField {
	if d.focus >= 0 && d.focus < len(d.fields) {
		return d.fields[d.focus]
	}
	return nil
}

// field finds a field by its label.
func (d *dialog) field(label string) *dlgField {
	for _, f := range d.fields {
		if f.label == label {
			return f
		}
	}
	return nil
}

func (d *dialog) setNote(s string, isErr bool) { d.note, d.noteErr = s, isErr }

// openDialog shows d over the output (over the dialog already open, which it returns to on close).
func (c *Client) openDialog(d *dialog) bool {
	if c.emo.picker != nil {
		c.closeEmojiPicker()
	}
	c.suggestClose(false)
	d.parent = c.dlg
	c.dlg = d
	c.dlgRefresh()
	return c.dlg == d
}

// closeDialog closes the top dialog.
func (c *Client) closeDialog() {
	if c.dlg == nil {
		return
	}
	c.dlg = c.dlg.parent
	if c.dlg == nil {
		c.ui.Overlay = nil
		c.ui.Redraw()
		c.scheduleRender()
		return
	}
	c.dlgRefresh()
}

// closeAllDialogs closes the dialog and every one below it.
func (c *Client) closeAllDialogs() {
	for c.dlg != nil {
		c.closeDialog()
	}
}

var (
	dlgErr = layout.Attr{FG: dtWarn, Bold: true}
)

// dlgRefresh draws the top dialog (also after a resize).
func (c *Client) dlgRefresh() {
	d := c.dlg
	if d == nil {
		return
	}
	d.sizeW, d.sizeH = c.ui.W, c.ui.OutRows()
	if d.before != nil {
		d.before()
	}
	o := c.dlgDraw(d)
	if o == nil { // the window is too small for it
		c.dlg = nil
		c.ui.Overlay = nil
		c.ui.Redraw()
		c.scheduleRender()
		return
	}
	c.ui.Overlay = o
	c.ui.Redraw()
	c.scheduleRender()
}

func (c *Client) dlgDraw(d *dialog) *ui.Overlay {
	sw, sh := c.ui.W, c.ui.OutRows()
	w := d.width
	if w == 0 {
		w = 64
	}
	w = min(w, sw)
	labelW := 0
	rows := 0
	if len(d.tabs) > 0 {
		rows = 2
	}
	buttons := 0
	var body *dlgField
	var wrapped []bodyLine
	for _, f := range d.fields {
		switch f.kind {
		case fText, fPassword, fChoice:
			labelW = max(labelW, utf8.RuneCountInString(f.label))
			rows++
			if f.desc != nil {
				rows += choiceDescRows
			}
		case fCheck:
			rows++
		case fList:
			rows += max(f.height, 1)
			if f.header != "" {
				rows++
			}
		case fButton:
			buttons++
		case fBody:
			body = f
			wrapped = wrapBody(f.lines, max(w-4, 1))
		}
	}
	// a long note wraps at the box's inner width instead of being cut at the border
	note := []string{""}
	if d.note != "" {
		note = wrapWords(d.note, max(w-4, 1))
	}
	for len(note) < d.noteMin {
		note = append(note, "")
	}
	if body != nil && d.note == "" && d.noteMin == 0 {
		note = nil // only the blank row over the buttons
	}
	buttonRows := min(buttons, 1)
	if d.stack {
		buttonRows = buttons
	}
	if body != nil { // the text takes what is left, and scrolls
		room := sh - (2 + rows + 1 + len(note) + buttonRows)
		if room < min(3, len(wrapped)) {
			return nil
		}
		body.total, body.height = len(wrapped), min(len(wrapped), room)
		body.top = max(min(body.top, body.total-body.height), 0)
		rows += body.height
	}
	h := 2 + rows + 1 + len(note) + buttonRows // border, fields, blank, note
	if rows == 0 {
		h-- // a question: the note and the buttons only
	}
	if w < 30 || h > sh {
		return nil
	}
	x0, y0 := (sw-w)/2, max((sh-h)/2, 0)
	d.box = layout.Rect{X: x0, Y: y0, W: w, H: h}
	gr := layout.NewGrid(w, h)
	box(gr, pickBorder)
	boxPut(gr, 2, 0, " "+d.title+" ", pickTitle)
	curX, curY := -1, 0
	y := 1
	if len(d.tabs) > 0 {
		d.tabAt = d.tabAt[:0]
		tx := 2
		for i, t := range d.tabs {
			a := pickDim
			if i == d.tab {
				a = pickTab
			}
			end := boxPut(gr, tx, y, " "+t+" ", a)
			d.tabAt = append(d.tabAt, layout.Rect{X: tx, Y: y, W: end - tx, H: 1})
			tx = end + 1
		}
		y += 2
	}
	fx := 2 + labelW + 2
	bx := 2
	for i, f := range d.fields {
		focus := i == d.focus
		la := pickText
		if focus {
			la = pickBold
		}
		switch f.kind {
		case fBody:
			for r := 0; r < f.height; r++ {
				l := wrapped[f.top+r]
				boxPut(gr, 2+l.indent, y+r, l.text, l.a)
			}
			if f.top > 0 {
				boxPut(gr, w-2, y, "▲", pickTitle)
			}
			if f.top+f.height < f.total {
				boxPut(gr, w-2, y+f.height-1, "▼", pickTitle)
			}
			f.at = layout.Rect{X: 2, Y: y, W: w - 4, H: f.height}
			y += f.height
		case fText, fPassword:
			boxPut(gr, 2, y, f.label, la)
			fw := w - 2 - fx
			for x := fx; x < w-2; x++ {
				gr.Set(x, y, layout.Cell{R: ' ', A: pickField})
			}
			shown := f.text
			if f.kind == fPassword {
				shown = []rune(strings.Repeat("•", len(f.text)))
			}
			off := max(f.cur-(fw-1), 0)
			if len(shown) == 0 && !focus && f.hint != "" {
				boxPut(gr, fx, y, f.hint, layout.Attr{Dim: true, Underline: true})
			} else if off < len(shown) {
				boxPut(gr, fx, y, string(shown[off:]), pickField)
			}
			if focus {
				curX, curY = fx+f.cur-off, y
			}
			f.at = layout.Rect{X: fx, Y: y, W: max(fw, 1), H: 1}
			y++
		case fCheck:
			mark := gpcell.CheckMark(f.on, false) + " "
			a := pickText
			if focus {
				a = pickSel
			}
			end := boxPut(gr, fx, y, mark, a)
			end = boxPut(gr, end, y, f.label, la)
			f.at = layout.Rect{X: fx, Y: y, W: end - fx, H: 1}
			y++
		case fChoice:
			boxPut(gr, 2, y, f.label, la)
			a := pickTab
			if focus {
				a = pickSel
			}
			end := boxPut(gr, fx, y, "‹ "+f.choice()+" ›", a)
			f.at = layout.Rect{X: fx, Y: y, W: end - fx, H: 1}
			y++
			if f.desc != nil {
				lines := wrapWords(f.desc(f.choice()), max(w-fx-2, 1))
				for i := 0; i < choiceDescRows; i++ {
					if i < len(lines) {
						boxPut(gr, fx, y, lines[i], pickDim)
					}
					y++
				}
			}
		case fList:
			if f.header != "" {
				boxPut(gr, 2, y, f.header, pickDim)
				y++
			}
			n := max(f.height, 1)
			f.sel = max(min(f.sel, len(f.rows)-1), 0)
			if f.sel < f.top {
				f.top = f.sel
			}
			if f.sel >= f.top+n {
				f.top = f.sel - n + 1
			}
			f.top = max(min(f.top, len(f.rows)-n), 0)
			for r := 0; r < n; r++ {
				i := f.top + r
				if i >= len(f.rows) {
					if len(f.rows) == 0 && r == 0 && f.hint != "" {
						boxPut(gr, 2, y+r, f.hint, pickDim)
					}
					continue
				}
				a := pickText
				if i == f.sel {
					a = pickTab
					if focus {
						a = pickSel
					}
					for x := 2; x < w-2; x++ {
						gr.Set(x, y+r, layout.Cell{R: ' ', A: a})
					}
				}
				boxPut(gr, 2, y+r, f.rows[i], a)
			}
			if len(f.rows) > n {
				boxPut(gr, w-2, y, "▲", pickDim)
				boxPut(gr, w-2, y+n-1, "▼", pickDim)
			}
			f.at = layout.Rect{X: 2, Y: y, W: w - 4, H: n}
			y += n
		}
	}
	// the note, then the buttons
	if rows > 0 {
		y++
	}
	if d.note != "" {
		a := pickDim
		if d.noteErr {
			a = dlgErr
		}
		for i, l := range note {
			boxPut(gr, 2, y+i, l, a)
		}
	}
	y += len(note)
	for i, f := range d.fields {
		if f.kind != fButton {
			continue
		}
		a := pickTab
		if i == d.focus {
			a = pickSel
		}
		label := " " + f.label + " "
		if d.stack || d.armed != nil { // the chosen button is marked, not only coloured
			label = "  " + f.label + "  "
			if i == d.focus {
				label = "> " + f.label + " <"
			}
		}
		end := boxPut(gr, bx, y, label, a)
		f.at = layout.Rect{X: bx, Y: y, W: end - bx, H: 1}
		bx = end + 2
		if d.stack {
			bx = 2
			y++
		}
	}
	keys := " Tab next · Enter OK · Esc cancel "
	if f := d.focused(); f != nil && f.kind == fList {
		keys = " ↑↓ choose · Tab buttons · Esc close "
	}
	if d.keys != "" {
		keys = d.keys
	}
	if utf8.RuneCountInString(keys)+4 < w {
		boxPut(gr, w-2-utf8.RuneCountInString(keys), h-1, keys, pickDim)
	}
	return &ui.Overlay{X: x0, Y: y0, Grid: gr, CurX: curX, CurY: curY}
}

// nextKey splits the first key off s: an escape sequence, or one character.
func nextKey(s string) (string, string) {
	if s == "" {
		return "", ""
	}
	if s[0] != 0x1b || len(s) == 1 {
		_, n := utf8.DecodeRuneInString(s)
		return s[:n], s[n:]
	}
	switch s[1] {
	case '[':
		for i := 2; i < len(s); i++ {
			if s[i] >= 0x40 && s[i] <= 0x7e {
				return s[:i+1], s[i+1:]
			}
		}
		return s, ""
	case 'O':
		if len(s) >= 3 {
			return s[:3], s[3:]
		}
	}
	return s[:1], s[1:] // a lone Esc, then the rest
}

// dialogKeys handles keys while a dialog is open; it takes every key (the dialog is modal).
func (c *Client) dialogKeys(s string) bool {
	if c.dlg == nil {
		return false
	}
	if d := c.dlg; d.single {
		if _, more := nextKey(s); more != "" {
			if d.dropped != nil {
				d.dropped(s)
			}
			return true
		}
	}
	for s != "" && c.dlg != nil {
		var k string
		k, s = nextKey(s)
		c.dialogKey(c.dlg, k)
	}
	c.dlgRefresh()
	return true
}

func (c *Client) moveFocus(d *dialog, by int) {
	if len(d.fields) == 0 {
		return
	}
	d.focus = (d.focus + by + len(d.fields)) % len(d.fields)
}

// firstButton is the dialog's default action (Enter in a field).
func (d *dialog) firstButton() *dlgField {
	for _, f := range d.fields {
		if f.kind == fButton {
			return f
		}
	}
	return nil
}

func (c *Client) dialogKey(d *dialog, k string) {
	if d.guard && c.rc.injecting {
		return
	}
	if d.onKey != nil && d.onKey(k) {
		return
	}
	f := d.focused()
	if f == nil {
		return
	}
	switch k {
	case "\x1b", "\x07": // Esc, ^G
		if d.onEsc != nil {
			d.onEsc()
		} else {
			c.closeDialog()
		}
		return
	case "\t":
		c.moveFocus(d, 1)
		return
	case "\x1b[Z":
		c.moveFocus(d, -1)
		return
	}
	switch f.kind {
	case fList:
		n := max(f.height, 1)
		switch k {
		case "\x1b[A", "\x1bOA":
			f.sel = max(f.sel-1, 0)
		case "\x1b[B", "\x1bOB":
			f.sel = min(f.sel+1, max(len(f.rows)-1, 0))
		case "\x1b[5~":
			f.sel = max(f.sel-n, 0)
		case "\x1b[6~":
			f.sel = min(f.sel+n, max(len(f.rows)-1, 0))
		case "\x1b[H", "\x1bOH", "\x1b[1~":
			f.sel = 0
		case "\x1b[F", "\x1bOF", "\x1b[4~":
			f.sel = max(len(f.rows)-1, 0)
		case "\r", "\n":
			if f.act != nil && len(f.rows) > 0 {
				f.act()
			}
		default:
			if r, _ := utf8.DecodeRuneInString(k); d.letters != nil && len(k) == utf8.RuneLen(r) {
				d.letters(r)
			} else if k == "\x1b[3~" && d.letters != nil {
				d.letters(0x7f)
			}
		}
		return
	case fButton:
		switch k {
		case "\r", "\n", " ":
			if f.act != nil {
				f.act()
			}
		case "\x1b[C", "\x1bOC", "\x1b[B", "\x1bOB":
			c.moveFocus(d, 1)
		case "\x1b[D", "\x1bOD", "\x1b[A", "\x1bOA":
			c.moveFocus(d, -1)
		default:
			if r, _ := utf8.DecodeRuneInString(k); d.letters != nil && len(k) == utf8.RuneLen(r) {
				d.letters(r)
			}
		}
		return
	}
	switch k {
	case "\r", "\n":
		if b := d.firstButton(); b != nil && b.act != nil {
			b.act()
		}
		return
	case "\x1b[A", "\x1bOA":
		c.moveFocus(d, -1)
		return
	case "\x1b[B", "\x1bOB":
		c.moveFocus(d, 1)
		return
	}
	switch f.kind {
	case fCheck:
		if k == " " {
			f.on = !f.on
		}
	case fChoice:
		switch k {
		case " ", "\x1b[C", "\x1bOC":
			f.ci = (f.ci + 1) % max(len(f.choices), 1)
			f.choiceChanged()
		case "\x1b[D", "\x1bOD":
			f.ci = (f.ci + len(f.choices) - 1) % max(len(f.choices), 1)
			f.choiceChanged()
		}
	case fText, fPassword:
		switch k {
		case "\x1b[C", "\x1bOC", "\x06":
			f.cur = min(f.cur+1, len(f.text))
		case "\x1b[D", "\x1bOD", "\x02":
			f.cur = max(f.cur-1, 0)
		case "\x1b[H", "\x1bOH", "\x1b[1~", "\x01":
			f.cur = 0
		case "\x1b[F", "\x1bOF", "\x1b[4~", "\x05":
			f.cur = len(f.text)
		case "\x7f", "\b":
			if f.cur > 0 {
				f.text = append(f.text[:f.cur-1], f.text[f.cur:]...)
				f.cur--
			}
		case "\x1b[3~", "\x04":
			if f.cur < len(f.text) {
				f.text = append(f.text[:f.cur], f.text[f.cur+1:]...)
			}
		case "\x15": // ^U
			f.text, f.cur = nil, 0
		case "\x0b": // ^K
			f.text = f.text[:f.cur]
		default:
			r, _ := utf8.DecodeRuneInString(k)
			if k[0] != 0x1b && r >= ' ' && r != 0x7f {
				f.text = append(f.text[:f.cur], append([]rune{r}, f.text[f.cur:]...)...)
				f.cur++
			}
		}
	}
}

// dialogMouse handles a mouse report while a dialog is open (it is modal: reports outside it do
// nothing). b is the SGR button code at the 0-based screen cell x, y.
func (c *Client) dialogMouse(b, x, y int) {
	d := c.dlg
	if d == nil || !inRect(d.box, x, y) || d.guard && c.rc.injecting {
		return
	}
	lx, ly := x-d.box.X, y-d.box.Y
	for i, at := range d.tabAt {
		if b&(3|32|64) == 0 && inRect(at, lx, ly) && d.onTab != nil {
			d.onTab(i)
			c.dlgRefresh()
			return
		}
	}
	for i, f := range d.fields {
		if !inRect(f.at, lx, ly) {
			continue
		}
		if b&64 != 0 { // the wheel over a list or a text
			if f.kind == fBody {
				dir := -1
				if b&3 == 1 {
					dir = 1
				}
				c.scrollBody(f, dir)
				c.dlgRefresh()
			}
			if f.kind == fList {
				dir := -1
				if b&3 == 1 {
					dir = 1
				}
				f.sel = max(min(f.sel+dir, len(f.rows)-1), 0)
				c.dlgRefresh()
			}
			return
		}
		if b&32 != 0 || b&3 != 0 {
			return // motion, other buttons
		}
		if f.kind == fBody || d.armed != nil && !d.armed() {
			return
		}
		d.focus = i
		switch f.kind {
		case fText, fPassword:
			off := max(f.cur-(f.at.W-1), 0)
			f.cur = min(max(lx-f.at.X+off, 0), len(f.text))
		case fCheck:
			f.on = !f.on
		case fChoice:
			f.ci = (f.ci + 1) % max(len(f.choices), 1)
			f.choiceChanged()
		case fList:
			row := f.top + ly - f.at.Y
			if row < len(f.rows) {
				now := c.cfg.Now()
				double := row == f.sel && row == d.lastRow && now.Sub(d.lastAt) < 400*time.Millisecond
				f.sel, d.lastRow, d.lastAt = row, row, now
				if double && f.act != nil {
					f.act()
				}
			}
		case fButton:
			if f.act != nil {
				f.act()
			}
		}
		c.dlgRefresh()
		return
	}
}
