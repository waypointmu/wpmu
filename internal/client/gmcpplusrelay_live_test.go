// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// GMCP+ through a real relay: a `wpmu --headless` on this computer holding the GMCP+ test game, a
// terminal display with its own library and consent, and beside it a second display that speaks the
// protocol by hand. Run with WPMU_RELAY_ADDR (127.0.0.1:port) and WPMU_RELAY_CODES (two, comma
// separated).

import (
	"context"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/gmcp/gnext/mux"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

type gpProbe struct {
	mu      sync.Mutex
	got     []string
	session string
}

func (p *gpProbe) ID() head.ID     { return "probe" }
func (p *gpProbe) Kind() head.Kind { return head.GUI }
func (p *gpProbe) Close(string)    {}
func (p *gpProbe) Deliver(b []head.Message) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, m := range b {
		switch x := m.Payload.(type) {
		case remote.GPlusOpen:
			p.got = append(p.got, "open")
		case remote.GPlusData:
			p.got = append(p.got, x.Pkg+" "+string(x.Data))
		case remote.GPlusClose:
			p.got = append(p.got, "close "+x.Reason)
		case proto.SessionInfo:
			if x.State != proto.StateEnded {
				p.session = x.ID
			}
		}
	}
	return nil
}

func (p *gpProbe) find(prefix string) (string, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	found, n := "", 0
	for _, g := range p.got {
		if strings.HasPrefix(g, prefix) {
			found, n = g, n+1
		}
	}
	return found, n
}

func TestGMCPPlusThroughALiveRelay(t *testing.T) {
	addr, codes := os.Getenv("WPMU_RELAY_ADDR"), strings.Split(os.Getenv("WPMU_RELAY_CODES"), ",")
	if addr == "" || len(codes) != 2 {
		t.Skip("WPMU_RELAY_ADDR and WPMU_RELAY_CODES not set")
	}
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatal("only a relay on this computer")
	}
	scr := vt.New(160, 48)
	c, err := New(Config{Term: scr, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Interactive: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	keys := func(s string) {
		c.Do(func(*tfe.Interp) { c.onKeys(s); c.afterTask() })
		c.Flush()
	}
	wait := func(what string, f func() bool) {
		t.Helper()
		deadline := time.Now().Add(40 * time.Second)
		for !f() {
			if time.Now().After(deadline) {
				c.Flush()
				t.Fatalf("timed out: %s\n%s", what, scr.Dump())
			}
			asked := false
			c.Do(func(*tfe.Interp) { asked = len(c.asks) > 0 })
			if asked {
				c.Flush()
				for _, l := range strings.Split(scr.Text(), "\n") {
					if strings.Contains(l, "?") {
						t.Log("question: " + strings.TrimSpace(l))
					}
				}
				keys("y")
			}
			time.Sleep(60 * time.Millisecond)
		}
	}
	c.Do(func(*tfe.Interp) {
		c.pkgManager().SetDeveloper("", true, gpAsker{c}, nil) // asked in the output, answered below
		c.afterTask()
	})
	wait("developer mode", func() bool {
		on := false
		c.Do(func(*tfe.Interp) { on = c.pkgManager().Developer() })
		return on
	})
	c.Do(func(in *tfe.Interp) { in.Exec("/attach " + addr + " " + codes[0]); c.afterTask() })
	var world string
	presented := func() bool {
		ok := false
		c.Do(func(*tfe.Interp) {
			for _, s := range c.order() {
				if s.remote == nil || s.gpv == nil {
					continue
				}
				world = s.scriptWorld()
				if m := s.gpv.world.Model(); m != nil && m.Place.Kind != "" && slices.Contains(s.gpv.world.Packages(), "fspace/core") {
					ok = true
				}
			}
		})
		return ok
	}
	wait("screens in the attached terminal", presented)
	c.Do(func(*tfe.Interp) {
		t.Logf("world %q, packages %v, subscribed %d", world, c.fg().gpv.world.Packages(), len(c.gnextClient().Subscribed(world)))
	})
	time.Sleep(time.Second)
	c.Flush()
	t.Log("terminal screen:\n" + scr.Text())

	// a second display with other capabilities, late
	p := &gpProbe{}
	key, _ := auth.GenerateKey()
	if err := pairKey("wss://"+addr, key, codes[1], "probe"); err != nil {
		t.Fatal(err)
	}
	link := remote.NewLink(remote.LinkConfig{URL: "wss://" + addr, Key: key, DeviceName: "probe", Sink: p})
	t.Cleanup(link.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := link.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	if !link.Has(remote.FeatGPlus) {
		t.Fatal("the relay does not offer gplus")
	}
	caps := mux.Caps{Classes: []string{"graphical"}, Widgets: []string{"radar"},
		Features: []string{"GNext 1"}}
	link.GPlusJoin(p.session, caps)
	wait("the late display's welcome", func() bool { _, n := p.find("GNext.Core.Welcome"); return n > 0 })
	if err := link.GPlusSend(p.session, "GNext.Subscribe", []byte(`{"subs":[{"pkg":"Player.Place"}]}`)); err != nil {
		t.Fatal(err)
	}
	wait("the late display's places", func() bool { _, n := p.find(`Player.Place {"places"`); return n > 0 })

	// what a display may not push through
	_ = link.GPlusSend(p.session, "GNext.Core.Welcome", []byte(`{}`))

	// detach and come back
	c.Do(func(in *tfe.Interp) { in.Exec("/attach suspend"); c.afterTask() })
	wait("screens gone while suspended", func() bool {
		gone := true
		c.Do(func(*tfe.Interp) {
			for _, s := range c.order() {
				gone = gone && s.gpv == nil
			}
		})
		return gone
	})
	c.Do(func(in *tfe.Interp) { in.Exec("/attach resume"); c.afterTask() })
	wait("screens back after resume", presented)
}
