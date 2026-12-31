// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"slices"
	"time"
)

// attachecho.go: the engine sends back every line it is given, typed here, on another device or
// at the engine itself. Whether they are shown is this terminal's %kecho, as for a connection of
// its own. A line sent from here is never shown from the engine: %kecho has shown it already as
// it was typed, and what a script sends is not echoed on a direct connection either.

// attachEchoWait is how long a sent line waits for the engine's echo of it.
const attachEchoWait = 10 * time.Second

type attachSent struct {
	id, text string
	at       time.Time
}

func (st *attachState) noteSent(id, text string, now time.Time) {
	st.sent = slices.DeleteFunc(st.sent, func(x attachSent) bool { return now.Sub(x.at) > attachEchoWait })
	st.sent = append(st.sent, attachSent{id: id, text: text, at: now})
}

// attachShowsEcho reports whether an echo line of session id is shown here.
func (c *Client) attachShowsEcho(st *attachState, id, text string) bool {
	now := c.cfg.Now()
	i := slices.IndexFunc(st.sent, func(x attachSent) bool {
		return x.id == id && x.text == text && now.Sub(x.at) <= attachEchoWait
	})
	if i >= 0 {
		st.sent = slices.Delete(st.sent, i, i+1)
		return false
	}
	return c.in.TermSettings().Kecho
}
