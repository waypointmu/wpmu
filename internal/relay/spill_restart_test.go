// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build unix

package relay

// A spilling game across a restart (restart.go): it exists only where the program can replace itself in place.

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSpillCarriedGameContinuesTheSameFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "h")
	mod := func(c *Config) { c.HistorySpill, c.HistoryDir = true, dir }
	old, g, tok := newFanRigMod(t, mod)
	r := &spillRig{platformRig: old, g: g, tok: tok}
	old.b.spills.set.seg = 8 << 10
	r.hold(t)
	var all strings.Builder
	say := func(rg *spillRig, text string) {
		all.WriteString(text)
		rg.g.say(t, text)
		waitFor(t, func() bool { return rg.total() == int64(all.Len()) })
	}
	say(r, lines(0, 3000))
	files := len(segFiles(t, r.s.spill.dir))

	var ff fdFiles
	data, _, err := old.b.HandoffSave("1", ff.add)
	if err != nil {
		t.Fatal(err)
	}
	var head struct {
		Format   int
		Sessions []struct{ Spill bool }
	}
	if json.Unmarshal(data, &head) != nil || head.Format != 1 || len(head.Sessions) != 1 || !head.Sessions[0].Spill {
		t.Fatalf("handoff: %s", data[:min(len(data), 80)])
	}
	// the new program: the same directory, the same game
	fresh := newRig(t, mod)
	fresh.account("alice", "")
	if n, err := fresh.b.HandoffAdopt(data, ff.file); err != nil || n != 1 {
		t.Fatalf("adopt %d %v", n, err)
	}
	fresh.b.startSpill(make(chan struct{}))
	if len(fresh.b.LostSessions()) != 0 {
		t.Fatalf("a carried session is lost: %+v", fresh.b.LostSessions())
	}
	nr := &spillRig{platformRig: fresh, g: g, tok: fresh.token("alice", nil)}
	nr.sid = r.sid
	nr.s = fresh.b.sessionByID(r.sid)
	if nr.s == nil || nr.s.spill == nil || nr.s.spill.dir != r.s.spill.dir {
		t.Fatal("the carried session does not spill to the same directory")
	}
	fresh.port = old.port
	say(nr, lines(3000, 3000))
	nr.s.spill.flush(5 * time.Second)
	if n := len(segFiles(t, nr.s.spill.dir)); n <= files {
		t.Fatalf("%d segments, had %d: nothing was appended", n, files)
	}
	got, start := nr.s.spill.read(0, int64(all.Len()))
	if start != 0 || string(got) != all.String() {
		t.Fatalf("the files after the handoff do not hold the whole stream (start %d, %d of %d bytes)", start, len(got), all.Len())
	}
}
