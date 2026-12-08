// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package client

import (
	"testing"

	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
)

// The game keeps the old process's GNext session and answers nothing to the same features, so the
// new process withdraws GNext and greets again; the welcome that follows is answered.
func TestRestartAsksForANewGNextSession(t *testing.T) {
	r := newRig(t)
	g := &gpGame{t: t, srv: r.connect("w", "4000")}
	g.srv.Send(nettest.IAC(telnet.WILL, telnet.OptGMCP))
	g.wait(`"GNext.Package 1"`)
	g.send("GNext.Core.Welcome", map[string]any{"edition": 1, "limits": map[string]any{}})
	g.wait(`Player.Place`)
	if err := r.restart(false); err != nil {
		t.Fatal(err)
	}
	g.sent = nil
	g.wait(`Core.Supports.Remove ["GNext.Core"]`)
	g.wait(`Core.Supports.Set [`)
	g.wait(`"GNext.Core 1"`)
	g.send("GNext.Core.Welcome", map[string]any{"edition": 1, "limits": map[string]any{}})
	g.wait(`Player.Place`)
}
