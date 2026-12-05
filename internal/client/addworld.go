// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/world"
)

// addworld.go is wpmu's /addworld: TF's (gtfparser.AddWorldCommand, the stdlib macro's port), plus
// per-world settings as name=value words after the address. They are the /worldset settings, so
// /addworld Typhon typhon.example.org 1701 game_type=cobramush lua_mode=mudlet defines the world and
// then runs /worldset Typhon game_type=cobramush lua_mode=mudlet. Only names wpmu knows are taken
// (addworldSetting): any other word, a macro file named a=b included, goes to TF as it always did.
// With no arguments in visual mode it opens a form instead (worlddlg.go).
// /addtiny, /addlp and the other shortcuts are stdlib macros that call /addworld, so they take the
// settings too.

// addworldSettings are the /worldset names /addworld takes besides the script limits.
var addworldSettings = map[string]bool{
	world.GameTypeSetting: true, "lua_mode": true, "lua_force_mudlet": true, tlsVar: true, builtinCmcpVar: true, "mudlet_push": true,
	"ui_place": true, emojiVar: true, emojitypeVar: true,
}

// addworldSetting reports whether word is name=value with a name /addworld takes.
func addworldSetting(word string) bool {
	n, _, ok := strings.Cut(word, "=")
	if !ok || !world.ValidSettingName(n) {
		return false
	}
	n = strings.ToLower(n)
	return addworldSettings[n] || world.IsScriptLimit(n)
}

// splitAddworld separates the trailing settings from TF's own arguments, and finds the world name
// (the first word that is not an option).
func splitAddworld(args string) (tfArgs, name string, pairs []string) {
	words := strings.Fields(args)
	end := len(words)
	for end > 0 && addworldSetting(words[end-1]) {
		end--
	}
	pairs = words[end:]
	if len(pairs) == 0 {
		return args, "", nil // nothing of ours: TF sees the line exactly as typed
	}
	for _, w := range words[:end] {
		if !strings.HasPrefix(w, "-") {
			name = w
			break
		}
	}
	return strings.Join(words[:end], " "), name, pairs
}

// adoptAddworld removes tf-lib's /addworld macro once the library is loaded, so the command below
// (which does what that macro does, through gtfparser's port of it) runs instead: a macro of a
// name always wins over a command. A visible /addworld, the player's own, is kept.
func (c *Client) adoptAddworld() {
	if m := c.in.FindMacro("addworld"); m != nil && m.Invisible {
		c.in.Undef("addworld")
	}
}

func (c *Client) installAddworld() {
	base := gtfparser.AddWorldCommand("addworld", "")
	c.in.RegisterCommand("addworld", func(in *gtfparser.Interp, args string) gtfparser.Value {
		if strings.TrimSpace(args) == "" && c.ui != nil && c.ui.Visual && !c.cfg.Headless {
			// no arguments: the form (worlddlg.go); TF would only print its usage
			if c.openWorldForm(nil) {
				return gtfparser.Int(1)
			}
			c.termNote("% /addworld: the window is too small for the form; give the world on the command line.")
		}
		tfArgs, name, pairs := splitAddworld(args)
		v := base(in, tfArgs)
		if len(pairs) == 0 || name == "" || !v.Truth() {
			return v
		}
		return c.cmdWorldset(in, name+" "+strings.Join(pairs, " "))
	})
}
