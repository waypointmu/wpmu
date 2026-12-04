// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"strings"
	"unicode/utf8"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
	"github.com/itsnotyoutoday/wpmu/internal/ui"
)

// /recall with the lines' own colours. The engine's histories keep each line's text (and TF's
// line-level attribute letters); the colours, bold and the rest are in what wpmu showed. wpmu keeps
// the attributes of recent styled lines beside the history, keyed by their text, and while /recall
// prints to the screen each recalled line is shown with them again, as TinyFugue 5 does.
//
// TF's -a<attrs> on /recall suppresses those attributes in what is shown: -aB drops bold, -au
// underline, -ar reverse, -ai italic, -ah the hilite (bold), -ad dim, a colour -aC<name> every
// foreground colour and -aCbg<name> every background colour; -ag (gagged lines) is the engine's.
// -ax (wpmu) suppresses them all: the plain text, as /recall printed before. Output that does not
// go to the screen ($(/recall), /quote `/recall) is text, as always.

// recallKeepMax is how many styled lines keep their attributes for /recall (plain lines need none).
const recallKeepMax = 5000

type attrRun struct {
	end int // the run covers runes up to (not including) end
	a   layout.Attr
}

type recallKept struct {
	runs []attrRun
	seq  uint64
}

type recallStore struct {
	m     map[string]recallKept
	order []recallKey // oldest first
	seq   uint64

	active   int         // /recall calls in progress (it can run inside a macro run by another)
	numbers  bool        // the running /recall numbers its lines ("12: ")
	times    bool        // ... and stamps them (-t)
	suppress layout.Attr // the attributes -a turned off (true: off; a colour Kind other than Default: off)
	plain    bool        // -ax: no attributes at all
}

type recallKey struct {
	text string
	seq  uint64
}

// recallKeep remembers the attributes of a line just shown (its text is what the history records).
func (c *Client) recallKeep(cells []layout.Cell) {
	r := &c.rcl
	text := ui.StripCells(cells)
	var runs []attrRun
	styled := false
	n := 0
	for _, cl := range cells {
		if cl.R == 0 {
			continue
		}
		n++
		if cl.A != (layout.Attr{}) {
			styled = true
		}
		if k := len(runs); k > 0 && runs[k-1].a == cl.A {
			runs[k-1].end = n
		} else {
			runs = append(runs, attrRun{end: n, a: cl.A})
		}
	}
	if !styled {
		delete(r.m, text) // the newest line with this text is plain
		return
	}
	if r.m == nil {
		r.m = map[string]recallKept{}
	}
	r.seq++
	r.m[text] = recallKept{runs: runs, seq: r.seq}
	r.order = append(r.order, recallKey{text, r.seq})
	if len(r.order) > recallKeepMax {
		old := r.order[0]
		r.order = r.order[1:]
		if k, ok := r.m[old.text]; ok && k.seq == old.seq {
			delete(r.m, old.text)
		}
	}
}

// recallCells is a line /recall prints, with the recalled line's attributes when wpmu has them.
// A line whose text carries ANSI codes (an /echo of them is recorded that way) shows them, as before.
func (c *Client) recallCells(ln string) []layout.Cell {
	r := &c.rcl
	base := c.attrsCells(ln, "")
	if strings.IndexByte(ln, 0x1b) >= 0 {
		ln = ui.StripCells(base)
	}
	if r.plain {
		return ui.PlainCells(ln, layout.Attr{})
	}
	if k, ok := r.m[ln]; ok {
		return r.styled(ln, k)
	}
	// "12: " before the line with #, a time stamp and a space with -t
	pre := 0
	if r.numbers {
		i := 0
		for i < len(ln) && ln[i] >= '0' && ln[i] <= '9' {
			i++
		}
		if i > 0 && strings.HasPrefix(ln[i:], ": ") {
			pre = i + 2
			if k, ok := r.m[ln[pre:]]; ok {
				return append(ui.PlainCells(ln[:pre], layout.Attr{}), r.styled(ln[pre:], k)...)
			}
		}
	}
	if r.times {
		for i := pre + 1; i < len(ln); i++ {
			if ln[i-1] == ' ' {
				if k, ok := r.m[ln[i:]]; ok {
					return append(ui.PlainCells(ln[:i], layout.Attr{}), r.styled(ln[i:], k)...)
				}
			}
		}
	}
	for i := range base {
		base[i].A = r.mask(base[i].A)
	}
	return base
}

// styled rebuilds a kept line's cells, without the attributes -a suppressed.
func (r *recallStore) styled(text string, k recallKept) []layout.Cell {
	out := make([]layout.Cell, 0, len(text))
	i, run := 0, 0
	for len(text) > 0 {
		ch, sz := utf8.DecodeRuneInString(text)
		text = text[sz:]
		for run < len(k.runs)-1 && i >= k.runs[run].end {
			run++
		}
		a := layout.Attr{}
		if run < len(k.runs) {
			a = r.mask(k.runs[run].a)
		}
		out = append(out, ui.PlainCells(string(ch), a)...)
		i++
	}
	return out
}

func (r *recallStore) mask(a layout.Attr) layout.Attr {
	s := r.suppress
	if s.Bold {
		a.Bold = false
	}
	if s.Dim {
		a.Dim = false
	}
	if s.Italic {
		a.Italic = false
	}
	if s.Underline {
		a.Underline = false
	}
	if s.Reverse {
		a.Reverse = false
	}
	if s.FG.Kind != layout.Default {
		a.FG = layout.Color{}
	}
	if s.BG.Kind != layout.Default {
		a.BG = layout.Color{}
	}
	return a
}

// recallSuppress reads an -a value: the display attributes it names are suppressed.
func (r *recallStore) recallSuppress(v string) {
	on := layout.Color{Kind: layout.ANSI}
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case 'x':
			r.plain = true
		case 'B', 'h':
			r.suppress.Bold = true
		case 'd':
			r.suppress.Dim = true
		case 'i':
			r.suppress.Italic = true
		case 'u':
			r.suppress.Underline = true
		case 'r':
			r.suppress.Reverse = true
		case 'C':
			j := i + 1
			for j < len(v) && v[j] != ',' {
				j++
			}
			if strings.HasPrefix(v[i+1:j], "bg") {
				r.suppress.BG = on
			} else {
				r.suppress.FG = on
			}
			i = j - 1
		}
	}
}

// recallOptions reads what /recall's arguments say about how its lines look: -a values, -t and "#".
// It follows the engine's option syntax (tf's): options first, "-" or "--" ends them, -a, -w, -t,
// -m and -f take the rest of their word, -A, -B and -C a number.
func (r *recallStore) recallOptions(args string) {
	r.numbers, r.times, r.plain, r.suppress = false, false, false, layout.Attr{}
	words := strings.Fields(args)
	for wi, w := range words {
		if w == "-" || w == "--" {
			if wi+1 < len(words) {
				r.numbers = strings.HasPrefix(words[wi+1], "#")
			}
			return
		}
		if !strings.HasPrefix(w, "-") || len(w) < 2 || w[1] >= '0' && w[1] <= '9' {
			r.numbers = strings.HasPrefix(w, "#")
			return
		}
	opts:
		for i := 1; i < len(w); i++ {
			switch w[i] {
			case 'a':
				r.recallSuppress(w[i+1:])
				break opts
			case 't':
				r.times = true
				break opts
			case 'w', 'm', 'f':
				break opts
			}
		}
	}
}

// installRecall wraps the engine's /recall so its lines keep their attributes on the screen.
func (c *Client) installRecall() {
	orig, ok := c.in.Command("recall")
	if !ok {
		return
	}
	c.in.RegisterCommand("recall", func(in *gtfparser.Interp, args string) gtfparser.Value {
		r := &c.rcl
		saved := *r
		r.recallOptions(args)
		r.active++
		defer func() {
			r.active--
			r.numbers, r.times, r.plain, r.suppress = saved.numbers, saved.times, saved.plain, saved.suppress
		}()
		return orig(in, args)
	})
}
