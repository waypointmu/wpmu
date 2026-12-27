// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

import "github.com/waypointmu/wpmu/internal/layout"

// chrome.go: the look of the client's own controls, so that title bars, tabs, the view switch and
// menus match. Glyphs are single cells wide everywhere and none of them is an emoji.

// Tone is what a chip says about itself.
type Tone int

const (
	ChipIdle   Tone = iota // a control at rest
	ChipQuiet              // a tab that is not in front
	ChipFront              // the tab in front of a box without the focus
	ChipOn                 // what is chosen, or in front with the focus
	ChipDanger             // closing, on a focused bar
)

// Chip is the look of a control of the given tone: a filled background with 256 colours or more,
// else the terminal's own attributes.
func Chip(depth layout.Depth, t Tone) layout.Attr {
	if depth < layout.Depth256 {
		switch t {
		case ChipOn:
			return layout.Attr{Reverse: true, Bold: true}
		case ChipFront:
			return layout.Attr{Reverse: true}
		case ChipQuiet:
			return layout.Attr{Underline: true}
		}
		return layout.Attr{Bold: true}
	}
	c := func(r, g, b uint8) layout.Color { return layout.Color{Kind: layout.RGB, R: r, G: g, B: b} }
	switch t {
	case ChipQuiet:
		return layout.Attr{FG: c(158, 164, 184), BG: c(38, 40, 52)}
	case ChipFront:
		return layout.Attr{FG: c(255, 255, 255), BG: c(88, 96, 128), Bold: true}
	case ChipOn:
		return layout.Attr{FG: c(16, 14, 4), BG: c(232, 196, 64), Bold: true}
	case ChipDanger:
		return layout.Attr{FG: c(255, 255, 255), BG: c(166, 48, 56), Bold: true}
	}
	return layout.Attr{FG: c(224, 228, 240), BG: c(58, 62, 80), Bold: true}
}

// CheckMark is the box of something that is on or off.
func CheckMark(on, ascii bool) string {
	switch {
	case ascii && on:
		return "[x]"
	case ascii:
		return "[ ]"
	case on:
		return "☑"
	}
	return "☐"
}

// CloseMark is the three cells of a close button.
func CloseMark(ascii bool) string {
	if ascii {
		return "[x]"
	}
	return " ✕ "
}
