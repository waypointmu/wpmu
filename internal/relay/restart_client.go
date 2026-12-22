// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"errors"
)

// Restarting through the program that hosts the bridge. When the bridge runs inside the client, an
// administrator's restart or update has to be the client's /restart, which also carries the
// client's own engine sessions and the squatter; the relay's exec handoff would drop those. The
// client hands the bridge a restarter. Without one (a relay that runs alone) the bridge restarts
// itself as before.

// ErrRestartUnavailable is returned by a restarter that cannot restart just now; the bridge then
// falls back to its own handoff.
var ErrRestartUnavailable = errors.New("the program that hosts this relay cannot restart in place")

// SetRestarter makes restart and update commands go through fn, which gets the command's id (to be
// reported as done by the new program, see HandoffSave).
func (b *Bridge) SetRestarter(fn func(command string) error) {
	b.mu.Lock()
	b.restarter = fn
	b.mu.Unlock()
}

// restartWith restarts as the administrator asked: through the host's restarter when there is one and
// it can, else by the relay's own handoff of exe.
func (b *Bridge) restartWith(exe, command string) error {
	b.mu.Lock()
	r := b.restarter
	b.mu.Unlock()
	if r != nil {
		err := r(command)
		if err == nil || !errors.Is(err, ErrRestartUnavailable) {
			return err
		}
		b.log.Warn("relay: restarting with the relay's own handoff instead of the client's restart: the client's engine sessions and the squatter do not come along", "why", err)
	}
	return b.Handoff(exe, command)
}

// takeDoneCommand returns, once, the command an adopted restart was carrying out.
func (b *Bridge) takeDoneCommand() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	c := b.doneCommand
	b.doneCommand = ""
	return c
}
