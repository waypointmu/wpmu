// SPDX-License-Identifier: GPL-3.0-or-later

package squatter

import (
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/head/control"
)

// Whoever controls decides the width the game is told (38 section 10b): when control moves, the
// game is sent the new controller's window size; an observer never changes it; TTYPE is not
// touched here at all.
func TestControlChangeResendsControllerWidth(t *testing.T) {
	fastTimers(t)
	h := newFakeHost(t)
	s := New(h, Options{Home: t.TempDir(), Heads: &remote.Server{}, LocalHead: "local"})
	h.sq = s
	s.active.Store(true)
	s.cfg.NAWS = NAWSActive
	s.local.cols = 80
	id := s.SessionOpened(SessionMeta{World: "w"})
	if id == "" {
		t.Fatal("no session")
	}
	h.Do(func() { s.SessionCols(id, 80) }) // the game was told 80 at connect

	addPeer := func(pid uint64, cols int) string {
		g := &gtfPeer{features: map[string]bool{FeatNAWS: true}, attached: map[string]bool{id: true},
			widths: map[string]int{id: cols}, lastInput: map[string]time.Time{id: {}}}
		p := fakePeer{pid, "operator"}
		s.pmu.Lock()
		s.peers[pid] = &peerInfo{p: p, role: "operator", gtf: g}
		s.pmu.Unlock()
		hid := string(remote.HeadID(p))
		s.ctl.mgr.Attach(control.Head{ID: hid, Role: head.Admin, Kind: control.ActorClient, Account: remote.DefaultAccount, Device: "d"})
		return hid
	}
	a := addPeer(1, 132) // takes control
	b := addPeer(2, 50)  // only looks

	calls := func() []nawsCall { return h.nawsCalls() }
	waitCols := func(n int, cols int) {
		t.Helper()
		waitFor(t, "naws call", func() bool { c := calls(); return len(c) == n && c[n-1].cols == cols })
	}

	if err := s.ctl.mgr.Take(id, a, false); err != nil {
		t.Fatal(err)
	}
	waitCols(1, 132) // assume: A's size

	// the observer resizes and types: nothing changes while A controls
	s.pmu.Lock()
	s.peers[2].gtf.widths[id], s.peers[2].gtf.lastInput[id] = 40, time.Now().Add(time.Hour)
	s.pmu.Unlock()
	s.nawsTouch(id)
	time.Sleep(4 * nawsDebounce())
	if n := len(calls()); n != 1 {
		t.Fatalf("an observer changed what the game is told: %v", calls())
	}

	// handoff to B: the game gets B's window size
	if err := s.ctl.mgr.Take(id, b, true); err != nil {
		t.Fatal(err)
	}
	waitCols(2, 40)

	// release: control returns to the holder, whose terminal is 80 wide
	if err := s.ctl.mgr.Release(id, b); err != nil {
		t.Fatal(err)
	}
	waitCols(3, 80)

	// the same width again sends nothing
	if err := s.ctl.mgr.Take(id, a, false); err != nil {
		t.Fatal(err)
	}
	waitCols(4, 132)
	if err := s.ctl.mgr.Release(id, a); err != nil {
		t.Fatal(err)
	}
	waitCols(5, 80)
	time.Sleep(4 * nawsDebounce())
	if n := len(calls()); n != 5 {
		t.Fatalf("extra sends: %v", calls())
	}
}

// squatter_naws=local is gtf's own terminal only: control moving does not overrule it.
func TestControlChangeKeepsNAWSLocal(t *testing.T) {
	fastTimers(t)
	h := newFakeHost(t)
	s := New(h, Options{Home: t.TempDir(), Heads: &remote.Server{}, LocalHead: "local"})
	h.sq = s
	s.active.Store(true)
	s.cfg.NAWS = NAWSLocal
	id := s.SessionOpened(SessionMeta{World: "w"})
	g := &gtfPeer{features: map[string]bool{FeatNAWS: true}, attached: map[string]bool{id: true}, widths: map[string]int{id: 150}}
	p := fakePeer{1, "operator"}
	s.peers[1] = &peerInfo{p: p, role: "operator", gtf: g}
	hid := string(remote.HeadID(p))
	s.ctl.mgr.Attach(control.Head{ID: hid, Role: head.Admin, Kind: control.ActorClient, Account: remote.DefaultAccount, Device: "d"})
	if err := s.ctl.mgr.Take(id, hid, false); err != nil {
		t.Fatal(err)
	}
	time.Sleep(4 * nawsDebounce())
	if c := h.nawsCalls(); len(c) != 0 {
		t.Fatalf("local policy was overruled: %v", c)
	}
}

// A WaypointMU head is a plain swp peer (no gtf extension): its window size reaches the game through
// squatter_naws, per policy; it used to be dropped, leaving the game with the relay terminal's width.
func TestPlainHeadResizeFeedsNAWS(t *testing.T) {
	fastTimers(t)
	h := newFakeHost(t)
	s := New(h, Options{Home: t.TempDir(), Heads: &remote.Server{}, LocalHead: "local"})
	h.sq = s
	s.active.Store(true)
	s.cfg.NAWS = NAWSActive
	s.local.cols = 232 // the relay's own terminal, wider than the head's window
	id := s.SessionOpened(SessionMeta{World: "w"})
	h.Do(func() { s.SessionCols(id, 232) })

	p := fakePeer{7, "operator"}
	s.pmu.Lock()
	s.peers[7] = &peerInfo{p: p, role: "operator"}
	s.pmu.Unlock()
	b := &backend{s: s}
	waitCols := func(n, cols int) {
		t.Helper()
		waitFor(t, "naws call", func() bool { c := h.nawsCalls(); return len(c) == n && c[n-1].cols == cols })
	}

	// the head resizes, but has not typed: the local terminal still has the latest input only after it
	// typed, so with no input anywhere the tie keeps the local width ...
	if err := b.Resize(p, id, 150, 40); err != nil {
		t.Fatal(err)
	}
	// ... until the head types: then it is the active client and the game is told its width
	s.pmu.Lock()
	s.peers[7].head.lastInput[id] = time.Now()
	s.pmu.Unlock()
	s.nawsTouch(id)
	waitCols(1, 150)

	// a dock opens: a narrower window is sent again, and the game gets the new count
	if err := b.Resize(p, id, 105, 40); err != nil {
		t.Fatal(err)
	}
	waitCols(2, 105)

	// the same width again sends nothing
	_ = b.Resize(p, id, 105, 40)
	time.Sleep(4 * nawsDebounce())
	if n := len(h.nawsCalls()); n != 2 {
		t.Fatalf("a repeated width was sent again: %v", h.nawsCalls())
	}

	// min policy: the smaller of the relay terminal and the head
	s.cfg.NAWS = NAWSMin
	_ = b.Resize(p, id, 120, 40)
	waitCols(3, 120)
}
