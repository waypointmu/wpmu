// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package layout

// Minimum contrast between a text colour and what is behind it (/set min_contrast; internal/ui
// applies it to the game's text).

import (
	"math"

	"github.com/waypointmu/waypointmu/display"
)

// Contrast is the guard's setting. The zero value changes nothing. It is comparable.
type Contrast struct {
	Min float64 // the WCAG ratio text must reach, 1 to 21; 1 or less: off
	BG  Color   // the terminal's own background (RGB), as reported or assumed
	// Palette is the terminal's colours 0-15 when HavePalette, else the xterm ones are assumed.
	Palette     [16]display.RGB
	HavePalette bool
}

// rgb is what c looks like on this terminal.
func (k Contrast) rgb(c Color) display.RGB {
	switch c.Kind {
	case ANSI, Indexed:
		switch {
		case c.N < 16 && k.HavePalette:
			return k.Palette[c.N]
		case c.Kind == ANSI:
			return display.Standard16[c.N&15]
		}
		return display.Xterm256(int(c.N))
	}
	return display.RGB{R: c.R, G: c.G, B: c.B}
}

// Ratio is the WCAG contrast ratio of two colours as this terminal shows them.
func (k Contrast) Ratio(a, b Color) float64 { return ratio(k.rgb(a), k.rgb(b)) }

// Fore is the foreground to paint for fg on bg (Default: the terminal's own): fg itself when it
// reads, else fg lifted to the minimum with its hue.
func (k Contrast) Fore(fg, bg Color, bold bool) Color {
	if k.Min <= 1 || fg.Kind == Default {
		return fg
	}
	back := k.rgb(k.BG)
	if bg.Kind != Default {
		back = k.rgb(bg)
	}
	// Bold with one of the first eight colours is the bright one in some terminals and not in
	// others: it passes only if the plain one does, and is lifted from the bright one.
	plain, base := k.rgb(fg), k.rgb(fg)
	if bold && (fg.Kind == ANSI || fg.Kind == Indexed) && fg.N < 8 {
		base = k.rgb(Color{Kind: fg.Kind, N: fg.N + 8})
	}
	// the same colour as an explicit background is text hidden on purpose
	if ratio(plain, back) >= k.Min || bg.Kind != Default && plain == back {
		return fg
	}
	v := lift(base, back, k.Min)
	return Color{Kind: RGB, R: v.R, G: v.G, B: v.B}
}

func luminance(c display.RGB) float64 {
	f := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*f(c.R) + 0.7152*f(c.G) + 0.0722*f(c.B)
}

// ratio is the WCAG contrast ratio of two colours.
func ratio(a, b display.RGB) float64 {
	x, y := luminance(a), luminance(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// lift is c made lighter (or, on a light background, darker) until it reaches min against bg,
// keeping its hue: its OKLab lightness moves, and its chroma gives way only where the screen
// cannot show it.
func lift(c, bg display.RGB, min float64) display.RGB {
	if ratio(c, bg) >= min {
		return c
	}
	white, black := display.RGB{R: 255, G: 255, B: 255}, display.RGB{}
	end, to := 1.0, white
	if ratio(black, bg) > ratio(white, bg) {
		end, to = 0, black
	}
	l := c.OKLab()
	lo, hi, best := l.L, end, to
	for range 20 {
		mid := (lo + hi) / 2
		if got := fromLab(mid, l.A, l.B); ratio(got, bg) >= min {
			hi, best = mid, got
		} else {
			lo = mid
		}
	}
	return best
}

// fromLab is the sRGB colour of an OKLab one, with less chroma where it is outside the gamut.
func fromLab(L, a, b float64) display.RGB {
	for scale := 1.0; ; scale -= 0.05 {
		x, y := a*max(scale, 0), b*max(scale, 0)
		l := L + 0.3963377774*x + 0.2158037573*y
		m := L - 0.1055613458*x - 0.0638541728*y
		s := L - 0.0894841775*x - 1.2914855480*y
		l, m, s = l*l*l, m*m*m, s*s*s
		rgb := [3]float64{
			4.0767416621*l - 3.3077115913*m + 0.2309699292*s,
			-1.2684380046*l + 2.6097574011*m - 0.3413193965*s,
			-0.0041960863*l - 0.7034186147*m + 1.7076147010*s,
		}
		inside := true
		var out [3]uint8
		for i, v := range rgb {
			inside = inside && v >= -0.001 && v <= 1.001
			v = math.Max(0, math.Min(v, 1))
			if v <= 0.0031308 {
				v *= 12.92
			} else {
				v = 1.055*math.Pow(v, 1/2.4) - 0.055
			}
			out[i] = uint8(math.Round(v * 255))
		}
		if inside || scale <= 0 {
			return display.RGB{R: out[0], G: out[1], B: out[2]}
		}
	}
}
