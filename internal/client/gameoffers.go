// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"net"
	"strings"

	"github.com/waypointmu/waypointmu/gmcp"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
)

// gameOfferSaw hands a game's package offer (Client.Package, Client.GUI) to the package manager,
// Mudlet mode or not.
func (c *Client) gameOfferSaw(m gmcp.Message) {
	if !strings.HasPrefix(strings.ToLower(m.Package), "client.") {
		return
	}
	s := c.sess(m.Session)
	if s == nil || s.remote != nil {
		return
	}
	c.pkgManager().GameOffered(mpkg.OfferContext{World: s.scriptWorld(), Game: net.JoinHostPort(s.World.Host, s.World.Port),
		Mudlet: c.ls != nil && c.ls.mudlet[s.scriptWorld()] != nil}, m.Package, m.Data)
}
