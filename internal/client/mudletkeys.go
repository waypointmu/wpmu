// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// mudletkeys.go: Mudlet key bindings (a package's KeyPackage, tempKey) in wpmu. A terminal
// reports few keys distinctly, so wpmu hands the Mudlet layer of the foreground world the function
// keys F1-F12 (with Shift, Alt and Ctrl when the terminal encodes them as xterm does) and
// Alt+letter; a binding that matches takes the key before TinyFugue sees it. Other keys (Ctrl
// letters, keypad keys, plain letters) stay TinyFugue's: its editor and /bind need them.

import (
	"strconv"
	"strings"

	"github.com/itsnotyoutoday/waypointmu/lang/lua/mudlet"
)

// Qt key codes (mudlet.key) of the keys wpmu passes on.
const qtF1 = 0x01000030

var fkeyFinal = map[string]int{"P": 1, "Q": 2, "R": 3, "S": 4}
var fkeyTilde = map[string]int{"15": 5, "17": 6, "18": 7, "19": 8, "20": 9, "21": 10, "23": 11, "24": 12}

// mudletKeyOf decodes one terminal key into a Qt key code and modifiers.
func mudletKeyOf(s string) (code, mods int, ok bool) {
	xmods := func(m string) int {
		n, err := strconv.Atoi(m)
		if err != nil || n < 2 {
			return 0
		}
		n--
		out := 0
		if n&1 != 0 {
			out |= mudlet.ModShift
		}
		if n&2 != 0 {
			out |= mudlet.ModAlt
		}
		if n&4 != 0 {
			out |= mudlet.ModControl
		}
		return out
	}
	switch {
	case len(s) == 3 && strings.HasPrefix(s, "\x1bO"):
		if n, ok := fkeyFinal[s[2:]]; ok {
			return qtF1 + n - 1, 0, true
		}
	case strings.HasPrefix(s, "\x1b[1;") && len(s) == 6:
		if n, ok := fkeyFinal[s[5:]]; ok {
			return qtF1 + n - 1, xmods(s[4:5]), true
		}
	case strings.HasPrefix(s, "\x1b[") && strings.HasSuffix(s, "~"):
		body := s[2 : len(s)-1]
		num, mod, _ := strings.Cut(body, ";")
		if n, ok := fkeyTilde[num]; ok {
			return qtF1 + n - 1, xmods(mod), true
		}
	case len(s) == 2 && s[0] == 0x1b:
		r := s[1]
		switch {
		case r >= 'a' && r <= 'z':
			return int(r - 'a' + 'A'), mudlet.ModAlt, true
		case r >= 'A' && r <= 'Z':
			return int(r), mudlet.ModAlt | mudlet.ModShift, true
		case r >= '0' && r <= '9':
			return int(r), mudlet.ModAlt, true
		}
	}
	return 0, 0, false
}

// mudletKey offers a key to the foreground world's Mudlet layer; true when a binding took it.
func (c *Client) mudletKey(s string) bool {
	if c.ls == nil || c.fg == nil {
		return false
	}
	l := c.ls.mudlet[c.fg.World.Name]
	if l == nil {
		return false
	}
	code, mods, ok := mudletKeyOf(s)
	if !ok {
		return false
	}
	if l.Key(code, mods) {
		c.scheduleRender()
		return true
	}
	return false
}
