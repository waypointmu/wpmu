// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package keyname

import "testing"

func TestOf(t *testing.T) {
	for raw, want := range map[string]string{
		"\t": "tab", "\x1b[Z": "shift_tab", "\x1b": "esc", "\r": "enter", "\x1b[A": "up", "\x1bOB": "down",
		"\x1b[1;5C": "ctrl_right", "\x1b[15~": "f5", "\x18": "ctrl_x", "q": "q", "é": "é",
	} {
		if got, ok := Of(raw); !ok || got != want {
			t.Errorf("Of(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{"", "pasted text", "\x1b[99~", "\x7f"} {
		if got, ok := Of(raw); ok {
			t.Errorf("Of(%q) = %q, want none", raw, got)
		}
	}
}
