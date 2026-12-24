// SPDX-License-Identifier: GPL-3.0-or-later

package squatter

import (
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/front/remote"
)

// The wrap width the player chose (/wrap N, /set wrapsize=N with %wrap on) is the width the game is
// told, whichever client is attached and whatever squatter_naws picks; clearing it (wrap off, wrapsize
// back at the default) gives the policy's width again; with it never set, nothing changes.
func TestWrapSizeIsTheWidthTheGameIsTold(t *testing.T) {
	fastTimers(t)
	h := newFakeHost(t)
	s := New(h, Options{Home: t.TempDir(), Heads: &remote.Server{}, LocalHead: "local"})
	h.sq = s
	s.active.Store(true)
	s.cfg.NAWS = NAWSActive
	s.local.cols = 80
	id := s.SessionOpened(SessionMeta{World: "w"})
	h.Do(func() { s.SessionCols(id, 80) }) // the game was told 80 at connect

	p := fakePeer{7, "operator"}
	s.pmu.Lock()
	s.peers[7] = &peerInfo{p: p, role: "operator"}
	s.pmu.Unlock()
	b := &backend{s: s}
	waitCols := func(n, cols int) {
		t.Helper()
		waitFor(t, "naws call", func() bool { c := h.nawsCalls(); return len(c) == n && c[n-1].cols == cols })
	}

	// a head's pane (150 columns) is the width until a wrap width is set
	if err := b.Resize(p, id, 150, 40); err != nil {
		t.Fatal(err)
	}
	s.pmu.Lock()
	s.peers[7].head.lastInput[id] = time.Now()
	s.pmu.Unlock()
	s.nawsTouch(id)
	waitCols(1, 150)

	s.SetWrapSize(100) // /wrap 100
	waitCols(2, 100)

	if err := b.Resize(p, id, 120, 40); err != nil { // the pane changed: the wrap width still rules
		t.Fatal(err)
	}
	time.Sleep(4 * nawsDebounce())
	if c := h.nawsCalls(); len(c) != 2 {
		t.Fatalf("a resize changed the wrap width's game: %v", c)
	}

	s.SetWrapSize(100) // the same again sends nothing
	s.SetWrapSize(60)  // /wrap 60
	waitCols(3, 60)

	s.SetWrapSize(0) // /wrap off: the pane's width again (120 now)
	waitCols(4, 120)
}
