// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu/internal/registry"
	"github.com/waypointmu/wpmu/internal/ui"
)

// The client's session set is the registry (internal/registry): these are the thin wrappers the
// rest of the client calls. Nothing else touches the old maps (internal/archtest).

// sessReg is the registry specialised for the client's sessions and screens.
type sessReg = registry.Registry[*Session, *ui.Screen]

// reg is the registry (made on first use, so a bare Client in a test has one).
func (c *Client) reg() *sessReg {
	if c.regs == nil {
		r := registry.New[*Session, *ui.Screen]()
		r.Funcs = registry.Funcs[*Session]{
			State: func(s *Session) string { return sockStateNames[s.state] },
			Ended: func(s *Session) bool { return s.dead() },
		}
		c.regs = r
	}
	return c.regs
}

// sess is the session called name (a TF name or an attached world's script key; the case rule is
// the registry's, one place). Nil when there is none.
func (c *Client) sess(name string) *Session { return c.reg().Get(name) }

// fg is the foreground session (nil: the base screen).
func (c *Client) fg() *Session { return c.reg().Fg() }

// setFg records the foreground session.
func (c *Client) setFg(s *Session) { c.reg().SetFg(s) }

// order is the sessions in creation order (a copy: callers may reap while they walk it).
func (c *Client) order() []*Session { return c.reg().Order() }

// wscreen is the screen of a world (it outlives the socket); nil when there is none.
func (c *Client) wscreen(name string) *ui.Screen { return c.reg().Screen(name) }

// addrText is a session's address as the registry records it.
func addrText(w World) string {
	a := w.Host
	if w.Port != "" {
		a += ":" + w.Port
	}
	if w.SSL {
		a += " tls"
	}
	return a
}

// registerSession puts a new session in the registry: at the end of the creation order, or in the
// place of old (a dead socket of the same world, recycled).
func (c *Client) registerSession(s *Session, old *Session) {
	rec := &registry.Rec[*Session]{Name: s.sockKey(), World: s.World.Name, Ordinal: s.ordinal(), Address: addrText(s.World), Obj: s, Key: s.key, WorldID: s.World.ID, Bare: s.remote != nil}
	if s.ordinal() > 1 {
		rec.Label = s.label()
	}
	if rec.WorldID == "" && !rec.Bare {
		if w, ok := c.in.World(s.World.Name); ok {
			rec.WorldID = w.ID
		}
	}
	if s.remote != nil {
		rec.Kind = registry.KindAttached
		rec.Remote = s.remote.id
		rec.Holder = c.attachTarget()
	}
	if old != nil {
		c.reg().Replace(old, rec)
	} else {
		c.reg().Add(rec)
	}
}

// setSquat records the squatter's id of a session: the field the squatter code reads and the
// registry's index move together.
func (c *Client) setSquat(s *Session, id string) {
	s.squatID = id
	c.reg().SetSquat(s, id)
	c.controlSync(s) // a session given back by a restart keeps the pause of the control a client held
}

// sessionRef finds the session a display or a message names by anything it may hold: the world
// name, the script key, the registry's session id or the squatter's id (the wire has used the name
// alone for head input and layouts, while displays know sessions by their ids).
func (c *Client) sessionRef(ref string) *Session {
	if rec := c.reg().Resolve(ref); rec != nil && rec.Kind != registry.KindPipe {
		return rec.Obj
	}
	return nil
}

// syncWorlds refreshes the registry's world index from the engine's database (it mirrors it: the
// engine fires no event for a temp world, so every list refreshes before it reads).
func (c *Client) syncWorlds() {
	ws := c.in.Worlds()
	out := make([]registry.World, 0, len(ws))
	for _, w := range ws {
		a := w.Host + " " + w.Port
		if w.SSL {
			a += " tls"
		}
		out = append(out, registry.World{ID: w.ID, Name: w.Name, Address: a, Temp: w.Temp, Default: strings.EqualFold(w.Name, "default"), Rev: w.Rev, Info: w})
	}
	c.reg().SetWorlds(out)
}

// worldList is the engine's worlds for one audience, through the registry's one enumerator.
func (c *Client) worldList(v registry.WorldViewer) []gtfparser.WorldInfo {
	c.syncWorlds()
	rows := c.reg().Worlds(v)
	out := make([]gtfparser.WorldInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Info.(gtfparser.WorldInfo))
	}
	return out
}

// socketSessions is the sessions /listsockets and the socket functions see, in creation order.
func (c *Client) socketSessions(aud registry.Audience) []*Session {
	recs := c.reg().Sessions(registry.Viewer{Audience: aud})
	out := make([]*Session, len(recs))
	for i, r := range recs {
		out[i] = r.Obj
	}
	return out
}

// worldChanged keeps the registry's view of the worlds true when the engine says a world changed
// (it runs after a rename has moved its state). A live session carries a copy of its world's
// definition; an edit reaches it here (the name stays the session's own: a rename is worldRenamed's).
// A world deleted while no session holds it leaves no per-world state behind.
func (c *Client) worldChanged(e gtfparser.Event) {
	c.syncWorlds()
	if len(e.Args) < 2 || e.Kind == "renameworld" {
		return
	}
	name := e.Args[1]
	switch e.Args[0] {
	case "add", "update":
		for _, s := range c.worldSessions(name) {
			if s.remote != nil {
				continue
			}
			if w, ok := c.in.World(name); ok && strings.EqualFold(w.Name, s.World.Name) {
				keep := s.World.Name
				s.World = w
				s.World.Name = keep
				c.reg().SetAddress(s, addrText(s.World))
			}
		}
	case "remove":
		if c.sess(name) == nil && len(c.worldSessions(name)) == 0 {
			c.reg().DropWorld(name)
		}
	}
}

// attachByID is the local session of an engine session id on one attach link (nil when none).
func (c *Client) attachByID(st *attachState, id string) *Session {
	if rec := c.reg().ByRemote(st.target, id); rec != nil {
		return rec.Obj
	}
	return nil
}

// attachTarget is the holder the attached sessions being made belong to (the link's target).
func (c *Client) attachTarget() string {
	if c.att != nil {
		return c.att.target
	}
	return ""
}
