// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"testing"

	"github.com/itsnotyoutoday/waypointmu/display"
)

// A Windows console sets no TERM, COLORTERM or LANG: layer 1 then reads xterm-256color, truecolor
// and UTF-8 (24-bit colour on Windows Terminal and conhost); what is set wins, and other systems
// are read as they are.
func TestTermEnvWindows(t *testing.T) {
	none := func(string) string { return "" }
	e := display.ParseEnv(termEnv("windows", none))
	if e.Term != "xterm-256color" || e.ColorTerm != "truecolor" || !e.UTF8 {
		t.Fatalf("windows console env: %+v", e)
	}
	caps := display.ResolveTerminal(display.TerminalInput{Env: func() display.Env { e.TTY = true; return e }(), Cols: 80, Rows: 24})
	if caps.Depth != display.Depth24 {
		t.Fatalf("depth %d, want 24-bit", caps.Depth)
	}
	set := map[string]string{"TERM": "vt100", "COLORTERM": "", "LC_ALL": "C"}
	e = display.ParseEnv(termEnv("windows", func(k string) string { return set[k] }))
	if e.Term != "vt100" || e.UTF8 {
		t.Fatalf("what the user set must win: %+v", e)
	}
	e = display.ParseEnv(termEnv("linux", none))
	if e.Term != "" || e.ColorTerm != "" || e.UTF8 {
		t.Fatalf("linux env changed: %+v", e)
	}
}
