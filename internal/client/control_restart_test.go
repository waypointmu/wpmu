// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package client

// The control lease across /restart. It needs newSqRig, which restarts the program in place and so exists only where /restart does
// (restart_squatter_test.go); the other control tests (control_test.go) run everywhere.

import (
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/tfe"
)

// A restart carries the lease: the client that controls still does, nothing is announced, the
// numbering of changes goes on, and the new process's holder keeps its scripts paused for it.
func TestRestartKeepsTheControlLease(t *testing.T) {
	r := newSqRig(t)
	r.connect("w", "4000")
	r.squatterOnPlain(false)
	a := r.a
	exec(a, "/def -t'ping*' -w'w' trig = pong")
	key, _ := auth.GenerateKey()
	caps := display.GUICaps(120, 40, false)
	sink := &ctlSink{id: "A"}
	if err := enrolKey(a, key, pairCode(t, a, "operator"), "A"); err != nil {
		t.Fatal(err)
	}
	l := remote.NewLink(remote.LinkConfig{URL: "ws://" + v(a, "squatter_addr"), InsecureLoopback: true, Key: key, DeviceName: "A", Sink: sink, Display: &caps})
	t.Cleanup(l.Close)
	if err := l.Connect(ctx5(t)); err != nil {
		t.Fatal(err)
	}
	sid := l.Info().Sessions[0].ID
	if _, err := l.Assume(ctx5(t), sid); err != nil {
		t.Fatal(err)
	}
	eventually(t, "A controls", func() bool { st, _ := l.Controller(sid); return st.You })
	// Link.lockIn records the state first and hands the event to the sink after, so Controller() can say "you" a moment
	// before the sink has the assume announcement. Count from the announcement, not from the state, or that late delivery
	// is mistaken for a change the restart made.
	eventually(t, "A's sink has the assume announcement", func() bool { return len(sink.changes()) == 1 })
	n := len(sink.changes())
	if err := r.restart(false); err != nil {
		t.Fatal(err)
	}
	b := r.newClient()
	if b == nil {
		t.Fatal("no new client")
	}
	eventually(t, "the squatter listens again", func() bool { return v(b, "squatter_state") == "listening" })
	var seq uint64
	eventually(t, "the lease in the new process", func() bool {
		ok := false
		b.Do(func(*tfe.Interp) {
			ok = b.sq.sq.ControlOf(sid).Remote
			seq = b.sq.sq.Control().Export()[sid].Seq
		})
		return ok
	})
	if seq != 1 {
		t.Errorf("the change counter %d, want 1", seq)
	}
	var paused bool
	eventually(t, "automation paused in the new process", func() bool {
		b.Do(func(in *tfe.Interp) { paused = in.WorldAutomationPaused("w") })
		return paused
	})
	time.Sleep(150 * time.Millisecond)
	if got := len(sink.changes()); got != n {
		t.Errorf("a restart made %d change announcement(s): %+v", got-n, sink.changes()[n:])
	}
	if strings.Contains(r.scr.Text(), "Session control") {
		t.Errorf("a restart printed a control notice:\n%s", r.scr.Text())
	}
	// the carried head still holds it: it can give it back, and then the next change is number 2
	if _, err := l.ReleaseControl(ctx5(t), sid); err != nil {
		t.Fatal(err)
	}
	eventually(t, "released in the new process", func() bool {
		ok := false
		b.Do(func(in *tfe.Interp) { ok = !b.sq.sq.ControlOf(sid).Remote && !in.WorldAutomationPaused("w") })
		return ok
	})
	var seq2 uint64
	b.Do(func(*tfe.Interp) { seq2 = b.sq.sq.Control().Export()[sid].Seq })
	if seq2 != 2 {
		t.Errorf("the next change after the restart is number %d, want 2", seq2)
	}
}
