// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// mudletkeys.go: Mudlet key bindings (a package's KeyPackage, tempKey) in wpmu. A terminal
// reports few keys distinctly. wpmu hands the Mudlet layer of the foreground world the function
// keys F1-F12 (with Shift, Alt and Ctrl when the terminal encodes them as xterm does) and
// Alt+letter or digit; a binding that matches takes the key before TinyFugue sees it.
//
// Other keys a terminal reports distinctly (Ctrl+letter, the arrows, Home, End, Page Up and Down,
// Insert, Delete, Shift+Tab, Alt with punctuation) reach a Mudlet binding only when TinyFugue has no
// use for them: no /bind (the library's kbbind.tf among them) is bound to the key or begins with it,
// and the key is not one TinyFugue's editor handles itself (Enter, Backspace, Tab, Escape). Plain
// letters are typing and stay TinyFugue's.

import (
	"strconv"
	"strings"

	"github.com/itsnotyoutoday/waypointmu/lang/lua/mudlet"
)

// Qt key codes (mudlet.key) of the keys wpmu passes on.
const (
	qtF1       = 0x01000030
	qtBacktab  = 0x01000002
	qtInsert   = 0x01000006
	qtDelete   = 0x01000007
	qtHome     = 0x01000010
	qtEnd      = 0x01000011
	qtLeft     = 0x01000012
	qtUp       = 0x01000013
	qtRight    = 0x01000014
	qtDown     = 0x01000015
	qtPageUp   = 0x01000016
	qtPageDown = 0x01000017
)

var fkeyFinal = map[string]int{"P": 1, "Q": 2, "R": 3, "S": 4}
var fkeyTilde = map[string]int{"15": 5, "17": 6, "18": 7, "19": 8, "20": 9, "21": 10, "23": 11, "24": 12}

// cursorFinal are the cursor keys' final bytes (CSI or SS3: "\x1b[A", "\x1bOA", "\x1b[1;5A").
var cursorFinal = map[byte]int{'A': qtUp, 'B': qtDown, 'C': qtRight, 'D': qtLeft, 'H': qtHome, 'F': qtEnd}

// editTilde are the editing keys sent as "\x1b[<n>~" (with ";<mods>" when modified).
var editTilde = map[string]int{"1": qtHome, "2": qtInsert, "3": qtDelete, "4": qtEnd, "5": qtPageUp, "6": qtPageDown, "7": qtHome, "8": qtEnd}

// xmods decodes xterm's modifier parameter (1 + Shift 1, Alt 2, Ctrl 4).
func xmods(m string) int {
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

// mudletKeyOf decodes one terminal key wpmu always offers to the Mudlet bindings (the function
// keys and Alt with a letter or digit) into a Qt key code and modifiers.
func mudletKeyOf(s string) (code, mods int, ok bool) {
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

// mudletKeyMore decodes the other keys a terminal reports distinctly (see the file comment);
// they reach a Mudlet binding only when TinyFugue has no use for them (tfUsesKey).
func mudletKeyMore(s string) (code, mods int, ok bool) {
	switch {
	case len(s) == 1:
		b := s[0]
		switch b {
		case '\b', '\t', '\n', '\r', 0x1b: // TinyFugue's editor: Backspace, Tab, Enter, Escape
			return 0, 0, false
		}
		if b >= 0x01 && b <= 0x1a {
			return int('A' + b - 1), mudlet.ModControl, true
		}
	case s == "\x1b[Z":
		return qtBacktab, mudlet.ModShift, true
	case len(s) == 3 && (strings.HasPrefix(s, "\x1b[") || strings.HasPrefix(s, "\x1bO")):
		if k, ok := cursorFinal[s[2]]; ok {
			return k, 0, true
		}
	case strings.HasPrefix(s, "\x1b[1;") && len(s) == 6:
		if k, ok := cursorFinal[s[5]]; ok {
			return k, xmods(s[4:5]), true
		}
	case strings.HasPrefix(s, "\x1b[") && strings.HasSuffix(s, "~") && len(s) > 3:
		num, mod, _ := strings.Cut(s[2:len(s)-1], ";")
		if k, ok := editTilde[num]; ok {
			return k, xmods(mod), true
		}
	case len(s) == 2 && s[0] == 0x1b:
		r := s[1]
		if r > ' ' && r < 0x7f && !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') &&
			r != '[' && r != 'O' {
			return int(r), mudlet.ModAlt, true
		}
	}
	return 0, 0, false
}

// tfUsesKey reports whether a TinyFugue binding is bound to the key, begins with it (a longer
// sequence it starts) or is a prefix of it.
func (c *Client) tfUsesKey(s string) bool {
	for _, b := range c.in.Bindings() {
		if strings.HasPrefix(b.Seq, s) || strings.HasPrefix(s, b.Seq) {
			return true
		}
	}
	return false
}

// mudletKey offers a key to the foreground world's Mudlet layer; true when a binding took it.
func (c *Client) mudletKey(s string) bool {
	if c.ls == nil || c.fg == nil {
		return false
	}
	l := c.ls.mudlet[c.fg.scriptWorld()]
	if l == nil {
		return false
	}
	code, mods, ok := mudletKeyOf(s)
	if !ok {
		code, mods, ok = mudletKeyMore(s)
		if !ok || !l.KeyBound(code, mods) || c.tfUsesKey(s) {
			return false
		}
	}
	if l.Key(code, mods) {
		c.scheduleRender()
		return true
	}
	return false
}
