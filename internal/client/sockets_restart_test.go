// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package client

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/net/nettest"
)

// connectAnother opens a second session of world on the rig's client and returns its server.
func (r *rig) connectAnother(world string, first *nettest.Server) *nettest.Server {
	r.t.Helper()
	exec(r.cur(), "/connect -a "+world)
	var srv *nettest.Server
	eventually(r.t, "the second connection", func() bool {
		r.d.mu.Lock()
		srv = r.d.srv[world]
		r.d.mu.Unlock()
		return srv != nil && srv != first
	})
	eventually(r.t, world+" #2 connected", func() bool {
		open := false
		r.cur().Do(func(*gtfparser.Interp) { s := r.cur().sess(world + "#2"); open = s != nil && s.open() && s.conn != nil })
		return open
	})
	return srv
}

// /restart with two sessions of one world carries both: each keeps its connection, its screen, its
// ordinal and label, and the foreground one is still the foreground; the state file is read by
// the same code that reads one from before several sessions per world (the ordinal is optional).
func TestRestartCarriesTwoSessionsOfOneWorld(t *testing.T) {
	r := newRig(t)
	one := r.connect("w", "4000")
	two := r.connectAnother("w", one)
	one.Send([]byte("line for one\r\n"))
	two.Send([]byte("line for two\r\n"))
	r.wait("line for two")
	exec(r.a, "/fg w")
	r.wait("line for one")
	exec(r.a, "/fg w#2")
	var plan RestartPlan
	r.a.Do(func(*gtfparser.Interp) { plan = r.a.RestartPlan() })
	var names []string
	for _, it := range plan.Carried {
		if it.Section == secSessions {
			names = append(names, it.Name)
		}
	}
	if len(plan.Ends) != 0 || strings.Join(names, ",") != "w,w#2" {
		t.Fatalf("plan carries %v, ends %v", names, plan.Ends)
	}
	if err := r.restart(false); err != nil {
		t.Fatal(err)
	}
	b := r.newClient()
	b.Do(func(*gtfparser.Interp) {
		s1, s2 := b.sess("w"), b.sess("w#2")
		if s1 == nil || s2 == nil || s1 == s2 || !s1.open() || !s2.open() || s1.ordinal() != 1 || s2.ordinal() != 2 || s2.label() != "w (2)" {
			t.Fatalf("sessions after restart: %v %v", s1, s2)
		}
		if b.fg() != s2 || b.wscreen("w") != s1.scr || b.wscreen("w#2") != s2.scr {
			t.Errorf("fg %v; screens %v", b.fg().label(), b.reg().ScreenNames())
		}
		if len(b.order()) != 2 || len(b.in.Worlds()) != 1 {
			t.Errorf("%d sessions, %d worlds", len(b.order()), len(b.in.Worlds()))
		}
		if p := b.registryVerify(); len(p) != 0 {
			t.Errorf("verify: %v", p)
		}
	})
	if socks := sockRows(b); len(socks) != 2 || socks[1].Ordinal != 2 || socks[1].Label != "w (2)" || socks[0].ID == socks[1].ID {
		t.Fatalf("sockets %+v", socks)
	}
	r.wait("line for two")
	if strings.Contains(r.scr.Text(), "line for one") {
		t.Fatalf("screens mixed:\n%s", r.scr.Dump())
	}
	// both connections work through the new process, each on its own screen
	one.Send([]byte("one again\r\n"))
	two.Send([]byte("two again\r\n"))
	r.wait("two again")
	b.Do(func(*gtfparser.Interp) { b.onKeys("to two\r") })
	two.Expect([]byte("to two\r\n"))
	exec(b, "/fg w")
	r.wait("one again")
	b.Do(func(*gtfparser.Interp) { b.onKeys("to one\r") })
	one.Expect([]byte("to one\r\n"))
}

// A state file from before several sessions per world has no ordinals: its sessions are the first
// of their worlds, and a session record with an ordinal of 0 or 1 reads as the first.
func TestRestartReadsAnOldStateWithoutOrdinals(t *testing.T) {
	var rec sessionRec
	if rec.Ord != 0 || max(rec.Ord, 1) != 1 {
		t.Fatalf("a record without ord is the first session")
	}
	if got := ordIf(&Session{ord: 0}); got != 0 {
		t.Fatalf("ordIf(first) = %d", got)
	}
	if got := ordIf(&Session{ord: 3}); got != 3 {
		t.Fatalf("ordIf(third) = %d", got)
	}
}

// The same with the squatter on: the relay's two sessions of the world keep their ids and their
// names ("w", "w (2)") and are bound to the right connections after the restart (the binds are
// keyed by the session's own key, not by the world's name alone).
func TestRestartCarriesTwoSessionsOfOneWorldWithTheSquatter(t *testing.T) {
	r := newSqRig(t)
	one := r.connect("w", "4000")
	r.squatterOn()
	two := r.connectAnother("w", one)
	a := r.a
	one.Send([]byte("one before\r\n"))
	two.Send([]byte("two before\r\n"))
	pc, key := pairPeer(t, a, "operator", "phone")
	eventually(t, "both sessions on the relay", func() bool { return len(pc.Sessions()) == 2 })
	idOne, idTwo := peerSession(t, pc, "w").ID, peerSession(t, pc, "w (2)").ID
	if idOne == idTwo {
		t.Fatal("one id for two sessions")
	}
	pc.Close()
	if err := r.restart(false); err != nil {
		t.Fatal(err)
	}
	b := r.newClient()
	eventually(t, "squatter listening again", func() bool { return v(b, "squatter_state") == "listening" })
	pc2 := r.redial(key, "phone")
	ss := map[string]string{}
	for _, s := range pc2.Sessions() {
		ss[s.Name] = s.ID
	}
	if len(ss) != 2 || ss["w"] != idOne || ss["w (2)"] != idTwo {
		t.Fatalf("sessions after the restart: %+v (were w=%s, w (2)=%s)", pc2.Sessions(), idOne, idTwo)
	}
	b.Do(func(*gtfparser.Interp) {
		s1, s2 := b.sess("w"), b.sess("w#2")
		if s1 == nil || s2 == nil || s1.squatID != idOne || s2.squatID != idTwo {
			t.Fatalf("binds: %v %v", s1, s2)
		}
		if p := b.registryVerify(); len(p) != 0 {
			t.Errorf("verify: %v", p)
		}
	})
	// each relay session carries its own connection's text
	if err := pc2.Attach(bg(t), idTwo, nil, 0); err != nil {
		t.Fatal(err)
	}
	two.Send([]byte("two after\r\n"))
	readUntil(t, pc2, func(l string) bool { return l == "game:two after" })
}
