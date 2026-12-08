// SPDX-License-Identifier: GPL-3.0-or-later

package client

// remotepng.go: the screen's cells as a picture, for the remote-control server's screenshot. Text is
// set in the Go Mono fonts (a system font stands in for what they lack); box drawing, blocks,
// sextants and braille are drawn here so that character art joins up as in a terminal.

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/wpmu/internal/layout"
)

// rcColours is what the terminal shows for the default and the first sixteen colours.
type rcColours struct {
	fg, bg  display.RGB
	palette [16]display.RGB
	depth   layout.Depth
}

func (c *Client) rcColours() rcColours {
	p := rcColours{fg: display.RGB{R: 208, G: 208, B: 208}, bg: display.RGB{R: 16, G: 18, B: 22}, depth: c.ui.Depth}
	for i := range p.palette {
		p.palette[i] = display.Xterm256(i)
	}
	if c.term.on {
		col := c.term.caps.Color
		if col.Theme == "light" {
			p.fg, p.bg = display.RGB{R: 24, G: 24, B: 24}, display.RGB{R: 252, G: 252, B: 250}
		}
		if col.HaveFG {
			p.fg = col.FG
		}
		if col.HaveBG {
			p.bg = col.BG
		}
		if col.HavePalette16 {
			p.palette = col.Palette16
		}
	}
	return p
}

func (p rcColours) of(c layout.Color, def display.RGB) color.RGBA {
	c = c.Quantize(p.depth)
	v := def
	switch c.Kind {
	case layout.ANSI:
		v = p.palette[c.N&15]
	case layout.Indexed:
		if c.N < 16 {
			v = p.palette[c.N]
		} else {
			v = display.Xterm256(int(c.N))
		}
	case layout.RGB:
		v = display.RGB{R: c.R, G: c.G, B: c.B}
	}
	return color.RGBA{v.R, v.G, v.B, 255}
}

func blend(a, b color.RGBA, t int) color.RGBA { // t of 4 parts a
	m := func(x, y uint8) uint8 { return uint8((int(x)*t + int(y)*(4-t)) / 4) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}

type rcFont struct {
	f    *sfnt.Font
	face font.Face
}

var rcFonts struct {
	sync.Mutex
	parsed   []*sfnt.Font // regular, bold, italic, bold italic
	fallback []*sfnt.Font
	faces    map[rcFaceKey]font.Face
}

type rcFaceKey struct {
	f    *sfnt.Font
	size int
}

// rcSystemFonts stand in for glyphs the Go fonts lack, where they exist.
var rcSystemFonts = []string{
	"/System/Library/Fonts/Menlo.ttc", "/System/Library/Fonts/Apple Symbols.ttf", "/System/Library/Fonts/Hiragino Sans GB.ttc",
	"/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf", "/usr/share/fonts/TTF/DejaVuSansMono.ttf",
	`C:\Windows\Fonts\consola.ttf`, `C:\Windows\Fonts\seguisym.ttf`,
}

func rcLoadFonts() {
	if rcFonts.faces != nil {
		return
	}
	rcFonts.faces = map[rcFaceKey]font.Face{}
	for _, b := range [][]byte{gomono.TTF, gomonobold.TTF, gomonoitalic.TTF, gomonobolditalic.TTF} {
		f, _ := opentype.Parse(b)
		rcFonts.parsed = append(rcFonts.parsed, f)
	}
	for _, path := range rcSystemFonts {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if col, err := opentype.ParseCollection(b); err == nil {
			if f, err := col.Font(0); err == nil {
				rcFonts.fallback = append(rcFonts.fallback, f)
			}
		}
	}
}

// rcFace is a face that has r, or nil.
func rcFace(r rune, style, size int) font.Face {
	var buf sfnt.Buffer
	for _, f := range append([]*sfnt.Font{rcFonts.parsed[style]}, rcFonts.fallback...) {
		if f == nil {
			continue
		}
		if g, err := f.GlyphIndex(&buf, r); err != nil || g == 0 {
			continue
		}
		k := rcFaceKey{f, size}
		face := rcFonts.faces[k]
		if face == nil {
			// Go Mono advances 0.6 of its size: size pixels per ten cells' width
			face, _ = opentype.NewFace(f, &opentype.FaceOptions{Size: float64(size) / 0.6, DPI: 72, Hinting: font.HintingFull})
			rcFonts.faces[k] = face
		}
		return face
	}
	return nil
}

// rcPNG draws w by h cells and the cursor at cx, cy.
func rcPNG(cells []layout.Cell, w, h, cx, cy int, p rcColours) ([]byte, error) {
	rcFonts.Lock()
	defer rcFonts.Unlock()
	rcLoadFonts()
	cw, ch := 8, 17
	if w > 196 || h > 92 {
		cw, ch = 6, 13
	}
	w, h = min(w, 400), min(h, len(cells)/max(w, 1))
	stride := len(cells) / max(h, 1)
	img := image.NewRGBA(image.Rect(0, 0, w*cw, h*ch))
	for y := range h {
		for x := range w {
			c := cells[y*stride+x]
			if c.R == 0 {
				continue
			}
			n := 1
			if x+1 < w && cells[y*stride+x+1].R == 0 {
				n = 2
			}
			fgc := c.A.FG
			if c.A.Bold && fgc.Kind == layout.ANSI && fgc.N == 0 {
				fgc.N = 8 // as terminals brighten it: bold black is not invisible on black
			}
			fg, bg := p.of(fgc, p.fg), p.of(c.A.BG, p.bg)
			if c.A.Reverse {
				fg, bg = bg, fg
			}
			if c.A.Dim {
				fg = blend(fg, bg, 2)
			}
			cursor := x == cx && y == cy
			if cursor {
				fg, bg = bg, fg
			}
			box := image.Rect(x*cw, y*ch, (x+n)*cw, (y+1)*ch)
			fill(img, box, bg)
			if !rcShape(img, box, c.R, fg, bg) && c.R != ' ' {
				style := 0
				if c.A.Bold {
					style = 1
				}
				if c.A.Italic {
					style += 2
				}
				if face := rcFace(c.R, style, cw); face != nil {
					d := font.Drawer{Dst: img.SubImage(box).(*image.RGBA), Src: image.NewUniform(fg), Face: face,
						Dot: fixed.P(box.Min.X, box.Min.Y+ch*4/5)}
					d.DrawString(string(c.R))
				} else { // no font has it: a hollow box
					r := box.Inset(2)
					fill(img, r, fg)
					fill(img, r.Inset(1), bg)
				}
			}
			if c.A.Underline {
				fill(img, image.Rect(box.Min.X, box.Max.Y-2, box.Max.X, box.Max.Y-1), fg)
			}
		}
	}
	var out bytes.Buffer
	err := png.Encode(&out, img)
	return out.Bytes(), err
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src)
}

// part is the rectangle from x0/nx, y0/ny to x1/nx, y1/ny of box.
func part(box image.Rectangle, x0, y0, x1, y1, nx, ny int) image.Rectangle {
	w, h := box.Dx(), box.Dy()
	return image.Rect(box.Min.X+x0*w/nx, box.Min.Y+y0*h/ny, box.Min.X+x1*w/nx, box.Min.Y+y1*h/ny)
}

// rcLines is U+2500 to U+257F as the weight of the arms up, down, left and right: 0 none, 1 light,
// 2 heavy, 3 double. The diagonals (0000) are drawn apart.
const rcLines = "0011 0022 1100 2200 0011 0022 1100 2200 0011 0022 1100 2200 0101 0102 0201 0202 " +
	"0110 0120 0210 0220 1001 1002 2001 2002 1010 1020 2010 2020 1101 1102 2101 1201 " +
	"2201 2102 1202 2202 1110 1120 2110 1210 2210 2120 1220 2220 0111 0121 0112 0122 " +
	"0211 0221 0212 0222 1011 1021 1012 1022 2011 2021 2012 2022 1111 1121 1112 1122 " +
	"2111 1211 2211 2121 2112 1221 1212 2122 1222 2221 2212 2222 0011 0022 1100 2200 " +
	"0033 3300 0103 0301 0303 0130 0310 0330 1003 3001 3003 1030 3010 3030 1103 3301 " +
	"3303 1130 3310 3330 0133 0311 0333 1033 3011 3033 1133 3311 3333 0101 0110 1010 " +
	"1001 0000 0000 0000 0010 1000 0001 0100 0020 2000 0002 0200 0012 1200 0021 2100"

// rcShape draws the characters that must fill their cell exactly.
func rcShape(img *image.RGBA, box image.Rectangle, r rune, fg, bg color.RGBA) bool {
	switch {
	case r >= 0x2500 && r <= 0x257f:
		rcLine(img, box, r, fg)
	case r >= 0x2580 && r <= 0x259f:
		switch {
		case r == 0x2580:
			fill(img, part(box, 0, 0, 1, 1, 1, 2), fg)
		case r <= 0x2588:
			fill(img, part(box, 0, 8-int(r-0x2580), 1, 8, 1, 8), fg)
		case r <= 0x258f:
			fill(img, part(box, 0, 0, int(0x2590-r), 1, 8, 1), fg)
		case r == 0x2590:
			fill(img, part(box, 1, 0, 2, 1, 2, 1), fg)
		case r <= 0x2593:
			fill(img, box, blend(fg, bg, int(r-0x2590)))
		case r == 0x2594:
			fill(img, part(box, 0, 0, 1, 1, 1, 8), fg)
		case r == 0x2595:
			fill(img, part(box, 7, 0, 8, 1, 8, 1), fg)
		default:
			bits := [...]int{4, 8, 1, 13, 9, 7, 11, 2, 6, 14}[r-0x2596]
			for i := range 4 {
				if bits&(1<<i) != 0 {
					fill(img, part(box, i%2, i/2, i%2+1, i/2+1, 2, 2), fg)
				}
			}
		}
	case r >= 0x1fb00 && r <= 0x1fb3b: // sextants
		n := int(r-0x1fb00) + 1
		if n >= 21 {
			n++
		}
		if n >= 42 {
			n++
		}
		for i := range 6 {
			if n&(1<<i) != 0 {
				fill(img, part(box, i%2, i/2, i%2+1, i/2+1, 2, 3), fg)
			}
		}
	case r >= 0x2800 && r <= 0x28ff: // braille
		for i, at := range [...][2]int{{0, 0}, {0, 1}, {0, 2}, {1, 0}, {1, 1}, {1, 2}, {0, 3}, {1, 3}} {
			if int(r-0x2800)&(1<<i) != 0 {
				fill(img, part(box, at[0], at[1], at[0]+1, at[1]+1, 2, 4).Inset(1), fg)
			}
		}
	default:
		return false
	}
	return true
}

func rcLine(img *image.RGBA, box image.Rectangle, r rune, fg color.RGBA) {
	if r >= 0x2571 && r <= 0x2573 {
		w, h := box.Dx(), box.Dy()
		for y := range h {
			x := y * w / h
			if r != 0x2572 {
				img.SetRGBA(box.Min.X+w-1-x, box.Min.Y+y, fg)
			}
			if r != 0x2571 {
				img.SetRGBA(box.Min.X+x, box.Min.Y+y, fg)
			}
		}
		return
	}
	at := int(r-0x2500) * 5
	mx, my := box.Min.X+box.Dx()/2, box.Min.Y+box.Dy()/2
	for arm := range 4 {
		weight := int(rcLines[at+arm] - '0')
		if weight == 0 {
			continue
		}
		t, offsets := 1, []int{0}
		switch weight {
		case 2:
			t = 3
		case 3:
			offsets = []int{-2, 2}
		}
		for _, o := range offsets {
			var q image.Rectangle
			switch arm {
			case 0:
				q = image.Rect(mx+o-t/2, box.Min.Y, mx+o-t/2+t, my+t/2+1)
			case 1:
				q = image.Rect(mx+o-t/2, my-t/2, mx+o-t/2+t, box.Max.Y)
			case 2:
				q = image.Rect(box.Min.X, my+o-t/2, mx+t/2+1, my+o-t/2+t)
			default:
				q = image.Rect(mx-t/2, my+o-t/2, box.Max.X, my+o-t/2+t)
			}
			fill(img, q.Intersect(box), fg)
		}
	}
}
