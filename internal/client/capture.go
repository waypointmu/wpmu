// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"errors"
	"time"

	"github.com/itsnotyoutoday/gtfparser"

	"github.com/itsnotyoutoday/waypointmu/front/remote"
	"github.com/itsnotyoutoday/waypointmu/lang/js"
	"github.com/itsnotyoutoday/waypointmu/lang/lua"
	"github.com/itsnotyoutoday/waypointmu/line"
	gnet "github.com/itsnotyoutoday/waypointmu/net"
	"github.com/itsnotyoutoday/waypointmu/perm"
	wsess "github.com/itsnotyoutoday/waypointmu/session"
	"github.com/itsnotyoutoday/waypointmu/swp/wire"
)

// capture.go: quiet reads (waypointmu docs/design/03 "Capture", 05 "Remote capture", 11 step 2).
// wpmu.session.capture sends commands to the game bracketed by marker lines and returns the
// answer instead of showing it: the line pipeline offers every received line to the session's
// Capturer before triggers, display and history (processLine). A script other than the user's
// own needs session:capture (implicit for a package in its own world). In a world attached from a
// relay the relay runs the capture (Link.Capture); as a relay this wpmu runs one for an attached
// display (remote.Server.Capture).

// capturer is s's Capturer for the connection, made on first use; nil when s is not connected
// here (an attached world's captures run on the relay).
func (c *Client) capturer(s *Session) *wsess.Capturer {
	if s.capr != nil || s.remote != nil {
		return s.capr
	}
	s.capr = wsess.NewCapturer(wsess.CapturerOptions{
		Send: func(text string) error { // one line, no echo, no scripts, no history
			return s.write(func(conn *gnet.Conn) error { return conn.SendLine(text) })
		},
		After: func(d time.Duration, fn func()) func() {
			id := c.run.loop.After(d, func() { fn(); c.afterTask() })
			return func() { c.run.loop.Stop(id) }
		},
	})
	return s.capr
}

// captureOffer is the pipeline's step before the game-type probe and triggers: it reports whether
// the line belongs to a capture and goes no further.
func (c *Client) captureOffer(s *Session, plain string) bool {
	if s.capr == nil {
		return false
	}
	return s.capr.Offer(line.Line{Spans: []line.Span{{Text: plain}}})
}

// captureEnded fails a session's running and queued captures (its connection ended); the next
// connection gets a new Capturer.
func (c *Client) captureEnded(s *Session) {
	if s.capr != nil {
		s.capr.End()
		s.capr = nil
	}
}

// quietRead runs a quiet read on world for whoever already passed the permission check.
func (c *Client) quietRead(world string, cmds []string, o wsess.CaptureOptions, done func([]line.Line, error)) {
	s := c.sessions[world]
	if s == nil || s.dead() {
		done(nil, wsess.ErrCaptureEnded)
		return
	}
	if s.remote != nil {
		c.captureRemote(s, cmds, o, done)
		return
	}
	if !s.open() {
		done(nil, wsess.ErrCaptureEnded)
		return
	}
	c.capturer(s).Capture(cmds, o, done)
}

// captureRemote asks the relay holding an attached world to run the capture (ext.head capture).
func (c *Client) captureRemote(s *Session, cmds []string, o wsess.CaptureOptions, done func([]line.Line, error)) {
	st := c.att
	if st == nil || st.link == nil {
		done(nil, wsess.ErrCaptureEnded)
		return
	}
	id := s.remote.id
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), min(timeout, remote.MaxRemoteCaptureTimeout)+5*time.Second)
		defer cancel()
		texts, err := st.link.Capture(ctx, id, cmds, o)
		c.Post(func(*gtfparser.Interp) {
			if err != nil {
				done(nil, err)
				return
			}
			ls := make([]line.Line, len(texts))
			for i, t := range texts {
				ls[i] = line.Line{Spans: []line.Span{{Text: t}}}
			}
			done(ls, nil)
		})
	}()
}

var (
	_ lua.CaptureHost = (*luaHost)(nil)
	_ js.CaptureHost  = jsSessions{}
)

// Capture implements lua.CaptureHost: owner needs session:capture (asked like any permission;
// implicit for a package in its own world, never asked for the user's own scripts).
func (h *luaHost) Capture(world, owner string, cmds []string, o wsess.CaptureOptions, done func([]line.Line, error)) {
	c := h.c
	p := c.principal(world, owner)
	if p.Kind == perm.User {
		c.quietRead(world, cmds, o, done)
		return
	}
	c.perms().Request(p, perm.SessionCapture, "send commands to "+world+" quietly and read their answers", func(ok bool) {
		if !ok {
			done(nil, errors.New("session:capture was refused"))
			return
		}
		c.quietRead(world, cmds, o, done)
	})
}

// Capture implements js.CaptureHost (the realm has checked session:capture).
func (j jsSessions) Capture(world string, cmds []string, o wsess.CaptureOptions, done func([]line.Line, error)) {
	j.c.quietRead(world, cmds, o, done)
}

// relayCapture is remote.Server.Capture: an attached display's extension reads one of this
// engine's sessions quietly. The session is found by its squatter id; one this engine does not
// hold (or not connected) answers ErrCaptureEnded.
func (c *Client) relayCapture(_ wire.Peer, sess string, cmds []string, o wsess.CaptureOptions, done func([]string, error)) {
	var s *Session
	for _, x := range c.order {
		if x.squatID == sess && sess != "" {
			s = x
		}
	}
	if s == nil || s.remote != nil || !s.open() {
		done(nil, wsess.ErrCaptureEnded)
		return
	}
	c.capturer(s).Capture(cmds, o, func(ls []line.Line, err error) {
		if err != nil {
			done(nil, err)
			return
		}
		done(wsess.CaptureTexts(ls), nil)
	})
}
