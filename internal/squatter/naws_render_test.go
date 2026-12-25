// SPDX-License-Identifier: GPL-3.0-or-later

package squatter

import (
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/head/control"
)

// The effective width owner switches live, on one open session with no reconnect: a render client in
// control rules the width the game is told (its own wrap already applied, the relay's wrap size not put
// on top); the relay or a client that sends only columns keeps the old rule (the relay's wrap size).
func TestRenderClientInChargeRulesTheWidthLive(t *testing.T) {
	fastTimers(t)
	h := newFakeHost(t)
	s := New(h, Options{Home: t.TempDir(), Heads: &remote.Server{}, LocalHead: "local"})
	h.sq = s
	s.active.Store(true)
	s.cfg.NAWS = NAWSActive
	s.local.cols = 80
	s.SetWrapSize(100) // /wrap 100 typed in the relay's own terminal
	id := s.SessionOpened(SessionMeta{World: "w"})
	if id == "" {
		t.Fatal("no session")
	}
	h.Do(func() { s.SessionCols(id, 80) }) // told 100 at connect (the relay's wrap)
	b := &backend{s: s}

	addHead := func(pid uint64) (string, fakePeer) {
		p := fakePeer{pid, "operator"}
		s.pmu.Lock()
		s.peers[pid] = &peerInfo{p: p, role: "operator"}
		s.pmu.Unlock()
		hid := string(remote.HeadID(p))
		s.ctl.mgr.Attach(control.Head{ID: hid, Role: head.Admin, Kind: control.ActorClient, Account: remote.DefaultAccount, Device: "d"})
		return hid, p
	}
	a, pa := addHead(1) // a render client
	bb, pb := addHead(2)
	c, pc := addHead(3)                                       // a head that only sends its columns (an older client)
	if err := b.ResizeNAWS(pa, id, 120, 40, 70); err != nil { // A wraps at 70
		t.Fatal(err)
	}
	if err := b.ResizeNAWS(pb, id, 150, 40, 150); err != nil { // B has wrap off: its columns
		t.Fatal(err)
	}
	if err := b.Resize(pc, id, 132, 40); err != nil {
		t.Fatal(err)
	}
	n := 0
	waitCols := func(cols int) {
		t.Helper()
		n++
		waitFor(t, "naws call", func() bool { c := h.nawsCalls(); return len(c) == n && c[n-1].cols == cols })
	}
	quiet := func(what string) {
		t.Helper()
		time.Sleep(4 * nawsDebounce())
		if got := len(h.nawsCalls()); got != n {
			t.Fatalf("%s: extra sends %v", what, h.nawsCalls())
		}
	}
	take := func(who string, force bool) {
		t.Helper()
		if err := s.ctl.mgr.Take(id, who, force); err != nil {
			t.Fatal(err)
		}
	}

	if got := s.computeNAWS(id); got != 100 { // 0: the relay's wrap size (relay in charge, as today)
		t.Fatalf("relay in charge: %d", got)
	}
	take(a, false)
	waitCols(70)                                              // 1: A in control: A's width, not the relay's 100
	if err := b.ResizeNAWS(pa, id, 120, 40, 60); err != nil { // 2: A's /wrap 60 while in control
		t.Fatal(err)
	}
	waitCols(60)
	take(bb, true)
	waitCols(150)                                             // 3: another render client takes over: B's settings win at once
	if err := b.ResizeNAWS(pa, id, 120, 40, 55); err != nil { // 4: A is only an observer now
		t.Fatal(err)
	}
	quiet("an observer's wrap changed the width")
	if err := s.ctl.mgr.Release(id, bb); err != nil { // 5: nobody's: the relay's rule again
		t.Fatal(err)
	}
	waitCols(100)
	take(c, true) // 6: a client that sends only columns: the relay's rule stays (no new send)
	quiet("a columns-only client took control")
	take(a, true)
	waitCols(55)      // 7: A again (its last wrap)
	s.SetWrapSize(90) // 8: the relay's own /wrap changes while A rules: nothing
	quiet("the relay's wrap changed under a render client")
	b.PeerLeft(pa) // 9: A goes away while in charge
	waitCols(90)
}
