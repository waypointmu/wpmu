// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

// A drawing's character grid as a picture that can be shown at any size. The grid's block,
// quadrant and braille characters are taken apart into 2 by 4 dots to the cell (a dot is square),
// so that parts lie over one another with both colours of a cell, a part the data turned, scaled
// or resized is moved dot by dot, and the whole is fitted to the room by repeating or leaving out
// columns and rows that are the same as their neighbours. Lettering is kept as text and placed
// last. Nothing here reads the drawing's shapes: that is the compiler's work.

import (
	"math"
	"slices"
	"unicode"

	"github.com/waypointmu/waypointmu/ui/mudart"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

// dot is one of the eight places of a cell: the colour behind, and a braille dot over it.
type dot struct {
	area, ink  layout.Color
	has, inked bool
}

type lettering struct {
	x, y, w int // the run's cells in the grid
	s       string
	fg      layout.Color
	align   string
}

// point is a mark that stands for a thing (a body on a chart, a contact): placed after fitting,
// so that leaving columns out never loses it.
type point struct {
	x, y int
	ch   rune
	fg   layout.Color
}

type picture struct {
	cols, rows int
	dots       []dot // 2*cols by 4*rows
	glyph      []rune
	glyphFG    []layout.Color
	text       []lettering
	points     []point
	view       []float64
	diffs      [2][]int // differences, once: rows and columns
}

const maxPictureCells = 240 * 120

// blockMasks are the block characters as dots: bit y*2+x, from the top left.
var blockMasks = map[rune]uint8{
	'█': 0xff, '▀': 0x0f, '▄': 0xf0, '▌': 0x55, '▐': 0xaa,
	'▘': 0x05, '▝': 0x0a, '▖': 0x50, '▗': 0xa0, '▚': 0xa5, '▞': 0x5a,
	'▛': 0x5f, '▜': 0xaf, '▙': 0xf5, '▟': 0xfa,
	'▁': 0xc0, '▂': 0xc0, '▃': 0xf0, '▅': 0xfc, '▆': 0xfc, '▇': 0xff, '▔': 0x03,
	'▏': 0x55, '▎': 0x55, '▍': 0x55, '▋': 0xff, '▊': 0xff, '▉': 0xff, '▕': 0xaa,
}

// brailleBits are the dot of a braille character at x, y.
var brailleBits = [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

func mix(a, b layout.Color, t float64) layout.Color {
	if a.Kind != layout.RGB || b.Kind != layout.RGB {
		return a
	}
	f := func(x, y uint8) uint8 { return uint8(math.Round(float64(x)*(1-t) + float64(y)*t)) }
	return layout.Color{Kind: layout.RGB, R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B)}
}

// compose paints the parts of a grid in order. ghosts is how many fading copies a turning line
// leaves behind it.
func compose(g mudart.CellGrid, view []float64, ghosts int) *picture {
	if g.Cols <= 0 || g.Rows <= 0 || g.Cols*g.Rows > maxPictureCells {
		return nil
	}
	p := &picture{cols: g.Cols, rows: g.Rows, view: view,
		dots: make([]dot, 8*g.Cols*g.Rows), glyph: make([]rune, g.Cols*g.Rows), glyphFG: make([]layout.Color, g.Cols*g.Rows)}
	for _, part := range g.Parts {
		p.part(part, ghosts)
	}
	return p
}

type source struct {
	x, y int // in dots
	d    dot
}

func (p *picture) part(part mudart.CellPart, ghosts int) {
	var moved []source // of a part that is turned: kept apart, then placed
	turned := len(part.Matrix) == 6
	onlyDots := true
	for i, line := range part.Lines {
		x, y := part.X, part.Y+i
		for _, v := range line {
			if n, ok := v.(int); ok {
				x += n
				continue
			}
			run, ok := v.([]any)
			if !ok || len(run) != 4 {
				continue
			}
			s, _ := run[0].(string)
			fg, hasFG := colour(run[1])
			bg, hasBG := colour(run[2])
			width, _ := run[3].(int)
			if width > 0 || isLettering(s) {
				if width <= 0 {
					width = textWidth(s)
				}
				if s != "" {
					t := lettering{x: x, y: y, w: width, s: s, fg: fg, align: part.Align}
					if turned {
						t.x, t.y = p.carry(part.Matrix, x, y, width)
					}
					p.text = append(p.text, t)
				}
				if hasBG && !turned {
					for k := range width {
						p.cell(x+k, y, 0, fg, bg, false, true, false)
					}
				}
				x += width
				continue
			}
			for _, ch := range s {
				var mask uint8
				braille := ch >= 0x2800 && ch <= 0x28ff
				block, isBlock := blockMasks[ch]
				switch {
				case braille:
					for dy := range 4 {
						for dx := range 2 {
							if (ch-0x2800)&brailleBits[dy][dx] != 0 {
								mask |= 1 << (dy*2 + dx)
							}
						}
					}
				case isBlock:
					mask = block
				case ch == '░', ch == '▒', ch == '▓':
					mask, hasFG = 0xff, true
					under := bg
					if !hasBG {
						under = p.behind(x, y)
					}
					fg = mix(under, fg, float64(ch-'░'+1)/4)
				}
				switch {
				case turned:
					for k := range 8 {
						d := dot{}
						switch {
						case mask&(1<<k) != 0 && braille:
							d.ink, d.inked = fg, hasFG
						case mask&(1<<k) != 0:
							d.area, d.has = fg, hasFG
							onlyDots = false
						case hasBG:
							d.area, d.has = bg, true
							onlyDots = false
						}
						if d.has || d.inked {
							moved = append(moved, source{2*x + k%2, 4*y + k/2, d})
						}
					}
					if mask == 0 && !braille && ch != ' ' {
						// a mark of a turned or scaled part goes where the part goes
						nx, ny := p.carry(part.Matrix, x, y, 1)
						p.mark(nx, ny, ch, fg)
					}
				case mask != 0 || ch == ' ' || ch == 0x2800:
					p.cell(x, y, mask, fg, bg, hasFG, hasBG, braille)
				default: // a line or a mark: the character itself
					p.cell(x, y, 0, fg, bg, false, hasBG, false)
					p.mark(x, y, ch, fg)
				}
				x++
			}
		}
	}
	if !turned || len(moved) == 0 {
		return
	}
	m := part.Matrix
	if ghosts > 0 && onlyDots {
		// a turning line leaves a fading trail: the same line a little earlier
		if cx, cy, ok := centre(m); ok {
			for i := ghosts; i > 0; i-- {
				a := -float64(i) * 5 * math.Pi / 180
				sin, cos := math.Sincos(a)
				r := []float64{cos, sin, -sin, cos, cx - cos*cx + sin*cy, cy - sin*cx - cos*cy}
				p.place(moved, then(m, r), float64(i)/float64(ghosts+1))
			}
		}
	}
	p.place(moved, m, 0)
}

// mark puts a character that is a shape of its own, over the dots drawn before it.
func (p *picture) mark(x, y int, ch rune, fg layout.Color) {
	if x < 0 || x >= p.cols || y < 0 || y >= p.rows {
		return
	}
	if ch >= 0x25a0 && ch <= 0x25ff { // geometric shapes
		p.points = append(p.points, point{x, y, ch, fg})
		return
	}
	p.glyph[y*p.cols+x], p.glyphFG[y*p.cols+x] = ch, fg
	for k := range 8 {
		p.dots[(4*y+k/2)*2*p.cols+2*x+k%2].inked = false
	}
}

// then is m after r.
func then(m, r []float64) []float64 {
	return []float64{r[0]*m[0] + r[2]*m[1], r[1]*m[0] + r[3]*m[1], r[0]*m[2] + r[2]*m[3], r[1]*m[2] + r[3]*m[3],
		r[0]*m[4] + r[2]*m[5] + r[4], r[1]*m[4] + r[3]*m[5] + r[5]}
}

// centre is the point a turn leaves where it is.
func centre(m []float64) (float64, float64, bool) {
	a, c, b, d := 1-m[0], -m[2], -m[1], 1-m[3]
	det := a*d - c*b
	if math.Abs(det) < 1e-6 || math.Abs(m[1]) < 1e-6 {
		return 0, 0, false
	}
	return (d*m[4] - c*m[5]) / det, (a*m[5] - b*m[4]) / det, true
}

func isLettering(s string) bool {
	for _, r := range s {
		// words and numbers; lines, blocks and the marks that stand for a point (● ▲ ■ ○ ◂)
		// are shapes, which stay where they are
		return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsPunct(r)
	}
	return false
}

// units of one dot of the drawing.
func (p *picture) unit() (float64, float64) {
	return p.view[2] / float64(2*p.cols), p.view[3] / float64(4*p.rows)
}

// carry is where a turned part's lettering goes.
func (p *picture) carry(m []float64, x, y, w int) (int, int) {
	ux, uy := p.unit()
	u := p.view[0] + (2*float64(x)+float64(w))*ux
	v := p.view[1] + (4*float64(y)+2)*uy
	u, v = m[0]*u+m[2]*v+m[4], m[1]*u+m[3]*v+m[5]
	return int(math.Round((u-p.view[0])/(2*ux) - float64(w)/2)), int(math.Floor((v - p.view[1]) / (4 * uy)))
}

// place puts a turned part's dots where m takes them. Areas are looked up backwards, so a part
// scaled up has no holes; lines are carried forwards, so a thin one does not break up.
func (p *picture) place(list []source, m []float64, fade float64) {
	det := m[0]*m[3] - m[1]*m[2]
	ux, uy := p.unit()
	at := func(x, y float64, m []float64) (float64, float64) {
		u, v := p.view[0]+x*ux, p.view[1]+y*uy
		u, v = m[0]*u+m[2]*v+m[4], m[1]*u+m[3]*v+m[5]
		return (u - p.view[0]) / ux, (v - p.view[1]) / uy
	}
	W, H := 2*p.cols, 4*p.rows
	put := func(x, y int, d dot) {
		if x < 0 || y < 0 || x >= W || y >= H {
			return
		}
		t := &p.dots[y*W+x]
		if d.has {
			c := d.area
			if fade > 0 && t.has {
				c = mix(c, t.area, fade)
			}
			t.area, t.has, t.inked = c, true, false
		}
		if d.inked {
			c := d.ink
			if fade > 0 {
				under := layout.Color{Kind: layout.RGB}
				if t.has {
					under = t.area
				}
				c = mix(c, under, fade)
			}
			t.ink, t.inked = c, true
			p.glyph[(y/4)*p.cols+x/2] = 0
		}
	}
	src := map[[2]int]dot{}
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, s := range list {
		if s.d.inked {
			for _, o := range [][2]float64{{.25, .25}, {.75, .25}, {.25, .75}, {.75, .75}, {.5, .5}} {
				x, y := at(float64(s.x)+o[0], float64(s.y)+o[1], m)
				if o[0] == .5 || math.Abs(x-math.Floor(x)-.5) < .3 && math.Abs(y-math.Floor(y)-.5) < .3 {
					put(int(math.Floor(x)), int(math.Floor(y)), dot{ink: s.d.ink, inked: true})
				}
			}
		}
		if !s.d.has {
			continue
		}
		src[[2]int{s.x, s.y}] = s.d
		for _, o := range [][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
			x, y := at(float64(s.x)+o[0], float64(s.y)+o[1], m)
			x0, y0, x1, y1 = math.Min(x0, x), math.Min(y0, y), math.Max(x1, x), math.Max(y1, y)
		}
	}
	if len(src) == 0 || math.Abs(det) < 1e-9 {
		return
	}
	back := []float64{m[3] / det, -m[1] / det, -m[2] / det, m[0] / det,
		(m[2]*m[5] - m[3]*m[4]) / det, (m[1]*m[4] - m[0]*m[5]) / det}
	for y := max(int(y0), 0); y < min(int(math.Ceil(y1)), H); y++ {
		for x := max(int(x0), 0); x < min(int(math.Ceil(x1)), W); x++ {
			u, v := at(float64(x)+.5, float64(y)+.5, back)
			if d, ok := src[[2]int{int(math.Floor(u)), int(math.Floor(v))}]; ok {
				put(x, y, dot{area: d.area, has: true})
			}
		}
	}
}

// cell paints one character: the dots of mask in fg, the others in bg when it has one.
func (p *picture) cell(x, y int, mask uint8, fg, bg layout.Color, hasFG, hasBG, braille bool) {
	if x < 0 || y < 0 || x >= p.cols || y >= p.rows {
		return
	}
	if mask == 0xff || hasBG {
		p.glyph[y*p.cols+x] = 0
	}
	for k := range 8 {
		d := &p.dots[(4*y+k/2)*2*p.cols+2*x+k%2]
		on := mask&(1<<k) != 0
		switch {
		case on && hasFG && braille:
			d.ink, d.inked = fg, true
			p.glyph[y*p.cols+x] = 0
			if hasBG {
				d.area, d.has = bg, true
			}
		case on && hasFG:
			d.area, d.has, d.inked = fg, true, false
		case hasBG:
			d.area, d.has, d.inked = bg, true, false
		}
	}
}

// behind is the colour a cell has so far.
func (p *picture) behind(x, y int) layout.Color {
	if x >= 0 && y >= 0 && x < p.cols && y < p.rows {
		for k := range 8 {
			if d := p.dots[(4*y+k/2)*2*p.cols+2*x+k%2]; d.has {
				return d.area
			}
		}
	}
	return layout.Color{Kind: layout.RGB}
}

// same reports whether two cells look alike.
func (p *picture) same(a, b int) bool {
	if p.glyph[a] != p.glyph[b] || p.glyphFG[a] != p.glyphFG[b] {
		return false
	}
	ax, ay, bx, by := a%p.cols, a/p.cols, b%p.cols, b/p.cols
	for k := range 8 {
		if p.dots[(4*ay+k/2)*2*p.cols+2*ax+k%2] != p.dots[(4*by+k/2)*2*p.cols+2*bx+k%2] {
			return false
		}
	}
	return true
}

// differences counts, for each column or row, the cells that are unlike its neighbours': 0 is
// one that can be repeated or left out unseen.
func (p *picture) differences(columns bool) []int {
	i := boolInt(columns)
	if p.diffs[i] == nil {
		p.diffs[i] = p.compare(columns)
	}
	return p.diffs[i]
}

func (p *picture) compare(columns bool) []int {
	n, across := p.rows, p.cols
	if columns {
		n, across = p.cols, p.rows
	}
	at := func(i, j int) int {
		if columns {
			return j*p.cols + i
		}
		return i*p.cols + j
	}
	out := make([]int, n)
	for i := range n {
		for j := range across {
			if i > 0 && !p.same(at(i, j), at(i-1, j)) || i+1 < n && !p.same(at(i, j), at(i+1, j)) {
				out[i]++
			}
		}
	}
	if !columns {
		for _, t := range p.text {
			if t.y >= 0 && t.y < n {
				out[t.y] += across // a row with words is not one to leave out
			}
		}
	}
	return out
}

// seams maps want places onto the n of diff: the plainest are repeated or left out, evenly.
// The result is, for each place shown, the one of the picture it shows.
func seams(diff []int, want int) []int {
	n := len(diff)
	out := make([]int, 0, max(want, 0))
	if n == 0 || want <= 0 {
		return out
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return diff[a] - diff[b] })
	count := make([]int, n)
	for i := range count {
		count[i] = 1
	}
	if want >= n {
		// the plain ones: the least different, and those not much more so
		limit := diff[order[n/3]]
		var plain []int
		for i := range n {
			if diff[i] <= limit {
				plain = append(plain, i)
			}
		}
		extra := want - n
		for k, i := range plain {
			count[i] += (k+1)*extra/len(plain) - k*extra/len(plain)
		}
	} else {
		drop := n - want
		for level := 0; drop > 0; {
			// from the plainest up, spread over those of one level of plainness
			var same []int
			next := math.MaxInt
			for i := range n {
				switch {
				case count[i] == 0:
				case diff[i] <= level:
					same = append(same, i)
				default:
					next = min(next, diff[i])
				}
			}
			take := min(drop, (len(same)+1)/2)
			for k := range take {
				count[same[(2*k+1)*len(same)/(2*take)]] = 0
			}
			drop -= take
			if take == 0 {
				level = next
			}
		}
	}
	for i, c := range count {
		for range c {
			out = append(out, i)
		}
	}
	return out
}

// fitted is a picture at a size: which column and row of it each cell shows.
type fitted struct {
	p    *picture
	x, y []int
}

func (p *picture) fit(w, h int) fitted {
	return fitted{p, seams(p.differences(true), w), seams(p.differences(false), h)}
}

// at is the first place shown that is at or past i of the picture.
func at(m []int, i int) int {
	for k, v := range m {
		if v >= i {
			return k
		}
	}
	return len(m)
}

// rect is where a box of the drawing is shown.
func (f fitted) rect(box []float64) layout.Rect {
	if len(box) != 4 {
		return layout.Rect{}
	}
	v := f.p.view
	sx, sy := float64(f.p.cols)/v[2], float64(f.p.rows)/v[3]
	clamp := func(n float64, hi int) int {
		if !(n >= 0) {
			return 0
		}
		return int(math.Min(math.Round(n), float64(hi)))
	}
	x0, y0 := clamp((box[0]-v[0])*sx, f.p.cols), clamp((box[1]-v[1])*sy, f.p.rows)
	x1, y1 := clamp((box[0]+box[2]-v[0])*sx, f.p.cols), clamp((box[1]+box[3]-v[1])*sy, f.p.rows)
	a, b := at(f.x, x0), at(f.y, y0)
	return layout.Rect{X: a, Y: b, W: at(f.x, x1) - a, H: at(f.y, y1) - b}
}

// paint draws it with its top left corner at x0, y0.
func (f fitted) paint(cv *canvas, x0, y0 int) {
	p := f.p
	for j, sy := range f.y {
		for i, sx := range f.x {
			p.show(cv, x0+i, y0+j, sx, sy)
		}
	}
	var taken []int // the cells of the points: words keep off them
	for _, m := range p.points {
		i, j := at(f.x, m.x), at(f.y, m.y)
		if i < len(f.x) && j < len(f.y) {
			cx, cy := x0+i, y0+j
			if cx >= 0 && cy >= 0 && cx < cv.g.W && cy < cv.g.H {
				c := cv.g.At(cx, cy)
				back := c.A.BG
				if c.R == '█' {
					back = c.A.FG
				}
				cv.g.Set(cx, cy, layout.Cell{R: ' ', A: layout.Attr{BG: back}})
				cv.put(cx, cy, cx+1, m.ch, layout.Attr{FG: m.fg, BG: back})
				taken = append(taken, j*len(f.x)+i)
			}
		}
	}
	f.letter(cv, x0, y0, taken)
}

// show encodes one cell of the picture as a character.
func (p *picture) show(cv *canvas, cx, cy, x, y int) {
	if cx < 0 || cy < 0 || cx >= cv.g.W || cy >= cv.g.H {
		return
	}
	under := cv.g.At(cx, cy).A.BG
	var d [8]dot
	var ink [3]int
	var inks int
	var braille rune
	var areas [3]int
	var n int
	for k := range 8 {
		d[k] = p.dots[(4*y+k/2)*2*p.cols+2*x+k%2]
		if d[k].inked {
			braille |= brailleBits[k/2][k%2]
			ink[0], ink[1], ink[2] = ink[0]+int(d[k].ink.R), ink[1]+int(d[k].ink.G), ink[2]+int(d[k].ink.B)
			inks++
		}
		if d[k].has {
			areas[0], areas[1], areas[2] = areas[0]+int(d[k].area.R), areas[1]+int(d[k].area.G), areas[2]+int(d[k].area.B)
			n++
		}
	}
	average := func(s [3]int, n int) layout.Color {
		return layout.Color{Kind: layout.RGB, R: uint8(s[0] / n), G: uint8(s[1] / n), B: uint8(s[2] / n)}
	}
	back := under
	if n > 4 || n > 0 && under.Kind == layout.Default {
		back = average(areas, n)
	}
	switch {
	case inks > 0:
		cv.g.Set(cx, cy, layout.Cell{R: 0x2800 + braille, A: layout.Attr{FG: average(ink, inks), BG: back}})
		return
	case p.glyph[y*p.cols+x] != 0:
		cv.put(cx, cy, cx+1, p.glyph[y*p.cols+x], layout.Attr{FG: p.glyphFG[y*p.cols+x], BG: back})
		return
	case n == 0:
		return // nothing of the drawing here
	}
	// two colours to a cell: the quadrants of the two that differ most
	var q [4]layout.Color
	for k := range 4 {
		a, b := d[(k/2)*4+k%2], d[(k/2)*4+k%2+2]
		switch {
		case a.has && b.has:
			q[k] = mix(a.area, b.area, .5)
		case a.has:
			q[k] = a.area
		case b.has:
			q[k] = b.area
		default:
			q[k] = under
		}
	}
	far := func(a, b layout.Color) int {
		if a.Kind != b.Kind {
			return 1 << 20
		}
		r, g, bl := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
		return 2*r*r + 4*g*g + 3*bl*bl
	}
	first, second, best := q[0], q[0], 0
	for i := range 4 {
		for j := i + 1; j < 4; j++ {
			if v := far(q[i], q[j]); v > best {
				first, second, best = q[i], q[j], v
			}
		}
	}
	if best == 0 {
		cv.g.Set(cx, cy, layout.Cell{R: ' ', A: layout.Attr{BG: first}})
		return
	}
	if first.Kind == layout.Default {
		first, second = second, first // the terminal's own colour can only be behind
	}
	mask := 0
	for k := range 4 {
		if far(q[k], first) <= far(q[k], second) {
			mask |= 1 << k
		}
	}
	glyphs := []rune(" ▘▝▀▖▌▞▛▗▚▐▜▄▙▟█")
	cv.g.Set(cx, cy, layout.Cell{R: glyphs[mask], A: layout.Attr{FG: first, BG: second}})
}

// letter writes the drawing's words over it, where its anchor says, whole where there is room:
// kept inside the drawing and off other words.
func (f fitted) letter(cv *canvas, x0, y0 int, taken []int) {
	w, h := len(f.x), len(f.y)
	used := make([]bool, w*h)
	for _, i := range taken {
		used[i] = true
	}
	for _, t := range joined(f.p.text) {
		s := Clean(t.s)
		n := textWidth(s)
		if n == 0 || t.y < 0 || t.y >= f.p.rows || t.x >= f.p.cols || t.x+t.w <= 0 {
			continue
		}
		left, right := at(f.x, max(t.x, 0)), at(f.x, min(t.x+t.w, f.p.cols))
		x := left
		switch t.align {
		case "middle":
			x = (left + right - n) / 2
		case "end":
			x = right - n
		}
		row := at(f.y, t.y)
		if row >= h {
			continue
		}
		x = max(min(x, w-n), 0)
		free := func(row int) bool {
			if row < 0 || row >= h {
				return false
			}
			// a cell stays between two words, or they read as one
			return !slices.Contains(used[row*w+max(x-1, 0):row*w+min(x+n+1, w)], true)
		}
		if !free(row) {
			switch {
			case n < w/2 && free(row+1):
				row++
			case n < w/2 && free(row-1):
				row--
			default:
				continue // better left out than written through another
			}
		}
		fg := t.fg
		limit := min(x+n, w)
		cut := n > w-x
		col := x
		back := behindWord(cv, x0+x, x0+limit, y0+row)
		for _, r := range s {
			rw := ui.RuneWidth(r)
			if col+rw > limit {
				break
			}
			if cut && col+rw >= limit {
				r = '…'
			}
			cx, cy := x0+col, y0+row
			if cx >= 0 && cy >= 0 && cx < cv.g.W && cy < cv.g.H {
				ink := fg
				if back.Kind == layout.RGB && fg.Kind == layout.RGB {
					// words the shapes under them would swallow take a colour that reads
					if d := (299*(int(fg.R)-int(back.R)) + 587*(int(fg.G)-int(back.G)) + 114*(int(fg.B)-int(back.B))) / 1000; d > -48 && d < 48 {
						ink = inkOn(back)
					}
				}
				cv.g.Set(cx, cy, layout.Cell{R: ' ', A: layout.Attr{BG: back}})
				cv.put(cx, cy, x0+limit, r, layout.Attr{FG: ink, BG: back, Bold: true})
				for k := range rw {
					used[row*w+col+k] = true
				}
			}
			col += rw
		}
	}
}

// joined are the runs of lettering with those that carry straight on made one: a compiler cuts a
// word where the shapes under it change, and each piece placed by itself comes apart ("AL ERT").
func joined(text []lettering) []lettering {
	out := make([]lettering, 0, len(text))
next:
	for _, t := range text {
		for i := range out {
			if a := &out[i]; a.y == t.y && a.x+a.w == t.x && a.w == textWidth(Clean(a.s)) && t.w == textWidth(Clean(t.s)) && a.fg == t.fg && a.align == t.align {
				a.s, a.w = a.s+t.s, a.w+t.w
				continue next
			}
		}
		out = append(out, t)
	}
	return out
}

// behindWord is the one background a word is written on: what most of its cells have behind them,
// so that a lamp or a star under part of it does not break it up.
func behindWord(cv *canvas, from, to, y int) layout.Color {
	var best layout.Color
	seen, most := map[layout.Color]int{}, 0
	for x := max(from, 0); x < min(to, cv.g.W) && y >= 0 && y < cv.g.H; x++ {
		c := cv.g.At(x, y)
		back := c.A.BG
		if c.R == '█' {
			back = c.A.FG
		}
		if seen[back]++; seen[back] > most {
			best, most = back, seen[back]
		}
	}
	return best
}
