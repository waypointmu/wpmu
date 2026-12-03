// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	_ "embed"
	"strconv"
	"strings"

	"github.com/itsnotyoutoday/waypointmu/display"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
)

// startupart.go prints the Relay Beacon, the WaypointMU mark, above the startup banner when wpmu
// starts on a terminal: it is ordinary output, so it scrolls away as the first connection's text
// arrives. It is drawn from a pixel grid (startup_art.txt, made from the mark's SVG by
// scripts/beacon_art.py), two pixels per cell with half blocks, in the colours the terminal has:
// 24-bit, 256 or 16, and as plain ASCII when colour is off, the terminal is not UTF-8 or it is
// narrower than the art. Never with -n or -q, headless, without a terminal (compat runs), after a
// /restart, or with /set startup_art=off (a startup file may set it: the art goes in after them).

//go:embed startup_art.txt
var startupArtData string

type artInk struct {
	rgb   [3]uint8
	a16   uint8
	ascii byte
}

func parseStartupArt() (map[byte]artInk, []string) {
	pal := map[byte]artInk{}
	var rows []string
	grid := false
	for _, l := range strings.Split(startupArtData, "\n") {
		switch {
		case strings.HasPrefix(l, "#"), l == "" && !grid:
		case l == "G":
			grid = true
		case grid:
			if l != "" {
				rows = append(rows, l)
			}
		case strings.HasPrefix(l, "P "):
			f := strings.Fields(l)
			if len(f) != 7 {
				continue
			}
			n := func(s string) uint8 { v, _ := strconv.Atoi(s); return uint8(v) }
			pal[f[1][0]] = artInk{rgb: [3]uint8{n(f[2]), n(f[3]), n(f[4])}, a16: n(f[5]), ascii: f[6][0]}
		}
	}
	return pal, rows
}

// artColor is an RGB colour as the terminal can show it.
func artColor(rgb [3]uint8, a16 uint8, depth int) layout.Color {
	switch {
	case depth >= display.Depth24:
		return layout.Color{Kind: layout.RGB, R: rgb[0], G: rgb[1], B: rgb[2]}
	case depth >= display.Depth256:
		lv := func(v uint8) uint8 { // the xterm cube's nearest level
			steps := []int{0, 95, 135, 175, 215, 255}
			best := 0
			for i, s := range steps {
				if abs(int(v)-s) < abs(int(v)-steps[best]) {
					best = i
				}
			}
			return uint8(best)
		}
		return layout.Color{Kind: layout.Indexed, N: 16 + 36*lv(rgb[0]) + 6*lv(rgb[1]) + lv(rgb[2])}
	default:
		return layout.Color{Kind: layout.ANSI, N: a16}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// the name beside the mark: [text, rgb, ansi16, bold]
var artName = []struct {
	text string
	rgb  [3]uint8
	a16  uint8
	bold bool
}{
	{"W A Y P O I N T", [3]uint8{234, 242, 255}, 15, true},
	{"M U   C L I E N T", [3]uint8{159, 179, 204}, 7, false},
}

// startupArtLines draws the art for a terminal of the given colour depth (display.Depth*), UTF-8
// support and width, centred; nil when even the ASCII form does not fit.
func startupArtLines(depth int, utf8 bool, width int) [][]layout.Cell {
	pal, px := parseStartupArt()
	if len(px) == 0 {
		return nil
	}
	artW := 0
	for _, r := range px {
		artW = max(artW, len(r))
	}
	const gap = 3
	nameW := 0
	for _, n := range artName {
		nameW = max(nameW, len(n.text))
	}
	total := artW + gap + nameW
	if width < total {
		return nil
	}
	color := depth > display.DepthMono && utf8
	pad := (width - total) / 2
	rows := (len(px) + 1) / 2
	at := func(r, i int) byte {
		if r < len(px) && i < len(px[r]) {
			return px[r][i]
		}
		return '.'
	}
	var out [][]layout.Cell
	for y := 0; y < rows; y++ {
		line := make([]layout.Cell, 0, pad+total)
		for range pad {
			line = append(line, layout.Cell{R: ' '})
		}
		for i := range artW {
			t, b := at(2*y, i), at(2*y+1, i)
			ti, tok := pal[t]
			bi, bok := pal[b]
			if !color { // plain: the stronger of the two pixels' characters
				ch := byte(' ')
				if bok {
					ch = bi.ascii
				}
				if tok && (ti.ascii != '.' || !bok) {
					ch = ti.ascii
				}
				line = append(line, layout.Cell{R: rune(ch)})
				continue
			}
			var c layout.Cell
			switch {
			case !tok && !bok:
				c.R = ' '
			case tok && !bok:
				c = layout.Cell{R: '▀', A: layout.Attr{FG: artColor(ti.rgb, ti.a16, depth)}}
			case !tok && bok:
				c = layout.Cell{R: '▄', A: layout.Attr{FG: artColor(bi.rgb, bi.a16, depth)}}
			case t == b:
				c = layout.Cell{R: '█', A: layout.Attr{FG: artColor(ti.rgb, ti.a16, depth)}}
			default:
				c = layout.Cell{R: '▀', A: layout.Attr{FG: artColor(ti.rgb, ti.a16, depth), BG: artColor(bi.rgb, bi.a16, depth)}}
			}
			line = append(line, c)
		}
		// the name, on the rows level with the core
		if k := y - rows/2 + 1; k >= 0 && k < len(artName) {
			for range gap {
				line = append(line, layout.Cell{R: ' '})
			}
			n := artName[k]
			a := layout.Attr{Bold: n.bold}
			if color {
				a.FG = artColor(n.rgb, n.a16, depth)
			}
			for _, r := range n.text {
				line = append(line, layout.Cell{R: r, A: a})
			}
		}
		// no trailing blanks
		for len(line) > 0 && line[len(line)-1].R == ' ' && line[len(line)-1].A == (layout.Attr{}) {
			line = line[:len(line)-1]
		}
		out = append(out, line)
	}
	return append(out, nil) // a blank line before the banner
}

// startupArt puts the art above the banner (logical line `at` of the base screen), after the
// startup files ran, so a /set startup_art=off or color_depth in one of them applies.
func (c *Client) startupArt(at int) {
	if !c.term.on || c.cfg.Headless || c.cfg.Quiet || c.cfg.NoAuto || c.cfg.Restore != nil {
		return
	}
	if strings.EqualFold(strings.TrimSpace(c.in.Var("startup_art")), "off") {
		return
	}
	c.termCheck()
	lines := startupArtLines(c.term.caps.Depth, c.term.caps.UTF8, c.ui.W)
	for i, l := range lines {
		// InsertDivider puts a line before the last n logical lines: here, before the banner
		c.base.InsertDivider(c.base.SB.Logical()-(at+i), l)
	}
	if len(lines) > 0 {
		c.scheduleRender()
	}
}
