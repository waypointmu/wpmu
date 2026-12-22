// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/emoji"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

// emojipick.go is the emoji picker (waypointmu docs/design/18-input-emoji-speech.md, A4): a modal
// box centred over the output with a search line, a category row, a grid and a preview line.
// /emoji pick opens it; the default key, ^X e, is a binding in our TF standard library
// (cairn-tf's cairn-kbbind.tf: /def -i -b'^Xe' = /emoji pick), not Go, so it can be rebound like
// any other. While it is open it has the keyboard: typing searches, arrows move, PgUp and PgDn
// page, Tab and Shift+Tab change category, Enter inserts the emoji at the input cursor, Escape
// closes. It never sends anything.
//
// The grid shows only what a terminal draws reliably in one two-column cell (emoji.GridSafe): a
// single character with emoji presentation, no newer than emoji_max_version (default 13.0). ZWJ
// sequences, flags, keycaps and emoji that need VS16 are left out unless emoji_picker_all is on;
// Tab completion and :shortcodes: still reach every emoji.

const (
	maxVersionVar = "emoji_max_version"
	pickAllVar    = "emoji_picker_all"
)

// pickerCats are the category tabs: "Recent", "Auto" (what emojitype converts) and gemoji's
// categories, with short labels.
var pickerCats = []struct{ label, cat string }{
	{"Recent", ""}, {"Auto", ""}, {"Smileys", "Smileys & Emotion"}, {"People", "People & Body"},
	{"Nature", "Animals & Nature"}, {"Food", "Food & Drink"}, {"Travel", "Travel & Places"},
	{"Activity", "Activities"}, {"Objects", "Objects"}, {"Symbols", "Symbols"}, {"Flags", "Flags"},
}

const (
	catRecent = 0
	catAuto   = 1
)

type emojiPicker struct {
	query string
	cat   int // index into pickerCats
	sel   int // selected item
	top   int // first grid row (or list row) shown
	list  []emoji.Emoji
	auto  []string // the Auto tab: what is typed, beside list
	why   string   // the world cannot take emoji: shown, Enter does nothing
}

// openEmojiPicker opens the picker over the output (and closes a suggestion list).
func (c *Client) openEmojiPicker() {
	c.suggestClose(false)
	p := &emojiPicker{cat: catRecent}
	if len(c.emo.recent) == 0 {
		p.cat = catAuto + 1
	}
	if ok, why := c.emojiWorld(); !ok {
		p.why = why
	}
	c.emo.picker = p
	c.pickerRefresh()
}

func (c *Client) closeEmojiPicker() {
	c.emo.picker = nil
	c.ui.Overlay = nil
	c.ui.Redraw() // repaint under the box: a glyph a terminal drew wider than measured goes too
	c.scheduleRender()
}

// pickerMaxVersion is emoji_max_version, or the default.
func (c *Client) pickerMaxVersion() string {
	if v := strings.TrimSpace(c.in.Var(maxVersionVar)); v != "" {
		if _, err := strconv.ParseFloat(v, 64); err == nil {
			return v
		}
	}
	return emoji.DefaultMaxVersion
}

// pickerShows reports whether the grid may show e.
func (c *Client) pickerShows(e emoji.Emoji) bool {
	return isOn(c.in.Var(pickAllVar)) || emoji.GridSafe(e, c.pickerMaxVersion())
}

// pickerItems is what the picker shows: search results, the recent emoji, the Auto list, or a
// category.
func (c *Client) pickerItems(p *emojiPicker) []emoji.Emoji {
	p.auto = nil
	var out []emoji.Emoji
	switch {
	case strings.TrimSpace(p.query) != "":
		for _, e := range emoji.Search(p.query, 0) {
			if c.pickerShows(e) {
				out = append(out, e)
			}
		}
	case p.cat == catRecent:
		for _, ch := range c.emo.recent {
			out = append(out, emojiFor(ch))
		}
	case p.cat == catAuto:
		for _, e := range emoji.Emoticons {
			out = append(out, emojiFor(e.Emoji))
			p.auto = append(p.auto, e.Text)
		}
	default:
		for _, e := range emoji.All() {
			if e.Category == pickerCats[p.cat].cat && c.pickerShows(e) {
				out = append(out, e)
			}
		}
	}
	return out
}

func emojiFor(ch string) emoji.Emoji {
	for _, e := range emoji.All() {
		if e.Char == ch {
			return e
		}
	}
	return emoji.Emoji{Char: ch, Name: "emoji"}
}

// pickGeom is the panel's size and place: centred over the output, about 60% of the width and
// 50% of the height, at least 48 x 14 and at most 100 x 30; a terminal under 50 columns gets the
// full width, and a short one the whole output area.
type pickGeom struct {
	x, y, w, h int
	cols, rows int // grid cells across, grid rows shown
}

const (
	pickMinW, pickMaxW = 48, 100
	pickMinH, pickMaxH = 14, 30
	cellW              = 3 // a grid cell: the emoji's two columns and a space
	gridTop            = 5 // first grid row inside the box
	pickChrome         = 8 // rows that are not grid: border, search, categories, note, rule, rule, preview, border
)

func (c *Client) pickerGeom() (pickGeom, bool) {
	sw, sh := c.ui.W, c.ui.OutRows()
	w := min(max(sw*6/10, pickMinW), pickMaxW)
	if sw < 50 || w > sw-2 {
		w = sw
	}
	h := min(max(sh/2, pickMinH), pickMaxH, sh)
	g := pickGeom{x: (sw - w) / 2, y: (sh - h) / 2, w: w, h: h}
	g.cols = max((w-4)/cellW, 1)
	g.rows = h - pickChrome
	return g, w >= 20 && g.rows >= 1
}

// pickerRefresh recomputes the list and redraws the panel (also after a resize).
func (c *Client) pickerRefresh() {
	p := c.emo.picker
	if p == nil {
		return
	}
	p.list = c.pickerItems(p)
	if p.sel >= len(p.list) {
		p.sel = max(len(p.list)-1, 0)
	}
	g, ok := c.pickerGeom()
	if !ok {
		c.ui.Overlay = nil
		c.scheduleRender()
		return
	}
	per := g.cols
	if p.auto != nil {
		per = 1 // the Auto tab is a list, one conversion per row
	}
	row := p.sel / per
	if row < p.top {
		p.top = row
	}
	if row >= p.top+g.rows {
		p.top = row - g.rows + 1
	}
	if p.auto != nil && p.sel == len(p.list)-1 { // the Auto list's last row explains :shortcodes:
		p.top = max(len(p.list)+1-g.rows, 0)
	}
	c.ui.Overlay = c.pickerDraw(p, g)
	c.ui.Redraw()
	c.scheduleRender()
}

// The panel standard (13-ui-api, the DevTools panel): a focused panel has the green accent border
// and a title in reverse accent; the picker is modal, so it is focused for as long as it is open.
var (
	pickBorder = layout.Attr{FG: dtFocusC, Bold: true}
	pickTitle  = layout.Attr{FG: dtBg, BG: dtFocusC, Bold: true}
	pickText   = layout.Attr{}
	pickDim    = layout.Attr{Dim: true}
	pickTab    = layout.Attr{Reverse: true, Bold: true}
	pickSel    = layout.Attr{FG: dtBg, BG: dtFocusC, Bold: true}
	pickField  = layout.Attr{Underline: true}
	pickBold   = layout.Attr{Bold: true}
)

// boxPut writes s on row y from x, clipped to the box's inside (columns 1 .. w-2); each character
// takes emoji.RuneWidth columns. It returns the column after the text.
func boxPut(g *layout.Grid, x, y int, s string, a layout.Attr) int {
	for _, r := range s {
		rw := emoji.RuneWidth(r)
		if rw == 0 {
			continue
		}
		if x+rw > g.W-1 {
			break
		}
		g.Set(x, y, layout.Cell{R: r, A: a})
		if rw == 2 {
			g.Set(x+1, y, layout.Cell{R: 0, A: a})
		}
		x += rw
	}
	return x
}

// glyph puts an emoji's first character in a two-column cell at x: what the grid draws. A
// character a terminal draws one column wide gets a blank after it, so the next cell never moves.
func glyph(g *layout.Grid, x, y int, e string, a layout.Attr) {
	r, _ := utf8.DecodeRuneInString(e)
	g.Set(x, y, layout.Cell{R: r, A: a})
	if emoji.RuneWidth(r) == 2 {
		g.Set(x+1, y, layout.Cell{R: 0, A: a})
	} else {
		g.Set(x+1, y, layout.Cell{R: ' ', A: a})
	}
}

func box(g *layout.Grid, a layout.Attr, rules ...int) {
	w, h := g.W, g.H
	for x := 0; x < w; x++ {
		g.Set(x, 0, layout.Cell{R: '─', A: a})
		g.Set(x, h-1, layout.Cell{R: '─', A: a})
		for _, y := range rules {
			g.Set(x, y, layout.Cell{R: '─', A: pickDim})
		}
	}
	for y := 0; y < h; y++ {
		g.Set(0, y, layout.Cell{R: '│', A: a})
		g.Set(w-1, y, layout.Cell{R: '│', A: a})
	}
	g.Set(0, 0, layout.Cell{R: '╭', A: a})
	g.Set(w-1, 0, layout.Cell{R: '╮', A: a})
	g.Set(0, h-1, layout.Cell{R: '╰', A: a})
	g.Set(w-1, h-1, layout.Cell{R: '╯', A: a})
	for _, y := range rules {
		g.Set(0, y, layout.Cell{R: '├', A: a})
		g.Set(w-1, y, layout.Cell{R: '┤', A: a})
	}
}

func (c *Client) pickerDraw(p *emojiPicker, g pickGeom) *ui.Overlay {
	w, h := g.w, g.h
	gr := layout.NewGrid(w, h) // every cell of the box is painted: nothing below shows through
	box(gr, pickBorder, 4, h-3)
	boxPut(gr, 2, 0, " Emoji ", pickTitle)
	state := "emojitype: off · /set emojitype=on"
	if c.emojitypeOn() {
		state = "emojitype: on · /set emojitype=off"
	}
	if len(state)+12 < w {
		boxPut(gr, w-3-utf8.RuneCountInString(state), 0, " "+state+" ", pickDim)
	}
	// row 1: the search field
	x := boxPut(gr, 2, 1, "Search ", pickDim)
	for fx := x; fx < w-2; fx++ {
		gr.Set(fx, 1, layout.Cell{R: ' ', A: pickField})
	}
	curX := boxPut(gr, x, 1, p.query, pickField)
	// row 2: the categories (Tab, Shift+Tab), scrolled so the current one shows; a search covers
	// every category
	first := 0
	for {
		width := 0
		for i := first; i <= p.cat && i < len(pickerCats); i++ {
			width += len(pickerCats[i].label) + 3
		}
		if width <= w-4 || first >= p.cat {
			break
		}
		first++
	}
	x = 2
	if first > 0 {
		x = boxPut(gr, x, 2, "‹", pickDim)
	}
	for i := first; i < len(pickerCats); i++ {
		k := pickerCats[i]
		if x+len(k.label)+2 > w-3 {
			boxPut(gr, w-3, 2, "›", pickDim)
			break
		}
		a := pickDim
		if i == p.cat && p.query == "" {
			a = pickTab
		}
		x = boxPut(gr, x, 2, " "+k.label+" ", a) + 1
	}
	// row 3: a note on what is shown
	switch {
	case p.query != "":
		boxPut(gr, 2, 3, "Searching every category", pickDim)
	case p.auto != nil:
		boxPut(gr, 2, 3, "Typed in a UTF-8 world with emojitype on, these become emoji on the next space", pickDim)
	case p.cat == catRecent && len(p.list) == 0:
		boxPut(gr, 2, 3, "Nothing picked yet this session", pickDim)
	}
	// the grid (or the Auto list)
	switch {
	case p.why != "":
		boxPut(gr, 2, gridTop, p.why, pickText)
	case p.auto != nil:
		for r := 0; r < g.rows; r++ {
			i := p.top + r
			if i > len(p.list) {
				break
			}
			y := gridTop + r
			if i == len(p.list) { // the last row: shortcodes convert too
				boxPut(gr, 4, y, ":name:  a complete shortcode converts when you type its closing colon", pickDim)
				break
			}
			a := pickText
			if i == p.sel {
				a = pickSel
				for fx := 2; fx < w-2; fx++ {
					gr.Set(fx, y, layout.Cell{R: ' ', A: a})
				}
			}
			boxPut(gr, 4, y, p.auto[i], a)
			glyph(gr, 12, y, p.list[i].Char, a)
			boxPut(gr, 16, y, p.list[i].Name, a)
		}
	default:
		for r := 0; r < g.rows; r++ {
			for col := 0; col < g.cols; col++ {
				i := (p.top+r)*g.cols + col
				if i >= len(p.list) {
					break
				}
				a := pickText
				if i == p.sel {
					a = pickSel
				}
				x := 2 + col*cellW
				glyph(gr, x, gridTop+r, p.list[i].Char, a)
				gr.Set(x+2, gridTop+r, layout.Cell{R: ' ', A: pickText})
			}
		}
	}
	// the preview line: the selected emoji, its :shortcode: and its name; the page on the rule
	switch {
	case p.why != "":
	case p.sel < len(p.list):
		e := p.list[p.sel]
		glyph(gr, 2, h-2, e.Char, pickText)
		px := 6
		if p.auto != nil {
			px = boxPut(gr, px, h-2, p.auto[p.sel]+"  →  ", pickBold)
		}
		if len(e.Codes) > 0 {
			px = boxPut(gr, px, h-2, ":"+e.Codes[0]+":", pickBold) + 2
		}
		boxPut(gr, px, h-2, e.Name, pickText)
	default:
		boxPut(gr, 2, h-2, "Nothing matches.", pickDim)
	}
	per := g.cols
	if p.auto != nil {
		per = 1
	}
	if pages := ((len(p.list)+per-1)/per + g.rows - 1) / g.rows; pages > 1 && p.why == "" {
		label := " " + strconv.Itoa(p.top/g.rows+1) + "/" + strconv.Itoa(pages) + " "
		boxPut(gr, w-3-len(label), h-3, label, pickDim)
	}
	keys := " ←↑↓→ move · PgUp/PgDn page · Tab category · Enter insert · Esc close "
	if utf8.RuneCountInString(keys) > w-4 {
		keys = " Tab category · Enter insert · Esc close "
	}
	boxPut(gr, 2, h-1, keys, pickDim)
	return &ui.Overlay{X: g.x, Y: g.y, Grid: gr, CurX: curX, CurY: 1}
}

// emojiPickerKeys handles keys while the picker is open; true means it took them. The picker is
// modal: it takes every key first, and Escape gives the keyboard back to whatever had it before
// (the input line, or a focused panel such as DevTools, whose focus it never changes).
func (c *Client) emojiPickerKeys(s string) bool {
	p := c.emo.picker
	if p == nil {
		return false
	}
	g, _ := c.pickerGeom()
	per := g.cols
	if p.auto != nil {
		per = 1
	}
	page := per * max(g.rows, 1)
	last := max(len(p.list)-1, 0)
	switch s {
	case "\x1b", "\x07": // Escape, ^G
		c.closeEmojiPicker()
		return true
	case "\r", "\n":
		if p.why == "" && p.sel < len(p.list) {
			c.pickerInsert(p.list[p.sel].Char)
		}
		c.closeEmojiPicker()
		return true
	case "\x1b[A", "\x1bOA":
		if p.sel >= per {
			p.sel -= per
		}
	case "\x1b[B", "\x1bOB":
		if p.sel+per <= last {
			p.sel += per
		}
	case "\x1b[C", "\x1bOC":
		p.sel = min(p.sel+1, last)
	case "\x1b[D", "\x1bOD":
		p.sel = max(p.sel-1, 0)
	case "\x1b[5~": // PgUp
		p.sel = max(p.sel-page, 0)
		p.top = max(p.top-g.rows, 0)
	case "\x1b[6~": // PgDn
		p.sel = min(p.sel+page, last)
		p.top = min(p.top+g.rows, max(last/per-g.rows+1, 0))
	case "\x1b[H", "\x1bOH", "\x1b[1~": // Home
		p.sel, p.top = 0, 0
	case "\x1b[F", "\x1bOF", "\x1b[4~": // End
		p.sel = last
	case "\t":
		p.query, p.cat, p.sel, p.top = "", (p.cat+1)%len(pickerCats), 0, 0
	case "\x1b[Z":
		p.query, p.cat, p.sel, p.top = "", (p.cat+len(pickerCats)-1)%len(pickerCats), 0, 0
	case "\x7f", "\b":
		if p.query != "" {
			_, n := utf8.DecodeLastRuneInString(p.query)
			p.query = p.query[:len(p.query)-n]
			p.sel, p.top = 0, 0
		}
	default:
		if strings.HasPrefix(s, "\x1b") {
			return true // other keys do nothing while the picker is open
		}
		for _, r := range s {
			if r >= ' ' && r != 0x7f {
				p.query += string(r)
			}
		}
		p.sel, p.top = 0, 0
	}
	c.pickerRefresh()
	return true
}

// pickerInsert puts e at the input cursor and remembers it as recent.
func (c *Client) pickerInsert(e string) {
	ib := c.in.Input()
	t, cur := ib.Text(), ib.Cursor()
	ib.Set(t[:cur]+e+t[cur:], cur+len(e))
	c.rememberEmoji(e)
}

// rememberEmoji puts e first in the recent list (24 kept), for the Recent tab and the suggestions.
func (c *Client) rememberEmoji(e string) {
	r := []string{e}
	for _, x := range c.emo.recent {
		if x != e && len(r) < 24 {
			r = append(r, x)
		}
	}
	c.emo.recent = r
}

// /emoji pick
func (c *Client) cmdEmojiPick(*gtfparser.Interp) gtfparser.Value {
	if c.readerAlt("emoji") {
		return gtfparser.Int(1)
	}
	if !c.ui.Visual {
		c.termNote("% /emoji pick needs visual mode (/visual on).")
		return gtfparser.Int(0)
	}
	c.openEmojiPicker()
	if c.ui.Overlay == nil {
		c.closeEmojiPicker()
		c.termNote("% /emoji pick: the window is too small for the picker.")
		return gtfparser.Int(0)
	}
	return gtfparser.Int(1)
}
