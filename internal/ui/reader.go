// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package ui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/waypointmu/wpmu/internal/readerfilter"
)

// reader.go is the screen-reader screen (UI.Reader). A reader announces what the terminal prints, so
// this screen only ever appends:
//
//   - game output is written as plain text lines in order, one logical line each (the terminal
//     wraps a long one; a hard wrap would split a sentence for the reader), with no colour, no
//     blinking and no art: lines of nothing but decoration are left out and box-drawing characters
//     are dropped (the stored line is not changed);
//   - nothing is ever redrawn: no clear, no absolute cursor addressing (only the relative moves
//     of a line editor, and only while the input line is edited), and a resize is ignored;
//   - the input line is a row at the bottom that is written once and then only diffed: a typed
//     character writes that character, a delete moves back and erases, so the reader announces
//     what changed and not the whole line again; it is rewritten whole only when output arrives
//     above it (the row has to be cleared for the lines to land) or when it changed in the middle;
//   - the status line, the busy indicator and the panels are not drawn at all.
//
// The renderer is deliberately independent of renderNonVisual (which stays as it was for /visual
// off), so a tester can compare the two.

// readerState is what the last reader render left on the terminal.
type readerState struct {
	row   []rune // the input row as written
	at    int    // the terminal cursor's column on that row
	blank bool   // the last line written was blank (blank runs collapse to one)
	prev  string // the last line written, for collapsing repeats
	reps  int    // repeats of prev held back
}

func (u *UI) readerCollapse() bool { return u.RCollapse }

// readerLine is what a reader is given of a stored line (internal/readerfilter); keep is false for a
// line that is nothing but decoration.
func (u *UI) readerLine(s string) (text string, keep bool) {
	r := readerfilter.Line(s, u.RFilter)
	return r.Text, r.Keep
}

// readerRow is the input row: the prompt and the typed text, with the cursor's column.
func (u *UI) readerRow() ([]rune, int) {
	if u.PagerPrompt != "" {
		r := []rune(u.PagerPrompt)
		return r, len(r)
	}
	text := []rune(u.Prompt)
	cur := len(text)
	if !u.Hidden {
		ed := u.editor()
		t := ed.Text()
		bc := min(max(ed.Cursor(), 0), len(t))
		cur += utf8.RuneCountInString(t[:bc])
		text = append(text, []rune(t)...)
	}
	return text, cur
}

// columns is the width of r on the terminal.
func columns(r []rune) (n int) {
	for _, c := range r {
		n += RuneWidth(c)
	}
	return n
}

func (u *UI) renderReader() {
	s := u.Scr
	s.rewrap(u.W, u.Wrap)
	st := &u.rd
	var b strings.Builder
	if u.nvScr != s {
		first := u.nvScr == nil
		u.nvScr, u.nvPrinted = s, u.switchStart(s)
		if first {
			u.nvPrinted = 0
		}
	}
	u.needFull = false // a resize or a world switch never clears or redraws
	// moveTo puts the cursor at column col of the input row, with relative moves only
	moveTo := func(col int) {
		switch {
		case col > st.at:
			b.WriteString("\x1b[" + strconv.Itoa(col-st.at) + "C")
		case col < st.at:
			b.WriteString("\x1b[" + strconv.Itoa(st.at-col) + "D")
		}
		st.at = col
	}
	// clearRow empties the input row so a line can be written there
	clearRow := func() {
		if len(st.row) > 0 || st.at > 0 {
			b.WriteString("\r\x1b[K")
		}
		st.row, st.at = nil, 0
	}
	emit := func(text string) {
		clearRow()
		b.WriteString(text + "\r\n")
	}
	flushReps := func() {
		if st.reps > 0 {
			n := "(the line above repeated " + strconv.Itoa(st.reps) + " more times)"
			if st.reps == 1 {
				n = "(the line above repeated once more)"
			}
			emit(n)
			st.reps = 0
		}
	}
	line := func(text string) {
		if text == "" {
			if st.blank {
				return
			}
			flushReps()
			st.blank, st.prev = true, ""
			emit("")
			return
		}
		if u.readerCollapse() && text == st.prev {
			st.reps++
			return
		}
		flushReps()
		st.blank, st.prev = false, text
		emit(text)
	}
	flushQ := func(upto int) {
		for len(u.nvQueue) > 0 && u.nvQueue[0].at <= upto {
			it := u.nvQueue[0]
			u.nvQueue = u.nvQueue[1:]
			flushReps()
			st.prev, st.blank = "", false
			if string(st.row) == it.text || (u.Hidden && it.text == "") {
				// what was typed is on the row and has been announced as it was typed: only end the line
				b.WriteString("\r\n")
				st.row, st.at = nil, 0
				continue
			}
			emit(it.text)
		}
	}
	for ; u.nvPrinted < s.vis; u.nvPrinted++ {
		flushQ(u.nvPrinted)
		i := u.nvPrinted
		if i > 0 && s.SB.Owner(i) == s.SB.Owner(i-1) {
			continue // a wrapped continuation: its logical line was written whole
		}
		line2, keep := u.readerLine(StripCells(s.SB.LogicalOf(i)))
		if !keep {
			continue
		}
		line(line2)
	}
	flushQ(s.vis)
	flushReps()
	row, cx := u.readerRow()
	if len(st.row) == 0 && st.at == 0 {
		// the row is blank (a fresh line): write it whole
		b.WriteString(string(row))
		st.row, st.at = row, columns(row)
	} else {
		p := 0
		for p < len(row) && p < len(st.row) && row[p] == st.row[p] {
			p++
		}
		wide := columns(row) >= u.W-1 || columns(st.row) >= u.W-1
		switch {
		case p == len(row) && p == len(st.row):
			// unchanged
		case wide && p != len(st.row):
			// a row that wraps cannot be moved around in: written again whole
			b.WriteString("\r\x1b[K" + string(row))
			st.row, st.at = row, columns(row)
		default:
			moveTo(columns(row[:p]))
			b.WriteString(string(row[p:]))
			st.at = columns(row)
			if columns(st.row) > columns(row) {
				b.WriteString("\x1b[K")
			}
			st.row = row
		}
	}
	if !(columns(row) >= u.W-1) {
		moveTo(columns(row[:min(cx, len(row))]))
	}
	u.CursorX, u.CursorY = st.at, u.H-1
	if b.Len() > 0 {
		u.term.Write([]byte(b.String()))
	}
}
