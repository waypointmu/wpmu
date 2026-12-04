// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
)

// A /connect typed in the foreground world brings the new world to the
// foreground (tf's opensock: xsock == fsock means CONN_FG).
func TestConnectFromForegroundTakesForeground(t *testing.T) {
	c, scr, d := newConnTest(t)
	exec(c, "/addworld A localhost 2", "/addworld B localhost 4", "/connect A")
	d.server(t, c, "A")
	waitScreen(t, c, scr, "% Connected to A.")
	exec(c, "/connect B")
	d.server(t, c, "B")
	waitScreen(t, c, scr, "% Connected to B.")
	var fg string
	c.Do(func(*gtfparser.Interp) { fg = c.ForegroundWorld() })
	if fg != "B" {
		t.Fatalf("foreground is %q, want B", fg)
	}
}

// A /connect run by a background world's trigger leaves the new world in the
// background: only the foreground's own commands move the foreground.
func TestConnectFromBackgroundTriggerStaysBackground(t *testing.T) {
	c, scr, d := newConnTest(t)
	exec(c, "/addworld A localhost 2", "/addworld B localhost 4", "/addworld C localhost 6",
		"/def -wA -t'open the next' opennext = /connect C", "/connect A")
	a := d.server(t, c, "A")
	waitScreen(t, c, scr, "% Connected to A.")
	exec(c, "/connect B")
	d.server(t, c, "B")
	waitScreen(t, c, scr, "% Connected to B.")
	a.Send([]byte("open the next\r\n"))
	d.server(t, c, "C")
	var fg string
	var socks []gtfparser.SocketInfo
	for range 100 {
		c.Do(func(*gtfparser.Interp) { fg = c.ForegroundWorld(); socks = c.Sockets() })
		if len(socks) == 3 {
			break
		}
		sleepMs(10)
	}
	if len(socks) != 3 || fg != "B" {
		t.Fatalf("foreground %q with %d sockets, want B with 3", fg, len(socks))
	}
}
