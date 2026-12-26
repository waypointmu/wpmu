// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"errors"
	"unicode/utf8"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/keys"
)

// scriptkeys.go: wpmu.keys in the terminal client. A terminal reports only some chords
// (keys.FromTerminal): Shift on a character, most Ctrl combinations beyond the letters, and the
// number pad outside application keypad mode never arrive as such.

// newScriptKeys is the registry of the chords scripts bind; their actions run on the loop.
func (c *Client) newScriptKeys() *keys.Registry {
	return keys.NewRegistry(func(fn func()) {
		c.run.Post(func(*gtfparser.Interp) {
			fn()
			c.afterTask()
		})
	})
}

// scriptKey gives one key to the bindings of the world in front; false: none took it. A key
// TinyFugue has a binding for stays TinyFugue's (tfTakesKey).
func (c *Client) scriptKey(seq string) bool {
	if c.sc == nil {
		return false
	}
	chord, ok := keys.FromTerminal(seq)
	if !ok || clientKey(chord) || c.tfTakesKey(seq) {
		return false
	}
	world := ""
	if s := c.fg(); s != nil {
		world = s.scriptWorld()
	}
	return c.sc.keys.DispatchIn(world, chord)
}

// clientKey reports a chord no package gets: typing and editing, and wpmu's own window keys.
func clientKey(chord string) bool {
	switch chord {
	case "Tab", "Shift+Tab", "Enter", "Esc", "Backspace", "Space", "Ctrl+o", "Ctrl+x":
		return true
	}
	return utf8.RuneCountInString(chord) == 1
}

// tfTakesKey reports whether TinyFugue does something with the sequence: a binding of it, except
// a stock one that only calls a /key_<name> nobody has defined (it just says the key is undefined).
func (c *Client) tfTakesKey(seq string) bool {
	for _, b := range c.in.Bindings() {
		if b.Seq != seq {
			continue
		}
		defined := func(name string) bool { return c.in.FindMacro(name) != nil }
		return keys.TFTakes(b.Macro.Body, b.Macro.Invisible, defined)
	}
	return false
}

// keyCommand runs a binding made with a command string, as a widget's button does.
func (c *Client) keyCommand(world, _, text string) error {
	if world == "" {
		world = c.ForegroundWorld()
	}
	if world == "" {
		return errors.New("no world to send to")
	}
	c.jsRunCommand(world, text)
	return nil
}

// Keys and KeyCommand implement lang/lua.KeysHost.
func (h *luaHost) Keys() *keys.Registry { return h.c.scripts().keys }

func (h *luaHost) KeyCommand(world, owner, text string) error {
	return h.c.keyCommand(world, owner, text)
}
