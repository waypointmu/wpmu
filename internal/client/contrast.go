// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// /set min_contrast: how far game text must stand out from the terminal's background.

import (
	"strconv"
	"strings"

	"github.com/waypointmu/wpmu/internal/layout"
)

// defaultContrast is WCAG 2.1 AA for normal text.
const defaultContrast = 4.5

// contrastMin reads the variable: unset, "on", "auto" or anything unreadable is the default;
// "off" (or 1 and less) is off.
func contrastMin(v string) float64 {
	switch v = strings.ToLower(strings.TrimSpace(v)); v {
	case "off", "no", "false":
		return 0
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f != f {
		return defaultContrast
	}
	return max(0, min(f, 21))
}

// contrast is the setting with the background to measure against: what the terminal reported
// (OSC 11), else a dark one, or white when the theme is light.
func (c *Client) contrast() layout.Contrast {
	grey := func(v uint8) layout.Color { return layout.Color{Kind: layout.RGB, R: v, G: v, B: v} }
	out := layout.Contrast{Min: contrastMin(c.in.Var("min_contrast")), BG: grey(30)}
	col := c.term.caps.Color
	theme := strings.ToLower(strings.TrimSpace(c.in.Var("theme")))
	switch {
	case col.HaveBG && theme != "light" && theme != "dark":
		out.BG = layout.Color{Kind: layout.RGB, R: col.BG.R, G: col.BG.G, B: col.BG.B}
	case theme == "light" || theme != "dark" && col.Theme == "light":
		out.BG = grey(255)
	}
	if col.HavePalette16 {
		out.Palette, out.HavePalette = col.Palette16, true
	}
	return out
}
