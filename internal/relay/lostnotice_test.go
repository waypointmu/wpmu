// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type lostCatch struct {
	mu sync.Mutex
	n  []LostNotice
}

func (c *lostCatch) hook(n LostNotice) { c.mu.Lock(); c.n = append(c.n, n); c.mu.Unlock() }
func (c *lostCatch) all() []LostNotice {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]LostNotice(nil), c.n...)
}

// The owner is told once, when the sweep at start finds a game the relay lost, and not again on
// the next sweep or the next start.
func TestLostHookToldOnceWhenFoundAtStart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "relay-history")
	sid, _ := crashedSpill(t, dir, "alice", 4000, lines(0, 50))
	second := spillBridge(t, func(c *Config) { c.HistoryDir = dir })
	var c lostCatch
	second.SetLostHook(c.hook)
	stop := make(chan struct{})
	defer close(stop)
	second.startSpill(stop)
	got := c.all()
	if len(got) != 1 || got[0].Session.ID != sid || got[0].Served || got[0].Kept == 0 {
		t.Fatalf("notices: %+v", got)
	}
	second.spills.sweep()
	if n := len(c.all()); n != 1 {
		t.Fatalf("told %d times in one run", n)
	}
	line := LostLine(got[0])
	for _, want := range []string{"game connection", "was lost", "Here is what was kept", "alice", "127.0.0.1:4000"} {
		if !strings.Contains(line, want) {
			t.Errorf("line lacks %q: %s", want, line)
		}
	}
}

// A window that comes back for the lost game is sent the kept tail and the owner is told what it got.
func TestLostHookToldWhenAWindowIsServed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "h")
	rig, _, tok := newFanRigMod(t, func(c *Config) { c.HistorySpill, c.HistoryDir = true, dir })
	rig.b.spills.release()
	text := lines(0, 200)
	sid, total := crashedSpill(t, dir, "alice", rig.port, text)
	rig.b.spills.relock()
	ks, err := openKeyStore(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	rig.b.spills.ks = ks
	rig.b.spills.set.sealer = gcmSealer{ks: ks, owner: rig.b.spills.ownerOf}
	var c lostCatch
	rig.b.SetLostHook(c.hook)
	rig.b.spills.sweep()
	conn, _ := rig.dialFan(t, tok, fanQuery("head=1&hid=a&history=1&from=0&session="+sid))
	f := startFan(conn)
	f.frame(t, "lost")
	if code := f.closed(t); code != StatusLost {
		t.Fatalf("closed with %d, want %d", code, StatusLost)
	}
	var served *LostNotice
	deadline := time.Now().Add(3 * time.Second)
	for served == nil && time.Now().Before(deadline) {
		for _, n := range c.all() {
			if n.Served {
				n := n
				served = &n
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if served == nil || served.Session.ID != sid || served.Kept != total {
		t.Fatalf("served notice: %+v (total %d)", served, total)
	}
	if l := LostLine(*served); !strings.Contains(l, "was lost") || !strings.Contains(l, "Here is what was kept") || !strings.Contains(l, "came back") {
		t.Fatalf("line: %s", l)
	}
}

func TestLostLineWording(t *testing.T) {
	base := LostSession{Host: "game.example", Port: 4201, World: "trek"}
	cases := []struct {
		n    LostNotice
		want []string
	}{
		{LostNotice{Session: base, Kept: 0}, []string{"was lost", "Nothing of its text was kept"}},
		{LostNotice{Session: base, Kept: 10, Served: true, Gap: "before"}, []string{"trek (game.example:4201)", "10 bytes", "older text it missed is gone"}},
		{LostNotice{Session: base, Kept: 10, Gap: "after"}, []string{"never written to disk", "Connect again"}},
	}
	for _, c := range cases {
		l := LostLine(c.n)
		if !strings.HasPrefix(l, "% relay: ") {
			t.Errorf("not in the client's line style: %s", l)
		}
		for _, w := range c.want {
			if !strings.Contains(l, w) {
				t.Errorf("%q lacks %q", l, w)
			}
		}
	}
}
