// SPDX-License-Identifier: GPL-3.0-or-later

package svgpix

import (
	"encoding/xml"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
)

// Limits on one document.
const (
	MaxBytes    = 2 << 20
	maxElements = 20000
	maxDepth    = 32
	maxSegments = 120000
	maxText     = 256
	maxStops    = 64
	maxGrads    = 512
	maxNumber   = 1e7
)

// Matrix is an affine transform: x' = a*x + c*y + e, y' = b*x + d*y + f, as {a b c d e f}.
type Matrix [6]float64

// Identity changes nothing.
var Identity = Matrix{1, 0, 0, 1, 0, 0}

// Mul is m after n: a point goes through n, then m.
func (m Matrix) Mul(n Matrix) Matrix {
	return Matrix{m[0]*n[0] + m[2]*n[1], m[1]*n[0] + m[3]*n[1], m[0]*n[2] + m[2]*n[3], m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4], m[1]*n[4] + m[3]*n[5] + m[5]}
}

// Apply moves a point.
func (m Matrix) Apply(x, y float64) Point {
	return Point{m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5]}
}

func (m Matrix) scale() float64 { return math.Sqrt(math.Abs(m[0]*m[3] - m[1]*m[2])) }

const (
	paintInherit = iota
	paintNone
	paintColour
	paintRef
)

type paint struct {
	kind  uint8
	c     RGB
	alpha float64
	ref   string
}

// props are an element's own presentation attributes; a negative number is "not said".
type props struct {
	fill, stroke                                     paint
	fillOpacity, strokeOpacity, opacity, strokeWidth float64
	fontSize                                         float64
	evenOdd, roundCap, roundJoin                     int8 // 0 unsaid, 1 yes, -1 no
	anchor                                           string
	bold                                             int8
	hidden                                           bool
}

type segment struct {
	op byte // M, L, C, Z
	p  [6]float64
}

type element struct {
	props
	transform *Matrix
	path      []segment
	kids      []*element
	pos       bool // the group a caller places (mudart's data-mudart="pos")
	text      *textRun
	img       *imageEl
}

// imageEl is a raster <image>: its box in the document's units and what it names. The bytes are
// read by the caller (Options.Image); the document itself never reads a file.
type imageEl struct {
	x, y, w, h float64
	href       string
}

type textRun struct {
	x, y float64
	s    string
}

type stop struct {
	at, alpha float64
	c         RGB
}

type gradient struct {
	radial, user bool
	v            [4]float64 // x1 y1 x2 y2, or cx cy r
	m            Matrix
	stops        []stop
	href         string
}

// Doc is a parsed document.
type Doc struct {
	ViewBox [4]float64
	root    *element
	grads   map[string]*gradient
}

var errLimit = errors.New("svgpix: the drawing is too large")

// maxImages bounds the raster pictures one document may name.
const maxImages = 64

// Parse reads a document. Unknown elements and attributes are left out.
func Parse(src string) (*Doc, error) {
	if len(src) > MaxBytes {
		return nil, errLimit
	}
	d := &Doc{grads: map[string]*gradient{}}
	dec := xml.NewDecoder(strings.NewReader(src))
	var stack []*element
	var grad *gradient
	var text *element
	elements, segments, skip := 0, 0, 0
	images := 0
	for {
		t, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch x := t.(type) {
		case xml.StartElement:
			elements++
			if elements > maxElements || len(stack)+skip > maxDepth {
				return nil, errLimit
			}
			if skip > 0 {
				skip++
				continue
			}
			a := attributes(x.Attr)
			name := x.Name.Local
			if d.root == nil {
				if name != "svg" {
					return nil, errors.New("svgpix: not svg")
				}
				d.root = &element{props: presentation(a)}
				if v := floats(a["viewBox"], 4); len(v) == 4 && v[2] > 0 && v[3] > 0 {
					d.ViewBox = [4]float64(v)
				}
				stack = append(stack, d.root)
				continue
			}
			if len(stack) == 0 {
				return nil, errors.New("svgpix: content after the drawing")
			}
			switch name {
			case "linearGradient", "radialGradient":
				grad = newGradient(name == "radialGradient", a)
				if id := a["id"]; id != "" && len(d.grads) < maxGrads {
					d.grads[id] = grad
				}
				stack = append(stack, &element{})
				continue
			case "stop":
				if grad != nil && len(grad.stops) < maxStops {
					grad.stops = append(grad.stops, readStop(a))
				}
				stack = append(stack, &element{})
				continue
			case "defs":
				stack = append(stack, &element{})
				continue
			case "tspan":
				if text != nil {
					stack = append(stack, &element{})
					continue
				}
				skip = 1
				continue
			case "g", "a", "svg", "path", "rect", "circle", "ellipse", "line", "polyline", "polygon", "text", "image":
			default:
				skip = 1 // scripts, styles, foreign content: not drawn
				continue
			}
			e := &element{props: presentation(a), pos: a["data-mudart"] == "pos"}
			if s := a["transform"]; s != "" {
				m := transform(s)
				e.transform = &m
			}
			num := func(k string) float64 { return number(a[k], 0) }
			switch name {
			case "path":
				e.path = pathData(a["d"], maxSegments-segments)
			case "rect":
				e.path = rect(num("x"), num("y"), num("width"), num("height"), number(a["rx"], -1), number(a["ry"], -1))
			case "circle":
				e.path = ellipse(num("cx"), num("cy"), num("r"), num("r"))
			case "ellipse":
				e.path = ellipse(num("cx"), num("cy"), num("rx"), num("ry"))
			case "line":
				e.path = []segment{{op: 'M', p: [6]float64{num("x1"), num("y1")}}, {op: 'L', p: [6]float64{num("x2"), num("y2")}}}
				e.fill = paint{kind: paintNone}
			case "polyline", "polygon":
				v := floats(a["points"], 2*(maxSegments-segments))
				for i := 0; i+1 < len(v); i += 2 {
					op := byte('L')
					if i == 0 {
						op = 'M'
					}
					e.path = append(e.path, segment{op: op, p: [6]float64{v[i], v[i+1]}})
				}
				if name == "polygon" && len(e.path) > 0 {
					e.path = append(e.path, segment{op: 'Z'})
				}
			case "text":
				e.text = &textRun{x: num("x"), y: num("y")}
				text = e
			case "image":
				if images < maxImages {
					images++
					e.img = &imageEl{x: num("x"), y: num("y"), w: num("width"), h: num("height"), href: a["href"]}
				}
			}
			if segments += len(e.path); segments > maxSegments {
				return nil, errLimit
			}
			p := stack[len(stack)-1]
			p.kids = append(p.kids, e)
			stack = append(stack, e)
		case xml.EndElement:
			if skip > 0 {
				skip--
				continue
			}
			if len(stack) > 0 {
				switch x.Name.Local {
				case "linearGradient", "radialGradient":
					grad = nil
				case "text":
					text = nil
				}
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if text != nil && skip == 0 && len(text.text.s) < maxText*4 {
				text.text.s += string(x[:min(len(x), maxText*4)])
			}
		}
	}
	if d.root == nil {
		return nil, errors.New("svgpix: not svg")
	}
	return d, nil
}

func attributes(list []xml.Attr) map[string]string {
	a := make(map[string]string, len(list))
	for _, x := range list {
		k := x.Name.Local
		if x.Name.Space != "" && k != "href" {
			continue
		}
		a[k] = x.Value
	}
	// style="a: b" says the same as the attributes, and wins
	if s := a["style"]; s != "" && len(s) < 4096 {
		for part := range strings.SplitSeq(s, ";") {
			if k, v, ok := strings.Cut(part, ":"); ok {
				a[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	}
	return a
}

func number(s string, def float64) float64 {
	s = strings.TrimSuffix(strings.TrimSpace(s), "px")
	if s == "" {
		return def
	}
	pct := strings.HasSuffix(s, "%")
	f, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
	if err != nil || f != f {
		return def
	}
	if pct {
		f /= 100
	}
	return math.Max(-maxNumber, math.Min(f, maxNumber))
}

// floats reads a list of numbers separated by spaces and commas, at most limit of them.
func floats(s string, limit int) []float64 {
	l := lexer{s: s}
	var out []float64
	for len(out) < limit {
		v, ok := l.number()
		if !ok {
			break
		}
		out = append(out, v)
	}
	return out
}

func unit(v float64) float64 { return math.Max(0, math.Min(v, 1)) }

func presentation(a map[string]string) props {
	p := props{fill: readPaint(a["fill"]), stroke: readPaint(a["stroke"]), fillOpacity: -1, strokeOpacity: -1, opacity: -1,
		strokeWidth: -1, fontSize: -1, anchor: a["text-anchor"]}
	opt := func(k string, into *float64) {
		if v := number(a[k], math.NaN()); !math.IsNaN(v) {
			*into = math.Max(v, 0)
		}
	}
	opt("fill-opacity", &p.fillOpacity)
	opt("stroke-opacity", &p.strokeOpacity)
	opt("opacity", &p.opacity)
	opt("stroke-width", &p.strokeWidth)
	opt("font-size", &p.fontSize)
	flag := func(k, yes string, into *int8) {
		switch a[k] {
		case "":
		case yes:
			*into = 1
		default:
			*into = -1
		}
	}
	flag("fill-rule", "evenodd", &p.evenOdd)
	flag("stroke-linecap", "round", &p.roundCap)
	flag("stroke-linejoin", "round", &p.roundJoin)
	switch w := a["font-weight"]; {
	case w == "":
	case w == "bold", w >= "600" && w <= "999":
		p.bold = 1
	default:
		p.bold = -1
	}
	p.hidden = a["display"] == "none" || a["visibility"] == "hidden"
	return p
}

var named = map[string]RGB{"black": {}, "white": {255, 255, 255}, "red": {255, 0, 0}, "green": {0, 128, 0},
	"blue": {0, 0, 255}, "yellow": {255, 255, 0}, "gray": {128, 128, 128}, "grey": {128, 128, 128},
	"orange": {255, 165, 0}, "cyan": {0, 255, 255}, "magenta": {255, 0, 255}, "silver": {192, 192, 192}}

// Colour reads a colour: #rgb, #rgba, #rrggbb, #rrggbbaa, rgb(), rgba() or a common name.
func Colour(s string) (RGB, float64, bool) {
	s = strings.TrimSpace(s)
	if len(s) == 0 || len(s) > 64 {
		return RGB{}, 0, false
	}
	if s[0] == '#' {
		h := s[1:]
		if len(h) == 3 || len(h) == 4 {
			long := make([]byte, 0, 8)
			for i := range len(h) {
				long = append(long, h[i], h[i])
			}
			h = string(long)
		}
		if len(h) != 6 && len(h) != 8 {
			return RGB{}, 0, false
		}
		n, err := strconv.ParseUint(h, 16, 32)
		if err != nil {
			return RGB{}, 0, false
		}
		a := 1.0
		if len(h) == 8 {
			a, n = float64(n&0xff)/255, n>>8
		}
		return RGB{uint8(n >> 16), uint8(n >> 8), uint8(n)}, a, true
	}
	if rest, ok := strings.CutPrefix(s, "rgb"); ok {
		rest = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(rest, "a"), "("), ")")
		v := floats(rest, 4)
		if len(v) < 3 {
			return RGB{}, 0, false
		}
		c := func(f float64) uint8 { return uint8(math.Max(0, math.Min(f, 255))) }
		a := 1.0
		if len(v) == 4 {
			a = unit(v[3])
		}
		return RGB{c(v[0]), c(v[1]), c(v[2])}, a, true
	}
	c, ok := named[strings.ToLower(s)]
	return c, 1, ok
}

func readPaint(s string) paint {
	s = strings.TrimSpace(s)
	switch {
	case s == "" || s == "inherit":
		return paint{}
	case s == "none" || s == "transparent":
		return paint{kind: paintNone}
	case strings.HasPrefix(s, "url("):
		// only a reference inside this document
		ref := strings.Trim(strings.TrimPrefix(strings.SplitN(s, ")", 2)[0], "url("), `"' `)
		if id, ok := strings.CutPrefix(ref, "#"); ok {
			return paint{kind: paintRef, ref: id, alpha: 1}
		}
		return paint{kind: paintNone}
	}
	if c, a, ok := Colour(s); ok {
		return paint{kind: paintColour, c: c, alpha: a}
	}
	return paint{kind: paintNone}
}

func newGradient(radial bool, a map[string]string) *gradient {
	g := &gradient{radial: radial, user: a["gradientUnits"] == "userSpaceOnUse", m: Identity}
	if radial {
		g.v = [4]float64{number(a["cx"], 0.5), number(a["cy"], 0.5), number(a["r"], 0.5), 0}
	} else {
		g.v = [4]float64{number(a["x1"], 0), number(a["y1"], 0), number(a["x2"], 1), number(a["y2"], 0)}
	}
	if s := a["gradientTransform"]; s != "" {
		g.m = transform(s)
	}
	g.href, _ = strings.CutPrefix(a["href"], "#")
	return g
}

func readStop(a map[string]string) stop {
	s := stop{at: unit(number(a["offset"], 0)), alpha: 1}
	if c, al, ok := Colour(a["stop-color"]); ok {
		s.c, s.alpha = c, al
	}
	s.alpha *= unit(number(a["stop-opacity"], 1))
	return s
}

// transform reads a transform list.
func transform(s string) Matrix {
	m := Identity
	if len(s) > 2048 {
		return m
	}
	for range 16 {
		name, rest, ok := strings.Cut(s, "(")
		if !ok {
			break
		}
		args, after, ok := strings.Cut(rest, ")")
		if !ok {
			break
		}
		s = after
		v := floats(args, 6)
		if len(v) == 0 {
			continue
		}
		at := func(i int, def float64) float64 {
			if i < len(v) {
				return v[i]
			}
			return def
		}
		switch strings.Trim(name, " ,\t\r\n") {
		case "matrix":
			if len(v) == 6 {
				m = m.Mul(Matrix(v))
			}
		case "translate":
			m = m.Mul(Matrix{1, 0, 0, 1, v[0], at(1, 0)})
		case "scale":
			m = m.Mul(Matrix{v[0], 0, 0, at(1, v[0]), 0, 0})
		case "rotate":
			sin, cos := math.Sincos(v[0] * math.Pi / 180)
			cx, cy := at(1, 0), at(2, 0)
			m = m.Mul(Matrix{1, 0, 0, 1, cx, cy}).Mul(Matrix{cos, sin, -sin, cos, 0, 0}).Mul(Matrix{1, 0, 0, 1, -cx, -cy})
		case "skewX":
			m = m.Mul(Matrix{1, 0, math.Tan(v[0] * math.Pi / 180), 1, 0, 0})
		case "skewY":
			m = m.Mul(Matrix{1, math.Tan(v[0] * math.Pi / 180), 0, 1, 0, 0})
		}
	}
	return m
}
