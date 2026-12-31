// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/gmcp/gnext"
	"github.com/waypointmu/waypointmu/gmcp/gnext/mux"
	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/swp/wire"
)

// gmcpplusrelay.go: GMCP+ and relays (waypointmu docs/design/05-forwarding.md, "GMCP+ through a
// relay"), both sides.
//
// As a relay (the squatter): the game's GNext session is shared through a mux between the attached
// displays and this wpmu's own screen. The displays present, ask and install; nothing here does it
// for them. A headless wpmu has no screen: it leaves the game's offers to its displays and speaks
// GNext itself only for GMCP+ packages its owner installed here.
//
// As a display (/attach): an attached world's GMCP+ is presented here, from this computer's
// package library, consent and trust, under the world's relay identity.

// ---- the relay side ----

// gpRelayMux is the mux of this wpmu's own connections. On the loop.
func (c *Client) gpRelayMux() *mux.Mux {
	if c.gp.relay == nil {
		c.gp.relay = mux.New(mux.Options{
			Send: func(world, pkg string, data json.RawMessage) error {
				s := c.sess(world)
				if s == nil || s.remote != nil || s.conn == nil || !s.open() {
					return errors.New("not connected")
				}
				return s.sendProto("gmcp", pkg, string(data))
			},
			Supports: func(world string, entries []string) bool {
				before := len(c.gm.Supports(world))
				_ = c.gm.AddSupportsAs(world, mux.Owner, entries...)
				return len(c.gm.Supports(world)) > before
			},
			Unsupports: func(world string, entries []string) { _ = c.gm.RemoveSupportsAs(world, mux.Owner, entries...) },
			// not a bare withdrawal, which the game announces as the screens closing
			Greet: func(world string) error { return c.gm.Announce(world, gnext.Marker) },
			Local: func(world, pkg string, data json.RawMessage) {
				// after the caller: it may be this wpmu's own GNext client, mid-request
				c.run.loop.Post(srcEngine, func() { _, _ = c.gm.Feed(world, []byte(pkg+" "+string(data))) })
			},
		})
	}
	return c.gp.relay
}

// gpRelayHost serves the displays' GMCP+ (ext.head gplus).
func (c *Client) gpRelayHost() *remote.GPlusHost {
	return &remote.GPlusHost{Mux: c.gpRelayMux(), Session: func(_ wire.Peer, id string) (string, bool) {
		s := c.squatSession(id)
		// one still connecting is taken: the mux opens it when GMCP comes on
		if s == nil || s.remote != nil || s.dead() || !c.gpEnabled(s.World.Name) {
			return "", false
		}
		return s.World.Name, true
	}}
}

// gpAddr is the game address of a connection, as this wpmu connected to it.
func gpAddr(s *Session) (string, int, bool) {
	port, err := strconv.Atoi(s.World.Port)
	if f := strings.Fields(s.addr); err != nil && len(f) == 2 {
		port, err = strconv.Atoi(f[1]) // a service name: the number connected to
	}
	return s.World.Host, port, err == nil
}

// gpRelayOption follows a connection's GMCP; call it before GMCP is enabled.
func (c *Client) gpRelayOption(s *Session, on, resumed bool) {
	if s.remote != nil {
		return
	}
	name := s.World.Name
	if !on {
		c.gpRelayMux().Down(name, "the game turned GMCP off")
		return
	}
	host, port, ok := gpAddr(s)
	if !ok || !c.gpEnabled(name) {
		return
	}
	if !c.gp.relayTicks { // here, not where the mux is made: there is no loop yet then
		c.gp.relayTicks = true
		c.run.loop.Every(250*time.Millisecond, c.gpRelayMux().Tick)
	}
	if resumed {
		c.gpRelayMux().Resume(name, host, port)
	} else {
		c.gpRelayMux().Up(name, host, port)
	}
}

// gpRelayIn passes a game message to the displays. It returns what this wpmu itself is to take
// (ok false: nothing) and whether the squatter records it.
func (c *Client) gpRelayIn(s *Session, name, raw string) (own string, ok, record bool) {
	if s.remote != nil || c.gp.relay == nil {
		return raw, true, true
	}
	b, ok, record := c.gp.relay.FromGame(s.World.Name, name, []byte(raw))
	return string(b), ok, record
}

// gpLocalScreen reports whether this wpmu speaks GNext itself for a world.
func (c *Client) gpLocalScreen(world string) bool {
	return !c.cfg.Headless || len(c.pkgManager().Presented(world)) > 0
}

// ---- the display side ----

// gpAttachedCaps is what this terminal tells a relay it draws.
func (c *Client) gpAttachedCaps() mux.Caps {
	return gplus.RelayCaps(c.gpCaps(), gnext.Options{MaxBody: mux.MaxMessage, Sound: c.gpBellOn()})
}

// gpAttachedJoin asks the relay for an attached world's GMCP+, once its session is there.
func (c *Client) gpAttachedJoin(st *attachState, world string, info proto.SessionInfo) {
	s := c.sess(world)
	if st.local == nil || s == nil || s.remote == nil || info.State == proto.StateEnded ||
		!st.local.GPlus() || !c.gpEnabled(s.World.Name) {
		return
	}
	st.local.GPlusJoin(world, c.gpAttachedCaps())
}

// GPlusOpen implements remote.LocalGPlus.
func (r attachRunner) GPlusOpen(world string) {
	c := r.c
	s := c.sess(world)
	if s == nil || s.remote == nil || c.att != r.st {
		return
	}
	c.gpClose(s)
	host, port, ok := gpAddr(s)
	if !ok || !c.gpEnabled(s.World.Name) {
		return
	}
	if r.st.gmcp == nil {
		r.st.gmcp = map[string]bool{}
	}
	r.st.gmcp[world] = true
	c.gm.Resume(world) // negotiated by the relay: nothing is sent from here
	c.pkgManager().OfferFetch = func(w string) mpkg.RelayFetch {
		if c.att == nil || c.att.local == nil {
			return nil
		}
		return c.att.local.OfferFetch(w)
	}
	// the origin is the address the relay connected to, never anything the game says
	c.gpPresent(s, world, mpkg.RelayOriginHost(host, r.st.host), port)
}

// GPlusData implements remote.LocalGPlus: the message takes the way any GMCP of the world takes.
func (r attachRunner) GPlusData(world, pkg string, data json.RawMessage) {
	r.Data(world, proto.GmcpMsg{T: "gmcp", Session: world, Package: pkg, Data: data}, true)
}

// GPlusClose implements remote.LocalGPlus.
func (r attachRunner) GPlusClose(world, _ string) {
	if s := r.c.sess(world); s != nil && s.remote != nil {
		r.c.gpClose(s)
		r.c.scheduleRender()
	}
}

// gpPlayerSend counts a command made by the player's action on an attached screen as the player's.
func (c *Client) gpPlayerSend(world string, send func()) {
	if s := c.sess(world); s != nil && s.remote != nil && c.att != nil && c.att.local != nil {
		c.att.local.Typed(world, send)
		return
	}
	send()
}

var (
	_ remote.LocalGPlus = attachRunner{}
)
