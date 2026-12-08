// SPDX-License-Identifier: GPL-3.0-or-later

package svgpix

import (
	"math"
	"strconv"
)

type lexer struct {
	s string
	i int
}

func (l *lexer) space() {
	for l.i < len(l.s) {
		switch l.s[l.i] {
		case ' ', ',', '\t', '\r', '\n':
			l.i++
		default:
			return
		}
	}
}

func digit(c byte) bool { return c >= '0' && c <= '9' }

func (l *lexer) number() (float64, bool) {
	l.space()
	start := l.i
	if l.i < len(l.s) && (l.s[l.i] == '-' || l.s[l.i] == '+') {
		l.i++
	}
	digits := 0
	for l.i < len(l.s) && digit(l.s[l.i]) {
		l.i, digits = l.i+1, digits+1
	}
	if l.i < len(l.s) && l.s[l.i] == '.' {
		l.i++
		for l.i < len(l.s) && digit(l.s[l.i]) {
			l.i, digits = l.i+1, digits+1
		}
	}
	if digits == 0 {
		l.i = start
		return 0, false
	}
	if l.i+1 < len(l.s) && (l.s[l.i] == 'e' || l.s[l.i] == 'E') {
		j := l.i + 1
		if l.s[j] == '-' || l.s[j] == '+' {
			j++
		}
		if j < len(l.s) && digit(l.s[j]) {
			for j < len(l.s) && digit(l.s[j]) {
				j++
			}
			l.i = j
		}
	}
	f, err := strconv.ParseFloat(l.s[start:l.i], 64)
	if err != nil && !math.IsInf(f, 0) {
		return 0, false
	}
	return math.Max(-maxNumber, math.Min(f, maxNumber)), true
}

// flag reads an arc's one-digit flag, which may be written against what follows.
func (l *lexer) flag() (float64, bool) {
	l.space()
	if l.i < len(l.s) && (l.s[l.i] == '0' || l.s[l.i] == '1') {
		l.i++
		return float64(l.s[l.i-1] - '0'), true
	}
	return 0, false
}

// pathData turns path data into moves, lines, cubic curves and closes; at most limit of them.
func pathData(d string, limit int) []segment {
	l := lexer{s: d}
	var out []segment
	var cx, cy, sx, sy float64 // the point, the start of the part
	var qx, qy float64         // the last control point, for S and T
	var cmd, last byte
	add := func(op byte, p ...float64) {
		s := segment{op: op}
		for i, v := range p {
			s.p[i] = math.Max(-maxNumber, math.Min(v, maxNumber))
		}
		out = append(out, s)
	}
	quad := func(x1, y1, x, y float64) {
		add('C', cx+2*(x1-cx)/3, cy+2*(y1-cy)/3, x+2*(x1-x)/3, y+2*(y1-y)/3, x, y)
		qx, qy, cx, cy = x1, y1, x, y
	}
	for len(out) < limit {
		l.space()
		if l.i >= len(l.s) {
			break
		}
		if c := l.s[l.i]; c >= 'A' && c <= 'Z' && c != 'E' || c >= 'a' && c <= 'z' && c != 'e' {
			cmd = c
			l.i++
		} else if cmd == 0 || cmd == 'Z' || cmd == 'z' {
			break
		}
		up := cmd &^ 0x20
		rel := cmd >= 'a'
		var v [7]float64
		n := map[byte]int{'M': 2, 'L': 2, 'H': 1, 'V': 1, 'C': 6, 'S': 4, 'Q': 4, 'T': 2, 'A': 7, 'Z': 0}
		need, known := n[up]
		if !known {
			break
		}
		for i := range need {
			var ok bool
			if up == 'A' && (i == 3 || i == 4) {
				v[i], ok = l.flag()
			} else {
				v[i], ok = l.number()
			}
			if !ok {
				return out
			}
		}
		ox, oy := 0.0, 0.0
		if rel {
			ox, oy = cx, cy
		}
		if len(out) == 0 && up != 'M' {
			break
		}
		switch up {
		case 'M':
			cx, cy = v[0]+ox, v[1]+oy
			sx, sy = cx, cy
			add('M', cx, cy)
			cmd = 'L' | cmd&0x20 // more pairs are lines
		case 'L':
			cx, cy = v[0]+ox, v[1]+oy
			add('L', cx, cy)
		case 'H':
			cx = v[0] + ox
			add('L', cx, cy)
		case 'V':
			cy = v[0] + oy
			add('L', cx, cy)
		case 'C':
			qx, qy = v[2]+ox, v[3]+oy
			x, y := v[4]+ox, v[5]+oy
			add('C', v[0]+ox, v[1]+oy, qx, qy, x, y)
			cx, cy = x, y
		case 'S':
			x1, y1 := cx, cy
			if last == 'C' || last == 'S' {
				x1, y1 = 2*cx-qx, 2*cy-qy
			}
			qx, qy = v[0]+ox, v[1]+oy
			x, y := v[2]+ox, v[3]+oy
			add('C', x1, y1, qx, qy, x, y)
			cx, cy = x, y
		case 'Q':
			quad(v[0]+ox, v[1]+oy, v[2]+ox, v[3]+oy)
		case 'T':
			x1, y1 := cx, cy
			if last == 'Q' || last == 'T' {
				x1, y1 = 2*cx-qx, 2*cy-qy
			}
			quad(x1, y1, v[0]+ox, v[1]+oy)
		case 'A':
			x, y := v[5]+ox, v[6]+oy
			arc(add, cx, cy, v[0], v[1], v[2], v[3] != 0, v[4] != 0, x, y)
			cx, cy = x, y
		case 'Z':
			add('Z')
			cx, cy = sx, sy
		}
		last = up
	}
	return out
}

// arc writes an elliptical arc as cubic curves (SVG 1.1, appendix F.6).
func arc(add func(byte, ...float64), x1, y1, rx, ry, rot float64, large, sweep bool, x2, y2 float64) {
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 || x1 == x2 && y1 == y2 {
		add('L', x2, y2)
		return
	}
	sin, cos := math.Sincos(rot * math.Pi / 180)
	dx, dy := (x1-x2)/2, (y1-y2)/2
	px, py := cos*dx+sin*dy, -sin*dx+cos*dy
	if s := px*px/(rx*rx) + py*py/(ry*ry); s > 1 {
		rx, ry = rx*math.Sqrt(s), ry*math.Sqrt(s)
	}
	num := rx*rx*ry*ry - rx*rx*py*py - ry*ry*px*px
	den := rx*rx*py*py + ry*ry*px*px
	k := 0.0
	if den > 0 && num > 0 {
		k = math.Sqrt(num / den)
	}
	if large == sweep {
		k = -k
	}
	ex, ey := k*rx*py/ry, -k*ry*px/rx
	mx, my := cos*ex-sin*ey+(x1+x2)/2, sin*ex+cos*ey+(y1+y2)/2
	a0 := math.Atan2((py-ey)/ry, (px-ex)/rx)
	a1 := math.Atan2((-py-ey)/ry, (-px-ex)/rx)
	d := a1 - a0
	if sweep && d < 0 {
		d += 2 * math.Pi
	} else if !sweep && d > 0 {
		d -= 2 * math.Pi
	}
	if d != d {
		add('L', x2, y2)
		return
	}
	n := max(min(int(math.Ceil(math.Abs(d)/(math.Pi/2))), 4), 1)
	step := d / float64(n)
	t := 4.0 / 3 * math.Tan(step/4)
	for i := range n {
		s0, c0 := math.Sincos(a0 + step*float64(i))
		s1, c1 := math.Sincos(a0 + step*float64(i+1))
		at := func(u, v float64) (float64, float64) { return mx + cos*rx*u - sin*ry*v, my + sin*rx*u + cos*ry*v }
		ax, ay := at(c0-t*s0, s0+t*c0)
		bx, by := at(c1+t*s1, s1-t*c1)
		x, y := at(c1, s1)
		if i == n-1 {
			x, y = x2, y2
		}
		add('C', ax, ay, bx, by, x, y)
	}
}

const kappa = 0.5522847498

func ellipse(cx, cy, rx, ry float64) []segment {
	if !(rx > 0) || !(ry > 0) {
		return nil
	}
	kx, ky := rx*kappa, ry*kappa
	c := func(a, b, c, d, e, f float64) segment { return segment{op: 'C', p: [6]float64{a, b, c, d, e, f}} }
	return []segment{{op: 'M', p: [6]float64{cx + rx, cy}},
		c(cx+rx, cy+ky, cx+kx, cy+ry, cx, cy+ry), c(cx-kx, cy+ry, cx-rx, cy+ky, cx-rx, cy),
		c(cx-rx, cy-ky, cx-kx, cy-ry, cx, cy-ry), c(cx+kx, cy-ry, cx+rx, cy-ky, cx+rx, cy), {op: 'Z'}}
}

func rect(x, y, w, h, rx, ry float64) []segment {
	if !(w > 0) || !(h > 0) {
		return nil
	}
	if rx < 0 {
		rx = ry
	}
	if ry < 0 {
		ry = rx
	}
	rx, ry = math.Max(0, math.Min(rx, w/2)), math.Max(0, math.Min(ry, h/2))
	s := func(op byte, p ...float64) segment {
		out := segment{op: op}
		copy(out.p[:], p)
		return out
	}
	if rx == 0 || ry == 0 {
		return []segment{s('M', x, y), s('L', x+w, y), s('L', x+w, y+h), s('L', x, y+h), s('Z')}
	}
	kx, ky := rx*(1-kappa), ry*(1-kappa)
	return []segment{s('M', x+rx, y), s('L', x+w-rx, y), s('C', x+w-kx, y, x+w, y+ky, x+w, y+ry),
		s('L', x+w, y+h-ry), s('C', x+w, y+h-ky, x+w-kx, y+h, x+w-rx, y+h),
		s('L', x+rx, y+h), s('C', x+kx, y+h, x, y+h-ky, x, y+h-ry),
		s('L', x, y+ry), s('C', x, y+ky, x+kx, y, x+rx, y), s('Z')}
}

// RoundRect is a rectangle with rounded corners as one closed polygon.
func RoundRect(x, y, w, h, r float64) []Point {
	return flatten(rect(x, y, w, h, r, r), Identity).first()
}

type outline struct {
	parts  [][]Point
	closed []bool
}

func (o outline) first() []Point {
	if len(o.parts) == 0 {
		return nil
	}
	return o.parts[0]
}

// flatten turns segments into polylines in pixels.
func flatten(path []segment, m Matrix) outline {
	var o outline
	var cur []Point
	var at, start Point
	end := func(closed bool) {
		if len(cur) > 1 {
			o.parts, o.closed = append(o.parts, cur), append(o.closed, closed)
		}
		cur = nil
	}
	points := 0
	for _, s := range path {
		if points > 4*maxSegments {
			break
		}
		switch s.op {
		case 'M':
			end(false)
			at = m.Apply(s.p[0], s.p[1])
			start, cur = at, []Point{at}
		case 'L':
			if cur == nil {
				cur = []Point{at}
			}
			at = m.Apply(s.p[0], s.p[1])
			cur = append(cur, at)
			points++
		case 'C':
			if cur == nil {
				cur = []Point{at}
			}
			a, b, c := m.Apply(s.p[0], s.p[1]), m.Apply(s.p[2], s.p[3]), m.Apply(s.p[4], s.p[5])
			length := math.Hypot(a.X-at.X, a.Y-at.Y) + math.Hypot(b.X-a.X, b.Y-a.Y) + math.Hypot(c.X-b.X, c.Y-b.Y)
			n := 1
			if length == length {
				n = max(min(int(math.Sqrt(length))+1, 48), 1)
			}
			for i := 1; i <= n; i++ {
				t := float64(i) / float64(n)
				u := 1 - t
				k0, k1, k2, k3 := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
				cur = append(cur, Point{k0*at.X + k1*a.X + k2*b.X + k3*c.X, k0*at.Y + k1*a.Y + k2*b.Y + k3*c.Y})
			}
			points += n
			at = c
		case 'Z':
			end(true)
			at = start
		}
	}
	end(false)
	return o
}
