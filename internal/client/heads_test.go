// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/head"
)

func TestHeadsLocalAndRemote(t *testing.T) {
	c, _, _ := newTestClient(t)
	hs := c.Heads()
	if len(hs) != 1 || hs[0].ID != localHeadID || hs[0].Remote || hs[0].Role != head.Local {
		t.Fatalf("heads at start: %+v", hs)
	}
	h := &squatHost{c: c}
	c.Do(func(*gtfparser.Interp) { h.HeadJoined("swp:7", "dev1", "Phone", "viewer") })
	hs = c.Heads()
	if len(hs) != 2 || hs[1].ID != "swp:7" || !hs[1].Remote || hs[1].Role != head.Viewer || hs[1].Name != "Phone" {
		t.Fatalf("after join: %+v", hs)
	}
	c.Do(func(*gtfparser.Interp) { h.HeadLeft("swp:7", "disconnected") })
	if hs = c.Heads(); len(hs) != 1 {
		t.Fatalf("after leave: %+v", hs)
	}
}
