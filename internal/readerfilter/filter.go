// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package readerfilter is the reader-mode text rewrite: what a screen reader is given of a line the
// game sent, with the decoration taken out. It ports the safe rules of the desktop client's speech
// filter (waypointmu-ui-common docs/speech-filter.md; the ids T0-n and T1-n are that catalogue's).
//
// The stored line is never changed: callers keep the raw line and ask here for what to print. Letters
// and digits of a line are never dropped, with two exceptions that are not text by definition: control
// characters (T0-0) and markup tags (T0-10); a test enforces it.
//
// Levels (the setting reader_filter):
//
//	off      control characters and zero-width characters only
//	plain    the Tier 0 rules, the default
//	summary  plain, plus the Tier 1 rules that work on one line: bars as percentages, arrows as words,
//	         exit legends spelled out, rulers inside a line (the client also collapses repeated lines)
//
// Rules that need to see several lines (table detection, numbered lists, map summaries) are not here:
// a reader screen writes each line as it arrives and cannot hold lines back.
package readerfilter

import (
	"regexp"
	"strconv"
	"strings"
)

// Level is how much of a line is rewritten.
type Level int

const (
	Plain Level = iota // the default
	Off
	Summary
)

// ParseLevel reads off, plain or summary; anything else is plain.
func ParseLevel(s string) Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "off", "0", "no", "none", "raw":
		return Off
	case "summary", "2", "full":
		return Summary
	}
	return Plain
}

func (l Level) String() string {
	switch l {
	case Off:
		return "off"
	case Summary:
		return "summary"
	}
	return "plain"
}

// Result is what a reader is given of one line.
type Result struct {
	Text  string
	Keep  bool     // false: the line is only decoration and is left out
	Rules []string // the rules that changed it, by catalogue id
}

// Line rewrites one logical line (already without colour codes).
func Line(s string, lv Level) Result {
	var rules []string
	note := func(id string) {
		for _, r := range rules {
			if r == id {
				return
			}
		}
		rules = append(rules, id)
	}
	orig := strings.TrimSpace(s)

	// T0-0 and T0-8: control and invisible characters
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return r
		case r < 0x20 || r == 0x7f:
			return -1
		case r == 0x200B || r == 0x200C || r == 0x200D || r == 0x2060 || r == 0xFEFF || r == 0x00AD || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || (r >= 0xFE00 && r <= 0xFE0F):
			return -1
		case r == 0x00A0 || r == 0x2007 || r == 0x202F:
			return ' '
		}
		return r
	}, s)
	if cleaned != s {
		note("T0-0")
	}
	s = cleaned
	if lv == Off {
		return Result{Text: strings.TrimRight(strings.ReplaceAll(s, "\t", " "), " "), Keep: true, Rules: rules}
	}

	if lv == Summary {
		var changed bool
		if s, changed = bars(s); changed {
			note("T1-3")
		}
	}

	// T0-10: markup tags
	if t := markup.ReplaceAllString(s, ""); t != s {
		s = t
		note("T0-10")
	}

	// box drawing and block elements are decoration; the tab is an alignment gap
	boxed := strings.Map(func(r rune) rune {
		if r >= 0x2500 && r <= 0x259F {
			return ' '
		}
		return r
	}, s)
	if boxed != s {
		note("T0-6")
	}
	s = strings.ReplaceAll(boxed, "\t", "   ")

	t := strings.TrimSpace(s)
	if t == "" {
		return Result{Keep: orig == "", Rules: rules} // a blank line stays; a frame edge of box drawing goes
	}
	// T0-9: a spinner frame
	switch t {
	case "|", "/", "-", "\\", ".", "..", "...":
		return Result{Rules: append(rules, "T0-9")}
	}
	// T0-1 and T0-6: a line of nothing but decoration
	deco, n := 0, 0
	for _, r := range t {
		if r == ' ' {
			continue
		}
		n++
		if isDecoration(r) {
			deco++
		}
	}
	if deco == n && n >= 4 {
		return Result{Rules: append(rules, "T0-1")}
	}

	// T0-5: pipe edges, cell by cell
	if strings.HasPrefix(t, "|") || strings.HasSuffix(t, "|") || strings.Count(t, "|") >= 2 {
		var cells []string
		for _, c := range strings.Split(t, "|") {
			if c = strings.TrimSpace(c); c != "" {
				cells = append(cells, c)
			}
		}
		if len(cells) > 0 {
			t = strings.Join(cells, ", ")
			note("T0-5")
		}
	}

	// T0-3 and T0-4: a run of decoration at the edges, and a title it framed
	before := t
	t = trimDecoRun(t, false)
	t = trimDecoRun(t, true)
	if t != before {
		note("T0-3")
		t = strings.TrimSpace(t)
		if len(t) > 2 && strings.HasPrefix(t, "<") && strings.HasSuffix(t, ">") ||
			len(t) > 2 && strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") && !strings.ContainsAny(t[1:len(t)-1], "[]") {
			t = strings.TrimSpace(t[1 : len(t)-1])
			note("T0-4")
		}
	}

	// T0-2: four or more identical decoration characters inside a line are a pause
	if u := barOnly.ReplaceAllStringFunc(t, func(m string) string {
		if hasRun(m, 4) {
			return " " // a bracketed bar
		}
		return m
	}); u != t {
		t = strings.TrimSpace(u)
		note("T0-2")
	}
	if u := innerRuns(t); u != t {
		t = u
		note("T0-2")
	}
	if lv == Summary {
		if u := ruler.ReplaceAllStringFunc(t, func(m string) string {
			if alternating(strings.TrimSpace(m)) {
				return ", "
			}
			return m
		}); u != t {
			t = strings.Trim(strings.TrimSpace(u), ", ")
			note("T1-10")
		}
		if u := arrows(t); u != t {
			t = u
			note("T1-8")
		}
		if u := exits(t); u != t {
			t = u
			note("T1-9")
		}
	}

	// T0-7: runs of spaces: a comma pause when they are alignment, else one space
	if u := alignment(t); u != t {
		t = u
		note("T0-7")
	}
	t = strings.TrimSpace(t)
	if t == "" {
		return Result{Rules: rules}
	}
	return Result{Text: t, Keep: true, Rules: rules}
}

var (
	markup = regexp.MustCompile(`(?i)</?(?:samp|a|b|i|u|s|em|strong|tt|small|big|font|color|colour|send|br|nobr|p|h[1-6]|dest|frame|expire|version|support|image|hr|var|code|b|center|ul|ol|li|tr|td|th|table|span|div)(?:\s[^<>]*)?/?>`)
	// an alternating ruler: -=-=-
	ruler   = regexp.MustCompile(`\s*[=\-_*#~+]{5,}\s*`)
	barOnly = regexp.MustCompile(`\s*\[[#=*>|\-._ ]{4,}\]\s*`)
)

func isDecoration(r rune) bool {
	switch r {
	case '=', '-', '_', '*', '#', '~', '+', '|', '\\', '/', '<', '>', '^', '.', ':', '`', '\'', '"', '[', ']', '(', ')', '{', '}', 0x2022, 0x2219, 0x00B7:
		return true
	}
	return false
}

func alternating(m string) bool {
	r := []rune(m)
	if r[0] == r[1] {
		return false
	}
	for i := 2; i < len(r); i++ {
		if r[i] != r[i-2] {
			return false
		}
	}
	return true
}

// trimDecoRun takes a run of the same decoration character off one end: 3 or more, 4 for a dot; a
// bracket, a quote or a colon is never a border.
func trimDecoRun(t string, end bool) string {
	rs := []rune(t)
	if len(rs) < 4 {
		return t
	}
	pick := func(i int) rune {
		if end {
			return rs[len(rs)-1-i]
		}
		return rs[i]
	}
	c := pick(0)
	if !isDecoration(c) || strings.ContainsRune("()[]{}<>'\"`:", c) {
		return t
	}
	n := 0
	for n < len(rs) && pick(n) == c {
		n++
	}
	need := 3
	if c == '.' {
		need = 4
	}
	if n < need || n >= len(rs) {
		return t
	}
	if end {
		return string(rs[:len(rs)-n])
	}
	return string(rs[n:])
}

// alignment: 3 or more spaces become a comma pause (none after , ; : . ! ?), 2 become one space.
func alignment(t string) string {
	if !strings.Contains(t, "  ") {
		return t
	}
	var b strings.Builder
	rs := []rune(t)
	for i := 0; i < len(rs); {
		if rs[i] != ' ' {
			b.WriteRune(rs[i])
			i++
			continue
		}
		j := i
		for j < len(rs) && rs[j] == ' ' {
			j++
		}
		gap := j - i
		prev := rune(0)
		if i > 0 {
			prev = rs[i-1]
		}
		switch {
		case gap >= 3 && j < len(rs) && i > 0 && !strings.ContainsRune(",;:.!?", prev):
			b.WriteString(", ")
		default:
			b.WriteByte(' ')
		}
		i = j
	}
	return b.String()
}

var (
	barBracket = regexp.MustCompile(`\[([#=*>|]+)([\-._ ]*)\]`)
	barBlock   = regexp.MustCompile(`([█▓]+)([░▒ ]+)`)
	afterNum   = regexp.MustCompile(`^\s*\d+(?:\s*%|\s*/\s*\d+)`)
)

// bars turns a bar into a percentage when it has a label before it, and drops it when a number follows.
func bars(s string) (string, bool) {
	changed := false
	repl := func(re *regexp.Regexp, rs string, locs [][]int, fill, empty func(string) int) string {
		var b strings.Builder
		last := 0
		for _, m := range locs {
			if m[0] == 0 || strings.TrimSpace(rs[:m[0]]) == "" {
				continue // a bar needs a label before it
			}
			f := fill(rs[m[2]:m[3]])
			total := f + empty(rs[m[4]:m[5]])
			if f+empty(rs[m[4]:m[5]]) < 4 {
				continue
			}
			b.WriteString(strings.TrimRight(rs[last:m[0]], " ") + " ")
			if afterNum.MatchString(rs[m[1]:]) {
				// a number next to it says it already
			} else {
				b.WriteString(strconv.Itoa(f*100/total) + " percent")
			}
			last = m[1]
			changed = true
		}
		b.WriteString(rs[last:])
		return b.String()
	}
	runes := func(x string) int { return len([]rune(x)) }
	s = repl(barBracket, s, barBracket.FindAllStringSubmatchIndex(s, -1), runes, runes)
	s = repl(barBlock, s, barBlock.FindAllStringSubmatchIndex(s, -1), runes, runes)
	return strings.TrimRight(s, " "), changed
}

func arrows(t string) string {
	t = strings.NewReplacer("->", " to ", "=>", " to ", "→", " to ", "<-", " from ", "←", " from ").Replace(t)
	for strings.Contains(t, "  ") {
		t = strings.ReplaceAll(t, "  ", " ")
	}
	t = strings.TrimSpace(t)
	for _, b := range []string{"* ", "• "} {
		if strings.HasPrefix(t, b) {
			t = strings.TrimSpace(t[len(b):])
		}
	}
	return t
}

var exitLegend = regexp.MustCompile(`(?i)^[\[(<]?\s*((?:obvious )?exits?)\s*:?\s*([^\])>]*?)\s*[\])>]?$`)

var dirs = map[string]string{"n": "north", "s": "south", "e": "east", "w": "west", "ne": "northeast", "nw": "northwest",
	"se": "southeast", "sw": "southwest", "u": "up", "d": "down", "north": "north", "south": "south", "east": "east",
	"west": "west", "up": "up", "down": "down", "northeast": "northeast", "northwest": "northwest",
	"southeast": "southeast", "southwest": "southwest", "in": "in", "out": "out"}

// exits spells out an exit legend, only when every word is a direction.
func exits(t string) string {
	m := exitLegend.FindStringSubmatch(t)
	if m == nil || strings.TrimSpace(m[2]) == "" {
		return t
	}
	words := strings.FieldsFunc(m[2], func(r rune) bool { return r == ' ' || r == ',' || r == '|' })
	var out []string
	for _, w := range words {
		d, ok := dirs[strings.ToLower(w)]
		if !ok {
			return t
		}
		out = append(out, d)
	}
	return "Exits: " + strings.Join(out, ", ")
}

// innerRuns turns a run of 4 or more of one decoration character, between words, into a pause.
func innerRuns(t string) string {
	rs := []rune(t)
	var b strings.Builder
	for i := 0; i < len(rs); {
		j := i
		for j < len(rs) && rs[j] == rs[i] {
			j++
		}
		if j-i >= 4 && strings.ContainsRune("=-_*#~+", rs[i]) {
			out := strings.TrimRight(b.String(), " ")
			b.Reset()
			b.WriteString(out)
			for j < len(rs) && rs[j] == ' ' {
				j++
			}
			if out != "" && j < len(rs) {
				b.WriteString(", ")
			}
			i = j
			continue
		}
		b.WriteString(string(rs[i:j]))
		i = j
	}
	return b.String()
}

func hasRun(s string, n int) bool {
	rs := []rune(s)
	for i := 0; i < len(rs); {
		j := i
		for j < len(rs) && rs[j] == rs[i] {
			j++
		}
		if j-i >= n && rs[i] != ' ' {
			return true
		}
		i = j
	}
	return false
}
