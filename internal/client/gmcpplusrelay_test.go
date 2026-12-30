// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// An interactive wpmu that is also a relay: its own screen and an attached display share the game's
// GNext session. What the display does is never done, asked or installed here.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/gmcp/gnext/mux"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/tfe"
)

func TestGMCPPlusRelayWithItsOwnScreen(t *testing.T) {
	c, _, d := squatClient(t)
	c.Do(func(in *tfe.Interp) {
		in.Exec("/addworld w localhost 4000")
		in.Exec("/connect w")
	})
	g := &gpGame{t: t, srv: <-d.srv}
	g.srv.Send(nettest.IAC(telnet.WILL, telnet.OptGMCP))
	g.wait(`"GNext 1"`)
	g.send("GNext.Core.Welcome", map[string]any{"edition": 1, "limits": map[string]any{}})
	g.wait(`GNext.Core.Client {"classes":["cell","text"],"max_body":262144,"unsupported":["GNext.Package.Upload","GNext.Frame","GNext.Sound"],"widgets":["viewscreen"]}`)

	p := &gpProbe{}
	key, _ := auth.GenerateKey()
	if err := pairKey("wss://"+v(c, "squatter_addr"), key, pairCode(t, c, "operator"), "probe"); err != nil {
		t.Fatal(err)
	}
	link := remote.NewLink(remote.LinkConfig{URL: "wss://" + v(c, "squatter_addr"), Key: key, DeviceName: "probe", Fingerprint: v(c, "squatter_fingerprint"), Sink: p})
	t.Cleanup(link.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := link.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the session", 5*time.Second, func() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.session != "" })
	link.GPlusJoin(p.session, mux.Caps{Classes: []string{"graphical"},
		Features: []string{"GNext 1"}})
	g.wait(`GNext.Core.Client {"classes":["graphical","cell","text"],"widgets":["viewscreen"]}`)
	g.wait(`Core.Supports.Add ["GNext 1"]`)
	waitFor(t, "the welcome at the display", 5*time.Second, func() bool { _, n := p.find("GNext.Core.Welcome"); return n > 0 })

	// a package the display runs is the display's: the game hears of it, nothing happens here
	if err := link.GPlusSend(p.session, "GNext.Package.State", []byte(`{"id":"mu/game/gui","version":"1","state":"running"}`)); err != nil {
		t.Fatal(err)
	}
	g.wait(`"mu/game/gui"`)
	// what the display's packages listen for is asked of the game by the relay
	for _, say := range []struct{ names, want string }{
		{`["Space.Event.*"]`, `Core.Supports.Add ["Space.Event 1"]`},
		{`[]`, `Core.Supports.Remove ["Space.Event"]`},
	} {
		if err := link.GPlusSend(p.session, "GNext.Relay.Listen", []byte(`{"names":`+say.names+`}`)); err != nil {
			t.Fatal(err)
		}
		g.wait(say.want)
	}
	// the display's command is a message to the game, not a line typed here
	if err := link.GPlusSend(p.session, "GNext.Cmd", []byte(`{"id":7,"cmd":"ship.jump","args":{}}`)); err != nil {
		t.Fatal(err)
	}
	g.wait(`"cmd":"ship.jump"`)
	g.send("GNext.Cmd.Reply", map[string]any{"id": 1, "ok": true})
	waitFor(t, "the reply", 5*time.Second, func() bool { r, _ := p.find("GNext.Cmd.Reply"); return strings.Contains(r, `"id":7`) })
	c.Do(func(*tfe.Interp) {
		if c.kbLine != "" || len(c.asks) != 0 || len(c.pkgManager().Presented("w")) != 0 {
			t.Error("the relay acted for the display")
		}
	})

	// the game connection ends and the relay connects again: the display's screens close, and it
	// joins the new session, here before the game has turned GMCP on
	old := p.session
	g.srv.Close()
	waitFor(t, "closed with the game", 5*time.Second, func() bool { _, n := p.find("close"); return n > 0 })
	c.Do(func(in *tfe.Interp) { in.Exec("/connect w") })
	g = &gpGame{t: t, srv: <-d.srv}
	waitFor(t, "the new session", 5*time.Second, func() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.session != old })
	_, opened := p.find("open")
	link.GPlusJoin(p.session, mux.Caps{Classes: []string{"graphical"},
		Features: []string{"GNext 1"}})
	g.srv.Send(nettest.IAC(telnet.WILL, telnet.OptGMCP))
	g.wait(`"GNext 1"`)
	g.send("GNext.Core.Welcome", map[string]any{"edition": 1, "limits": map[string]any{}})
	waitFor(t, "opened again", 5*time.Second, func() bool { _, n := p.find("open"); return n > opened })

	// the display leaves: this screen's session goes on as before
	g.sent = nil
	link.Close()
	g.wait(`GNext.Core.Client {"classes":["cell","text"],"max_body":262144,"unsupported":["GNext.Package.Upload","GNext.Frame","GNext.Sound"],"widgets":["viewscreen"]}`)
}
