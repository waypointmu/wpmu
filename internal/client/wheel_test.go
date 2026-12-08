// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
)

// fillHistory echoes n numbered lines so there is history to scroll.
func fillHistory(c *Client, n int) {
	c.Do(func(in *gtfparser.Interp) {
		for i := 0; i < n; i++ {
			in.Exec("/echo history line " + itoa(i))
		}
	})
	c.Flush()
}

// In a terminal wpmu detected on the player's own computer (a clipboard tool there), %mouse auto asks
// for mouse reports over plain output too: the wheel scrolls wpmu's history (not the terminal's), a
// drag is wpmu's own selection, and the first report says so once. /set mouse=off gives the mouse
// back to the terminal. (Inside tmux and over SSH: wheel_tmux_test.go.)
func TestWheelScrollsPlainOutput(t *testing.T) {
	setTermEnv(t, map[string]string{"TERM": "xterm-256color"})
	t.Setenv("SSH_TTY", "")
	noLocalClipboard(t, true)
	c, _, scr := newProbeClient(t)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/set term_probe=off") })
	fillHistory(c, 100)
	var on, plain bool
	c.Do(func(*gtfparser.Interp) { on, plain = c.mouseOn, c.mousePlain })
	if !on || !plain {
		t.Fatalf("mouse over plain output: on %v plain %v", on, plain)
	}
	back := func() (n int) {
		c.Do(func(*gtfparser.Interp) { n = c.scrolledBack() })
		return
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys(sgr(64, 10, 5, "M")) }) // wheel up
	c.Flush()
	if got := back(); got != wheelLines {
		t.Fatalf("wheel up scrolled %d lines back, want %d", got, wheelLines)
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys(sgr(64, 10, 5, "M") + sgr(64, 10, 5, "M")) })
	if got := back(); got != 3*wheelLines {
		t.Fatalf("two more notches: %d lines back", got)
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys(sgr(65, 10, 5, "M")) }) // wheel down
	if got := back(); got != 2*wheelLines {
		t.Fatalf("wheel down: %d lines back", got)
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys(strings.Repeat(sgr(65, 10, 5, "M"), 5)) })
	if got := back(); got != 0 {
		t.Fatalf("wheel down to the bottom: %d lines back", got)
	}
	if text := inputOf(c); text != "" {
		t.Fatalf("wheel reports were typed: %q", text)
	}
	c.Flush()
	if n := strings.Count(scr.Text(), "wpmu has the mouse"); n != 1 {
		t.Fatalf("the mouse note shown %d times:\n%s", n, scr.Text())
	}
	// a drag selects and copies (wpmu's own selection), as it does with panels
	var copied string
	copyHook = func(s string) string { copied = s; return "test" }
	t.Cleanup(func() { copyHook = nil })
	c.Do(func(*gtfparser.Interp) {
		c.onKeys(sgr(0, 0, 3, "M"))
		c.onKeys(sgr(32, 12, 3, "M"))
		c.onKeys(sgr(0, 12, 3, "m"))
	})
	if !strings.HasPrefix(copied, "history line") {
		t.Fatalf("drag over plain output copied %q", copied)
	}
	// off: the terminal keeps the mouse
	c.Do(func(in *gtfparser.Interp) { in.Exec("/set mouse=off") })
	c.Flush()
	c.Do(func(*gtfparser.Interp) { on = c.mouseOn })
	if on {
		t.Fatal("/set mouse=off left mouse reporting on")
	}
	// visual off: wpmu draws no screen of its own, so the terminal keeps the mouse
	c.Do(func(in *gtfparser.Interp) { in.Exec("/set mouse=auto"); in.Exec("/visual off") })
	c.Flush()
	c.Flush()
	c.Do(func(*gtfparser.Interp) { on = c.mouseOn })
	if on {
		t.Fatal("mouse reporting on with visual off")
	}
}

// Without terminal detection (tests, headless, embedding) plain output leaves the mouse alone, as before.
func TestNoPlainMouseWithoutDetection(t *testing.T) {
	c, _, _ := newTestClient(t)
	fillHistory(c, 10)
	var on bool
	c.Do(func(*gtfparser.Interp) { on = c.mouseOn })
	if on {
		t.Fatal("mouse reporting on without a detected terminal")
	}
}

// The wheel over a gtf /panel whose content does not fit scrolls that panel, not the history.
func TestWheelScrollsAPanel(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		var b strings.Builder
		for i := 0; i < 60; i++ {
			b.WriteString("row" + itoa(i) + "\\n")
		}
		in.Exec("/panel -dock=right -w=20 side = " + b.String())
	})
	fillHistory(c, 80)
	waitScreen(t, c, scr, "row0")
	var x, y int
	c.Do(func(*gtfparser.Interp) {
		hl := c.hostLayout()
		p := hl.res.Places[gtfKey("side")]
		x, y = int(p.Box.X)+5, int(p.Box.Y)+3
	})
	c.Do(func(*gtfparser.Interp) { c.onKeys(sgr(65, x, y, "M")) }) // wheel down over the panel
	c.Flush()
	if strings.Contains(scr.Text(), "row0 ") || !strings.Contains(scr.Text(), "row3") {
		t.Fatalf("the panel did not scroll:\n%s", scr.Text())
	}
	var back int
	c.Do(func(*gtfparser.Interp) { back = c.scrolledBack() })
	if back != 0 {
		t.Fatalf("the wheel over a panel scrolled the history %d lines", back)
	}
}

func inputOf(c *Client) (s string) {
	c.Do(func(*gtfparser.Interp) { s = c.in.Input().Text() })
	return
}

// With nothing bound to them, PageUp and PageDown scroll the history.
func TestPageKeysScrollHistory(t *testing.T) {
	c, _, _ := newTestClient(t)
	fillHistory(c, 120)
	back := func() (n int) {
		c.Do(func(*gtfparser.Interp) { n = c.scrolledBack() })
		return
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b[5~") })
	c.Flush()
	if got := back(); got < 10 {
		t.Fatalf("PageUp scrolled back %d lines", got)
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b[6~") })
	if got := back(); got != 0 {
		t.Fatalf("PageDown left %d lines back", got)
	}
}

// A stray mouse report is never typed as text, and %cmcp_mouse off keeps reporting off even where
// a panel asks for it.
func TestMouseOffTypesNothingAndStaysOff(t *testing.T) {
	c, _, _ := newTestClient(t)
	var on bool
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/set cmcp_mouse=off")
		c.setMouse(true)
		on = c.mouseOn
		c.onKeys(sgr(0, 40, 20, "M") + sgr(0, 40, 20, "m"))
	})
	if on {
		t.Error("cmcp_mouse off still turned reporting on")
	}
	if got := inputOf(c); got != "" {
		t.Fatalf("a mouse report was typed: %q", got)
	}
}
