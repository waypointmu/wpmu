// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"unicode/utf8"

	"github.com/itsnotyoutoday/waypointmu/emoji"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
	"github.com/itsnotyoutoday/wpmu/internal/ui"
)

// emojisuggest.go is the live shortcode list (waypointmu docs/design/18, A4): with emojitype on, in
// a UTF-8 world, typing ':' and two or more shortcode characters as a word of its own (not at the
// start of the line, not in a /command) shows up to eight matches just above the input line,
// anchored at the word, ranked as the WaypointMU Client ranks them (emoji.Suggest: an exact
// shortcode, then recent emoji, then common ones). Up and Down choose, Tab or Enter put the emoji
// in place of the word (Enter does not send), Escape closes the list and keeps the text, and
// typing goes on filtering it. The input line keeps the cursor; the list takes keys only while it
// is shown.

const suggestMax = 8

type emojiSuggest struct {
	start int // byte offset of the ':' in the input
	end   int // the cursor when the list was made
	list  []emoji.Match
	sel   int
}

// suggestKeys handles a key while the list is shown; true means it took it.
func (c *Client) suggestKeys(s string) bool {
	sg := c.emo.sug
	if sg == nil {
		return false
	}
	switch s {
	case "\x1b[A", "\x1bOA":
		sg.sel = (sg.sel + len(sg.list) - 1) % len(sg.list)
	case "\x1b[B", "\x1bOB":
		sg.sel = (sg.sel + 1) % len(sg.list)
	case "\t", "\r", "\n":
		c.suggestInsert(sg)
		return true
	case "\x1b", "\x07":
		c.emo.dismissed = sg.start
		c.suggestClose(true)
		return true
	default:
		return false
	}
	c.suggestDraw(sg)
	return true
}

// suggestUpdate shows, filters or closes the list after a key changed the input line.
func (c *Client) suggestUpdate() {
	if c.emo.picker != nil || !c.ui.Visual || !c.emojitypeOn() {
		c.suggestClose(true)
		return
	}
	ib := c.in.Input()
	text, cur := ib.Text(), ib.Cursor()
	start, part, ok := emoji.Token(text, cur, "/")
	if !ok {
		c.emo.dismissed = -1
		c.suggestClose(true)
		return
	}
	if start == c.emo.dismissed {
		return // Escape closed it for this word
	}
	if ok, _ := c.emojiWorld(); !ok {
		c.suggestClose(true)
		return
	}
	list := emoji.Suggest(part, c.emo.recent, suggestMax)
	if len(list) == 0 {
		c.suggestClose(true)
		return
	}
	sg := &emojiSuggest{start: start, end: cur, list: list}
	if old := c.emo.sug; old != nil && old.start == start {
		for i, m := range list { // keep the chosen entry while the word grows
			if m.Emoji.Char == old.list[old.sel].Emoji.Char {
				sg.sel = i
			}
		}
	}
	c.emo.sug = sg
	c.suggestDraw(sg)
}

func (c *Client) suggestInsert(sg *emojiSuggest) {
	ib := c.in.Input()
	text, cur := ib.Text(), ib.Cursor()
	if sg.start < 0 || sg.start > cur || cur > len(text) {
		c.suggestClose(true)
		return
	}
	e := sg.list[sg.sel].Emoji.Char
	ib.Set(text[:sg.start]+e+text[cur:], sg.start+len(e))
	c.rememberEmoji(e)
	c.suggestClose(true)
}

func (c *Client) suggestClose(redraw bool) {
	if c.emo.sug == nil {
		return
	}
	c.emo.sug = nil
	if c.ui.Overlay != nil && c.ui.Overlay.AtInput {
		c.ui.Overlay = nil
	}
	if redraw {
		c.ui.Redraw()
		c.scheduleRender()
	}
}

// suggestDraw builds the list's box: one row per match (emoji, :shortcode:, name), then the keys.
// It is not focused (the input line keeps the keyboard), so its border is dim.
func (c *Client) suggestDraw(sg *emojiSuggest) {
	hint := "↑↓ choose · Tab insert · Esc keep text"
	w := utf8.RuneCountInString(hint) + 4
	for _, m := range sg.list {
		w = max(w, 4+3+len(m.Code)+2+2+utf8.RuneCountInString(m.Emoji.Name)+2)
	}
	w = min(w, c.ui.W, 64)
	h := len(sg.list) + 3
	g := layout.NewGrid(w, h)
	box(g, pickDim, h-2)
	for i, m := range sg.list {
		a := pickText
		if i == sg.sel {
			a = pickSel
			for x := 1; x < w-1; x++ {
				g.Set(x, 1+i, layout.Cell{R: ' ', A: a})
			}
		}
		glyph(g, 2, 1+i, m.Emoji.Char, a)
		x := boxPut(g, 5, 1+i, ":"+m.Code+":", layout.Attr{Bold: true, Reverse: a.Reverse, FG: a.FG, BG: a.BG})
		boxPut(g, x+2, 1+i, m.Emoji.Name, a)
	}
	boxPut(g, 2, h-1, " "+hint+" ", pickDim)
	ib := c.in.Input()
	back := emoji.Width(ib.Text()[sg.start:min(ib.Cursor(), len(ib.Text()))]) + 2
	c.ui.Overlay = &ui.Overlay{Grid: g, CurX: -1, AtInput: true, Back: back}
	c.scheduleRender()
}
