// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package keyname names the byte sequences a terminal sends for a key.
package keyname

import "unicode/utf8"

// rawKeys names the terminal byte sequences wpmu's panel and window keys know.
var rawKeys = map[string]string{
	"\t": "tab", "\x1b[Z": "shift_tab", "\x1ba": "alt_a", "\x1b,": "alt_,", "\x1b.": "alt_.", "\x1b": "esc", "\r": "enter", "\n": "enter",
	"\x1b[A": "up", "\x1b[B": "down", "\x1b[C": "right", "\x1b[D": "left",
	"\x1bOA": "up", "\x1bOB": "down", "\x1bOC": "right", "\x1bOD": "left",
	"\x1b[H": "home", "\x1b[F": "end", "\x1bOH": "home", "\x1bOF": "end", "\x1b[5~": "pgup", "\x1b[6~": "pgdn",
	"\x1bOP": "f1", "\x1bOQ": "f2", "\x1bOR": "f3", "\x1bOS": "f4", "\x1b[12~": "f2", "\x1b[13~": "f3", "\x1b[14~": "f4", "\x1b[15~": "f5", "\x1b[17~": "f6",
	"\x1b[[B": "f2", "\x1b[[C": "f3", "\x1b[[D": "f4", "\x1b[[E": "f5", "\x1b[1;2Q": "f2",
	// modified arrows are named so a caller can swallow them
	"\x1b[1;2A": "shift_up", "\x1b[1;2B": "shift_down", "\x1b[1;2C": "shift_right", "\x1b[1;2D": "shift_left",
	"\x1b[1;3A": "alt_up", "\x1b[1;3B": "alt_down", "\x1b[1;3C": "alt_right", "\x1b[1;3D": "alt_left",
	"\x1b[1;5A": "ctrl_up", "\x1b[1;5B": "ctrl_down", "\x1b[1;5C": "ctrl_right", "\x1b[1;5D": "ctrl_left",
}

// Of gives the name of a raw key sequence: a table entry, a control character ("ctrl_x"), or a
// single printable character. ok is false for anything else (a paste, an unknown sequence): those
// are the input line's.
func Of(raw string) (string, bool) {
	if n, ok := rawKeys[raw]; ok {
		return n, true
	}
	if len(raw) == 1 && raw[0] < 0x20 {
		return "ctrl_" + string(rune('a'+raw[0]-1)), true
	}
	if utf8.RuneCountInString(raw) == 1 && raw[0] >= 0x20 && raw[0] != 0x7f {
		return raw, true
	}
	return "", false
}
