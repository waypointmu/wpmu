// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// cmcppkg.go: CMCP 0.2 is a package the user installs (waypointmu docs/design/25 4.5). wpmu
// negotiates CMCP with a world (holds "Cobra 2" in Core.Supports, makes the CMCP core, draws
// screens with the cmcp-0.2 extension or its built-in Go screens) only while cmcp-0.2 is installed
// and active there (pkg/mpkg CmcpActive). It is never offered because a game offers CMCP:
// /package install cmcp-0.2 installs and activates it, /package -e|-d and autoadd switch it, and
// a connected world declares CMCP at once (Core.Supports.Add) or withdraws it. A world whose game
// looks like a CMCP game gets one hint, once.

import (
	"slices"

	"github.com/itsnotyoutoday/waypointmu/gmcp"
	"github.com/itsnotyoutoday/waypointmu/net/telnet"
	"github.com/itsnotyoutoday/waypointmu/pkg/mpkg"
)

// cmcpInstalled reports whether the cmcp-0.2 library can be loaded (not in safe mode).
func (c *Client) cmcpInstalled() bool {
	_, ok := c.scriptLib(cmcpExtID)
	return ok
}

// cmcpActive is the gate: cmcp-0.2 installed and active for world.
func (c *Client) cmcpActive(world string) bool {
	return c.cmcpInstalled() && c.extSwitches().Enabled(world, cmcpExtID)
}

// cmcpMigrate keeps cmcp-0.2 where it ran before it became a package: an installed copy with no
// activation becomes an "all worlds" activation (once per data folder; mpkg.MigrateCmcpPackage).
// Safe mode sees no libraries, so it does not decide.
func (c *Client) cmcpMigrate() {
	if c.cmcpMigrated || (c.boot != nil && c.boot.Mode().Safe) {
		return
	}
	c.cmcpMigrated = true
	if _, err := mpkg.MigrateCmcpPackage(wpmuHome(c.cfg.HomeDir), c.cmcpInstalled()); err != nil {
		c.echoLine("% cmcp-0.2: " + err.Error())
	}
}

// cmcpHint tells a world whose game looks like a CMCP game, once per world (shared with the
// WaypointMU Client), that cmcp-0.2 would show its screens.
func (c *Client) cmcpHint(s *Session) {
	if s == nil || s.gt == nil || !c.cmcpEnabled() || c.cfg.Headless {
		return
	}
	world := s.World.Name
	if !mpkg.GameMayOfferCmcp(s.gt.Result().Type) || c.cmcpActive(world) {
		return
	}
	if mpkg.HintOnce(wpmuHome(c.cfg.HomeDir), mpkg.CmcpPackage, world) {
		c.echoTo(s.scr, "", mpkg.CmcpHint(world, c.cmcpInstalled()))
	}
}

// cmcpSwitched applies cmcp-0.2 being switched on or off for a connected world now: on declares
// CMCP with Core.Supports.Add (CMCP 0.2 3.1 takes a late declaration) and starts the presentation;
// off stops it and withdraws the gate with Core.Supports.Remove, so the game ends CMCP.
func (c *Client) cmcpSwitched(s *Session) {
	world := s.World.Name
	gmcpOn := s.open() && s.conn != nil && s.conn.Enabled(telnet.OptGMCP, telnet.Them)
	if c.cmcpEnabled() && c.cmcpActive(world) {
		if !gmcpOn || slices.Contains(c.gm.Supports(world), gmcp.CobraGate) {
			return // it negotiates when GMCP comes on; or it already did
		}
		if c.cmcpUses(s) == "js" && c.scriptsDisabled(world) {
			return
		}
		c.cmcpOption(s, true)
		_ = c.gm.AddSupportsAs(world, "cmcp", gmcp.CobraGate)
		return
	}
	if s.cmcpJS {
		c.jsCmcpStop(world, "cmcp-0.2 off")
	}
	if s.cm != nil {
		s.cm.Option(false)
		s.cm.Close()
		s.cm = nil
		c.cmcpDirty(s)
	}
	_ = c.gm.RemoveSupportsAs(world, "cmcp", gmcp.CobraGate)
}
