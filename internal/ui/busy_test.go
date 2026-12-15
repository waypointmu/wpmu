// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package ui

import (
	"strings"
	"testing"

	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

func TestBusyLineUpdatesInPlace(t *testing.T) {
	scr := vt.New(40, 10)
	u := New(scr)
	for _, s := range []string{"one", "two"} {
		u.AddLine(u.Scr, PlainCells(s, layout.Attr{}))
	}
	u.Render()
	before := scr.Text()
	for _, line := range []string{"| Loading… 1 of 3", "/ Loading… 2 of 3"} {
		u.Busy = line
		u.Render()
		rows := scr.Lines()
		if y := u.OutRows() - 1; !strings.HasPrefix(rows[y], line) || !strings.HasPrefix(rows[y-1], "two") {
			t.Fatalf("busy line not at the bottom of the output:\n%s", scr.Dump())
		}
		if strings.Count(scr.Text(), "Loading") != 1 {
			t.Fatalf("more than one busy line:\n%s", scr.Dump())
		}
	}
	if u.Scr.SB.Len() != 2 {
		t.Fatalf("the busy line reached the scrollback: %d lines", u.Scr.SB.Len())
	}
	u.Busy = ""
	u.Render()
	if scr.Text() != before {
		t.Fatalf("not gone:\n%s", scr.Dump())
	}
}

func TestBusyLineAbovePagerPrompt(t *testing.T) {
	scr := vt.New(40, 10)
	u := New(scr)
	u.PagerPrompt, u.Busy = "(more)", "Working…"
	u.Render()
	rows, y := scr.Lines(), u.OutRows()-1
	if !strings.HasPrefix(rows[y], "(more)") || !strings.HasPrefix(rows[y-1], "Working…") || u.CursorY != y {
		t.Fatalf("cursor %d:\n%s", u.CursorY, scr.Dump())
	}
}

func TestBusyLineCannotEscapeItsRow(t *testing.T) {
	got := StripCells(lineCells("a\x1b[2J\r\nb\u009bc", 40))
	if got != "a[2Jbc" {
		t.Fatalf("control characters kept: %q", got)
	}
	if c := lineCells("ab漢", 3); len(c) != 3 || c[2].R != ' ' {
		t.Fatalf("wide character cut: %v", c)
	}
}

func TestBusyLineNonVisual(t *testing.T) {
	scr := vt.New(40, 10)
	u := New(scr)
	u.SetVisual(false)
	u.In.Insert("look")
	u.Busy = "Loading…"
	u.Render()
	u.Render()
	if strings.Count(scr.Text(), "Loading… look") != 1 || u.CursorX != len([]rune("Loading… look")) {
		t.Fatalf("cursor %d:\n%s", u.CursorX, scr.Dump())
	}
	u.Busy = ""
	u.Render()
	if strings.Contains(scr.Text(), "Loading") || !strings.Contains(scr.Text(), "look") {
		t.Fatalf("not gone:\n%s", scr.Dump())
	}
}
