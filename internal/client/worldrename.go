// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// worldrename.go: a world renamed while it is open (/renameworld, the world form, a peer's world edit).
// The TF record is renamed by the interpreter, which then notifies "renameworld"; everything wpmu
// and the engine keep by the world's name follows here, on the loop, in one piece of work, so the
// connection, its screen and scrollback, its scripts and packages, its layouts and what attached
// displays see all go by the new name before anything else runs.

import (
	"errors"
	"fmt"
	"os"
)

// worldRenamed moves everything keyed by world old to newName. The TF record is renamed already.
func (c *Client) worldRenamed(old, newName string) {
	if old == "" || newName == "" || old == newName {
		return
	}

	// the session and its screen: the registry moves the name (the script-key alias stays put)
	s := c.sess(old)
	if extra := c.worldSessions(old); len(extra) > 0 {
		// every session of the world follows: the first keeps the plain name, the others "name#N"
		for _, x := range extra {
			oldKey := x.sockKey()
			x.World.Name = newName
			newKey := x.sockKey()
			if x.ordinal() > 1 {
				if scr, ok := c.reg().MoveScreen(oldKey, newKey); ok && scr != nil {
					scr.Name = newKey
				}
				if c.bf.st != nil {
					_ = c.bf.st.Rename(oldKey, newKey)
				}
			}
		}
		c.reg().RenameWorldSessions(old, newName)
		if c.xsock != nil && c.xsock.World.Name == newName {
			c.xworld = newName
		}
	} else if s != nil {
		if rec := c.reg().Rename(old, newName); rec != nil {
			rec.World = newName
		}
		s.World.Name = newName
	}
	if scr, ok := c.reg().MoveScreen(old, newName); ok && scr != nil {
		scr.Name = newName
	}
	if c.xworld == old {
		c.xworld = newName
	}

	// everything else keyed by the world's name, in the order it registered (worldstores.go)
	c.rnMudlet, c.rnExtra = false, nil
	var errs []error
	for _, e := range c.reg().RenameWorld(old, newName) {
		errs = append(errs, fmt.Errorf("%s: %w", e.Store, e.Err))
	}
	for _, n := range c.rnExtra {
		errs = append(errs, fmt.Errorf("%s: %w", n.what, n.err))
	}
	mudletMode := c.rnMudlet
	c.rnExtra = nil

	if mudletMode && s != nil {
		c.luaRuntime(newName)
		c.echoLine("% " + newName + " runs Mudlet mode: its Lua started again under the new name.")
	}

	// attached displays: the squatter tells them the session's new name (session.state)
	for _, x := range c.worldSessions(newName) {
		if x.squatID != "" && c.sq != nil && c.sq.active() {
			c.sq.sq.RenameSession(x.squatID, newName)
			c.squatWorldRef(x) // a rename keeps the id; it saves a temp world
		}
	}
	if s != nil && len(c.worldSessions(newName)) == 0 && s.squatID != "" && c.sq != nil && c.sq.active() {
		c.sq.sq.RenameSession(s.squatID, newName)
		c.squatWorldRef(s)
	}
	for _, e := range errs {
		c.echoLine("% Renaming " + old + " to " + newName + ": " + e.Error())
	}
	c.scheduleRender()
}

// jsWorldRenamed moves the JavaScript stage's world: runtimes and their realms, storage, widget
// trees and window manager, /js consoles, and the grants.
func (c *Client) jsWorldRenamed(st *jsStage, old, newName string, note func(string, error)) {
	if st.rs != nil && !st.rs.RenameWorld(old, newName) {
		note("JavaScript", errors.New(newName+" has a JavaScript runtime of its own"))
	}
	note("JavaScript storage", st.stores.RenameWorld(old, newName))
	if st.trees != nil {
		st.trees.RenameSession(old, newName)
	}
	if m := st.wms[old]; m != nil {
		delete(st.wms, old)
		m.RenameSession(newName)
		st.wms[newName] = m
	}
	if n := st.wmNames[old]; n != nil {
		delete(st.wmNames, old)
		n.s = newName
		st.wmNames[newName] = n
	}
	moveKey(st.console, old, newName)
	moveKey(st.pending, old, newName)
	moveKey(st.scripts, old, newName)
	if st.pm != nil {
		st.pm.RenameWorld(old, newName)
	}
}

// moveKey moves m[old] to m[nw] when it is there.
func moveKey[V any](m map[string]V, old, nw string) {
	if v, ok := m[old]; ok {
		delete(m, old)
		m[nw] = v
	}
}

// renameDir renames a folder; a missing one is nothing to move, and one in the way (a deleted
// world's) is kept aside as <dir>.replaced-<n>.
func renameDir(from, to string) error {
	if from == to {
		return nil
	}
	if _, err := os.Stat(from); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if _, err := os.Stat(to); err == nil {
		for n := 1; ; n++ {
			aside := fmt.Sprintf("%s.replaced-%d", to, n)
			if _, err := os.Stat(aside); os.IsNotExist(err) {
				if err := os.Rename(to, aside); err != nil {
					return err
				}
				break
			}
		}
	}
	return os.Rename(from, to)
}
