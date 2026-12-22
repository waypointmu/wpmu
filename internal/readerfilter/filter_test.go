// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package readerfilter

import (
	"math/rand"
	"strings"
	"testing"
	"unicode"
)

func TestPlainRules(t *testing.T) {
	for _, c := range []struct{ in, want, rule string }{
		{"You are hit.\x07", "You are hit.", "T0-0"},
		{"=====< Deck 1 - Pathfinder >======", "Deck 1 - Pathfinder", "T0-4"},
		{"--- Unread Postings ---", "Unread Postings", "T0-3"},
		{"***** Welcome to Foo", "Welcome to Foo", "T0-3"},
		{"Name ---- Level ---- Class", "Name, Level, Class", "T0-2"},
		{"| Sword   | 12 |", "Sword, 12", "T0-5"},
		{"HP:   120/150     MP:  40/60", "HP: 120/150, MP: 40/60", "T0-7"},
		{"Hel\u200blo", "Hello", "T0-0"},
		{"<SAMP>Exits: n, e</SAMP>", "Exits: n, e", "T0-10"},
		{"Item\tQty\tPrice", "Item, Qty, Price", "T0-7"},
		// left alone
		{"You wait...", "You wait...", ""},
		{"Well :) <3 !!! ???", "Well :) <3 !!! ???", ""},
		{"a | b", "a | b", ""},
		{"-- More --", "-- More --", ""},
		{"<100hp 50m>", "<100hp 50m>", ""},
		{"1,234,567 and 12.50", "1,234,567 and 12.50", ""},
		{"héllo wörld 日本語", "héllo wörld 日本語", ""},
	} {
		r := Line(c.in, Plain)
		if !r.Keep || r.Text != c.want {
			t.Errorf("%q: got %q keep=%v, want %q", c.in, r.Text, r.Keep, c.want)
		}
		if c.rule != "" && !has(r.Rules, c.rule) {
			t.Errorf("%q: rules %v lack %s", c.in, r.Rules, c.rule)
		}
		if c.rule == "" && len(r.Rules) != 0 {
			t.Errorf("%q: rules %v, want none", c.in, r.Rules)
		}
	}
}

func has(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func TestDecorationOnlyLinesAreLeftOut(t *testing.T) {
	for _, in := range []string{"==============================", "+------+----+", "│ ─────── │", "|", "...", "┌──────┐", "*****"} {
		if r := Line(in, Plain); r.Keep {
			t.Errorf("%q kept as %q", in, r.Text)
		}
	}
	if r := Line("   ", Plain); !r.Keep || r.Text != "" {
		t.Errorf("a blank line stays blank: %+v", r)
	}
}

func TestOffOnlyCleans(t *testing.T) {
	r := Line("=====< Deck 1 >=====\x07", Off)
	if !r.Keep || r.Text != "=====< Deck 1 >=====" {
		t.Fatalf("%+v", r)
	}
}

func TestSummaryRules(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"HP [#######---]", "HP 70 percent"},
		{"MP [########--] 80%", "MP 80%"},
		{"HP ████░░░░", "HP 50 percent"},
		{"-> north door", "to north door"},
		{"* a rusty key", "a rusty key"},
		{"- 5 gold", "- 5 gold"},
		{"[Exits: n s u]", "Exits: north, south, up"},
		{"Exits: north, castle", "Exits: north, castle"},
		{"Mail -=-=-=-=- Inbox", "Mail, Inbox"},
		{"go west <- the hall", "go west from the hall"},
	} {
		r := Line(c.in, Summary)
		if r.Text != c.want {
			t.Errorf("%q: got %q, want %q (%v)", c.in, r.Text, c.want, r.Rules)
		}
	}
	// plain drops a bracketed bar (T0-2)
	if p := Line("HP [#######---]", Plain); p.Text != "HP" {
		t.Errorf("plain rewrote a bar: %q", p.Text)
	}
}

// letters and digits are never dropped (markup tags and controls aside)
func TestLettersAndDigitsSurvive(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	alpha := []rune("xy Z9 =-_*#~+|<>[]().:,   \t┌─│")
	for i := 0; i < 5000; i++ {
		n := 1 + rng.Intn(30)
		rs := make([]rune, n)
		for j := range rs {
			rs[j] = alpha[rng.Intn(len(alpha))]
		}
		in := string(rs)
		for _, lv := range []Level{Plain} {
			r := Line(in, lv)
			if got, want := alnum(r.Text), alnum(in); got != want {
				t.Fatalf("level %v %q: alnum %q -> %q", lv, in, want, got)
			}
		}
	}
}

func alnum(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func TestParseLevel(t *testing.T) {
	for in, want := range map[string]Level{"off": Off, "PLAIN": Plain, "summary": Summary, "": Plain, "junk": Plain} {
		if got := ParseLevel(in); got != want {
			t.Errorf("%q: %v", in, got)
		}
	}
}
