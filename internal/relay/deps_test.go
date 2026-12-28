// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"os/exec"
	"strings"
	"testing"
)

// The relay is a server that forwards connections. It uses nothing from the client engine, and
// that is what lets it become a small program of its own. The one thing it takes from the shared
// module is the control state machine (head/control, docs/design/38), which both the single-user
// relay and this bridge run; and net/route, how every client decides what kind of connection a game
// gets. What those packages themselves need is allowed, nothing else.
func TestRelayDoesNotLinkTheEngine(t *testing.T) {
	const mod = "github.com/waypointmu/waypointmu"
	deps := func(pkg string) []string {
		out, err := exec.Command("go", "list", "-deps", pkg).Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.Fields(string(out))
	}
	allowed := map[string]bool{}
	for _, shared := range []string{"/head/control", "/net/route"} {
		for _, p := range deps(mod + shared) {
			allowed[p] = true
		}
	}
	for _, p := range deps(".") {
		if (p == mod || strings.HasPrefix(p, mod+"/")) && !allowed[p] {
			t.Errorf("the relay now links %s", p)
		}
	}
}
