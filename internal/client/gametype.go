// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"errors"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/lang/tf"
	wsess "github.com/waypointmu/waypointmu/session"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/waypointmu/world"
)

// gametype.go wires the engine's game-type detection (waypointmu session.Detector, docs/design/26)
// into wpmu: each connection has a Detector, fed with the world's lines, MSSP and GMCP; the world's
// override is /worldset game_type; /gametype, gametype(), gametype_info() and wpmu.session read it.

// gameTypeProbeDelay is how long after a connect line (the login, or one the player typed) the
// version probe waits; gameTypeProbeWait is how long its answer is waited for.
var (
	gameTypeProbeDelay = 3 * time.Second
	gameTypeProbeWait  = 4 * time.Second
)

// gameTypeStart gives a new connection its detector: the world's override and the TF type hint.
func (c *Client) gameTypeStart(s *Session) {
	v, ok := c.ws.book.Setting(s.World.Name, world.GameTypeSetting)
	if !ok {
		v = s.World.Opts[world.GameTypeSetting] // what a peer's request said of its world (squatter.go)
	}
	s.gt = wsess.NewDetector(strings.ToLower(strings.TrimSpace(v)), s.World.Type)
	s.gtLast = s.gt.Result()
}

// gameTypeChanged tells DevTools and the world's Lua when the result moved.
func (c *Client) gameTypeChanged(s *Session) {
	if s.gt == nil {
		return
	}
	g := s.gt.Result()
	if g == s.gtLast {
		return
	}
	s.gtLast = g
	c.squatGameType(s, g)
	c.devtoolsEvent(s.World.Name, "session.gametype", "engine", g.Fields())
	c.luaEvent(s.World.Name, "gametype", g.Fields())
}

// gameTypeLine feeds one line of the game's text; true hides it (the probe's answer).
func (c *Client) gameTypeLine(s *Session, plain string) bool {
	if s.gt == nil {
		return false
	}
	changed, gag := s.gt.Line(plain)
	if changed {
		c.gameTypeChanged(s)
	}
	return gag
}

// gameTypeMessage feeds MSSP.
func (c *Client) gameTypeMessage(s *Session, proto, name, raw string, value any) {
	if s.gt == nil {
		return
	}
	var changed bool
	switch proto {
	case "mssp":
		v, _ := value.(string)
		changed = s.gt.MSSP(name, v)
	}
	if changed {
		c.gameTypeChanged(s)
	}
}

// gameTypeSent notes a line sent to the world: a connect line schedules the version probe.
func (c *Client) gameTypeSent(s *Session, text string) {
	if s.gt == nil || !wsess.IsConnectLine(text) || !s.gt.ProbeDue() {
		return
	}
	s.gtGen++
	gen := s.gtGen
	time.AfterFunc(gameTypeProbeDelay, func() {
		c.Post(func(*tfe.Interp) { c.gameTypeProbe(s, gen) })
	})
}

func (c *Client) gameTypeProbe(s *Session, gen int) {
	if c.sess(s.sockKey()) != s || !s.open() || s.gtGen != gen || !s.gt.ProbeDue() {
		return
	}
	if err := s.sendLine(s.gt.Probe()); err != nil {
		s.gt.ProbeExpired()
		return
	}
	time.AfterFunc(gameTypeProbeWait, func() {
		c.Post(func(*tfe.Interp) {
			if s.gtGen == gen {
				s.gt.ProbeExpired()
			}
		})
	})
}

// GameType is a world's game type (its connection's; false when it has none).
func (c *Client) GameType(name string) (wsess.GameType, bool) {
	s := c.sess(name)
	if s == nil || s.gt == nil {
		return wsess.GameType{}, false
	}
	return s.gt.Result(), true
}

// SetGameType chooses the game type for a world's connection ("" or auto: detect).
func (c *Client) SetGameType(name, t string) error {
	s := c.sess(name)
	if s == nil || s.gt == nil {
		return errors.New(name + " is not connected")
	}
	if _, err := s.gt.SetOverride(t, wsess.GameSourceUser); err != nil {
		return err
	}
	c.gameTypeChanged(s)
	return nil
}

// gameTypeWorldSetting follows /worldset game_type for a live connection of that world.
func (c *Client) gameTypeWorldSetting(name string) {
	s := c.sess(name)
	if s == nil || s.gt == nil {
		return
	}
	v, _ := c.ws.book.Setting(name, world.GameTypeSetting)
	if _, err := s.gt.SetOverride(v, wsess.GameSourceWorld); err == nil {
		c.gameTypeChanged(s)
	}
}

func (c *Client) installGameType() {
	tf.RegisterGameType(c.in, tf.GameTypeAccess{Get: c.GameType, Set: c.SetGameType, Echo: func(l string) { c.out(l) }})
}

func (h *luaHost) GameType(w string) wsess.GameType {
	g, _ := h.c.GameType(w)
	return g
}
func (h *luaHost) SetGameType(w, t string) error { return h.c.SetGameType(w, t) }
func (j jsSessions) GameType(w string) wsess.GameType {
	g, _ := j.c.GameType(w)
	return g
}
func (j jsSessions) SetGameType(w, t string) error { return j.c.SetGameType(w, t) }

// squatGameType tells the relay's session (and so every attached display) the game type.
func (c *Client) squatGameType(s *Session, g wsess.GameType) {
	if s.squatID != "" && c.sq.active() {
		c.sq.sq.SetGameType(s.squatID, g.Type, g.Source)
	}
}
