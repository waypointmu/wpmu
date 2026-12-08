// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/lang/js"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/perm"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
)

// relayworld.go: an attached world's script world is its relay identity (waypointmu
// docs/design/25 5.3): mpkg.RelayWorld(host, port, relay), "host:port @relay", the game's address
// as the relay connects to it and the relay's name here (the host /attach was given, the WaypointMU
// Client's default name for a relay). Its packages, package settings and data, Lua state, JS
// realms, window manager and GMCP tables are keyed by it, as in the WaypointMU Client, so both
// clients find the same things and renaming the world on the relay breaks nothing. The world keeps
// its TF name, <world>@<host>, for the status line and TF's commands; c.sessions holds the session
// under both names (the key as an alias), and c.scriptWorld turns a TF name into the key.

// scriptWorld is the world a session's scripts and packages know it by.
func (s *Session) scriptWorld() string {
	if s.key != "" {
		return s.key
	}
	return s.World.Name
}

// scriptWorld turns a world name (a TF name or already a script world) into the script world.
func (c *Client) scriptWorld(name string) string {
	if s := c.sessions[name]; s != nil && s.key != "" {
		return s.key
	}
	return name
}

// tfWorld turns a script world back into the TF name (the world's settings, its echo state).
func (c *Client) tfWorld(name string) string {
	if s := c.sessions[name]; s != nil {
		return s.World.Name
	}
	return name
}

// isAlias reports whether c.sessions' entry name is a session's key alias (not its TF name).
func isAlias(name string, s *Session) bool { return s != nil && name != s.World.Name }

// relayKeyMigrate moves what wpmu kept under an attached world's old key (its TF name,
// <world>@<host>, before the relay identity) to the relay identity, once: the package lists and
// package data (packages/<world>/), the Mudlet folder (mudlet/<world>/), JavaScript storage
// (js-storage/<world>/), saved element layouts (ui-layouts/<world>/), the panel layouts file, and
// the world's entries in activations.json (excluded and included worlds) and extensions.json. Each
// is first copied to <name>.pre-relaykey; nothing is moved onto something that already exists
// under the new key. On the loop, before the world's packages start.
func (c *Client) relayKeyMigrate(old, key string) {
	if old == "" || key == "" || old == key {
		return
	}
	home := wpmuHome(c.cfg.HomeDir)
	oldSafe, newSafe := mpkg.SafeWorld(old), mpkg.SafeWorld(key)
	stores := &js.Stores{Root: c.jsStorageDir()}
	storeDir := func(w string) string { return filepath.Dir(stores.Dir(perm.Principal{World: w, ID: "x"})) }
	moves := [][2]string{
		{filepath.Join(home, "packages", oldSafe), filepath.Join(home, "packages", newSafe)},
		{c.mudletHome(old), c.mudletHome(key)},
		{storeDir(old), storeDir(key)},
		{c.layoutStore(old).dir, c.layoutStore(key).dir},
		{c.layoutsPath(old), c.layoutsPath(key)},
	}
	moved := false
	for _, m := range moves {
		if m[0] == m[1] {
			continue
		}
		if _, err := os.Stat(m[0]); err != nil {
			continue
		}
		if _, err := os.Stat(m[1]); err == nil {
			c.privateLine("% " + key + ": " + m[1] + " exists already, so " + m[0] + " (the world's data under its old name) was left where it is")
			continue
		}
		if err := backupPath(m[0]); err != nil {
			c.privateLine("% " + key + ": could not back up " + m[0] + " (" + err.Error() + "); it was not moved")
			continue
		}
		_ = os.MkdirAll(filepath.Dir(m[1]), 0o700)
		if err := os.Rename(m[0], m[1]); err != nil {
			c.privateLine("% " + key + ": could not move " + m[0] + ": " + err.Error())
			continue
		}
		moved = true
	}
	if renameWorldKeys(filepath.Join(home, "packages", "activations.json"), oldSafe, newSafe, rewriteActivations) {
		moved = true
	}
	if renameWorldKeys(filepath.Join(home, "extensions.json"), oldSafe, newSafe, rewriteExtSwitches) {
		moved = true
		c.exts = nil // read again
	}
	if moved {
		c.privateLine("% " + old + ": its packages and data are now kept under the relay identity \"" + key +
			"\" (as the WaypointMU Client keeps them); the old copies are *.pre-relaykey")
	}
}

// backupPath copies a file or folder to <path>.pre-relaykey (kept if one is there already;
// copyTree, update_common.go).
func backupPath(p string) error {
	b := p + ".pre-relaykey"
	if _, err := os.Stat(b); err == nil {
		return nil
	}
	return copyTree(p, b)
}

// renameWorldKeys rewrites a JSON file's references to world oldSafe as newSafe through rw,
// keeping <file>.pre-relaykey first. It reports whether it changed the file.
func renameWorldKeys(path, oldSafe, newSafe string, rw func(map[string]any, string, string) bool) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var doc map[string]any
	if json.Unmarshal(b, &doc) != nil || !rw(doc, oldSafe, newSafe) {
		return false
	}
	if _, err := os.Stat(path + ".pre-relaykey"); err != nil {
		if os.WriteFile(path+".pre-relaykey", b, 0o600) != nil {
			return false
		}
	}
	nb, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return false
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, append(nb, '\n'), 0o600) != nil {
		return false
	}
	return os.Rename(tmp, path) == nil
}

// renameIn replaces old with new in a JSON list of strings.
func renameIn(v any, old, new string) (any, bool) {
	l, ok := v.([]any)
	if !ok {
		return v, false
	}
	changed := false
	for i, x := range l {
		if s, ok := x.(string); ok && strings.EqualFold(s, old) {
			l[i], changed = new, true
		}
	}
	return l, changed
}

// rewriteActivations: activations.json's world lists (excluded, included) and its per-world map.
func rewriteActivations(doc map[string]any, old, new string) bool {
	changed := false
	fix := func(acts any) {
		l, _ := acts.([]any)
		for _, a := range l {
			m, _ := a.(map[string]any)
			for _, k := range []string{"excluded", "included"} {
				if v, ok := m[k]; ok {
					var c bool
					m[k], c = renameIn(v, old, new)
					changed = changed || c
				}
			}
		}
	}
	fix(doc["global"])
	if ws, ok := doc["worlds"].(map[string]any); ok {
		for k, v := range ws {
			fix(v)
			if k == old {
				if _, taken := ws[new]; !taken {
					ws[new] = v
					delete(ws, k)
					changed = true
				}
			}
		}
	}
	return changed
}

// rewriteExtSwitches: extensions.json's per-world overrides.
func rewriteExtSwitches(doc map[string]any, old, new string) bool {
	ws, ok := doc["worlds"].(map[string]any)
	if !ok {
		return false
	}
	v, ok := ws[old]
	if !ok {
		return false
	}
	if _, taken := ws[new]; taken {
		return false
	}
	ws[new] = v
	delete(ws, old)
	return true
}

// installPackageCommands replaces tf's /package, /pkg and /mudletrepo (waypointmu lang/tf) with
// ones that name an attached world by its relay identity: the current world, and a -w naming an
// attached world by its TF name.
func (c *Client) installPackageCommands() {
	pkg := func(in *gtfparser.Interp, args string) gtfparser.Value {
		if mpkg.NeedsPlayer(args) && !tf.PlayerTyped(c, args, "package", "pkg") {
			c.echoLine(mpkg.NotTyped)
			return gtfparser.Int(0)
		}
		if c.answerByCommand(args) { // a game's question waiting above the input line
			return gtfparser.Int(1)
		}
		c.Packages().Package(c.packageCmdWorld(in), c.relayArgs(args))
		return gtfparser.Int(1)
	}
	c.in.RegisterCommand("package", pkg)
	c.in.RegisterCommand("pkg", pkg)
	c.in.RegisterCommand("mudletrepo", func(in *gtfparser.Interp, args string) gtfparser.Value {
		if mpkg.NeedsPlayerRepo(args) && !tf.PlayerTyped(c, args, "mudletrepo") {
			c.echoLine(mpkg.NotTyped)
			return gtfparser.Int(0)
		}
		c.Packages().MudletRepo(c.packageCmdWorld(in), c.relayArgs(args))
		return gtfparser.Int(1)
	})
}

// packageCmdWorld is the world a client command acts on (tf's commandWorld), as scripts name it.
func (c *Client) packageCmdWorld(in *gtfparser.Interp) string {
	w := c.CurrentWorld()
	if w == "" {
		w = in.CurrentWorld()
	}
	return c.scriptWorld(w)
}

// relayArgs rewrites a world named by its TF name after -w, -x or -i (the world options of
// /package) to its relay identity, quoted (it has a space). Other arguments are left as typed.
func (c *Client) relayArgs(args string) string {
	f := strings.Fields(args)
	changed := false
	for i := 0; i+1 < len(f); i++ {
		switch f[i] {
		case "-w", "-x", "-i":
			if k := c.scriptWorld(f[i+1]); k != f[i+1] {
				f[i+1] = `"` + k + `"`
				changed = true
			}
			i++
		}
	}
	if !changed {
		return args
	}
	return strings.Join(f, " ")
}
