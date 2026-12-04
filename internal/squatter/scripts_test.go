// SPDX-License-Identifier: GPL-3.0-or-later

package squatter

import (
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/itsnotyoutoday/waypointmu/front/remote"
	"github.com/itsnotyoutoday/waypointmu/head"
)

// The ext.head side gets the sessions and the primary head (the head whose width squatter_naws
// chose; the terminal's own head when it is the terminal's) for feature scripts.
func TestScriptsPrimaryFollowsNAWS(t *testing.T) {
	now := time.Now()
	mk := func(policy, local string, headless bool) *Squatter {
		s := New(newFakeHost(t), Options{Home: t.TempDir(), Heads: &remote.Server{}, LocalHead: head.ID(local)})
		s.active.Store(true)
		s.cfg.NAWS = policy
		s.local.cols = 80
		s.SetNoLocal(headless)
		ss, err := s.newSession("s", SessionMeta{World: "w"}, 10)
		if err != nil {
			t.Fatal(err)
		}
		s.sessions["s"], s.order = ss, []string{"s"}
		return s
	}
	add := func(s *Squatter, id uint64, cols int, input time.Time) {
		g := &gtfPeer{features: map[string]bool{FeatNAWS: true}, attached: map[string]bool{"s": true}, widths: map[string]int{"s": cols}, lastInput: map[string]time.Time{"s": input}}
		s.peers[id] = &peerInfo{p: fakePeer{id, "operator"}, role: "operator", gtf: g}
	}
	cases := []struct {
		name, policy string
		headless     bool
		build        func(*Squatter)
		want         head.ID
	}{
		{"local policy: the terminal", NAWSLocal, false, func(s *Squatter) { add(s, 1, 200, now) }, "local"},
		{"active: the peer typed last", NAWSActive, false, func(s *Squatter) { add(s, 7, 200, now.Add(time.Second)) }, "swp:7"},
		{"active: nobody typed, the terminal", NAWSActive, false, func(s *Squatter) { add(s, 7, 200, time.Time{}) }, "local"},
		{"min: the narrow peer", NAWSMin, false, func(s *Squatter) { add(s, 3, 60, now); add(s, 4, 120, now) }, "swp:3"},
		{"max: the terminal is widest", NAWSMax, false, func(s *Squatter) { add(s, 3, 60, now) }, "local"},
		{"headless: the only display", NAWSMin, true, func(s *Squatter) { add(s, 5, 100, now) }, "swp:5"},
		{"headless, no display: the hub decides", NAWSMin, true, func(s *Squatter) {}, ""},
	}
	for _, tc := range cases {
		s := mk(tc.policy, "local", tc.headless)
		tc.build(s)
		if s.heads.Primary == nil || s.heads.Sessions == nil {
			t.Fatal("Primary and Sessions not set on the ext.head server")
		}
		if got := s.heads.Primary("s"); got != tc.want {
			t.Errorf("%s: primary %q, want %q", tc.name, got, tc.want)
		}
	}
	s := mk(NAWSActive, "local", false)
	if got := s.heads.Primary("nope"); got != "" {
		t.Errorf("unknown session: %q", got)
	}
	if got := s.heads.Sessions(); !slices.Equal(got, []string{"s"}) {
		t.Errorf("sessions %v", got)
	}
	if s.heads.Locked != nil {
		t.Error("Locked set, but wpmu has no takeover locks")
	}
}

// ScriptsChanged is asked for when a session is added or removed and when a NAWS evaluation runs
// (whose width it is may change without the width changing).
func TestScriptsChangedCalls(t *testing.T) {
	var posts atomic.Int32
	srv := &remote.Server{Post: func(func()) { posts.Add(1) }} // the work itself is the engine's (no hub here)
	s := New(newFakeHost(t), Options{Home: t.TempDir(), Heads: srv, LocalHead: "local"})
	s.active.Store(true)
	s.cfg.NAWS = NAWSActive
	id := s.SessionOpened(SessionMeta{World: "w"})
	if id == "" || posts.Load() != 1 {
		t.Fatalf("session added: %d ScriptsChanged", posts.Load())
	}
	s.nawsFire(id)
	if posts.Load() != 2 {
		t.Fatalf("NAWS evaluated: %d ScriptsChanged", posts.Load())
	}
	s.SessionEnded(id, "closed", "")
	if err := (&backend{s: s}).Dismiss(fakePeer{1, "admin"}, id); err != nil {
		t.Fatal(err)
	}
	if posts.Load() != 3 {
		t.Fatalf("session removed: %d ScriptsChanged", posts.Load())
	}
	// no ext.head served: nothing to tell
	q := New(newFakeHost(t), Options{Home: t.TempDir()})
	q.active.Store(true)
	q.SessionOpened(SessionMeta{World: "w"})
}
