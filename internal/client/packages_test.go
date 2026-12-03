// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"testing"

	"github.com/itsnotyoutoday/waypointmu/lang/lua/mudlet"
	"github.com/itsnotyoutoday/waypointmu/swp/proto"
)

func TestMudletKeyOf(t *testing.T) {
	for in, want := range map[string][2]int{
		"\x1bOP":     {qtF1, 0},
		"\x1bOS":     {qtF1 + 3, 0},
		"\x1b[15~":   {qtF1 + 4, 0},
		"\x1b[24~":   {qtF1 + 11, 0},
		"\x1b[1;2P":  {qtF1, mudlet.ModShift},
		"\x1b[15;5~": {qtF1 + 4, mudlet.ModControl},
		"\x1bk":      {'K', mudlet.ModAlt},
	} {
		code, mods, ok := mudletKeyOf(in)
		if !ok || code != want[0] || mods != want[1] {
			t.Errorf("%q: %x %x %v, want %x %x", in, code, mods, ok, want[0], want[1])
		}
	}
	for _, in := range []string{"a", "\x1b[A", "\r", "\x1b[99~"} {
		if _, _, ok := mudletKeyOf(in); ok {
			t.Errorf("%q should stay TinyFugue's", in)
		}
	}
}

func TestMudletLinkCells(t *testing.T) {
	c := &Client{}
	cells := c.mudletLinkCells("w", []proto.Span{{S: "go "}, {S: "north", Link: "mudlet:3"}})
	if len(cells) != 8 || cells[0].L != 0 || cells[3].L == 0 || cells[7].L != cells[3].L {
		t.Fatalf("links: %+v", cells)
	}
	k := c.mx.links[cells[3].L]
	if k.mudletWorld != "w" || k.mudletHref != "mudlet:3" {
		t.Errorf("link: %+v", k)
	}
}
