// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"os/exec"
	"strings"
	"testing"
)

// The relay is a server that forwards connections. It uses nothing from the client engine, and
// that is what lets it become a small program of its own.
func TestRelayDoesNotLinkTheEngine(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range strings.Fields(string(out)) {
		if p == "github.com/waypointmu/waypointmu" || strings.HasPrefix(p, "github.com/waypointmu/waypointmu/") {
			t.Errorf("the relay now links %s", p)
		}
	}
}
