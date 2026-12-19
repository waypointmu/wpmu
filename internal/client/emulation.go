// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"

	"github.com/waypointmu/wpmu/internal/layout"
)

// decodeLine turns a line received from a world into cells the way tf does under %emulation and
// %tabsize: ansi_attr (the default) reads the colour and style codes, ansi_strip drops them,
// print shows the text with its control characters dropped and the codes' text left as it is,
// debug shows every control character as ^X, and raw (which a cell screen cannot pass through to
// the terminal) is shown as print. Tabs are expanded to %tabsize in every mode.
func (c *Client) decodeLine(s *Session, line string) []layout.Cell {
	c.noteScroll()
	s.ansi.TabSize = c.in.TermSettings().Tabsize
	switch c.in.Var("emulation") {
	case "ansi_strip":
		line = stripSGR(line)
	case "print", "raw":
		line = dropControls(line)
	case "debug":
		line = caretControls(line) + "^M" // tf shows the line as it came, its carriage return too
	}
	return s.ansi.Parse(line)
}

// stripSGR removes the colour and style sequences (ESC [ ... m), leaving everything else.
func stripSGR(s string) string {
	if !strings.Contains(s, "\x1b[") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j < len(s) && s[j] == 'm' {
				i = j + 1
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// dropControls removes the control characters but the tab; an escape sequence's text stays visible.
func dropControls(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' || (r >= 0x20 && r != 0x7f) {
			return r
		}
		return -1
	}, s)
}

// caretControls shows control characters as ^X (ESC is ^[, DEL is ^?).
func caretControls(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\t':
			b.WriteRune(r)
		case r < 0x20:
			b.WriteString("^" + string(rune('@'+r)))
		case r == 0x7f:
			b.WriteString("^?")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// noteScroll starts or ends tf's %scroll=off on every screen at the moment the variable changes, which
// is before the next line of output is placed (so the first line after it lands on the bottom row, as in tf).
func (c *Client) noteScroll() {
	off := c.in.Var("scroll") == "off"
	if off == c.scrollOff {
		return
	}
	c.scrollOff = off
	for _, scr := range c.screens() {
		scr.SetRing(off)
	}
}
