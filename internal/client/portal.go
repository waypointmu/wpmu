// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	_ "embed"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/wpmu/internal/layout"
)

// portal.go is the /restart portal: a ring of energy ignites, the old version is drawn into its
// rippling pool, a warp of streaking stars and a white-amber flash mark the hand-over (the old process
// execs the new one there), then the new version rises out of the pool and the ring spins down. The
// old process plays "going in" (about 0.8 s) after the rehearsal succeeded, with every connection
// already paused; the new one plays "coming out" (about 1.2 s) before it resumes them, so game output
// waits in the sockets and arrives right after, and nothing is sent to the game. The screen is then
// redrawn from the model: scrollback, input line, status and screens as they were.
//
// Tiers, from the display detection (never assumed):
//
//	1  truecolor and UTF-8: sub-cell pixels (sextants on terminals known to have them, else quadrants),
//	   24-bit blending, a swirl, motion-blurred text, a particle spray; up to 30 frames a second
//	2  256 colours and UTF-8: half blocks, colours through the OKLab quantiser, no blending, no
//	   particles, 15 frames a second
//	3  16 colours, or no UTF-8: an ASCII ring and flash, the version at 1 and 3 rows
//	4  no colour, a small terminal, or reduced motion: a one-line notice from the new process
//
// /set restart_art=off skips it; =simple caps it at tier 2; =full (or unset) lets the detection
// decide, and =full also uses sextants where they are not known to be safe. /set reduced_motion=on
// gives tier 4. Never headless, without a terminal (compat runs) or with -q. Each frame is computed
// from geometry precomputed for the size (radius and angle per pixel) and only changed cells are
// written. POSIX only, like /restart.

//go:embed portal_art.txt
var portalArtData string

type prgb struct{ r, g, b float64 }

type portalData struct {
	pal  map[string]prgb
	font map[rune][5]string
	seg  map[rune][3]string
}

var portalArt = func() portalData {
	d := portalData{pal: map[string]prgb{}, font: map[rune][5]string{}, seg: map[rune][3]string{}}
	for _, l := range strings.Split(portalArtData, "\n") {
		f := strings.Fields(l)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		switch {
		case f[0] == "C" && len(f) == 5:
			n := func(s string) float64 { v, _ := strconv.Atoi(s); return float64(v) }
			d.pal[f[1]] = prgb{n(f[2]), n(f[3]), n(f[4])}
		case f[0] == "F" && len(f) == 7:
			ch := []rune(f[1])[0]
			if f[1] == "_" {
				ch = ' '
			}
			d.font[ch] = [5]string{f[2], f[3], f[4], f[5], f[6]}
		case f[0] == "S" && len(f) == 3:
			rows := strings.Split(strings.ReplaceAll(f[2], "~", " "), "/")
			if len(rows) == 3 {
				d.seg[[]rune(f[1])[0]] = [3]string{rows[0], rows[1], rows[2]}
			}
		}
	}
	return d
}()

func pc(name string) prgb { return portalArt.pal[name] }

func mix(a, b prgb, t float64) prgb {
	t = clamp01(t)
	return prgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}
func add(a, b prgb, k float64) prgb { return prgb{a.r + b.r*k, a.g + b.g*k, a.b + b.b*k} }
func scale(a prgb, k float64) prgb  { return prgb{a.r * k, a.g * k, a.b * k} }
func clamp01(v float64) float64     { return math.Max(0, math.Min(1, v)) }
func lum(c prgb) float64            { return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b }
func smooth(t float64) float64      { t = clamp01(t); return t * t * (3 - 2*t) }

// ---- choosing the tier ----

type portalTier int

const (
	portalOff portalTier = iota
	portalNotice
	portalFull
	portal256
	portalASCII
)

// portalTierFor picks what this terminal gets; sextants only where they are known to be in the font
// (or restart_art=full says so).
func portalTierFor(depth int, utf8 bool, cols, rows int, setting string, reduced bool, env func(string) string) (portalTier, bool) {
	switch strings.ToLower(strings.TrimSpace(setting)) {
	case "off":
		return portalOff, false
	}
	if reduced || depth <= display.DepthMono || cols < 40 || rows < 14 {
		return portalNotice, false
	}
	if !utf8 || depth < display.Depth256 {
		return portalASCII, false
	}
	simple := strings.EqualFold(strings.TrimSpace(setting), "simple")
	if depth < display.Depth24 || simple {
		return portal256, false
	}
	return portalFull, strings.EqualFold(strings.TrimSpace(setting), "full") || sextantTerminal(env)
}

// sextantTerminal: terminals whose fonts are known to carry the sextants (U+1FB00).
func sextantTerminal(env func(string) string) bool {
	tp := strings.ToLower(env("TERM_PROGRAM"))
	term := strings.ToLower(env("TERM"))
	switch {
	case tp == "wezterm", tp == "iterm.app", tp == "ghostty":
		return true
	case strings.Contains(term, "kitty"), strings.Contains(term, "ghostty"), strings.HasPrefix(term, "foot"), strings.Contains(term, "wezterm"):
		return true
	case env("KITTY_WINDOW_ID") != "", env("WEZTERM_PANE") != "":
		return true
	}
	return false
}

// ---- the canvas: pixels with precomputed polar geometry ----

type portalCanvas struct {
	tier       portalTier
	cols, rows int // the whole screen
	sx, sy     int // pixels per cell
	pw, ph     int
	cx, cy     float64   // the centre, in cell widths
	R          float64   // the ring's radius, in cell widths
	rad, ang   []float64 // per pixel: radius / R and angle
	px         []prgb
	alpha      []float64
	prev       []string // the last frame's cells, for damage-only output
	depth      layout.Depth
	sextants   bool
	particles  [][3]float64 // angle, speed, size
}

func newPortalCanvas(tier portalTier, cols, rows int, sextants bool, depth int) *portalCanvas {
	c := &portalCanvas{tier: tier, cols: cols, rows: rows, sextants: sextants, depth: layout.Depth(depth)}
	switch {
	case tier == portalFull && sextants:
		c.sx, c.sy = 2, 3
	case tier == portalFull:
		c.sx, c.sy = 2, 2
	default:
		c.sx, c.sy = 1, 2
	}
	c.pw, c.ph = cols*c.sx, rows*c.sy
	c.cx, c.cy = float64(cols)/2, float64(rows) // a cell is two widths tall
	c.R = math.Min(float64(cols)/2, float64(rows)) * 0.78
	n := c.pw * c.ph
	c.rad, c.ang, c.px, c.alpha = make([]float64, n), make([]float64, n), make([]prgb, n), make([]float64, n)
	for j := 0; j < c.ph; j++ {
		for i := 0; i < c.pw; i++ {
			x := (float64(i)+0.5)/float64(c.sx) - c.cx
			y := ((float64(j)+0.5)/float64(c.sy))*2 - c.cy
			c.rad[j*c.pw+i] = math.Hypot(x, y) / c.R
			c.ang[j*c.pw+i] = math.Atan2(y, x)
		}
	}
	c.prev = make([]string, cols*rows)
	// a fixed particle spray (no randomness at run time: the same every restart)
	for k := 0; k < 72; k++ {
		h := math.Sin(float64(k)*12.9898) * 43758.5453
		f := h - math.Floor(h)
		c.particles = append(c.particles, [3]float64{float64(k) * 2 * math.Pi / 72 * 1.618, 0.8 + 1.6*f, 0.03 + 0.04*f})
	}
	return c
}

// portalState is one moment of the choreography.
type portalState struct {
	t       float64 // seconds since the portal opened (drives the spin and the ripples)
	ring    float64 // ring intensity 0..1
	pool    float64 // pool intensity 0..1
	ripple  float64 // a splash ripple's radius (0 = none), in R
	warp    float64 // tunnel streaks 0..1
	flash   float64 // the white-amber burst 0..1
	spray   float64 // particles' age 0..1 (0 = none)
	text    string
	textS   float64 // text height in R (0 = no text)
	stretch float64 // horizontal stretch of the text going in
	blur    float64 // the previous frame kept for motion blur, 0..1
}

func hash1(v float64) float64 {
	h := math.Sin(v*127.1+311.7) * 43758.5453
	return h - math.Floor(h)
}

// shade computes every pixel of one frame.
func (c *portalCanvas) shade(s portalState) {
	navy, cyan, teal, lav, peach, amber, white := pc("navy"), pc("cyan"), pc("teal"), pc("lavender"), pc("peach"), pc("amber"), pc("white")
	core := prgb{150, 235, 240}
	deep := prgb{18, 34, 72}
	for k := range c.px {
		r, a := c.rad[k], c.ang[k]
		col := navy
		// the pool: rippling water, light at the core, darker towards the rim
		if s.pool > 0 && r < 0.97 {
			w := 0.5 + 0.5*math.Sin(r*22-s.t*9+0.7*math.Sin(a*3+s.t*2.3))
			sw := 0.5 + 0.5*math.Sin(a*2+r*7-s.t*3.5) // the swirl
			base := mix(core, deep, math.Pow(r, 0.7))
			base = mix(base, lav, 0.22*sw*(1-r))
			p := scale(base, 0.62+0.38*w)
			edge := smooth((0.97 - r) / 0.08)
			col = mix(navy, p, s.pool*edge)
		}
		// a splash ripple spreading from where the text enters or leaves
		if s.ripple > 0 && r < 1 {
			d := math.Abs(r - s.ripple)
			col = add(col, white, 0.45*math.Exp(-d*d/0.004)*(1-s.ripple))
		}
		// the ring: a cyan-to-lavender band with light streaks running round it
		if s.ring > 0 {
			d := (r - 1) / 0.075
			band := math.Exp(-d*d) * s.ring
			if band > 0.002 {
				hue := mix(cyan, lav, 0.5+0.5*math.Sin(a+s.t*2.2))
				hue = mix(hue, teal, 0.25*(0.5+0.5*math.Sin(a*3-s.t*1.3)))
				streak := math.Pow(math.Max(0, math.Sin(a*6-s.t*12+r*4)), 10)
				col = mix(col, hue, band)
				col = add(col, mix(peach, white, 0.5), 0.75*streak*band)
			}
			// the glow outside the band
			if r > 1 {
				col = add(col, cyan, 0.18*math.Exp(-(r-1)*7)*s.ring)
			}
		}
		// the warp: star streaks rushing outward from the centre
		if s.warp > 0 {
			bin := math.Floor((a + math.Pi) / (2 * math.Pi) * 56)
			h := hash1(bin)
			head := math.Mod(s.t*2.2+h, 1) * 1.6
			ln := 0.15 + 0.35*s.warp
			if r < head && r > head-ln && math.Abs(math.Mod((a+math.Pi)/(2*math.Pi)*56, 1)-0.5) < 0.22 {
				k2 := (r - (head - ln)) / ln
				col = add(col, mix(lav, white, k2), 0.9*k2*s.warp)
			}
		}
		// the flash: a white-amber burst from the core
		if s.flash > 0 {
			f := math.Exp(-math.Pow(r/(0.15+1.1*s.flash), 2)) * s.flash
			col = add(col, mix(amber, white, 0.6), 1.3*f)
		}
		c.px[k] = col
		c.alpha[k] = 0
	}
	// the particle spray (tier 1)
	if s.spray > 0 && c.tier == portalFull {
		for _, p := range c.particles {
			rr := p[1] * s.spray * 1.2
			x := c.cx + math.Cos(p[0])*rr*c.R
			y := c.cy + math.Sin(p[0])*rr*c.R
			i := int(x * float64(c.sx))
			j := int(y / 2 * float64(c.sy))
			if i >= 0 && i < c.pw && j >= 0 && j < c.ph {
				k := j*c.pw + i
				c.px[k] = mix(c.px[k], mix(amber, peach, p[2]*10), 1-s.spray)
			}
		}
	}
	if s.text != "" && s.textS > 0 {
		c.drawText(s)
	}
}

// drawText puts the version, in the pixel font scaled smoothly, at the centre (coverage-blended in
// tier 1, thresholded below).
func (c *portalCanvas) drawText(s portalState) {
	glyphs := []rune(strings.ToUpper(s.text))
	cols := len(glyphs)*4 - 1
	fh := s.textS * c.R * 2 / 5 // a font pixel's height, in half-cells (pixel rows of a 1x2 grid)
	fw := fh * (1 + s.stretch)
	// in canvas pixels
	pxh := fh / 2 * float64(c.sy) // font pixel height in canvas pixels
	pxw := fw / 2 * float64(c.sx) * 1.0
	if pxh <= 0 || pxw <= 0 {
		return
	}
	// never wider than the pool (the stretch going in may reach past it)
	if fit := 2 * c.R * 0.86 * float64(c.sx) * (1 + s.stretch*0.5); float64(cols)*pxw > fit {
		k := fit / (float64(cols) * pxw)
		pxw, pxh = pxw*k, pxh*k
	}
	tw, th := float64(cols)*pxw, 5*pxh
	x0 := float64(c.pw)/2 - tw/2
	y0 := float64(c.ph)/2 - th/2
	white, cyan := pc("white"), pc("cyan")
	sub := 1
	if c.tier == portalFull {
		sub = 3
	}
	lit := func(u, v float64) bool {
		gi := int(math.Floor(u / 4))
		if u < 0 || v < 0 || gi >= len(glyphs) {
			return false
		}
		fx, fy := int(math.Floor(u))-gi*4, int(math.Floor(v))
		if fx > 2 || fy > 4 {
			return false
		}
		g, ok := portalArt.font[glyphs[gi]]
		return ok && g[fy][fx] == '#'
	}
	i0, i1 := int(math.Max(0, math.Floor(x0))), int(math.Min(float64(c.pw), math.Ceil(x0+tw)))
	j0, j1 := int(math.Max(0, math.Floor(y0))), int(math.Min(float64(c.ph), math.Ceil(y0+th)))
	for j := j0; j < j1; j++ {
		for i := i0; i < i1; i++ {
			hit := 0
			for a := 0; a < sub; a++ {
				for b := 0; b < sub; b++ {
					u := (float64(i) + (float64(a)+0.5)/float64(sub) - x0) / pxw
					v := (float64(j) + (float64(b)+0.5)/float64(sub) - y0) / pxh
					if lit(u, v) {
						hit++
					}
				}
			}
			cov := float64(hit) / float64(sub*sub)
			if c.tier != portalFull {
				cov = math.Round(cov)
			}
			if cov <= 0 {
				continue
			}
			k := j*c.pw + i
			ink := mix(white, cyan, float64(j-j0)/math.Max(1, float64(j1-j0))*0.6)
			c.px[k] = mix(c.px[k], ink, cov)
		}
	}
}

// ---- encoding the pixels as cells ----

var quadChars = [16]rune{' ', '▘', '▝', '▀', '▖', '▌', '▞', '▛', '▗', '▚', '▐', '▜', '▄', '▙', '▟', '█'}

func sextantRune(bits int) rune {
	switch bits {
	case 0:
		return ' '
	case 63:
		return '█'
	case 21:
		return '▌'
	case 42:
		return '▐'
	}
	v := bits - 1
	if bits > 21 {
		v--
	}
	if bits > 42 {
		v--
	}
	return rune(0x1FB00 + v)
}

func (c *portalCanvas) rgbColor(p prgb) layout.Color {
	q := func(v float64) uint8 { return uint8(math.Max(0, math.Min(255, v))) }
	return layout.Color{Kind: layout.RGB, R: q(p.r), G: q(p.g), B: q(p.b)}
}

// cell encodes one cell's pixels: the best two colours and the glyph that splits them.
func (c *portalCanvas) cell(ci, cj int) (rune, prgb, prgb) {
	n := c.sx * c.sy
	ps := make([]prgb, 0, 6)
	for b := 0; b < c.sy; b++ {
		for a := 0; a < c.sx; a++ {
			ps = append(ps, c.px[(cj*c.sy+b)*c.pw+ci*c.sx+a])
		}
	}
	if n == 2 { // half blocks: top over bottom
		return '▀', ps[0], ps[1]
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, p := range ps {
		l := lum(p)
		lo, hi = math.Min(lo, l), math.Max(hi, l)
	}
	if hi-lo < 6 {
		var s prgb
		for _, p := range ps {
			s = add(s, p, 1/float64(n))
		}
		return ' ', s, s
	}
	mid := (lo + hi) / 2
	var fg, bg prgb
	nf, nb, bits := 0.0, 0.0, 0
	for k, p := range ps {
		if lum(p) >= mid {
			fg = add(fg, p, 1)
			nf++
			bits |= 1 << k
		} else {
			bg = add(bg, p, 1)
			nb++
		}
	}
	fg, bg = scale(fg, 1/nf), scale(bg, 1/nb)
	if c.sy == 3 {
		return sextantRune(bits), fg, bg
	}
	return quadChars[bits], fg, bg
}

// frame renders the cells that changed since the last frame (synchronized output where supported).
func (c *portalCanvas) frame() string {
	var b strings.Builder
	b.WriteString("\x1b[?2026h")
	last := ""
	for j := 0; j < c.rows; j++ {
		for i := 0; i < c.cols; i++ {
			ch, fg, bg := c.cell(i, j)
			sgr := layout.Attr{FG: c.rgbColor(fg), BG: c.rgbColor(bg)}.SGR(c.depth)
			if ch == ' ' {
				sgr = layout.Attr{BG: c.rgbColor(bg)}.SGR(c.depth)
			}
			key := sgr + string(ch)
			if c.prev[j*c.cols+i] == key {
				continue
			}
			c.prev[j*c.cols+i] = key
			b.WriteString("\x1b[" + strconv.Itoa(j+1) + ";" + strconv.Itoa(i+1) + "H")
			if sgr != last {
				b.WriteString(sgr)
				last = sgr
			}
			b.WriteRune(ch)
		}
	}
	b.WriteString("\x1b[0m\x1b[?2026l")
	return b.String()
}

// ---- the ASCII portal (tier 3) ----

type asciiCell struct {
	ch  string
	col uint8
}

// asciiGrid lays out one ASCII frame: a ring of o, * and ( ), the flash, the version at 1 or 3 rows.
func asciiGrid(cols, rows int, s portalState) [][]asciiCell {
	g := make([][]asciiCell, rows)
	for j := range g {
		g[j] = make([]asciiCell, cols)
	}
	cx, cy := float64(cols)/2, float64(rows)/2
	R := math.Min(float64(cols)/2, float64(rows)) * 0.7
	put := func(x, y int, ch string, col uint8) {
		for k, r := range ch {
			if x+k >= 0 && y >= 0 && x+k < cols && y < rows {
				g[y][x+k] = asciiCell{string(r), col}
			}
		}
	}
	if s.ring > 0.2 {
		for k := 0; k < 64; k++ {
			a := float64(k) / 64 * 2 * math.Pi
			x := int(math.Round(cx + math.Cos(a)*R))
			y := int(math.Round(cy + math.Sin(a)*R/2))
			ch, col := "o", uint8(14)
			if (k+int(s.t*20))%8 == 0 {
				ch, col = "*", 13
			}
			if math.Abs(math.Cos(a)) > 0.92 {
				ch = map[bool]string{true: ")", false: "("}[math.Cos(a) > 0]
			}
			put(x, y, ch, col)
		}
	}
	if s.flash > 0.3 {
		for _, d := range [][2]int{{0, 0}, {-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-2, 0}, {2, 0}} {
			put(int(cx)+d[0], int(cy)+d[1], "*", 11)
		}
		put(int(cx), int(cy), "@", 15)
	}
	if s.text != "" && s.textS > 0 {
		v := s.text
		if s.textS >= 0.45 { // the 3-row digits
			out := [3]string{}
			for _, ch := range v {
				d, ok := portalArt.seg[ch]
				if !ok {
					d = [3]string{"   ", "   ", "   "}
				}
				for k := 0; k < 3; k++ {
					out[k] += d[k]
				}
			}
			for k := 0; k < 3; k++ {
				put(int(cx)-len(out[k])/2, int(cy)-1+k, out[k], 15)
			}
		} else {
			put(int(cx)-len(v)/2, int(cy), v, 15)
		}
	}
	return g
}

func asciiFrame(cols, rows int, s portalState, depth layout.Depth) string {
	var b strings.Builder
	b.WriteString("\x1b[0m\x1b[2J")
	for j, row := range asciiGrid(cols, rows, s) {
		for i, c := range row {
			if c.ch == "" {
				continue
			}
			b.WriteString("\x1b[" + strconv.Itoa(j+1) + ";" + strconv.Itoa(i+1) + "H")
			b.WriteString(layout.Attr{FG: layout.Color{Kind: layout.ANSI, N: c.col}}.SGR(depth) + c.ch)
		}
	}
	b.WriteString("\x1b[0m")
	return b.String()
}

// ---- the choreography ----

type portalPhase int

const (
	portalGoingIn portalPhase = iota
	portalComingOut
)

// portalStates is the whole sequence for one side of the hand-over, at fps frames a second.
func portalStates(phase portalPhase, version string, fps float64, tier portalTier) []portalState {
	var out []portalState
	dt := 1 / fps
	if phase == portalGoingIn {
		// 0.25 s the ring ignites, 0.4 s the version is drawn in, 0.15 s warp, 2 frames of flash
		for t := 0.0; t < 0.8; t += dt {
			s := portalState{t: t, text: version}
			s.ring = smooth(t / 0.25)
			s.pool = smooth((t - 0.1) / 0.25)
			if t < 0.65 {
				g := smooth((t - 0.2) / 0.45) // 0 -> 1 as it goes in
				s.textS = 0.55 * (1 - g)
				s.stretch = 0.8 * g
				s.blur = 0.5 * g
				if g > 0.85 {
					s.ripple = (g - 0.85) / 0.15 * 0.9
				}
			} else {
				s.warp = smooth((t - 0.65) / 0.15)
			}
			out = append(out, s)
		}
		for k := 0; k < 2; k++ {
			out = append(out, portalState{t: 0.8 + float64(k)*dt, ring: 1, pool: 1, warp: 1, flash: 1 - 0.3*float64(k)})
		}
		return out
	}
	// coming out: the flash's afterglow and spray, 0.7 s the version rises and grows, a hold, the ring spins down
	for t := 0.0; t < 1.35; t += dt {
		s := portalState{t: t, text: version, ring: 1, pool: 1}
		s.flash = math.Max(0, 0.8-t*5)
		if t < 0.5 && tier == portalFull {
			s.spray = t / 0.5
		}
		g := smooth((t - 0.1) / 0.7) // slow, satisfying growth
		s.textS = 0.55 * g
		if g > 0 && g < 1 {
			s.ripple = math.Min(0.95, (t-0.1)/0.7*1.1)
		}
		if t > 1.0 {
			k := smooth((t - 1.0) / 0.35)
			s.ring = 1 - k
			s.pool = 1 - k
		}
		out = append(out, s)
	}
	return out
}

// portalVersionText is what the portal shows: the version number (the name is too long for the font).
func portalVersionText(v string) string {
	v = strings.TrimSpace(v)
	if i := strings.IndexAny(v, " +"); i > 0 {
		v = v[:i]
	}
	if len(v) > 16 { // "10.2.0-alpha.123"
		v = v[:16]
	}
	return v
}

// ---- playing it ----

type portalWriter interface{ Write([]byte) (int, error) }

// playPortal draws one side of the hand-over on w, frame by frame, and leaves the screen for the
// caller to redraw.
func playPortal(w portalWriter, tier portalTier, sextants bool, depth, cols, rows int, phase portalPhase, version string, sleep func(time.Duration)) {
	if tier < portalFull {
		return
	}
	fps := 30.0
	if tier == portal256 {
		fps = 15
	}
	if tier == portalASCII {
		fps = 12
	}
	text := portalVersionText(version)
	states := portalStates(phase, text, fps, tier)
	w.Write([]byte("\x1b[?25l"))
	if tier == portalASCII {
		for _, s := range states {
			w.Write([]byte(asciiFrame(cols, rows, s, layout.Depth(depth))))
			sleep(time.Duration(float64(time.Second) / fps))
		}
		w.Write([]byte("\x1b[0m"))
		return
	}
	c := newPortalCanvas(tier, cols, rows, sextants, depth)
	var prev []prgb
	for _, s := range states {
		start := time.Now()
		c.shade(s)
		if s.blur > 0 && prev != nil && tier == portalFull { // motion blur on the text going in
			for k := range c.px {
				c.px[k] = mix(c.px[k], prev[k], s.blur*0.5)
			}
		}
		if tier == portalFull {
			prev = append(prev[:0], c.px...)
		}
		w.Write([]byte(c.frame()))
		if d := time.Duration(float64(time.Second)/fps) - time.Since(start); d > 0 {
			sleep(d)
		}
	}
	w.Write([]byte("\x1b[0m"))
}

// ---- the client's side ----

// portalChoice is what this client shows for a restart, from the settings and the terminal.
func (c *Client) portalChoice() (portalTier, bool) {
	if !c.term.on || c.cfg.Headless || c.cfg.Quiet {
		return portalOff, false
	}
	reduced := strings.EqualFold(strings.TrimSpace(c.in.Var("reduced_motion")), "on")
	return portalTierFor(c.term.caps.Depth, c.term.caps.UTF8, c.ui.W, c.ui.H, c.in.Var("restart_art"), reduced, os.Getenv)
}

// portalGoIn plays "going in" in the old process, just before it execs the new one.
func (c *Client) portalGoIn() {
	tier, sext := c.portalChoice()
	if tier < portalFull || c.cfg.Term == nil {
		return
	}
	playPortal(c.cfg.Term, tier, sext, c.term.caps.Depth, c.ui.W, c.ui.H, portalGoingIn, Version, time.Sleep)
}

// portalComeOut plays "coming out" in the new process before the connections resume, then has the
// screen redrawn; tier 4 prints the one-line notice instead.
func (c *Client) portalComeOut() {
	tier, sext := c.portalChoice()
	switch {
	case tier == portalNotice:
		c.echoLine("% Restarted: " + VersionLine())
	case tier >= portalFull && c.cfg.Term != nil:
		playPortal(c.cfg.Term, tier, sext, c.term.caps.Depth, c.ui.W, c.ui.H, portalComingOut, Version, time.Sleep)
		c.ui.Redraw()
	}
}
