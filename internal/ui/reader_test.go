// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package ui

import (
	"regexp"
	"strings"
	"testing"
)

// rdTerm records the bytes the reader screen writes.
type rdTerm struct {
	w, h int
	out  strings.Builder
}

func (r *rdTerm) Write(p []byte) (int, error) { return r.out.Write(p) }
func (r *rdTerm) Size() (int, int)            { return r.w, r.h }
func (r *rdTerm) take() string                { s := r.out.String(); r.out.Reset(); return s }

func newReaderUI() (*UI, *rdTerm) {
	t := &rdTerm{w: 80, h: 24}
	u := New(t)
	u.Visual, u.Reader = false, true
	return u, t
}

// addoc adds a line the way the client does.
func add(u *UI, s string) { addText(u, s) }

var absolute = regexp.MustCompile(`\x1b\[[0-9;]*[Hf]|\x1b\[[0-9]*J|\x1b\[\?25|\x1b\[[0-9]*[ABEFGd]`)

func TestReaderAppendsInOrderWithoutAddressing(t *testing.T) {
	u, tm := newReaderUI()
	u.Render() // first paint
	tm.take()
	add(u, "\x1b[31mfirst\x1b[0m")
	add(u, "\x1b[5mblink\x1b[0m second")
	u.Render()
	out := tm.take()
	if out != "first\r\nblink second\r\n" {
		t.Fatalf("got %q", out)
	}
	// a resize and a full redraw request write nothing at all
	tm.w, tm.h = 100, 30
	u.Resize()
	u.Redraw()
	u.Render()
	if out := tm.take(); out != "" {
		t.Fatalf("resize wrote %q", out)
	}
	add(u, "third")
	u.Render()
	if out := tm.take(); out != "third\r\n" || absolute.MatchString(out) {
		t.Fatalf("got %q", out)
	}
}

func TestReaderDecorationAndBlankRuns(t *testing.T) {
	u, tm := newReaderUI()
	for _, l := range []string{"======================", "=====< Deck 1 >=====", "┌──────────┐", "│ hello    │", "", "", "└──────────┘", "done"} {
		add(u, l)
	}
	u.Render()
	got := tm.take()
	want := "Deck 1\r\nhello\r\n\r\ndone\r\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestReaderLongLineIsOneLine(t *testing.T) {
	u, tm := newReaderUI()
	long := strings.Repeat("word ", 40)
	add(u, long)
	u.Render()
	if got := tm.take(); got != strings.TrimSpace(long)+"\r\n" {
		t.Fatalf("got %q", got)
	}
}

func TestReaderInputIsDiffed(t *testing.T) {
	u, tm := newReaderUI()
	u.Render()
	tm.take()
	u.In.Insert("he")
	u.Render()
	if got := tm.take(); got != "he" {
		t.Fatalf("first %q", got)
	}
	u.In.Insert("l")
	u.Render()
	if got := tm.take(); got != "l" {
		t.Fatalf("typed char: %q", got)
	}
	u.In.Insert("lo")
	u.Render()
	if got := tm.take(); got != "lo" {
		t.Fatalf("typed: %q", got)
	}
	u.Render()
	if got := tm.take(); got != "" {
		t.Fatalf("idle render wrote %q", got)
	}
	// delete the last character: move back and erase, nothing re-sent
	u.In.Delete(u.In.Point() - 1)
	u.Render()
	got := tm.take()
	if strings.Contains(got, "hell") || absolute.MatchString(got) {
		t.Fatalf("backspace: %q", got)
	}
	// output arrives while a line is half typed: the row is cleared, the line lands, the row comes back
	add(u, "ping")
	u.Render()
	if got := tm.take(); got != "\r\x1b[Kping\r\nhell" {
		t.Fatalf("output over input: %q", got)
	}
	// Enter: the typed text stays where it is and the line ends
	line := u.Submit()
	if line != "hell" {
		t.Fatalf("submitted %q", line)
	}
	u.Render()
	if got := tm.take(); got != "\r\n" {
		t.Fatalf("enter: %q", got)
	}
}

func TestReaderNoStatusOrBusy(t *testing.T) {
	u, tm := newReaderUI()
	u.SetStatus(statusLine(80, "STATUS"))
	u.Busy = "working"
	u.Render()
	if got := tm.take(); strings.Contains(got, "STATUS") || strings.Contains(got, "working") {
		t.Fatalf("got %q", got)
	}
}

func TestReaderCollapsesRepeats(t *testing.T) {
	u, tm := newReaderUI()
	u.RCollapse = true
	for i := 0; i < 4; i++ {
		add(u, "You hear a drip.")
	}
	add(u, "Something else.")
	u.Render()
	want := "You hear a drip.\r\n(the line above repeated 3 more times)\r\nSomething else.\r\n"
	if got := tm.take(); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

// A /connect puts the world's screen in front, and the game's first lines can arrive before the next
// render. They are written: a screen is counted from where it stood when it was switched to. (The
// e2e reader scenario lost the game greeting in most runs without this.) Lines that were on the
// screen at the switch are still not written again.
func TestScreenSwitchWritesLinesThatArriveBeforeTheRender(t *testing.T) {
	for _, reader := range []bool{true, false} {
		u, tm := newReaderUI()
		u.Reader = reader
		u.Render()
		tm.take()
		w := NewScreen("trek", 1000)
		var p AnsiParser
		u.AddLine(w, p.Parse("old line, already there"))
		u.SetScreen(w)
		u.AddLine(w, p.Parse("Reader game."))
		u.AddLine(w, p.Parse("second"))
		u.Render()
		out := tm.take()
		if !strings.Contains(out, "Reader game.") || !strings.Contains(out, "second") {
			t.Fatalf("reader=%v: the lines that arrived after the switch were not written: %q", reader, out)
		}
		if strings.Contains(out, "old line") {
			t.Fatalf("reader=%v: what was on the screen at the switch was written again: %q", reader, out)
		}
		// a later switch to the same screen starts again from where it stands then
		other := NewScreen("other", 1000)
		u.SetScreen(other)
		u.Render()
		tm.take()
		u.AddLine(w, p.Parse("while away"))
		u.SetScreen(w)
		u.Render()
		if out := tm.take(); strings.Contains(out, "while away") {
			t.Fatalf("reader=%v: a line from before the switch back was written: %q", reader, out)
		}
	}
}
