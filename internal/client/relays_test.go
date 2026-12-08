// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/ledger"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/swp/proto"
)

// attached is a wpmu attached (/attach) to the engine eng.
func attached(t *testing.T, eng *Client) (*Client, func() string) {
	t.Helper()
	hc, hscr, _ := newTestClient(t)
	addr := v(eng, "squatter_addr")
	dir := filepath.Join(wpmuHome(hc.cfg.HomeDir), "attach")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "known_engines"), []byte(addr+" "+v(eng, "squatter_fingerprint")+"\n"), 0o600)
	code := pairCode(t, eng, "operator")
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/attach " + addr + " " + code) })
	waitScreen(t, hc, hscr, "attached to "+addr)
	return hc, func() string { hc.Flush(); return hscr.Text() }
}

// dialed waits for d to be asked for a game: a connect that went elsewhere fails the test, not hangs it.
func dialed(t *testing.T, d *fakeDialer, what string) *nettest.Server {
	t.Helper()
	select {
	case srv := <-d.srv:
		return srv
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		return nil
	}
}

// /connect -r opens the world on the relay (the engine wpmu is attached to), and so does a plain
// /connect with %connect_via, except for an address of this computer; -L stays here.
func TestConnectOnTheRelay(t *testing.T) {
	eng, _, d := squatClient(t)
	hc, text := attached(t, eng)

	// a relay that is not paired is said so (asked first: a world still opening takes the foreground,
	// and the screen with the message)
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/connect -rnexus localhost 4004") })
	eventually(t, "the error", func() bool { return strings.Contains(text(), "no relay named nexus") })

	// the relay is named by the host /attach was given: 127.0.0.1
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/connect -r 127.0.0.1 localhost 4000") })
	dialed(t, d, "the engine to dial the game")
	world := "(unnamed1)@127.0.0.1"
	eventually(t, "the relay's world here", func() bool {
		ok := false
		hc.Do(func(*gtfparser.Interp) { ok = hc.sessions[world] != nil && hc.sessions[world].remote != nil })
		return ok
	})
	eventually(t, "the last relay recorded", func() bool {
		return ledger.Open(dataDirFor(hc.cfg.HomeDir)).String(ledger.TUI, "connect", "last_relay") == "127.0.0.1"
	})

	// -r without a relay name: the only (and last) relay
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/connect -r localhost 4001") })
	dialed(t, d, "-r without a relay name")

	// %connect_via: a plain /connect opens on the relay
	hc.Do(func(in *gtfparser.Interp) {
		in.Exec("/set connect_via=127.0.0.1")
		in.Exec("/connect mud.example 4002")
	})
	dialed(t, d, "the default relay to dial")

	// -L stays here, and so does this computer's own address: the default relay does not take it
	local := func(port string) {
		t.Helper()
		eventually(t, "a local world on port "+port, func() bool {
			ok := false
			hc.Do(func(*gtfparser.Interp) {
				for _, s := range hc.sessions {
					if s.remote == nil && s.World.Port == port {
						ok = true
					}
				}
			})
			return ok
		})
	}
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/connect -L mud.example 4003") })
	local("4003")
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/connect localhost 4005") })
	local("4005")
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/connect 127.0.0.1 4006") })
	local("4006")
	n := 0
	eng.Do(func(*gtfparser.Interp) { n = len(eng.sessions) })
	if n != 3 {
		t.Fatalf("the relay holds %d sessions, want 3", n)
	}
}

// A display asks the relay to reconnect an ended world (ext.head session.reconnect).
func TestRelayReconnectsAWorldForADisplay(t *testing.T) {
	eng, escr, d := squatClient(t)
	eng.Do(func(in *gtfparser.Interp) { in.Exec("/connect localhost 4000") })
	srv := <-d.srv
	srv.Send([]byte("First visit\r\n"))
	waitScreen(t, eng, escr, "First visit")

	key, _ := auth.GenerateKey()
	link := remote.NewLink(remote.LinkConfig{URL: "wss://" + v(eng, "squatter_addr"), Key: key, PairCode: pairCode(t, eng, "operator"),
		DeviceName: "gui", Fingerprint: v(eng, "squatter_fingerprint"), Sink: &nullSink{}})
	t.Cleanup(link.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := link.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	if !link.Has(remote.FeatSession) {
		t.Fatalf("feature session not agreed: %v", link.Info().Features)
	}
	old := link.Info().Sessions[0]
	if _, err := link.Reconnect(ctx, old.ID); err == nil || !strings.Contains(err.Error(), "still connected") {
		t.Fatalf("a live world: %v", err)
	}
	srv.Close()
	eventually(t, "the world ended", func() bool {
		for _, s := range link.Info().Sessions {
			if s.ID == old.ID && s.State == proto.StateEnded {
				return true
			}
		}
		return false
	})
	in, err := link.Reconnect(ctx, old.ID)
	if err != nil || in.ID == old.ID || in.Host != "localhost" || in.Port != 4000 {
		t.Fatalf("reconnect: %+v %v", in, err)
	}
	srv = <-d.srv
	srv.Send([]byte("Second visit\r\n"))
	eventually(t, "the new connection in the relay", func() bool {
		ok := false
		eng.Do(func(*gtfparser.Interp) { s := eng.sessions["(unnamed2)"]; ok = s != nil && s.open() })
		return ok
	})
}

// nullSink is a head that drops what it is delivered.
type nullSink struct{}

func (*nullSink) ID() head.ID                  { return "null" }
func (*nullSink) Kind() head.Kind              { return head.GUI }
func (*nullSink) Close(string)                 {}
func (*nullSink) Deliver([]head.Message) error { return nil }
