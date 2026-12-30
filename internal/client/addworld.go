// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"

	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/waypointmu/world"
)

// addworld.go is wpmu's /addworld: TF's (tfe.AddWorldCommand, the stdlib macro's port), plus
// per-world settings as name=value words after the address. They are the /worldset settings, so
// /addworld Typhon typhon.example.org 1701 game_type=cobramush lua_mode=mudlet defines the world and
// then runs /worldset Typhon game_type=cobramush lua_mode=mudlet. Only names wpmu knows are taken
// (addworldSetting): any other word, a macro file named a=b included, goes to TF as it always did.
// A name with spaces is given in quotes, as to TF's (the engine saves it with "_").
// Typed with no arguments it opens a form instead: cairn-gtf's /addworld macro (cairn-worlds.tf)
// calls wpmu_dialog("worlds-add") (worlddlg.go) then, and this command as /@addworld otherwise.
// /addtiny, /addlp and the other shortcuts are stdlib macros that call /addworld, so they take the
// settings too.

// addworldSettings are the /worldset names /addworld takes besides the script limits.
var addworldSettings = map[string]bool{
	world.GameTypeSetting: true, "lua_mode": true, "lua_force_mudlet": true, tlsVar: true, "mudlet_push": true,
	"ui_place": true, emojiVar: true, emojitypeVar: true,
	// retired and unused; still taken so an old /addworld line goes on defining its world
	"enable_builtin_cmcp2": true,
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

// addworldName is the world /addworld args defines: the first word that is not an option, read as
// the engine reads it, so that "Typhon Accords" in quotes is the world Typhon_Accords. tfArgs is
// only the fallback for a line whose quotes do not close, which the engine refuses.
func addworldName(tfArgs, args string) string {
	w, _, _, quoted := addworldNameWord(args)
	if !quoted || strings.TrimSpace(w) != w {
		return w
	}
	return spacedWorldName(w)
}

// addworldNameWord finds that word: its text without the quotes, where it is in args, and whether
// it was quoted. "" when there is none.
func addworldNameWord(args string) (word string, start, end int, quoted bool) {
	for i := 0; i < len(args); {
		if args[i] == ' ' || args[i] == '\t' {
			i++
			continue
		}
		var b []byte
		start, quoted = i, false
		for i < len(args) && args[i] != ' ' && args[i] != '\t' {
			// a quote opens at the start of a word, of a switch's value or of an option's value
			if args[i] != '"' || !(i == start || i == start+2 && args[start] == '-' || args[i-1] == '=') {
				b = append(b, args[i])
				i++
				continue
			}
			quoted = true
			for i++; i < len(args) && args[i] != '"'; i++ {
				if args[i] == '\\' && i+1 < len(args) && (args[i+1] == '"' || args[i+1] == '\\') {
					i++
				}
				b = append(b, args[i])
			}
			if i == len(args) {
				return "", 0, 0, false
			}
			i++
		}
		if args[start] != '-' {
			return string(b), start, i, quoted
		}
	}
	return "", 0, 0, false
}

// formArgs gives a typed /addworld the world name the form gives the same text: quotes, %, $, \
// and ; become "_" as blanks do (tfWorldName), and the name as typed is returned to be shown. args
// is unchanged, and display "", when there is nothing to change or a world is already named as the
// engine would name it (a saved world is never renamed).
func (c *Client) formArgs(args string) (out, name, display string) {
	word, start, end, _ := addworldNameWord(args)
	engine := addworldName("", args)
	name = tfWorldName(engine)
	if name == engine || strings.HasPrefix(name, "-") {
		return args, "", ""
	}
	if _, ok := c.in.World(engine); ok {
		return args, "", ""
	}
	return args[:start] + name + args[end:], name, strings.TrimSpace(word)
}

// spacedWorldName is the world name the engine gives a quoted name with spaces (/addworld).
func spacedWorldName(name string) string { return strings.Join(strings.Fields(name), "_") }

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
	name = addworldName(strings.Join(words[:end], " "), args)
	return strings.Join(words[:end], " "), name, pairs
}

func (c *Client) installAddworld() {
	base, _ := c.in.Command("addworld") // the engine's own
	c.in.RegisterCommand("addworld", func(in *tfe.Interp, args string) tfe.Value {
		tfArgs, name, pairs := splitAddworld(args)
		display, mapped := "", ""
		if in.Typed() {
			tfArgs, mapped, display = c.formArgs(tfArgs)
		}
		if mapped != "" {
			name = mapped
		}
		v := base(in, tfArgs)
		if display != "" && v.Bool() {
			c.setWorldDisplay(mapped, display) // as the form keeps it
		}
		if len(pairs) == 0 || name == "" || !v.Bool() {
			return v
		}
		return c.cmdWorldset(in, name+" "+strings.Join(pairs, " "))
	})
}
