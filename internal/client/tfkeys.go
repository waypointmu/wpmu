// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import "github.com/waypointmu/waypointmu/tfe"

// keyDefaults gives Shift-Tab and F2 to F6 a macro that does nothing: the standard library binds these terminal
// keys to key_<name> macros it does not define, and pressing one would otherwise print an error.
// A script's own key_<name> replaces it.
func (c *Client) keyDefaults(in *tfe.Interp) {
	for _, k := range []string{"shift_tab", "f2", "f3", "f4", "f5", "f6"} {
		in.Exec("/def -q key_" + k + " = /test 1")
	}
}
