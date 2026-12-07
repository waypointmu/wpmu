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
	"path/filepath"
	"strings"

	"github.com/waypointmu/waypointmu/ledger"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/waypointmu/ui/wm"
)

// worldRenamed moves everything keyed by world old to newName. The TF record is renamed already.
func (c *Client) worldRenamed(old, newName string) {
	if old == "" || newName == "" || old == newName {
		return
	}
	var errs []error
	note := func(what string, err error) {
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", what, err))
		}
	}
	move := func(m map[string]bool) {
		if v, ok := m[old]; ok {
			delete(m, old)
			m[newName] = v
		}
	}

	// the session and its screen
	s := c.sessions[old]
	if s != nil {
		delete(c.sessions, old)
		s.World.Name = newName
		c.sessions[newName] = s
	}
	if scr := c.wscreens[old]; scr != nil {
		delete(c.wscreens, old)
		scr.Name = newName
		c.wscreens[newName] = scr
	}
	if c.xworld == old {
		c.xworld = newName
	}
	if v, ok := c.completions[old]; ok {
		delete(c.completions, old)
		c.completions[newName] = v
	}
	if v, ok := c.items[old]; ok {
		delete(c.items, old)
		c.items[newName] = v
	}
	move(c.mudletOffered)
	for k, v := range c.cmdAsks {
		if rest, ok := strings.CutPrefix(k, old+"\x00"); ok {
			delete(c.cmdAsks, k)
			c.cmdAsks[newName+"\x00"+rest] = v
		}
	}
	for k, v := range c.cmdAnswered {
		if rest, ok := strings.CutPrefix(k, old+"\x00"); ok {
			delete(c.cmdAnswered, k)
			c.cmdAnswered[newName+"\x00"+rest] = v
		}
	}
	if c.panels != nil {
		if v, ok := c.panels.world[old]; ok {
			delete(c.panels.world, old)
			c.panels.world[newName] = v
		}
	}
	if v, ok := c.wprof[old]; ok {
		delete(c.wprof, old)
		c.wprof[newName] = v
	}

	// the persistent scrollback, the protocols, DevTools, TLS pins, per-world settings
	if c.bf.st != nil {
		note("scrollback", c.bf.st.Rename(old, newName))
	}
	if c.gm != nil {
		c.gpRename(old, newName) // the GNext session and the widget choices (gmcpplus.go)
		c.gm.Rename(old, newName)
	}
	if c.cmHub != nil {
		c.cmHub.RenameWorld(old, newName)
	}
	if c.dt != nil {
		c.dt.Rename(old, newName)
	}
	note("TLS pin", c.pins().Rename(old, newName))
	c.ws.book.Renamed(old, newName)
	c.saveWorldsets()

	// scripts: the trigger dispatch, Lua, JS
	if c.sc != nil {
		c.sc.reg.RenameWorld(old, newName)
		move(c.sc.off)
	}
	mudletMode := false
	if c.ls != nil {
		if c.ls.mudlet[old] != nil {
			// a Mudlet layer has its world's folders and names in many places: it starts again
			// under the new name (as on a profile switch) once its folders moved
			mudletMode = true
			c.ls.worlds.Close(old)
			delete(c.ls.mudlet, old)
			if h := c.ls.homes[old]; h != nil {
				_ = h.Close()
				delete(c.ls.homes, old)
			}
		} else if !c.ls.worlds.Rename(old, newName) {
			note("Lua", errors.New(newName+" has a Lua state of its own"))
		}
	}
	if c.js != nil {
		c.jsWorldRenamed(c.js, old, newName, note)
	}
	if c.http != nil {
		for p, jar := range c.http.jars {
			if p.World == old {
				delete(c.http.jars, p)
				p.World = newName
				c.http.jars[p] = jar
			}
		}
	}

	// packages (their folders, data, settings, grants, activations) and the scripts' databases
	note("packages", c.pkgManager().RenameWorld(old, newName))
	data := wpmuHome(c.cfg.HomeDir)
	note("script databases", renameDir(filepath.Join(data, "db", mpkg.SafeWorld(old)), filepath.Join(data, "db", mpkg.SafeWorld(newName))))

	note("saved element layouts", renameDir(c.layoutStore(old).dir, c.layoutStore(newName).dir))
	if renameWorldKeys(filepath.Join(data, "extensions.json"), mpkg.SafeWorld(old), mpkg.SafeWorld(newName), rewriteExtSwitches) {
		c.exts = nil // read again
	}

	// layouts: the panel-layouts file and the active profile's name
	note("layouts", wm.RenameLayouts(dataDirFor(c.cfg.HomeDir), orStr(old, "_none"), newName))
	led := ledger.Open(dataDirFor(c.cfg.HomeDir))
	if p := led.String(ledger.TUI, "worlds", old, "profile"); p != "" {
		_ = led.Set(ledger.TUI, []string{"worlds", newName, "profile"}, p)
		_ = led.Set(ledger.TUI, []string{"worlds", old}, nil)
	}

	if mudletMode && s != nil {
		c.luaRuntime(newName)
		c.echoLine("% " + newName + " runs Mudlet mode: its Lua started again under the new name.")
	}

	// attached displays: the squatter tells them the session's new name (session.state)
	if s != nil && s.squatID != "" && c.sq != nil && c.sq.active() {
		c.sq.sq.RenameSession(s.squatID, newName)
	}
	for _, e := range errs {
		c.echoLine("% Renaming " + old + " to " + newName + ": " + e.Error())
	}
	c.scheduleRender()
}

// jsWorldRenamed moves the JavaScript stage's world: runtimes and their realms, storage, widget
// trees and window manager, the cmcp-0.2 extension and /js consoles, and the grants.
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
	moveKey(st.cmcp, old, newName)
	moveKey(st.loading, old, newName)
	st.autoMu.Lock()
	moveKey(st.auto, old, newName)
	st.autoMu.Unlock()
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
