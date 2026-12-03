// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"errors"

	"github.com/itsnotyoutoday/waypointmu/gmcp"
	"github.com/itsnotyoutoday/waypointmu/net/telnet"
)

// gmcp.go wires the engine's GMCP layer (waypointmu/gmcp) to wpmu's sessions, keyed by world name:
// every received message is merged into its tree, and when the game turns GMCP on the layer sends
// Core.Hello and Core.Supports.Set (what the telnet layer used to send itself, byte for byte). The
// data store, the GMCP hook and CMCP keep receiving messages as before.

// newGMCP builds the layer: the packages wpmu has always announced, held by the engine.
func (c *Client) newGMCP() *gmcp.State {
	g := gmcp.New(gmcp.Options{Client: WireName, Version: Version, Sender: gmcpSender{c}})
	g.RegisterSupports("engine", gmcp.DefaultSupports...)
	return g
}

type gmcpSender struct{ c *Client }

// SendGMCP sends one payload ("Package.Name data") on the world's connection, through its writer.
func (g gmcpSender) SendGMCP(world string, payload []byte) error {
	s := g.c.sessions[world]
	if s == nil {
		return errors.New("gmcp: no connection to " + world)
	}
	name, data := gmcp.Split(payload)
	var v any
	if len(data) > 0 {
		v = string(data) // JSON text: the telnet layer sends it verbatim
	}
	return s.sendProto("gmcp", name, v)
}

// gmcpConnect resets a world's GMCP state for a new connection.
func (c *Client) gmcpConnect(world string) { c.gm.Drop(world) }

// gmcpOption follows telnet option 201 on a world's connection. The CMCP gate is held when the
// connection was opened with CMCP wanted (its environment says so, as the telnet layer read it
// before), so Core.Supports.Set carries "Cobra 2" exactly when it used to. With the cmcp-0.2
// extension (the default; enable_builtin_cmcp2 off) the gate is held the same way on the cmcp-0.2 extension's behalf when it can run (installed,
// scripts on): the extension loads after GMCP came on, and a game must see the same
// Core.Supports.Set from either client; its own supports.add is then already advertised and
// sends nothing. jsCmcpStop lets the hold go.
func (c *Client) gmcpOption(s *Session, on bool) {
	if on {
		if s.conn != nil && s.conn.Env().Snapshot().Extra["cmcp"] == "1" && (c.cmcpUses(s) != "js" || c.jsCmcpCanRun(s.World.Name)) {
			_ = c.gm.AddSupportsAs(s.World.Name, "cmcp", gmcp.CobraGate)
		}
		_ = c.gm.Enable(s.World.Name)
	} else {
		c.gm.Disable(s.World.Name)
	}
}

// gmcpResume marks the GMCP of a connection carried across /restart as on: it was negotiated by the
// old process, and nothing is re-sent here (cmcpAfterRestore re-declares CMCP itself).
func (c *Client) gmcpResume(s *Session) {
	if s.conn == nil || !s.conn.Enabled(telnet.OptGMCP, telnet.Them) {
		return
	}
	if c.cmcpEnabled() && c.cmcpUses(s) != "js" {
		_ = c.gm.AddSupportsAs(s.World.Name, "cmcp", gmcp.CobraGate)
	}
	c.gm.Resume(s.World.Name)
}

// gmcpFeed merges one received message into the world's tree.
func (c *Client) gmcpFeed(s *Session, name, raw string) {
	defer c.luaGMCP(s.World.Name, name, raw)
	if c.jsHoldGMCP(s.World.Name, name, raw) { // cmcp-0.2 is loading: it is fed when it has
		return
	}
	p := name
	if raw != "" {
		p += " " + raw
	}
	_, _ = c.gm.Feed(s.World.Name, []byte(p)) // a body that does not decode keeps the old value
}
