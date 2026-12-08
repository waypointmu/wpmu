// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

// The words of a drawing's repeated parts are of two kinds. Scattered ones name marks on a picture
// (contacts, places): there may be many, so only some are written and the marks stand for the rest.
// Ones that stand in columns are a table drawn as a picture: every row is wanted, so a name too
// long is cut with an ellipsis, and a table with fewer lines than rows is written in characters
// and scrolls.

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/mudart"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/svgpix"
)

const (
	fewNames  = 4  // names a picture always has room for: the chosen mark and the nearest
	inkShare  = 10 // beyond those, plain names cover at most this part in a hundred of it
	leastName = 6  // cells a table's name keeps before the table is written in characters
	listCol   = 14 // the narrowest column of a table written in characters
)

// cut shortens s to w cells, ending in an ellipsis.
func cut(s string, w int) string {
	if textWidth(s) <= w {
		return s
	}
	out, n := "", 0
	for _, ch := range s {
		k := textWidth(string(ch))
		if n+k > w-1 {
			break
		}
		out, n = out+string(ch), n+k
	}
	if w < 1 {
		return ""
	}
	return strings.TrimRight(out, " ") + "…"
}

// abbreviate shortens a caption to w cells. Its longest word gives way first, so that the short
// words and numbers that tell captions apart are kept: it loses vowels inside it, then its end;
// where much has to go, ends only ("Pat buf").
func abbreviate(s string, w int) string {
	parts := strings.Fields(s)
	much := textWidth(strings.Join(parts, " "))-w > w/2
	for textWidth(strings.Join(parts, " ")) > w {
		at, drop := -1, -1
		// the longest word that has a vowel to lose, else the longest
		for _, vowels := range []bool{!much, false} {
			for i, p := range parts {
				r := []rune(p)
				if len(r) <= 3 || at >= 0 && len(r) <= len([]rune(parts[at])) {
					continue
				}
				v := len(r) - 1
				if vowels {
					for v = len(r) - 2; v > 0 && !strings.ContainsRune("aeiouAEIOU", r[v]); v-- {
					}
					if v <= 0 {
						continue
					}
				}
				at, drop = i, v
			}
			if at >= 0 {
				break
			}
		}
		if at < 0 {
			break
		}
		r := []rune(parts[at])
		parts[at] = string(slices.Delete(r, drop, drop+1))
	}
	return cut(strings.Join(parts, " "), w)
}

// cutName shortens a row's name to w cells. Where its last word can stay whole it does, as that
// and the start tell rows apart: "Sta… Phaser".
func cutName(s string, w int) string {
	if i := strings.LastIndexByte(s, ' '); i > 0 && textWidth(s) > w {
		if head := w - textWidth(s[i:]); head >= 2 {
			return cut(s[:i], head) + s[i:]
		}
	}
	return cut(s, w)
}

// column is where a word of n cells starts.
func (t *word) column(n int) int {
	switch t.anchor {
	case 0:
		return int(math.Round(t.x/sx - float64(n)/2))
	case 1:
		return int(math.Round(t.x/sx)) - n
	}
	return int(math.Round(t.x / sx))
}

func (t *word) line() int { return int(math.Floor((t.y - 0.34*t.size) / sy)) }

// columnar reports whether the repeated words of a drawing stand as a table.
func columnar(list []word) bool {
	count, across, per := map[string]int{}, map[string]map[int]bool{}, map[string]int{}
	for i := range list {
		t := &list[i]
		if !t.row {
			continue
		}
		count[t.part]++
		per[t.key]++
		if across[t.part] == nil {
			across[t.part] = map[int]bool{}
		}
		across[t.part][int(math.Round(t.x))] = true
	}
	if len(count) == 0 {
		return false
	}
	columns, pairs := true, true
	for p, n := range count {
		columns = columns && n >= 2 && (len(across[p]) == 1 || len(across[p])*3 <= n)
		pairs = pairs && len(across[p]) <= 2
	}
	for _, n := range per {
		pairs = pairs && n >= 2
	}
	return columns || pairs
}

// tableRows are the rows of a table's words, each from left to right, in the drawing's columns.
func tableRows(list []word) [][]*word {
	at := map[string]int{}
	var rows [][]*word
	for i := range list {
		t := &list[i]
		if !t.row || strings.TrimSpace(t.s) == "" {
			continue
		}
		k, ok := at[t.key]
		if !ok {
			k = len(rows)
			at[t.key] = k
			rows = append(rows, nil)
		}
		rows[k] = append(rows[k], t)
	}
	for _, r := range rows {
		slices.SortStableFunc(r, func(a, b *word) int { return cmp.Compare(a.x, b.x) })
	}
	slices.SortStableFunc(rows, func(a, b []*word) int {
		return cmp.Or(cmp.Compare(math.Round(a[0].x), math.Round(b[0].x)), cmp.Compare(a[0].y, b[0].y))
	})
	return rows
}

// settle gives every word of a table its own cells on its line. false: the table has fewer lines
// than rows, or no room for names.
func settle(rows [][]*word, box layout.Rect) bool {
	taken := map[[2]int]bool{}
	ok := true
	for _, r := range rows {
		first := [2]int{int(math.Round(r[0].x)), r[0].line()}
		ok = ok && !taken[first] && first[1] >= box.Y && first[1] < box.Y+box.H
		taken[first] = true
		left := max(box.X, 0)
		for i, t := range r {
			s := Clean(t.s)
			start, end := max(t.column(textWidth(s)), left), box.X+box.W
			if i+1 < len(r) {
				next := r[i+1]
				end = min(end, next.column(textWidth(Clean(next.s)))-1)
			}
			end = min(end, max(t.column(textWidth(s))+textWidth(s), start+1))
			ok = ok && end-start >= min(textWidth(s), leastName)
			t.row, t.named, t.box = false, i == 0, layout.Rect{X: start, Y: t.line(), W: max(end-start, 1), H: 1}
			left = end + 1
		}
	}
	return ok
}

// list writes a table in characters: in the drawing's columns where they are wide enough, else in
// one, scrolling as a table of the layout does.
func (c *composer) list(rows [][]*word, box layout.Rect, n *gplus.Node, f mudart.Frame, cx ctx) {
	r := c.r
	cols := 1
	across := map[int]bool{}
	for _, w := range rows {
		across[int(math.Round(w[0].x))] = true
	}
	if len(rows) > box.H && box.W/max(len(across), 1) >= listCol {
		cols = max(len(across), 1)
	}
	per := (len(rows) + cols - 1) / cols
	id := cx.scope + n.ID
	focused := r.focused(id)
	cur := max(min(r.o.State.Cursor[id], per-1), 0)
	off := max(min(r.o.State.Off[id], cur, per-box.H), 0, min(cur-box.H+1, per-box.H))
	// the hits of a row, and the line the keyboard is on
	line := map[string]int{}
	for i, w := range rows {
		line[w[0].key] = i
	}
	for _, h := range f.Hits {
		if i, ok := line[gplus.Text(h.Key)]; ok && n.Drawing != nil {
			ref := nz(h.Rows, h.Ref)
			if r.focused(cx.scope + n.Drawing.Target + "#" + ref + "#" + gplus.Text(h.Key)) {
				l := i % per
				off = max(min(off, l), l-box.H+1, 0)
			}
		}
	}
	r.o.State.Off[id] = off
	width := box.W / cols
	place := func(i int) layout.Rect {
		y := i%per - off
		if y < 0 || y >= box.H {
			return layout.Rect{}
		}
		w := width
		if i/per < cols-1 {
			w-- // a space before the next column
		}
		return layout.Rect{X: c.area.X + box.X + i/per*width, Y: c.area.Y + box.Y + y, W: w, H: 1}
	}
	c.after = append(c.after, func(cv *canvas) {
		own := c.apart(cv)
		ink := func(t *word) layout.Attr {
			fg := legible(t.fg, rgbOf(cx.s.panel, svgpix.RGB{}))
			return layout.Attr{Bold: t.bold, FG: layout.Color{Kind: layout.RGB, R: fg.R, G: fg.G, B: fg.B}}
		}
		// how many are below: its own room at the end of the last line
		more := ""
		if per > box.H && off+box.H < per && !focused {
			more = " +" + itoa((per-off-box.H)*cols)
		}
		for i, w := range rows {
			q := place(i)
			if q.W <= 0 {
				continue
			}
			if i/per == cols-1 && i%per-off == box.H-1 {
				q.W -= len(more)
			}
			// the last words (the value) are kept whole at the right, the name has the rest
			end := q.X + q.W
			for j := len(w) - 1; j > 0; j-- {
				s := cut(Clean(w[j].s), max(end-q.X-leastName-1, 0))
				if s == "" {
					continue
				}
				end -= textWidth(s)
				own.text(end, q.Y, textWidth(s), s, ink(w[j]))
				end--
			}
			a := ink(w[0])
			a.Reverse = focused && i%per == cur
			own.text(q.X, q.Y, end-q.X, cutName(Clean(w[0].s), end-q.X), a)
		}
		if more != "" {
			own.text(c.area.X+box.X+box.W-len(more), c.area.Y+box.Y+box.H-1, len(more), more, cx.s.dim)
		}
		if n.Drawing != nil {
			hits(own, cx.scope, n.Drawing, f, func(h mudart.Hit, _ int) layout.Rect {
				if i, ok := line[gplus.Text(h.Key)]; ok {
					return place(i)
				}
				return layout.Rect{}
			}, r.focused)
		}
		if per > box.H {
			all := make([]Row, per)
			for i := range all {
				all[i] = Row{Key: rows[i][0].key, Value: rows[i][0].s}
			}
			own.ctl = append(own.ctl, Control{ID: id, Kind: "rows", Label: nz(propText(n, "label"), nz(n.Name, n.Local)),
				Letter: n.Key, Rows: all, Cursor: cur, Off: off, Why: n.Unavailable,
				Rect: layout.Rect{X: c.area.X + box.X, Y: c.area.Y + box.Y, W: box.W, H: box.H}})
		}
		c.take(cv, own)
	})
}
