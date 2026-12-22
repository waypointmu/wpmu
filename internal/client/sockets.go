// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// sockets.go: several connections to one world record (/connect -a, a relay peer's fresh connect).
//
// The world record is one: its definition, scripts, packages, history, triggers and every store
// the registry lists (worldstores.go) belong to the WORLD and are shared by all its sessions. What
// belongs to the SESSION is the connection itself and what only it can say: its screen and
// scrollback, its paging state (MoreState), its prompt and its echo-off (password) state. Those
// are kept under the session's key: the world's own name for the first session (so one session per
// world works exactly as it always did) and "name#N" for the Nth, the key the engine uses for its
// per-socket state (gtfparser sockets.go). The registry names a session by that key too, so
// c.sess("name#2") finds it and a rename of the world moves every key.
//
// Not yet per session (they follow the world, so a second session of a world shares them with
// the first): GMCP+ screens and widgets, the Lua and JavaScript runtimes and their storage, MXP,
// devtools and the diagnostics log's per-world rows. The telnet state is per connection; the GMCP
// values are the world's (the second session's packets update the same table).

import (
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/wpmu/internal/registry"
)

// ordinal is the session's number within its world (1 for the first).
func (s *Session) ordinal() int {
	if s.ord < 1 {
		return 1
	}
	return s.ord
}

// sockKey is the key the session's own state goes by: the world name, or "name#N" for the Nth.
func (s *Session) sockKey() string { return registry.SockName(s.World.Name, s.ordinal()) }

// label is what lists call the session: the world name, or "name (N)".
func (s *Session) label() string { return registry.DefaultLabel(s.World.Name, s.ordinal()) }

// sid is the session's immutable registry id ("" when it is not registered).
func (c *Client) sid(s *Session) string {
	if rec := c.reg().Of(s); rec != nil {
		return rec.ID
	}
	return ""
}

// sessByID is the session with the registry id (nil when none).
func (c *Client) sessByID(id string) *Session {
	if id == "" {
		return nil
	}
	if rec := c.reg().ByID(id); rec != nil && rec.Kind != registry.KindPipe {
		return rec.Obj
	}
	return nil
}

// worldSessions are the sessions of one world record, in creation order.
func (c *Client) worldSessions(world string) []*Session {
	recs := c.reg().WorldSessions(world)
	out := make([]*Session, len(recs))
	for i, r := range recs {
		out[i] = r.Obj
	}
	return out
}

// liveOfWorld is a session of the world that has not ended, or nil.
func (c *Client) liveOfWorld(world string) *Session {
	for _, s := range c.worldSessions(world) {
		if !s.dead() {
			return s
		}
	}
	return nil
}

// curSock is the session the running command or trigger belongs to: the session whose line or
// event is being handled, else the foreground session when it is of the interpreter's current
// world. Nil when the world has no such session (the world's first session is meant).
func (c *Client) curSock() *Session {
	if c.xsock != nil && !c.xsock.dead() {
		return c.xsock
	}
	if f := c.fg(); f != nil && strings.EqualFold(f.World.Name, c.in.CurrentWorld()) {
		return f
	}
	return nil
}

// localEchoOf is the session's echo state (false while the server asked for echo off).
func (c *Client) localEchoOf(s *Session) bool { return c.in.LocalEcho(s.sockKey()) }

// connectAnother opens an extra session on the world's existing record: the same definition, no
// second record. With no live session of the world it is a plain connect.
func (c *Client) connectAnother(w World, o gtfparser.ConnectOptions) error {
	o.Another = true
	return c.connect(w, o)
}

// ---- the interpreter's host ----

// engineHost is the host the interpreter is given: waypointmu's tf.Host with the optional
// interfaces that make several sockets per world work (gtfparser AnotherHost and SocketIDHost),
// and the socket list with ids, ordinals and labels. The embedded host does everything else.
type engineHost struct {
	*tf.Host
	c *Client
}

var (
	_ gtfparser.AnotherHost  = engineHost{}
	_ gtfparser.SocketIDHost = engineHost{}
	_ gtfparser.SocketHost   = engineHost{}
)

// Sockets is tf.Host's list with every session's id, ordinal and label (SocketFacts' order).
func (h engineHost) Sockets() []gtfparser.SocketInfo {
	out := h.Host.Sockets()
	ss := h.c.socketSessions(registry.Sockets)
	if len(ss) != len(out) {
		return out
	}
	for i, s := range ss {
		out[i].ID = h.c.sid(s)
		out[i].Ordinal = s.ordinal()
		if s.ordinal() > 1 {
			out[i].Label = s.label()
		}
	}
	return out
}

// ConnectAnother implements gtfparser.AnotherHost (/connect -a).
func (h engineHost) ConnectAnother(world string, o gtfparser.ConnectOptions) error {
	w, ok := h.c.in.World(world)
	if !ok {
		return tf.ErrNoWorld(world)
	}
	return h.c.connectAnother(w, o)
}

// DisconnectSocket implements gtfparser.SocketIDHost (/dc name#N).
func (h engineHost) DisconnectSocket(id string) error {
	c := h.c
	s := c.sessByID(id)
	if s == nil {
		return tf.ErrNoWorld(id)
	}
	if s.ordinal() == 1 {
		return h.Host.Disconnect(s.World.Name) // the first session: exactly /dc name
	}
	s.flushPartial()
	msg := gtfparser.AttrString{Text: "% Connection to " + s.label() + " closed."}
	c.showWorldLine(s, c.attrCells(msg), msg.Text, nil)
	if c.fg() != s {
		c.PrintAttr(tf.Target{Fg: true}, msg)
	}
	if s.remote != nil && !s.dead() {
		c.attachClose(s)
	}
	s.endReason = "client_quit"
	c.zombie(s)
	c.scheduleRender()
	return nil
}

// ForegroundSocket implements gtfparser.SocketIDHost (/fg name#N).
func (h engineHost) ForegroundSocket(id string, quiet bool) error {
	s := h.c.sessByID(id)
	if s == nil {
		return tf.ErrNoWorld(id)
	}
	if s.ordinal() == 1 {
		return h.Host.ForegroundQuiet(s.World.Name, quiet)
	}
	h.c.foreground(s, quiet)
	return nil
}

// ForegroundSocketID implements gtfparser.SocketIDHost.
func (h engineHost) ForegroundSocketID() string {
	if f := h.c.fg(); f != nil {
		return h.c.sid(f)
	}
	return ""
}

// CurrentSocketID implements gtfparser.SocketIDHost.
func (h engineHost) CurrentSocketID() string {
	if s := h.c.curSock(); s != nil {
		return h.c.sid(s)
	}
	return ""
}

// keyEcho runs a key press with the foreground session's own echo state standing in for its
// world's: the interpreter reads the plain world key for the typing buffer (history, the secret
// line), and the second session of a world keeps its state under "name#2". A password typed in it
// is not recorded.
func (c *Client) keyEcho(f func()) {
	fgs := c.fg()
	if fgs == nil || fgs.ordinal() <= 1 {
		f()
		return
	}
	w := fgs.World.Name
	was := c.in.LocalEcho(w)
	c.in.SetLocalEcho(w, c.localEchoOf(fgs))
	f()
	c.in.SetLocalEcho(w, was)
}
