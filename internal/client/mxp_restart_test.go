// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package client

import "testing"

// /restart carries the game connection; the new process still shows MXP and Pueblo text as text
// (nothing the old process saw can turn markup on).
func TestRestartKeepsMarkupOff(t *testing.T) {
	r := newRig(t)
	srv := r.connect("w", "4000")
	srv.Send([]byte("This world is Pueblo 1.10 Enhanced.\r\n"))
	r.wait("Pueblo 1.10 Enhanced.")
	srv.Send([]byte("\x1b[1z&lt;A&gt; before\r\n"))
	r.wait("&lt;A&gt; before")
	if err := r.restart(false); err != nil {
		t.Fatal(err)
	}
	srv.Send([]byte("</xch_mudtext><b>Exits:</b> &lt;TL&gt; Turbolift\r\n"))
	r.wait("<b>Exits:</b> &lt;TL&gt; Turbolift")
}
