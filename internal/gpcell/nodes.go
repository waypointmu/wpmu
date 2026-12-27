// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

// Widgets and containers of a resolved screen, in cells. Layout units (SPEC.3 3.2.2): size, gap
// and pad are eighths of a cell across and sixteenths down; a "c" suffix means whole cells.

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/wpmu/internal/layout"
)

const (
	maxDepth   = 24
	maxListNat = 10 // rows a list asks for
	// minColumn is the narrowest a column of an hbox may be before they are stacked.
	minColumn = 20
)

// style is the look of what is being drawn, from a screen's tokens.
type style struct {
	base, accent, dim, warn layout.Attr
	tokens                  map[string]string
	onArt                   bool // drawn over a screen's drawing
	// rich: 256 colours or more and UTF-8. Panels, headers, buttons and bars are then coloured
	// by the palette below, the package's tokens or the client's own.
	rich                                       bool
	panel, ink, mark, rule, ok, caution, alarm layout.Color
}

func (r *renderer) style(tokens map[string]string) style {
	s := style{dim: layout.Attr{Dim: true}, accent: layout.Attr{Bold: true}, warn: layout.Attr{Bold: true}, tokens: tokens}
	if r.o.Depth <= layout.DepthMono {
		return s
	}
	if r.o.Depth >= layout.Depth256 && !r.o.ASCII {
		s.rich = true
		token := func(name, def string) layout.Color {
			if c, ok := colour(tokens["color."+name]); ok {
				return c
			}
			c, _ := colour(def)
			return c
		}
		s.panel = token("panel", "#171c26")
		s.ink = token("text", "#dfe6ee")
		s.mark = token("accent", "#7fb6ea")
		s.rule = token("lilac", gplus.Text(nz(tokens["color.accent2"], "#5c7391")))
		s.ok = token("ok", "#6fcf97")
		s.caution = token("warn", "#e8c15a")
		s.alarm = token("alert", "#ff5d52")
	}
	if c, ok := colour(tokens["color.text"]); ok {
		s.base.FG = c
		s.accent.FG = c
	}
	// the package's background only where its text colour comes with it
	if c, ok := colour(tokens["color.bg"]); ok && s.base.FG.Kind != layout.Default && r.o.Depth >= layout.Depth256 {
		s.base.BG = c
		s.accent.BG, s.dim.BG, s.warn.BG = c, c, c
	}
	if c, ok := colour(tokens["color.accent"]); ok {
		s.accent.FG = c
	}
	if c, ok := colour(tokens["color.dim"]); ok {
		s.dim.FG, s.dim.Dim = c, false
	}
	s.warn.FG = layout.Color{Kind: layout.ANSI, N: 11}
	if c, ok := colour(tokens["color.alert"]); ok {
		s.warn.FG = c
	}
	return s
}

// toned is a node's own colour, when it asks for one.
func (r *renderer) toned(n *gplus.Node, s style, a layout.Attr) layout.Attr {
	if r.o.Depth <= layout.DepthMono {
		return a
	}
	for _, k := range []string{"color", "fill", "tone"} {
		v, _ := n.Props[k].(string)
		if v == "" {
			continue
		}
		if k == "tone" {
			if t, ok := colour(s.tokens["color."+v]); ok {
				a.FG = t
				return a
			}
		}
		if c, ok := colour(v); ok {
			a.FG = c
			return a
		}
	}
	return a
}

// panelled is the style inside a widget: on its panel, in the palette's text colour.
func panelled(s style) style {
	if !s.rich {
		return s
	}
	s.base = layout.Attr{FG: s.ink, BG: s.panel}
	s.accent = layout.Attr{FG: s.mark, BG: s.panel, Bold: true}
	s.dim = layout.Attr{FG: mix(s.ink, s.panel, 0.45), BG: s.panel}
	s.warn = layout.Attr{FG: s.alarm, BG: s.panel, Bold: true}
	return s
}

// inkOn is a text colour that reads on c.
func inkOn(c layout.Color) layout.Color {
	if 299*int(c.R)+587*int(c.G)+114*int(c.B) > 110000 {
		return layout.Color{Kind: layout.RGB, R: 8, G: 10, B: 14}
	}
	return layout.Color{Kind: layout.RGB, R: 245, G: 247, B: 250}
}

// chosen is the colour a node asks for itself.
func chosen(n *gplus.Node, s style) (layout.Color, bool) {
	if t := propText(n, "tone"); t != "" {
		if c, ok := colour(s.tokens["color."+t]); ok {
			return c, true
		}
		switch t {
		case "ok":
			return s.ok, true
		case "warn":
			return s.caution, true
		case "alert":
			return s.alarm, true
		case "accent":
			return s.mark, true
		}
	}
	for _, k := range []string{"color", "fill"} {
		if c, ok := colour(propText(n, k)); ok && c.Kind == layout.RGB {
			return c, true
		}
	}
	return layout.Color{}, false
}

// pill is a filled button: half blocks round its ends, so that neighbours stand apart.
func pill(cv *canvas, at layout.Rect, label string, fill layout.Color, bold bool) {
	if at.W < 3 {
		cv.text(at.X, at.Y, at.W, label, layout.Attr{FG: inkOn(fill), BG: fill})
		return
	}
	// the halves outside the ends keep the colour of what the button lies on
	under := func(x, y int) layout.Color {
		if x < 0 || y < 0 || x >= cv.g.W || y >= cv.g.H {
			return layout.Color{}
		}
		return cv.g.At(x, y).A.BG
	}
	for y := at.Y; y < at.Y+at.H; y++ {
		cv.put(at.X, y, at.X+1, '▐', layout.Attr{FG: fill, BG: under(at.X, y)})
		cv.fill(layout.Rect{X: at.X + 1, Y: y, W: at.W - 2, H: 1}, ' ', layout.Attr{BG: fill})
		cv.put(at.X+at.W-1, y, at.X+at.W, '▌', layout.Attr{FG: fill, BG: under(at.X+at.W-1, y)})
	}
	n := min(textWidth(Clean(label)), at.W-2)
	cv.text(at.X+(at.W-n)/2, at.Y+at.H/2, n, label, layout.Attr{FG: inkOn(fill), BG: fill, Bold: bold})
}

// ctx is where a node is drawn.
type ctx struct {
	s      style
	pkg    string
	reason string // the unavailability already said around this node
	scope  string // prefix of control ids
	// textH, when positive, is the least a textport node takes in the flow, textW its least
	// width; text receives where it went (place.go).
	textH, textW int
	text         *layout.Rect
	across       bool // a column of a row: its size is its width, not its height
	scrolled     bool // inside a part that already scrolls
	raised       bool // the text is raised: the other parts keep their floors
	minCol       int  // the narrowest column of a row; 0: minColumn
	painted      bool // by the pixel painter: drawings are painted to the size of their room
	flat         bool // painted, a screen with no drawing of its own
	compact      bool // rows of buttons take one row, whatever size they ask for
	fill         bool // in a widget: a drawing takes spare height, up to its own proportions
	depth        int
}

func propText(n *gplus.Node, name string) string { return gplus.Text(n.Props[name]) }

func propNum(n *gplus.Node, name string, def float64) float64 {
	if v, ok := n.Props[name].(float64); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
		return v
	}
	return def
}

// cells reads a size, gap or pad: per is the units of one cell (8 across, 16 down). -1: none.
func cells(n *gplus.Node, name string, per int) int {
	s := strings.TrimSpace(propText(n, name))
	if s == "" {
		return -1
	}
	whole := strings.HasSuffix(s, "c")
	f, err := strconv.ParseFloat(strings.TrimSuffix(s, "c"), 64)
	if err != nil || !(f >= 0) {
		return -1
	}
	if !whole {
		f /= float64(per)
		if name == "size" && f > 0 {
			f = math.Max(f, 1)
		}
	}
	return int(math.Round(math.Min(f, 1000)))
}

func weight(n *gplus.Node) float64 { return math.Max(0, math.Min(propNum(n, "weight", 0), 1000)) }

// grows reports whether a node takes spare height by nature.
func grows(n *gplus.Node) bool {
	switch n.Widget {
	case "list", "table", "log":
		return true
	case "vbox", "stack":
		return slices.ContainsFunc(n.Children, func(k *gplus.Node) bool { return weight(k) > 0 || grows(k) })
	case "hbox", "grid":
		// the weights of a row's columns are widths: they ask for no height
		return slices.ContainsFunc(n.Children, grows)
	case "slot":
		return n.Slot != nil
	}
	return false
}

func flow(kids []*gplus.Node) bool {
	return len(kids) > 0 && !slices.ContainsFunc(kids, func(k *gplus.Node) bool { return k.Widget != "button" && k.Widget != "toggle" })
}

// columns are the widths of an hbox's children; nil when they are to be stacked.
func columns(n *gplus.Node, w, narrowest int) []int {
	kids := n.Children
	if len(kids) == 0 {
		return nil
	}
	gap := max(cells(n, "gap", 8), 1)
	out := make([]int, len(kids))
	rest := w - gap*(len(kids)-1)
	total, free := 0.0, 0
	for i, k := range kids {
		if f := cells(k, "size", 8); f >= 0 {
			out[i] = min(f, max(rest, 0))
			rest -= out[i]
			continue
		}
		out[i] = -1
		total += max(weight(k), 0.0001) * boolf(weight(k) > 0)
		if weight(k) == 0 {
			total++
		}
		free++
	}
	if free > 0 && (rest < free*cmp.Or(narrowest, minColumn) && len(kids) > 1 && !allShort(kids)) {
		return nil
	}
	left := rest
	for i, k := range kids {
		if out[i] >= 0 {
			continue
		}
		wt := weight(k)
		if wt == 0 {
			wt = 1
		}
		out[i] = max(int(float64(rest)*wt/total), 1)
		if free--; free == 0 {
			out[i] = max(left, 1)
		}
		left -= out[i]
	}
	return out
}

func boolf(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// allShort: columns of labels and buttons may be narrow.
func allShort(kids []*gplus.Node) bool {
	return !slices.ContainsFunc(kids, func(k *gplus.Node) bool {
		return k.Widget != "button" && k.Widget != "toggle" && k.Widget != "label"
	})
}

func buttonText(n *gplus.Node) string {
	t := propText(n, "text")
	if t == "" {
		t = n.Name
	}
	if n.Widget == "toggle" {
		mark := " "
		if on, _ := n.Props["value"].(bool); on {
			mark = "x"
		}
		return "[" + mark + "] " + t
	}
	return "[ " + t + " ]"
}

// flowRows places buttons left to right, wrapping.
func flowRows(kids []*gplus.Node, w int) (at []layout.Rect, rows int) {
	x, y := 0, 0
	for _, k := range kids {
		s := buttonText(k)
		if k.Unavailable != "" {
			s += " (" + k.Unavailable + ")"
		}
		n := min(textWidth(Clean(s)), w)
		if x > 0 && x+n > w {
			x, y = 0, y+1
		}
		at = append(at, layout.Rect{X: x, Y: y, W: n, H: 1})
		x += n + 1
	}
	return at, y + 1
}

// say reports whether this node has to give a reason of its own.
func say(n *gplus.Node, c ctx) bool { return n.Unavailable != "" && n.Unavailable != c.reason }

// measure is the height a node asks for at width w, and the least it can do with.
func (r *renderer) measure(n *gplus.Node, w int, c ctx) (nat, least int) {
	if n == nil || c.depth > maxDepth {
		return 0, 0
	}
	key := keyOfMeasure(n, w, c, false)
	if m, ok := r.measures[key]; ok {
		return m.nat, m.least
	}
	if r.spent() {
		return 1, 1
	}
	nat, least = r.measureNode(n, w, c)
	r.remember(key, measured{nat, least})
	return nat, least
}

func (r *renderer) measureNode(n *gplus.Node, w int, c ctx) (nat, least int) {
	c.depth++
	title := 0
	if propText(n, "title") != "" {
		title = 1
	}
	fixed := cells(n, "size", 16)
	if c.across {
		fixed = -1
	}
	if c.compact && fixed > 1 && n.Widget == "hbox" && flow2(n) {
		fixed = 1
	}
	c.across = false
	n = r.boxed(n, w, c)
	switch n.Widget {
	case "textport":
		if c.textH <= 0 {
			return 0, 0
		}
		return max(c.textH, fixed), c.textH
	case "vbox", "slot":
		kids := n.Children
		if n.Slot != nil {
			kids = n.Slot.Nodes
		}
		nat, least = r.measureColumn(kids, w, max(cells(n, "gap", 16), 0), c)
	case "hbox":
		if flow(n.Children) {
			_, rows := flowRows(n.Children, w)
			nat, least = rows, rows
		} else if cols := r.boxColumns(n, w, c); cols != nil {
			for i, k := range n.Children {
				c.across = true
				kn, kl := r.measure(k, cols[i], c)
				nat, least = max(nat, kn), max(least, kl)
			}
		} else {
			nat, least = r.measureColumn(n.Children, w, 0, c)
		}
	case "grid":
		cols := gridColumns(n, w)
		cw := max((w-(cols-1))/cols, 1)
		for i := 0; i < len(n.Children); i += cols {
			rn, rl := 0, 0
			for _, k := range n.Children[i:min(i+cols, len(n.Children))] {
				kn, kl := r.measure(k, cw, c)
				rn, rl = max(rn, kn), max(rl, kl)
			}
			nat, least = nat+rn, least+rl
		}
	case "stack":
		for _, k := range n.Children {
			kn, kl := r.measure(k, w, c)
			nat, least = max(nat, kn), max(least, kl)
		}
	case "label":
		text := propText(n, "text")
		if say(n, c) && text == "" {
			text = "(" + n.Unavailable + ")"
		}
		if text == "" {
			return 0, 0
		}
		nat = len(wrap(text, w, 8))
		least = nat
	case "button", "toggle":
		nat, least = 1, 1
		if say(n, c) && textWidth(buttonText(n))+textWidth(n.Unavailable)+3 > w {
			nat, least = 2, 2
		}
	case "bar", "gauge", "slider":
		nat, least = 1, 1
	case "graph":
		nat, least = 2, 1
		if propText(n, "label") != "" {
			nat, least = 2, 2
		}
	case "list", "table", "log":
		head := 0
		if n.Widget == "table" || propText(n, "label") != "" {
			head = 1
		}
		count := min(max(len(rowsOf(n.Props["rows"])), 1), maxListNat)
		if say(n, c) {
			count = 1
		}
		nat, least = head+count, head+min(count, 2)
	case "drawing":
		if c.painted {
			nat, least = r.paintedHeight(n, w)
			break
		}
		nat = r.drawingHeight(n, w, c)
		least = nat
	case "viewscreen":
		if r.o.Viewscreen != nil {
			// a 4:3 picture in cells that are twice as tall as wide; the column may give it less
			nat = min(max(w*3/8, 4), 24)
			least = min(nat, 4)
			break
		}
		nat, least = 1, 1
	default:
		nat, least = 1, 1
	}
	// a row of buttons is never shorter than the lines they wrap to: none of them is dropped
	if fixed >= 0 && n.Widget == "hbox" && flow(n.Children) && !c.painted {
		fixed = max(fixed, nat)
	}
	if fixed >= 0 && !(c.textH > 0 && holds(n, 0)) {
		return fixed + title, fixed + title
	}
	return nat + title, least + title
}

func (r *renderer) measureColumn(kids []*gplus.Node, w, gap int, c ctx) (nat, least int) {
	shown := 0
	for _, k := range kids {
		kn, kl := r.measure(k, w, c)
		if kn == 0 {
			continue
		}
		nat, least = nat+kn, least+kl
		shown++
	}
	if shown > 1 {
		nat, least = nat+gap*(shown-1), least+gap*(shown-1)
	}
	return nat, least
}

// heights shares h rows among the children of a column.
func (r *renderer) heights(kids []*gplus.Node, w, h, gap int, c ctx) []int {
	n := len(kids)
	nat, least, wt := make([]int, n), make([]int, n), make([]float64, n)
	out := make([]int, n)
	used, shown := 0, 0
	for i, k := range kids {
		nat[i], least[i] = r.measure(k, w, c)
		switch {
		case k.Widget == "textport":
		case cells(k, "size", 16) >= 0:
		case weight(k) > 0:
			wt[i] = weight(k)
		case grows(k), c.fill && k.Widget == "drawing" && nat[i] > 1:
			wt[i] = 1
		}
		if nat[i] > 0 || wt[i] > 0 {
			shown++
		}
		out[i] = least[i]
		used += out[i]
	}
	free := h - used - gap*max(shown-1, 0)
	// first up to what each asks for, then the spare to those that grow
	for i := range kids {
		add := min(max(nat[i]-out[i], 0), max(free, 0))
		out[i] += add
		free -= add
	}
	total := 0.0
	for _, v := range wt {
		total += v
	}
	if free > 0 && total > 0 {
		left := free
		last := -1
		for i := range kids {
			if wt[i] > 0 {
				add := int(float64(free) * wt[i] / total)
				out[i] += add
				left -= add
				last = i
			}
		}
		out[last] += left
	}
	return out
}

func (r *renderer) column(cv *canvas, kids []*gplus.Node, at layout.Rect, gap int, c ctx) {
	var h []int
	if c.textH > 0 && holdsAny(kids) {
		if c.raised {
			// the text's holder takes what the floors of the others leave
			kids, h = r.raise(kids, at.W, at.H, gap, c)
		} else {
			kids, h = r.share(kids, at.W, at.H, gap, c)
		}
	} else {
		h = r.heights(kids, at.W, at.H, gap, c)
	}
	y := at.Y
	for i, k := range kids {
		if h[i] <= 0 || y >= at.Y+at.H {
			continue
		}
		r.part(cv, k, layout.Rect{X: at.X, Y: y, W: at.W, H: min(h[i], at.Y+at.H-y)}, c)
		y += h[i] + gap
	}
}

func gridColumns(n *gplus.Node, w int) int {
	cols := int(propNum(n, "cols", propNum(n, "columns", 2)))
	return max(min(cols, w/minColumn, 12), 1)
}

// node draws one node into at.
func (r *renderer) node(cv *canvas, n *gplus.Node, at layout.Rect, c ctx) {
	if n == nil || at.W <= 0 || at.H <= 0 || c.depth > maxDepth || r.spent() {
		return
	}
	c.depth++
	c.across = false
	n = r.boxed(n, at.W, c)
	if t := propText(n, "title"); t != "" {
		cv.text(at.X, at.Y, at.W, t, c.s.accent)
		at.Y, at.H = at.Y+1, at.H-1
		if at.H <= 0 {
			return
		}
	}
	id := c.scope + n.ID
	focused := r.focused(id)
	text := r.toned(n, c.s, c.s.base)
	if n.Disabled || n.Unavailable != "" {
		text = c.s.dim
	}
	label := propText(n, "label")
	switch n.Widget {
	case "textport":
		if c.text != nil {
			*c.text = at
		}
	case "vbox":
		r.column(cv, n.Children, at, max(cells(n, "gap", 16), 0), c)
	case "slot":
		if s := n.Slot; s != nil {
			inner := c
			inner.s, inner.pkg = r.style(s.Tokens), s.Package
			if s.Unavailable != "" && s.Unavailable != c.reason {
				cv.text(at.X, at.Y, at.W, "("+s.Unavailable+")", inner.s.dim)
				inner.reason = s.Unavailable
				at.Y, at.H = at.Y+1, at.H-1
			}
			if inner.s.onArt = false; c.s.onArt {
				inner.s = over(inner.s)
			}
			if s.Art != nil {
				full := r.style(s.Tokens)
				drawnAs := inner
				drawnAs.s = full
				if _, ok := r.drawn(cv, s, at, drawnAs, "", 0); ok {
					return
				}
			}
			r.column(cv, s.Nodes, at, 0, inner)
		}
	case "hbox":
		if flow(n.Children) {
			rects, _ := flowRows(n.Children, at.W)
			for i, k := range n.Children {
				q := rects[i]
				if q.Y < at.H {
					r.node(cv, k, layout.Rect{X: at.X + q.X, Y: at.Y + q.Y, W: q.W, H: 1}, c)
				}
			}
			return
		}
		cols := r.boxColumns(n, at.W, c)
		if cols == nil {
			r.column(cv, n.Children, at, 0, c)
			return
		}
		x, gap := at.X, max(cells(n, "gap", 8), 1)
		c.across = true
		for i, k := range n.Children {
			r.part(cv, k, layout.Rect{X: x, Y: at.Y, W: min(cols[i], at.X+at.W-x), H: at.H}, c)
			x += cols[i] + gap
		}
	case "grid":
		cols := gridColumns(n, at.W)
		cw := max((at.W-(cols-1))/cols, 1)
		y := at.Y
		for i := 0; i < len(n.Children) && y < at.Y+at.H; i += cols {
			row := n.Children[i:min(i+cols, len(n.Children))]
			rh := 0
			for _, k := range row {
				kn, _ := r.measure(k, cw, c)
				rh = max(rh, kn)
			}
			for j, k := range row {
				r.node(cv, k, layout.Rect{X: at.X + j*(cw+1), Y: y, W: cw, H: min(rh, at.Y+at.H-y)}, c)
			}
			y += rh
		}
	case "stack":
		for _, k := range n.Children {
			r.node(cv, k, at, c)
		}
	case "label":
		s := propText(n, "text")
		if say(n, c) && s == "" {
			s = "(" + n.Unavailable + ")"
		}
		for i, line := range wrap(s, at.W, at.H) {
			cv.text(at.X, at.Y+i, at.W, line, text)
		}
	case "button", "toggle":
		s := buttonText(n)
		if !cv.ascii && n.Widget == "toggle" {
			v, _ := n.Props["value"].(bool)
			s = CheckMark(v, false) + s[3:]
		}
		a := r.toned(n, c.s, c.s.accent)
		on, ok := n.Props["enabled"].(bool)
		disabled := n.Disabled || ok && !on
		if disabled {
			a = c.s.dim
		}
		if focused {
			a.Reverse = true
		}
		var used int
		if c.s.rich && at.W >= 5 {
			words := strings.TrimSuffix(strings.TrimPrefix(s, "[ "), " ]")
			fill, own := chosen(n, c.s)
			if !own {
				fill = c.s.mark
			}
			on, _ := n.Props["value"].(bool)
			switch {
			case disabled:
				fill = mix(c.s.rule, c.s.panel, 0.65)
			case focused:
				fill = layout.Color{Kind: layout.RGB, R: 255, G: 255, B: 255}
			case n.Widget == "toggle" && !on:
				fill = mix(fill, c.s.panel, 0.6)
			}
			used = min(textWidth(Clean(words))+4, at.W)
			tall := 1
			if c.s.onArt || at.H >= 2 && at.H <= 4 && c.across {
				used, tall = at.W, min(at.H, 4)
			}
			pill(cv, layout.Rect{X: at.X, Y: at.Y, W: used, H: tall}, words, fill, !disabled)
		} else {
			used = cv.text(at.X, at.Y, at.W, s, a)
		}
		if say(n, c) {
			if used+textWidth(n.Unavailable)+3 <= at.W {
				cv.text(at.X+used+1, at.Y, at.W-used-1, "("+n.Unavailable+")", c.s.dim)
			} else if at.H > 1 {
				cv.text(at.X, at.Y+1, at.W, "("+n.Unavailable+")", c.s.dim)
			}
		}
		if len(n.Events) > 0 {
			k := Control{ID: id, Kind: n.Widget, Label: nz(n.Name, propText(n, "text")), Letter: n.Key,
				Event: gplus.Event{Target: n.ID, Event: n.Events[0]}, Disabled: disabled, Why: n.Unavailable,
				Rect: layout.Rect{X: at.X, Y: at.Y, W: used, H: 1}}
			if n.Widget == "toggle" {
				v, _ := n.Props["value"].(bool)
				k.Event.Value = !v
			}
			cv.ctl = append(cv.ctl, k)
		}
	case "bar", "gauge":
		r.bar(cv, n, at, c, label, text)
	case "slider":
		r.slider(cv, n, at, c, id, label, text)
	case "graph":
		r.graph(cv, n, at, c, id, label, text)
	case "list", "table", "log":
		r.rows(cv, n, at, c, id)
	case "drawing":
		r.drawing(cv, n, at, c)
	case "viewscreen":
		if !r.viewscreen(cv, n, at) {
			cv.text(at.X, at.Y, at.W, nz(label, n.Name), text)
		}
	default:
		cv.text(at.X, at.Y, at.W, nz(label, n.Name), text)
	}
}

func nz(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

func number(f float64) string {
	return strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64)
}

func (r *renderer) bar(cv *canvas, n *gplus.Node, at layout.Rect, c ctx, label string, text layout.Attr) {
	v, has := n.Props["value"].(float64)
	if !has || n.Unavailable != "" {
		s := nz(label, n.Name)
		if say(n, c) {
			s = strings.TrimSpace(s + " (" + n.Unavailable + ")")
		} else if n.Unavailable != "" {
			s += " -"
		}
		cv.text(at.X, at.Y, at.W, s, text)
		return
	}
	hi := propNum(n, "max", 100)
	frac := 0.0
	if hi > 0 {
		frac = math.Max(0, math.Min(v/hi, 1))
	}
	value := " " + number(v) + "/" + number(hi)
	lw := 0
	if label != "" {
		lw = min(textWidth(Clean(label)), max(at.W/3, 4))
		cv.text(at.X, at.Y, lw, label, c.s.base)
		lw++
		if at.W >= 36 {
			lw = max(lw, 14) // bars under one another start in one column
		}
	}
	bw := at.W - lw - textWidth(value)
	if bw < 4 {
		cv.text(at.X+lw, at.Y, at.W-lw, strings.TrimSpace(value), text)
		return
	}
	if c.s.rich {
		bw = min(bw, 72)
		// the node's own colour, else by how much is left
		fill, own := chosen(n, c.s)
		if !own {
			switch {
			case frac < 0.25:
				fill = c.s.alarm
			case frac < 0.5:
				fill = c.s.caution
			default:
				fill = c.s.ok
			}
		}
		track := mix(c.s.panel, c.s.ink, 0.12)
		eighths := int(math.Round(frac * float64(bw*8)))
		for i := range bw {
			// darker at the start, so that the length reads at a glance
			shade := mix(fill, track, 0.35*(1-float64(i+1)/float64(bw)))
			ch, a := ' ', layout.Attr{BG: track}
			switch part := eighths - 8*i; {
			case part >= 8:
				ch, a = '▇', layout.Attr{FG: shade, BG: track}
			case part > 0:
				ch, a = []rune(" ▏▎▍▌▋▊▉")[part], layout.Attr{FG: shade, BG: track}
			}
			cv.put(at.X+lw+i, at.Y, at.X+at.W, ch, a)
		}
	} else {
		bw = min(bw, 40)
		full, empty := '█', '░'
		if cv.ascii {
			full, empty = '#', '-'
		}
		fill := r.toned(n, c.s, c.s.accent)
		k := int(math.Round(frac * float64(bw)))
		for i := range bw {
			ch, a := empty, c.s.dim
			if i < k {
				ch, a = full, fill
			}
			cv.put(at.X+lw+i, at.Y, at.X+at.W, ch, a)
		}
	}
	cv.text(at.X+lw+bw, at.Y, at.W-lw-bw, value, text)
}

func (r *renderer) slider(cv *canvas, n *gplus.Node, at layout.Rect, c ctx, id, label string, text layout.Attr) {
	lo, hi := propNum(n, "min", 0), propNum(n, "max", 100)
	v := math.Max(lo, math.Min(propNum(n, "value", lo), hi))
	if s, ok := r.o.State.Slide[id]; ok {
		v = math.Max(lo, math.Min(s, hi))
	}
	step := propNum(n, "step", 0)
	if !(step > 0) {
		step = math.Max((hi-lo)/20, 0.01)
	}
	lw := 0
	if s := nz(label, n.Name); s != "" {
		lw = min(textWidth(Clean(s)), max(at.W/3, 4))
		cv.text(at.X, at.Y, lw, s, c.s.base)
		lw++
	}
	value := " " + number(v)
	bw := max(min(at.W-lw-textWidth(value), 30), 3)
	a := c.s.accent
	if n.Disabled {
		a = c.s.dim
	}
	if r.focused(id) {
		a.Reverse = true
	}
	line, knob := '─', '●'
	if cv.ascii {
		line, knob = '-', 'O'
	}
	k := 0
	if hi > lo {
		k = int(math.Round((v - lo) / (hi - lo) * float64(bw-1)))
	}
	for i := range bw {
		ch := line
		if i == k {
			ch = knob
		}
		cv.put(at.X+lw+i, at.Y, at.X+at.W, ch, a)
	}
	cv.text(at.X+lw+bw, at.Y, at.W-lw-bw, value, text)
	if len(n.Events) > 0 {
		cv.ctl = append(cv.ctl, Control{ID: id, Kind: "slider", Label: nz(label, n.Name), Letter: n.Key,
			Event: gplus.Event{Target: n.ID, Event: n.Events[0], Value: v}, Min: lo, Max: hi, Step: step, Value: v,
			Disabled: n.Disabled, Why: n.Unavailable, Rect: layout.Rect{X: at.X, Y: at.Y, W: at.W, H: 1}})
	}
}

func (r *renderer) graph(cv *canvas, n *gplus.Node, at layout.Rect, c ctx, id, label string, text layout.Attr) {
	var vals []float64
	switch v := n.Props["value"].(type) {
	case []any:
		for _, x := range v {
			if f, ok := x.(float64); ok {
				vals = append(vals, f)
			}
		}
	case float64:
		vals = r.o.State.sample(id, v, r.rev, int(propNum(n, "samples", 60)))
	}
	if label != "" && at.H > 1 {
		cv.text(at.X, at.Y, at.W, label, c.s.base)
		at.Y, at.H = at.Y+1, at.H-1
	}
	if say(n, c) || len(vals) == 0 {
		if say(n, c) {
			cv.text(at.X, at.Y, at.W, "("+n.Unavailable+")", c.s.dim)
		}
		return
	}
	if len(vals) > at.W {
		vals = vals[len(vals)-at.W:]
	}
	lo, hi := propNum(n, "min", slices.Min(vals)), propNum(n, "max", slices.Max(vals))
	marks := []rune("▁▂▃▄▅▆▇█")
	if cv.ascii {
		marks = []rune("._-=+*%#")
	}
	for i, v := range vals {
		k := 0
		if hi > lo {
			k = int(math.Max(0, math.Min((v-lo)/(hi-lo), 1)) * float64(len(marks)-1))
		}
		cv.put(at.X+i, at.Y, at.X+at.W, marks[k], r.toned(n, c.s, text))
	}
}

// Row is one row of a list, table or log, keyed as the engine keys them.
type Row struct {
	Key   string
	Value any
}

func rowsOf(v any) []Row {
	const maxRows = 512
	var out []Row
	switch x := v.(type) {
	case []any:
		seen := map[string]bool{}
		for i, e := range x[:min(len(x), maxRows)] {
			key := itoa(i)
			if m, ok := e.(map[string]any); ok {
				if name, ok := m["name"].(string); ok && name != "" && !seen[name] {
					key = name
				}
			}
			seen[key] = true
			out = append(out, Row{key, e})
		}
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		slices.SortFunc(keys, func(a, b string) int {
			n, aerr := strconv.ParseFloat(a, 64)
			m, berr := strconv.ParseFloat(b, 64)
			switch {
			case aerr == nil && berr == nil && n < m:
				return -1
			case aerr == nil && berr == nil && n > m:
				return 1
			case (aerr == nil) != (berr == nil) && aerr == nil:
				return -1
			case (aerr == nil) != (berr == nil):
				return 1
			}
			return strings.Compare(a, b)
		})
		for _, k := range keys[:min(len(keys), maxRows)] {
			out = append(out, Row{k, x[k]})
		}
	}
	return out
}

func rowText(row Row) string {
	m, ok := row.Value.(map[string]any)
	if !ok {
		// a member of an object keeps its name: "warp  on"
		if _, err := strconv.Atoi(row.Key); err != nil && row.Key != "" {
			return row.Key + "  " + gplus.Text(row.Value)
		}
		return gplus.Text(row.Value)
	}
	var out []string
	main := ""
	for _, k := range []string{"title", "name", "label", "text"} {
		if s := gplus.Text(m[k]); s != "" {
			out, main = append(out, s), k
			break
		}
	}
	for _, k := range []string{"value", "state", "status"} {
		if s := gplus.Text(m[k]); s != "" {
			out = append(out, s)
		}
	}
	if main == "" && len(out) == 0 {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			out = append(out, k+" "+gplus.Text(m[k]))
		}
	}
	s := strings.Join(out, "  ")
	if m["active"] == true {
		s = "> " + s
	}
	return s
}

// rows draws a list, a table or a log, and makes it a control when rows can be chosen or there
// are more than fit.
func (r *renderer) rows(cv *canvas, n *gplus.Node, at layout.Rect, c ctx, id string) {
	if label := propText(n, "label"); label != "" {
		cv.text(at.X, at.Y, at.W, label, c.s.accent)
		at.Y, at.H = at.Y+1, at.H-1
	}
	var widths []int
	var cols []string
	rows := rowsOf(n.Props["rows"])
	focused := r.focused(id)
	if n.Widget == "table" && at.H > 0 {
		var titles []string
		for _, col := range n.Columns[:min(len(n.Columns), 12)] {
			cols = append(cols, col.Key)
			titles = append(titles, nz(col.Title, col.Key))
			widths = append(widths, textWidth(Clean(nz(col.Title, col.Key))))
		}
		for _, row := range rows {
			m, _ := row.Value.(map[string]any)
			for i, k := range cols {
				widths[i] = max(widths[i], min(textWidth(Clean(gplus.Text(m[k]))), 40))
			}
		}
		fit(widths, at.W)
		x := at.X
		if c.s.rich {
			cv.fill(layout.Rect{X: at.X, Y: at.Y, W: at.W, H: 1}, ' ', layout.Attr{BG: mix(c.s.panel, c.s.mark, 0.22)})
		}
		for i, t := range titles {
			head := c.s.accent
			if c.s.rich {
				head.BG = mix(c.s.panel, c.s.mark, 0.22)
			}
			cv.text(x, at.Y, min(widths[i], at.X+at.W-x), t, head)
			x += widths[i] + 1
		}
		at.Y, at.H = at.Y+1, at.H-1
	}
	if at.H <= 0 {
		return
	}
	if say(n, c) {
		cv.text(at.X, at.Y, at.W, "("+n.Unavailable+")", c.s.dim)
	}
	pick := len(n.Events) > 0 && !n.Disabled
	over := len(rows) > at.H
	cur, off := 0, 0
	if pick || over {
		if n.Widget == "log" {
			cur = len(rows) - 1
		}
		if v, ok := r.o.State.Cursor[id]; ok {
			cur = v
		}
		cur = max(min(cur, len(rows)-1), 0)
		off = r.o.State.Off[id]
		if n.Widget == "log" && !focused {
			off = len(rows) - at.H
		}
		off = max(min(off, cur, len(rows)-at.H), 0, min(cur-at.H+1, len(rows)-at.H))
		r.o.State.Off[id] = off
	}
	for i := 0; i < at.H && off+i < len(rows); i++ {
		row := rows[off+i]
		a := c.s.base
		if n.Disabled {
			a = c.s.dim
		}
		if c.s.rich && !c.s.onArt && (off+i)%2 == 1 {
			a.BG = mix(c.s.panel, c.s.ink, 0.07)
			cv.fill(layout.Rect{X: at.X, Y: at.Y + i, W: at.W, H: 1}, ' ', a)
		}
		if focused && off+i == cur {
			a.Reverse = true
			cv.fill(layout.Rect{X: at.X, Y: at.Y + i, W: at.W, H: 1}, ' ', a)
		}
		if n.Widget == "table" {
			m, _ := row.Value.(map[string]any)
			x := at.X
			for j, k := range cols {
				cv.text(x, at.Y+i, min(widths[j], at.X+at.W-x), gplus.Text(m[k]), a)
				x += widths[j] + 1
			}
			continue
		}
		cv.text(at.X, at.Y+i, at.W, rowText(row), a)
	}
	if over && !focused && n.Widget != "log" {
		more := " +" + itoa(len(rows)-off-at.H)
		if off+at.H < len(rows) {
			cv.text(at.X+at.W-len(more), at.Y+at.H-1, len(more), more, c.s.dim)
		}
	}
	if (pick || over) && len(rows) > 0 {
		k := Control{ID: id, Kind: "rows", Label: nz(propText(n, "label"), nz(n.Name, n.Local)), Letter: n.Key, Rows: rows,
			Cursor: cur, Off: off, Why: n.Unavailable, Rect: layout.Rect{X: at.X, Y: at.Y, W: at.W, H: at.H}}
		if pick {
			k.Event = gplus.Event{Target: n.ID, Event: n.Events[0]}
		}
		cv.ctl = append(cv.ctl, k)
	}
}

// fit narrows the widest columns until they fit in w.
func fit(widths []int, w int) {
	if len(widths) == 0 {
		return
	}
	for {
		total, wide := len(widths)-1, 0
		for i, n := range widths {
			total += n
			if n > widths[wide] {
				wide = i
			}
		}
		if total <= w || widths[wide] <= 1 {
			return
		}
		widths[wide]--
	}
}
