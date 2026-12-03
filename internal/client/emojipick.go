// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"
	"unicode/utf8"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/emoji"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
	"github.com/itsnotyoutoday/wpmu/internal/ui"
)

// emojipick.go is the emoji picker (waypointmu docs/design/18-input-emoji-speech.md, A4): a small
// panel over the output with a search line, a category row and a grid. /emoji pick opens it; the
// default key, ^X e, is a binding in our TF standard library (cairn-tf's cairn-kbbind.tf:
// /def -i -b'^Xe' = /emoji pick), not Go, so it can be rebound like any other. While it is open
// it has the keyboard: typing searches, arrows move, Tab and Shift+Tab change category, Enter inserts the
// emoji at the input cursor, Escape closes. It never sends anything.

// pickerCats are the category tabs: "Recent" and gemoji's categories, with short labels.
var pickerCats = []struct{ label, cat string }{
	{"Recent", ""}, {"Smileys", "Smileys & Emotion"}, {"People", "People & Body"},
	{"Nature", "Animals & Nature"}, {"Food", "Food & Drink"}, {"Travel", "Travel & Places"},
	{"Activity", "Activities"}, {"Objects", "Objects"}, {"Symbols", "Symbols"}, {"Flags", "Flags"},
}

type emojiPicker struct {
	query string
	cat   int // index into pickerCats
	sel   int // selected item
	top   int // first grid row shown
	list  []emoji.Emoji
	why   string // the world cannot take emoji: shown, Enter does nothing
}

const (
	pickW    = 50 // panel width at most
	pickRows = 5  // grid rows shown
	slotW    = 3  // columns per emoji
)

// openEmojiPicker opens the picker over the output.
func (c *Client) openEmojiPicker() {
	p := &emojiPicker{}
	if len(c.emo.recent) == 0 {
		p.cat = 1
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
	c.scheduleRender()
}

// pickerItems is what the grid shows: search results, the recent emoji, or a category.
func (c *Client) pickerItems(p *emojiPicker) []emoji.Emoji {
	if strings.TrimSpace(p.query) != "" {
		return emoji.Search(p.query, 0)
	}
	if p.cat == 0 {
		out := make([]emoji.Emoji, 0, len(c.emo.recent))
		for _, ch := range c.emo.recent {
			out = append(out, emoji.Emoji{Char: ch, Name: "recently used"})
			for _, e := range emoji.All() {
				if e.Char == ch {
					out[len(out)-1] = e
					break
				}
			}
		}
		return out
	}
	var out []emoji.Emoji
	for _, e := range emoji.All() {
		if e.Category == pickerCats[p.cat].cat {
			out = append(out, e)
		}
	}
	return out
}

func (c *Client) pickerCols() int {
	w := min(pickW, c.ui.W-2)
	return max((w-4)/slotW, 1)
}

// pickerRefresh recomputes the list and redraws the panel.
func (c *Client) pickerRefresh() {
	p := c.emo.picker
	if p == nil {
		return
	}
	p.list = c.pickerItems(p)
	if p.sel >= len(p.list) {
		p.sel = max(len(p.list)-1, 0)
	}
	cols := c.pickerCols()
	row := p.sel / cols
	if row < p.top {
		p.top = row
	}
	if row >= p.top+pickRows {
		p.top = row - pickRows + 1
	}
	c.ui.Overlay = c.pickerDraw(p, cols)
	c.scheduleRender()
}

// The panel's look: the accent border of a focused panel, the selection reversed.
var (
	pickAccent = layout.Attr{FG: layout.Color{Kind: layout.ANSI, N: 14}, Bold: true}
	pickText   = layout.Attr{}
	pickDim    = layout.Attr{Dim: true}
	pickSel    = layout.Attr{Reverse: true}
)

func (c *Client) pickerDraw(p *emojiPicker, cols int) *ui.Overlay {
	w := min(pickW, c.ui.W-2)
	h := pickRows + 6 // border, search, categories, grid, detail, keys, border
	if w < 12 || c.ui.OutRows() < h {
		return nil
	}
	g := layout.NewGrid(w, h)
	put := func(x, y int, s string, a layout.Attr) int {
		for _, r := range s {
			if x >= w-1 {
				break
			}
			g.Set(x, y, layout.Cell{R: r, A: a})
			x++
			if ui.RuneWidth(r) == 2 {
				g.Set(x, y, layout.Cell{R: 0, A: a})
				x++
			}
		}
		return x
	}
	// border
	for x := 0; x < w; x++ {
		g.Set(x, 0, layout.Cell{R: '─', A: pickAccent})
		g.Set(x, h-1, layout.Cell{R: '─', A: pickAccent})
	}
	for y := 0; y < h; y++ {
		g.Set(0, y, layout.Cell{R: '│', A: pickAccent})
		g.Set(w-1, y, layout.Cell{R: '│', A: pickAccent})
	}
	g.Set(0, 0, layout.Cell{R: '╭', A: pickAccent})
	g.Set(w-1, 0, layout.Cell{R: '╮', A: pickAccent})
	g.Set(0, h-1, layout.Cell{R: '╰', A: pickAccent})
	g.Set(w-1, h-1, layout.Cell{R: '╯', A: pickAccent})
	put(2, 0, " Emoji ", pickAccent)
	// search line
	x := put(2, 1, "Search: ", pickDim)
	curX := put(x, 1, p.query, pickText)
	// categories (Tab / Shift+Tab); with a search, they do not apply
	x = 2
	for i, k := range pickerCats {
		a := pickDim
		if i == p.cat && p.query == "" {
			a = pickSel
		}
		if x+len(k.label) >= w-2 {
			break
		}
		x = put(x, 2, k.label, a) + 1
	}
	// grid
	if p.why != "" {
		put(2, 4, p.why, pickText)
	}
	for r := 0; r < pickRows; r++ {
		for col := 0; col < cols; col++ {
			i := (p.top+r)*cols + col
			if i >= len(p.list) || p.why != "" {
				break
			}
			a := pickText
			if i == p.sel {
				a = pickSel
			}
			sx := 2 + col*slotW
			ch, _ := utf8.DecodeRuneInString(p.list[i].Char)
			g.Set(sx, 3+r, layout.Cell{R: ch, A: a})
			if ui.RuneWidth(ch) == 2 {
				g.Set(sx+1, 3+r, layout.Cell{R: 0, A: a})
			} else {
				g.Set(sx+1, 3+r, layout.Cell{R: ' ', A: a})
			}
		}
	}
	// detail of the selection
	if p.sel < len(p.list) && p.why == "" {
		e := p.list[p.sel]
		d := e.Name
		if len(e.Codes) > 0 {
			d = ":" + e.Codes[0] + ":  " + e.Name
		}
		put(2, h-3, d, pickText)
	} else if len(p.list) == 0 && p.why == "" {
		put(2, h-3, "nothing matches", pickDim)
	}
	put(2, h-2, "arrows move  Tab category  Enter insert  Esc close", pickDim)
	top := max(c.ui.OutRows()-h, 0)
	return &ui.Overlay{X: 1, Y: top, Grid: g, CurX: curX, CurY: 1}
}

// emojiPickerKeys handles keys while the picker is open; true means it took them.
func (c *Client) emojiPickerKeys(s string) bool {
	p := c.emo.picker
	if p == nil {
		return false
	}
	cols := c.pickerCols()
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
		p.sel = max(p.sel-cols, 0)
	case "\x1b[B", "\x1bOB":
		if p.sel+cols < len(p.list) {
			p.sel += cols
		}
	case "\x1b[C", "\x1bOC":
		if p.sel+1 < len(p.list) {
			p.sel++
		}
	case "\x1b[D", "\x1bOD":
		p.sel = max(p.sel-1, 0)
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
	if !c.ui.Visual {
		c.echoLine("% /emoji pick needs visual mode (/visual on).")
		return gtfparser.Int(0)
	}
	c.openEmojiPicker()
	if c.ui.Overlay == nil {
		c.closeEmojiPicker()
		c.echoLine("% /emoji pick: the window is too small for the picker.")
		return gtfparser.Int(0)
	}
	return gtfparser.Int(1)
}
