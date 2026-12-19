// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

// worldWith starts a client with one connected world, runs setup, and sends text from the game.
func worldWith(t *testing.T, setup []string, text string) (*Client, *vt.Screen) {
	t.Helper()
	c, scr, d := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	c.Do(func(in *gtfparser.Interp) {
		for _, s := range setup {
			in.Exec(s)
		}
	})
	srv.Send([]byte(text))
	time.Sleep(150 * time.Millisecond)
	c.Flush()
	time.Sleep(50 * time.Millisecond)
	c.Flush()
	return c, scr
}

func rowsOf(scr *vt.Screen) (rows []string) {
	for y := 0; y < 40; y++ {
		if y >= len(scr.Lines()) {
			break
		}
		rows = append(rows, strings.TrimRight(scr.Row(y), " "))
	}
	return
}

func hasRow(scr *vt.Screen, want string) bool {
	for _, r := range rowsOf(scr) {
		if r == want {
			return true
		}
	}
	return false
}

// %tabsize sets the tab stops of the text received.
func TestTabsizeApplies(t *testing.T) {
	_, scr := worldWith(t, []string{"/set tabsize=4"}, "a\tb\tc\r\n")
	if !hasRow(scr, "a   b   c") {
		t.Fatalf("tabs were not expanded to 4:\n%s", scr.Dump())
	}
}

// %emulation: ansi_strip drops the colour codes, print shows their text, debug shows control characters as ^X.
func TestEmulationModes(t *testing.T) {
	const in = "\x1b[1mBOLD\x1b[0m \x1b[31mRED\x1b[0m\r\n"
	cases := []struct {
		mode, want string
		attr       bool
	}{
		{"ansi_attr", "BOLD RED", true},
		{"ansi_strip", "BOLD RED", false},
		{"print", "[1mBOLD[0m [31mRED[0m", false},
		{"debug", "^[[1mBOLD^[[0m ^[[31mRED^[[0m^M", false},
	}
	for _, tc := range cases {
		_, scr := worldWith(t, []string{"/set emulation=" + tc.mode}, in)
		row := -1
		for y, r := range rowsOf(scr) {
			if r == tc.want {
				row = y
			}
		}
		if row < 0 {
			t.Fatalf("%s: no row %q:\n%s", tc.mode, tc.want, scr.Dump())
		}
		if got := scr.AttrRow(row) != ""; got != tc.attr {
			t.Fatalf("%s: coloured=%v, want %v (%q)", tc.mode, got, tc.attr, scr.AttrRow(row))
		}
	}
}

// %wrap=off still breaks at word boundaries (only the continuation indent is dropped).
func TestWrapOffBreaksAtWords(t *testing.T) {
	_, scr := worldWith(t, []string{"/set wrap=off", "/set wrapsize=12"}, "aaaa bbbb cccc dddd eeee\r\n")
	for _, want := range []string{"aaaa bbbb", "cccc dddd", "eeee"} {
		if !hasRow(scr, want) {
			t.Fatalf("no row %q (a word was split, or the continuation was indented):\n%s", want, scr.Dump())
		}
	}
}

// %status_height above 1 gives the status area that many rows.
func TestStatusHeightTwo(t *testing.T) {
	c, _ := worldWith(t, []string{"/set status_height=2"}, "hello\r\n")
	var h int
	c.Do(func(*gtfparser.Interp) { c.Render(); h = c.ui.StatH })
	if h != 2 {
		t.Fatalf("status rows = %d, want 2", h)
	}
}

// %cleardone empties the input window when a line is entered.
func TestClearDone(t *testing.T) {
	c, scr := worldWith(t, []string{"/set cleardone=on"}, "hello\r\n")
	for _, k := range []string{"one\r", "two\r"} {
		c.Do(func(*gtfparser.Interp) { c.onKeys(k) })
		c.Flush()
	}
	time.Sleep(100 * time.Millisecond)
	c.Flush()
	rows := rowsOf(scr)
	for _, r := range rows[len(rows)-3:] {
		if r != "" {
			t.Fatalf("the input window kept %q:\n%s", r, scr.Dump())
		}
	}
}

// %scroll=off: the window is a ring filled from the bottom row, with two blank rows after the newest line.
func TestScrollOffWrapsRound(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&b, "burst line %03d\r\n", i)
	}
	_, scr := worldWith(t, []string{"/set scroll=off"}, b.String())
	rows := rowsOf(scr)
	last := -1
	for y, r := range rows {
		if strings.HasPrefix(r, "burst line 040") {
			last = y
		}
	}
	if last < 0 || last+2 >= len(rows) || rows[last+1] != "" || rows[last+2] != "" || !strings.HasPrefix(rows[last+3], "burst line") {
		t.Fatalf("the newest line is not followed by two blank rows and the oldest (newest at row %d):\n%s", last, scr.Dump())
	}
	if !strings.HasPrefix(rows[0], "burst line") {
		t.Fatalf("output did not wrap round to the top:\n%s", scr.Dump())
	}
}
