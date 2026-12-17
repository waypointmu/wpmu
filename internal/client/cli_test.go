// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import "testing"

// --run and --pkg are found before any option reader can take what follows them.
func TestShellEntry(t *testing.T) {
	for _, tc := range []struct {
		args []string
		kind string
		at   int
	}{
		{[]string{"--run", "f.js", "instance=x", "--remote-port", "1"}, "--run", 0},
		{[]string{"--safe", "--pkg", "p", "--remote-inspect"}, "--pkg", 1},
		{[]string{"-n", "--run", "f"}, "", 0}, // -n is not a boot flag: the client's own start
		{[]string{"world", "--run"}, "", 0},
		{nil, "", 0},
	} {
		if kind, at := shellEntry(tc.args); kind != tc.kind || at != tc.at {
			t.Errorf("%v: %q %d", tc.args, kind, at)
		}
	}
}
