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

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/gmcp/gnext"
	"github.com/waypointmu/waypointmu/gmcp/gnext/mux"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/swp/proto"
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
		c.Do(func(*gtfparser.Interp) { c.onKeys(s); c.afterTask() })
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
			c.Do(func(*gtfparser.Interp) { asked = len(c.asks) > 0 })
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
	c.Do(func(*gtfparser.Interp) {
		c.pkgManager().SetDeveloper("", true, gpAsker{c}, nil) // asked in the output, answered below
		c.afterTask()
	})
	wait("developer mode", func() bool {
		on := false
		c.Do(func(*gtfparser.Interp) { on = c.pkgManager().Developer() })
		return on
	})
	c.Do(func(in *gtfparser.Interp) { in.Exec("/attach " + addr + " " + codes[0]); c.afterTask() })
	var world string
	presented := func() bool {
		ok := false
		c.Do(func(*gtfparser.Interp) {
			for _, s := range c.order {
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
	c.Do(func(*gtfparser.Interp) {
		t.Logf("world %q, packages %v, subscribed %d", world, c.fg.gpv.world.Packages(), len(c.gnextClient().Subscribed(world)))
	})
	time.Sleep(time.Second)
	c.Flush()
	t.Log("terminal screen:\n" + scr.Text())

	// a second display with other capabilities, late
	p := &gpProbe{}
	key, _ := auth.GenerateKey()
	link := remote.NewLink(remote.LinkConfig{URL: "wss://" + addr, Key: key, PairCode: codes[1], DeviceName: "probe", Sink: p})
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
		Features: []string{"GNext.Core 1", "GNext.Cmd 1", "GNext.Subscribe 1", "GNext.Layout 1", "GNext.Package 1"}}
	link.GPlusJoin(p.session, caps)
	wait("the late display's welcome", func() bool { _, n := p.find("GNext.Core.Welcome"); return n > 0 })
	if err := link.GPlusSend(p.session, "GNext.Subscribe", []byte(`{"subs":[{"pkg":"Player.Place"}]}`)); err != nil {
		t.Fatal(err)
	}
	wait("the late display's places", func() bool { _, n := p.find(`Player.Place {"f"`); return n > 0 })

	// both send command id 1: each gets its own reply only
	time.Sleep(time.Second) // the new welcome the second display brought
	var verbs []string
	c.Do(func(*gtfparser.Interp) {
		w, _ := c.gnextClient().Welcome(world)
		for _, v := range w.Commands {
			// a verb with a required argument, sent without it: refused, nothing happens
			for _, spec := range v.Args {
				if spec.Required && !slices.Contains(verbs, v.Name) {
					verbs = append(verbs, v.Name)
				}
			}
		}
		t.Logf("catalogue: %d verbs, with required args: %v", len(w.Commands), verbs)
	})
	if len(verbs) > 0 {
		verb := verbs[0]
		replies := 0
		_, before := p.find("GNext.Cmd.Reply")
		c.Do(func(*gtfparser.Interp) {
			if _, err := c.gnextClient().Command(world, verb, nil, gnext.CmdOpts{}, func(r gnext.Reply, err error) {
				replies++
				t.Logf("terminal reply to %s: ok=%v err=%q %v", verb, r.OK, r.Err, err)
			}); err != nil {
				t.Error(err)
			}
		})
		_ = link.GPlusSend(p.session, "GNext.Cmd", []byte(`{"id":1,"cmd":"`+verb+`","args":{}}`))
		wait("both replies", func() bool {
			n := 0
			c.Do(func(*gtfparser.Interp) { n = replies })
			_, m := p.find("GNext.Cmd.Reply")
			return n == 1 && m == before+1
		})
		r, _ := p.find("GNext.Cmd.Reply")
		t.Log("probe reply: " + r)
	} else {
		t.Log("no verb with a required argument in the catalogue")
	}

	// what a display may not push through
	_ = link.GPlusSend(p.session, "GNext.Core.Welcome", []byte(`{}`))

	// detach and come back
	c.Do(func(in *gtfparser.Interp) { in.Exec("/attach suspend"); c.afterTask() })
	wait("screens gone while suspended", func() bool {
		gone := true
		c.Do(func(*gtfparser.Interp) {
			for _, s := range c.order {
				gone = gone && s.gpv == nil
			}
		})
		return gone
	})
	c.Do(func(in *gtfparser.Interp) { in.Exec("/attach resume"); c.afterTask() })
	wait("screens back after resume", presented)
}
