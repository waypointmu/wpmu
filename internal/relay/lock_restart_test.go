// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build unix

package relay

// Saving a session for the next program (restart.go) exists only where the program can replace itself in place.

import (
	"encoding/json"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/head/control"
)

func TestLockRestartCarriesTheLeaseAndMakesNoNotice(t *testing.T) {
	rig, g, tok, _ := newLockRig(t)
	a, sid := lockHead(t, rig, g, tok, "a", "laptop", "")
	b, _ := lockHead(t, rig, g, tok, "b", "phone", sid)
	a.frame(t, "lock.state")
	b.frame(t, "lock.state")
	b.lock(t, "take", `,"force":true`)
	b.changed(t, "b")
	s := rig.session(t, sid)
	v := s.save(0)
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var back savedSession
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.Control == nil || back.Control.Controller != "b" || back.Control.Seq == 0 || len(back.Control.Records) == 0 || back.Control.Told != "a" {
		t.Fatalf("saved control: %+v", back.Control)
	}
	// the new program: the same lease, and the lease kept fresh while the head has not come back
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	b2 := NewBridge(rig.b.cfg, nil)
	var off time.Duration
	b2.now = func() time.Time { return time.Now().Add(off) }
	s2 := b2.load(back, c1)
	if got := s2.lock.Controller(sid); got != "b" {
		t.Fatalf("carried controller %q", got)
	}
	b2.sessions[s2.key] = s2
	var changes atomic.Int32
	s2.lock.Subscribe(func(control.Change) { changes.Add(1) })
	off = 100 * time.Second // past the lease, inside the restart window
	b2.sweepLocks()
	if got := s2.lock.Controller(sid); got != "b" || changes.Load() != 0 {
		t.Fatalf("a restart made the carried controller lose control: %q, %d changes", got, changes.Load())
	}
	off = 3 * time.Minute // it never came back
	b2.sweepLocks()
	if got := s2.lock.Controller(sid); got != "" {
		t.Fatalf("a controller that never came back kept control: %q", got)
	}
}
