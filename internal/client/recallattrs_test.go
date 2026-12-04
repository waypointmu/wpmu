// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"strings"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

// lastRow returns the attribute summary of the lowest screen row that contains s (the newest
// copy), and whether there is one.
func lastRow(scr *vt.Screen, s string) (string, bool) {
	_, h := scr.Size()
	for y := h - 1; y >= 0; y-- {
		if strings.Contains(scr.Row(y), s) {
			return scr.AttrRow(y), true
		}
	}
	return "", false
}

// /recall shows lines with the attributes they were shown with; -a suppresses some, -ax all of
// them; output that does not go to the screen stays text.
func TestRecallKeepsAttributes(t *testing.T) {
	c, scr, _ := newTestClient(t)
	run := func(cmd string) {
		c.Do(func(in *gtfparser.Interp) { in.Exec(cmd) })
		c.Flush()
	}
	run("/echo -aBCred alpha red bold")
	run("/echo \x1b[34mbeta\x1b[0m blue word")
	run("/echo gamma plain")
	row := func(s string) string {
		t.Helper()
		a, ok := lastRow(scr, s)
		if !ok {
			t.Fatalf("no %q on screen:\n%s", s, scr.Text())
		}
		return a
	}
	shown, beta := row("alpha red bold"), row("beta blue word")
	if shown == "" || !strings.HasPrefix(beta, "0-3:") {
		t.Fatalf("the echoed lines: %q %q", shown, beta)
	}
	run("/recall -l /1 alpha*")
	if got := row("alpha red bold"); got != shown {
		t.Fatalf("recalled alpha %q, shown as %q", got, shown)
	}
	if got := row("Recall end"); got != "" {
		t.Fatalf("recall footer: %q", got)
	}
	run("/recall -l -q /1 beta*")
	if got := row("beta blue word"); got != beta {
		t.Fatalf("recalled beta %q, shown as %q", got, beta)
	}
	run("/echo zzz")
	run("/recall -l -q /1 gamma*")
	if got := row("gamma plain"); got != "" {
		t.Fatalf("recalled plain line: %q", got)
	}

	// numbered and time-stamped: the prefix is plain, the line keeps its attributes
	run("/echo zzz")
	run("/recall -l -q -t #/1 alpha*")
	if got := row("alpha red bold"); got == "" || strings.HasPrefix(got, "0-") || !strings.HasSuffix(got, strings.SplitN(shown, ":", 2)[1]) {
		t.Fatalf("numbered, stamped alpha: %q (shown %q)", got, shown)
	}

	// -aB drops the bold, keeps the colour; -aBCred drops both
	run("/echo zzz")
	run("/recall -l -q -aB /1 alpha*")
	if got := row("alpha red bold"); got == "" || got == shown {
		t.Fatalf("-aB: %q (shown %q)", got, shown)
	}
	run("/echo zzz")
	run("/recall -l -q -aBCred /1 alpha*")
	if got := row("alpha red bold"); got != "" {
		t.Fatalf("-aBCred: %q", got)
	}
	// -ax: the plain form
	run("/echo zzz")
	run("/recall -l -q -ax /1 alpha*")
	if got := row("alpha red bold"); got != "" {
		t.Fatalf("-ax: %q", got)
	}
	// redirected output is text
	var v string
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/def -i recget = /set rec=$(/recall -l /1 alpha*)")
		in.Exec("/recget")
		v = in.Var("rec")
	})
	if strings.Contains(v, "\x1b") || !strings.Contains(v, "alpha red bold") {
		t.Fatalf("$(/recall): %q", v)
	}
}

// The newest line with a text decides: a plain repeat of a coloured line recalls plain.
func TestRecallNewestLineWins(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/echo -aCgreen same text")
		in.Exec("/echo same text")
		in.Exec("/echo zzz")
		in.Exec("/recall -l -q /1 same*")
	})
	c.Flush()
	if got, _ := lastRow(scr, "same text"); got != "" {
		t.Fatalf("recalled: %q", got)
	}
}

// A game's coloured line comes back from /recall in its colours, as the trigger hilite left it.
func TestRecallWorldLineColours(t *testing.T) {
	c, scr, d := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w localhost 4000")
		in.Exec("/def -t'*dragon*' -aB drag")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Send([]byte("\x1b[31mA red dragon\x1b[0m roars.\r\nplain line\r\n"))
	waitScreen(t, c, scr, "plain line")
	shown, _ := lastRow(scr, "A red dragon roars.")
	if shown == "" {
		t.Fatal("the game line has no attributes")
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec("/recall 2") })
	waitScreen(t, c, scr, "Recall end")
	if got, _ := lastRow(scr, "A red dragon roars."); got != shown {
		t.Fatalf("recalled %q, shown %q", got, shown)
	}
	if got, _ := lastRow(scr, "plain line"); got != "" {
		t.Fatalf("plain line recalled as %q", got)
	}
}
