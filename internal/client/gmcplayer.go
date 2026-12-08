// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/waypointmu/waypointmu/gmcp"
	"github.com/waypointmu/waypointmu/gmcp/gnext/mux"
	"github.com/waypointmu/waypointmu/net/telnet"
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
	if name == "GNext.Package.State" {
		g.c.gpNotInstalled(s, data)
	}
	if s.remote != nil {
		if a := g.c.att; a != nil && a.local != nil { // its GMCP+ goes through the relay's mux
			if handled, err := a.local.GPlusSend(s.scriptWorld(), name, string(data)); handled {
				return err
			}
		}
		return g.c.attachSendGMCP(s, name, string(data)) // an attached world: through its relay
	}
	if m := g.c.gp.relay; m != nil && strings.HasPrefix(name, "GNext.") {
		if _, _, up := m.Game(world); up { // shared with the attached displays (gmcpplusrelay.go)
			return m.Send(world, mux.LocalPort, name, json.RawMessage(data))
		}
	}
	var v any
	if len(data) > 0 {
		v = string(data) // JSON text: the telnet layer sends it verbatim
	}
	return s.sendProto("gmcp", name, v)
}

// gmcpConnect resets a world's GMCP state for a new connection.
func (c *Client) gmcpConnect(world string) { c.gm.Drop(world) }

// gmcpOption follows telnet option 201 on a world's connection. The CMCP gate is held for the
// engine's CMCP core when the connection was opened with CMCP wanted (its environment says so, as
// the telnet layer read it before) and the cmcp-0.2 package is installed and active for the world
// (waypointmu docs/design/25 4.5: until then the game sees a plain client), whichever presentation
// draws the screens; not when the cmcp-0.2 presentation was chosen and scripts are off for the
// world (the kill switch keeps CMCP off there).
func (c *Client) gmcpOption(s *Session, on bool) {
	if on {
		if s.conn != nil && s.conn.Env().Snapshot().Extra["cmcp"] == "1" && c.cmcpActive(s.World.Name) && (c.cmcpUses(s) != "js" || !c.scriptsDisabled(s.World.Name)) {
			_ = c.gm.AddSupportsAs(s.World.Name, "cmcp", gmcp.CobraGate)
		}
		c.gpRelayOption(s, true, false)
		c.gpOption(s, true) // GNext in the first Core.Supports.Set
		_ = c.gm.Enable(s.World.Name)
	} else {
		c.gpRelayOption(s, false, false)
		c.gpOption(s, false)
		c.gm.Disable(s.World.Name)
	}
}

// gmcpResume marks the GMCP of a connection carried across /restart as on: it was negotiated by the
// old process. The new one has no GNext session, so it asks the game for one; cmcpAfterRestore
// re-declares CMCP itself.
func (c *Client) gmcpResume(s *Session) {
	if s.conn == nil || !s.conn.Enabled(telnet.OptGMCP, telnet.Them) {
		return
	}
	if c.cmcpEnabled() && c.cmcpActive(s.World.Name) {
		_ = c.gm.AddSupportsAs(s.World.Name, "cmcp", gmcp.CobraGate)
	}
	c.gm.Resume(s.World.Name)
	c.gpRelayOption(s, true, true)
	c.gpOption(s, true)
	if s.gpv != nil {
		// the game still holds the old process's session and welcomes only a new one
		if err := c.gnextClient().Renew(s.World.Name); err != nil {
			c.gpSay(s.World.Name, "% GMCP+: "+err.Error())
		}
	}
}

// gmcpFeed merges one received message into the world's tree.
func (c *Client) gmcpFeed(s *Session, name, raw string) {
	defer c.luaGMCP(s.World.Name, name, raw)
	p := name
	if raw != "" {
		p += " " + raw
	}
	_, _ = c.gm.Feed(s.World.Name, []byte(p)) // a body that does not decode keeps the old value
	if c.js != nil && c.js.wms[s.World.Name] != nil {
		publishGMCP(c.js, c.gm, s.World.Name)
	}
}
