// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package client

import (
	"testing"

	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/ui"
)

// snapSink counts the model snapshots a remote head is delivered.
type snapSink struct {
	lineSink
	snaps int
}

func (s *snapSink) Deliver(b []head.Message) error {
	s.mu.Lock()
	for _, m := range b {
		if _, ok := m.Payload.(ui.Snapshot); ok {
			s.snaps++
		}
	}
	s.mu.Unlock()
	return s.lineSink.Deliver(b)
}

func (s *snapSink) count() int { s.mu.Lock(); defer s.mu.Unlock(); return s.snaps }

// An ext.head display (the WaypointMU Client) carried across /restart is a head of the new
// process: it is sent the new model at once and model.get is answered. Before, it was adopted as
// plain SWP and its screens froze.
func TestExtHeadCarriedAcrossRestart(t *testing.T) {
	ln, port := game(t)
	cmds := "/set squatter_port=0\n/set squatter_bind=127.0.0.1\n/relay on\n/addworld w localhost " + port + "\n/connect w"
	p := startProc(t, "GTF_TEST_CMDS="+cmds)
	g := acceptConn(t, ln)
	g.Write([]byte("before\r\n"))
	p.waitFor("before")
	code, fp, url := p.pairingInfo()
	key, _ := auth.GenerateKey()
	sink := &snapSink{}
	caps := display.GUICaps(100, 30, false)
	if err := pairKey(url, key, code, "gui"); err != nil {
		t.Fatal(err)
	}
	l := remote.NewLink(remote.LinkConfig{URL: url, Key: key, DeviceName: "gui", Fingerprint: fp, Display: &caps, Sink: sink})
	if err := l.Connect(bg(t)); err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	eventually(t, "the first snapshot", func() bool { return sink.count() >= 1 })
	n := sink.count()
	p.keys("/restart\r")
	p.waitGeneration(1)
	eventually(t, "a snapshot from the new process", func() bool { return sink.count() > n })
	n = sink.count()
	l.ModelGet()
	eventually(t, "model.get answered", func() bool { return sink.count() > n })
	g.Write([]byte("after\r\n"))
	eventually(t, "text after the restart", func() bool { return sink.has("after") })
	if in := l.Info(); in.State != remote.StateAttached {
		t.Fatalf("the link: %+v", in)
	}
}
