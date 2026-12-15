// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	gnet "github.com/waypointmu/waypointmu/net"
	"github.com/waypointmu/wpmu/internal/ui"
)

func TestBusyLineDelayFramesAndEnd(t *testing.T) {
	c, scr, _ := newTestClient(t)
	now := time.Now()
	c.Do(func(*gtfparser.Interp) {
		c.busy.now = func() time.Time { return now }
		c.term.caps.UTF8, c.term.caps.Glyphs.Braille = true, true
	})
	t.Setenv("TERM", "xterm-256color")
	at := func(d time.Duration) (line, screen string) {
		c.Do(func(*gtfparser.Interp) {
			now = now.Add(d)
			c.Render()
			line, screen = c.ui.Busy, scr.Text()
		})
		return
	}
	const label = "Loading Typhon packages…"
	c.BusyBegin("p", label, 3)
	if line, _ := at(busyDelay - time.Millisecond); line != "" {
		t.Fatalf("shown before the delay: %q", line)
	}
	if line, screen := at(time.Millisecond); line != "⠋ "+label || !strings.Contains(screen, line) {
		t.Fatalf("line %q:\n%s", line, screen)
	}
	c.BusyUpdate("p", 2, "")
	if line, _ := at(busyFrame); line != "⠙ "+label+" 2 of 3" {
		t.Fatalf("next frame: %q", line)
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec("/set reduced_motion=on") })
	if line, _ := at(busyFrame); line != label+" 2 of 3" {
		t.Fatalf("reduced motion: %q", line)
	}
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/set reduced_motion=off")
		c.term.caps.UTF8, c.term.caps.Glyphs.Braille = false, false
	})
	if line, _ := at(0); line != `- Loading Typhon packages... 2 of 3` {
		t.Fatalf("ascii: %q", line)
	}
	c.BusyEnd("p")
	if line, screen := at(0); line != "" || strings.Contains(screen, "Typhon") {
		t.Fatalf("still there %q:\n%s", line, screen)
	}
	c.Do(func(*gtfparser.Interp) {
		sb := c.fgScreen().SB
		for i := range sb.Len() {
			if strings.Contains(ui.StripCells(sb.Phys(i)), "Typhon") {
				t.Error("the busy line reached the scrollback")
			}
		}
	})
}

// hangDialer never connects until the dial is cancelled or release is closed.
type hangDialer struct{ release chan struct{} }

func (d hangDialer) Dial(ctx context.Context, w World, tr *DialTrace) (*gnet.Conn, error) {
	select {
	case <-ctx.Done():
	case <-d.release:
	}
	return nil, &DialError{Addr: w.Host + " " + w.Port, Why: "Connection refused"}
}

func TestBusyLineWhileConnecting(t *testing.T) {
	d := hangDialer{release: make(chan struct{})}
	c, scr, _ := newTestClientWith(t, d)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld slow localhost 4000")
		in.Exec("/connect slow")
	})
	// nothing but the indicator's own ticks repaints from here on
	text := func() (s string) { c.Do(func(*gtfparser.Interp) { s = scr.Text() }); return }
	wait := func(shown bool) {
		t.Helper()
		for deadline := time.Now().Add(3 * time.Second); strings.Contains(text(), "Connecting to slow...") != shown; {
			if time.Now().After(deadline) {
				t.Fatalf("shown=%v never:\n%s", !shown, text())
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	wait(true)
	close(d.release)
	wait(false)
}

func TestBusyLineEndsOnDisconnect(t *testing.T) {
	c, _, _ := newTestClientWith(t, hangDialer{release: make(chan struct{})})
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld slow localhost 4000")
		in.Exec("/connect slow")
		in.Exec("/dc slow")
		c.busy.mu.Lock()
		defer c.busy.mu.Unlock()
		if len(c.busy.tasks) != 0 {
			t.Errorf("still busy: %v", c.busy.tasks)
		}
	})
}
