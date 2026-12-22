// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"testing"

	"github.com/waypointmu/wpmu/internal/relay"
)

// The owner reads a clear line, on the terminal, when a game connection was lost and the relay kept
// its tail; the line is posted to the engine (the relay calls the hook from its own goroutines).
func TestRelayLostHookShowsAnOwnerLine(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.relayLostHook(relay.LostNotice{
		Session: relay.LostSession{ID: "x", Owner: "alice", Host: "game.example", Port: 4201, World: "trek"},
		Kept:    1234,
	})
	waitScreen(t, c, scr, "the game connection to trek (game.example:4201) for alice was lost")
	waitScreen(t, c, scr, "Here is what was kept")
}
