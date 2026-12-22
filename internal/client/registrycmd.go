// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/wpmu/internal/registry"
)

// /registry verify: a read-only check that the session registry, the engine's world database and
// every per-world store agree. Problems print as "% ..." lines; a clean check prints "registry ok".
// It is for the player: a script, a trigger or an attached display cannot run it.

const registryRefused = "% /registry: only the player can use it: type it at this wpmu's own keyboard."

func (c *Client) cmdRegistry(_ *gtfparser.Interp, args string) gtfparser.Value {
	if !tf.PlayerTyped(c, args, "registry") && !c.ownStartup {
		c.echoLine(registryRefused)
		return gtfparser.Int(0)
	}
	f := strings.Fields(args)
	if len(f) == 0 || f[0] != "verify" {
		c.out("% usage: /registry verify   (a read-only check of the session registry; prints problems, or \"registry ok\")")
		return gtfparser.Int(0)
	}
	probs := c.registryVerify()
	if len(probs) == 0 {
		c.out("% registry ok")
		return gtfparser.Int(1)
	}
	c.out(probs...)
	return gtfparser.Int(0)
}

// registryVerify is every problem the registry check finds, as "% ..." lines.
func (c *Client) registryVerify() []string {
	c.syncWorlds()
	var out []string
	add := func(f string, a ...any) { out = append(out, "% registry: "+fmt.Sprintf(f, a...)) }
	for _, p := range c.reg().Problems() {
		add("%s", p)
	}
	// the old fields and the index must agree
	for _, rec := range c.reg().Recs() {
		s := rec.Obj
		if s.squatID != rec.SquatID {
			add("session %s: the squat id field (%q) and the index (%q) differ", rec.Name, s.squatID, rec.SquatID)
		}
		if s.key != rec.Key {
			add("session %s: the script key field (%q) and the index (%q) differ", rec.Name, s.key, rec.Key)
		}
		if s.sockKey() != rec.Name || s.World.Name != rec.WorldOf() {
			add("session %s: its world copy is called %q (ordinal %d)", rec.Name, s.World.Name, s.ordinal())
		}
		if rec.Kind == registry.KindEngine && s.ordinal() != max(rec.Ordinal, 1) {
			add("session %s: the ordinal field (%d) and the index (%d) differ", rec.Name, s.ordinal(), rec.Ordinal)
		}
		if w, ok := c.in.World(s.World.Name); ok && s.remote == nil && w.ID != "" && s.worldID != "" && s.worldID != w.ID {
			add("session %s: it holds world id %q, the world database has %q", rec.Name, s.worldID, w.ID)
		}
		if scr := c.wscreen(rec.Name); scr != nil && scr != s.scr {
			add("session %s: the world's screen is not the session's", rec.Name)
		}
	}
	if fg := c.fg(); fg != nil && c.reg().Of(fg) == nil {
		add("the foreground session %s is not registered", fg.World.Name)
	}
	for _, p := range c.in.VerifyWorlds() {
		if strings.HasPrefix(p, "socket for world ") && c.registryBareSocket(p) {
			continue // an attached or bare session is explicit in the registry
		}
		add("engine: %s", p)
	}
	return out
}

// registryBareSocket says whether the engine's "socket for world X has no world record" names a
// session the registry marks bare (an attached world is another holder's, no local record).
func (c *Client) registryBareSocket(p string) bool {
	var name string
	if _, err := fmt.Sscanf(p, "socket for world %q has no world record", &name); err != nil {
		return false
	}
	rec := c.reg().ByName(name)
	return rec != nil && rec.Bare
}

// syncPipes puts the multi-user bridge's sessions in the registry as read-only pipe rows, so the
// doctor and the registry's list show them. They have no screen and no object: no script can
// foreground, send to or disconnect one.
func (c *Client) syncPipes() {
	if c.sq == nil || len(c.sq.bridges) == 0 {
		return // no relay ever ran: there are no pipe rows
	}
	var rows []registry.Rec[*Session]
	for i, b := range c.sq.bridges {
		for _, si := range b.Sessions() {
			state := "held"
			if si.Attached {
				state = "attached"
			}
			owner := si.User
			if owner == "" {
				owner = si.Device
			}
			tls := ""
			if si.TLS {
				tls = " tls"
			}
			rows = append(rows, registry.Rec[*Session]{
				ID: "pipe:" + si.ID, Name: fmt.Sprintf("%s:%d", si.Host, si.Port), Address: fmt.Sprintf("%s:%d%s", si.Host, si.Port, tls),
				Owner: owner, Holder: fmt.Sprintf("bridge %d", i+1), State: state, Since: si.Created,
			})
		}
	}
	c.reg().SyncPipes(rows)
}
