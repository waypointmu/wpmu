// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package ui

// Minimum contrast for the game's text (/set min_contrast). A game that writes in black or navy
// expects a lighter terminal than the player may have. Only what is painted on the screen changes:
// the scrollback, logs, copied text and attached displays keep the game's own colours.

import "github.com/waypointmu/wpmu/internal/layout"

type contrastKey struct {
	fg, bg layout.Color
	bold   bool
}

type contrastCache struct {
	of   layout.Contrast
	done map[contrastKey]layout.Color
}

// isArt reports whether r draws a picture rather than says something: block, braille and sextant
// art keeps the colours it was drawn in.
func isArt(r rune) bool {
	return r >= 0x2580 && r <= 0x259f || r >= 0x2800 && r <= 0x28ff || r >= 0x1fb00 && r <= 0x1fbff
}

// readable is line with the text colours that fail the contrast lifted; line itself when none do.
func (u *UI) readable(line []layout.Cell) []layout.Cell {
	if u.Contrast.Min <= 1 {
		return line
	}
	var out []layout.Cell
	for i, c := range line {
		// a reversed cell shows its foreground as the background: left as the game sent it
		if c.A.FG.Kind == layout.Default || c.A.Reverse || isArt(c.R) {
			continue
		}
		fg := u.contrasted(contrastKey{c.A.FG, c.A.BG, c.A.Bold})
		if fg == c.A.FG {
			continue
		}
		if out == nil {
			out = append([]layout.Cell(nil), line...)
		}
		out[i].A.FG = fg
	}
	if out == nil {
		return line
	}
	return out
}

// contrasted is Contrast.Fore, remembered: a screen uses few colours.
func (u *UI) contrasted(k contrastKey) layout.Color {
	cc := &u.contrast
	if cc.done == nil || cc.of != u.Contrast || len(cc.done) > 4096 {
		*cc = contrastCache{u.Contrast, map[contrastKey]layout.Color{}}
	}
	got, ok := cc.done[k]
	if !ok {
		got = u.Contrast.Fore(k.fg, k.bg, k.bold)
		cc.done[k] = got
	}
	return got
}
