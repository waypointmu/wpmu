// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"errors"
	"fmt"
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/head/control"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/squatter"
	"github.com/waypointmu/wpmu/internal/ui"
)

// Control and observing in wpmu (waypointmu docs/design/38). The lock is served by the squatter
// (internal/squatter/control.go); this file is wpmu's side:
//
//   - /assume and /release, typed at this keyboard only (never from a script, a trigger or a remote
//     control: the same guard as /relayadmin);
//   - the automation pause: while a client other than this relay controls a session, the engine does
//     not send what the world's triggers, timers and hooks would (a typed line and its aliases pass);
//   - control() and control_mine() for scripts, and the CONTROL hook;
//   - the status line segment and the /relay who lines that say who controls.

// controlUsage is the one-line usage of both commands.
const controlUsage = "% usage: /assume [session|world]   /release [session|world]   (/relay who shows who controls)"

// ControlSink: the squatter tells the engine what a control change does on this side.

// ControlPaused pauses or resumes the world's automation (the squatter calls it on the engine goroutine).
func (h *squatHost) ControlPaused(session string, paused bool) {
	c := h.c
	s := c.squatSession(session)
	if s == nil {
		return
	}
	if c.in.WorldAutomationPaused(s.World.Name) != paused {
		c.in.SetWorldAutomationPaused(s.World.Name, paused)
	}
	c.scheduleRender() // the status line shows who controls
}

// ControlChanged fires the CONTROL hook in the world's context.
func (h *squatHost) ControlChanged(session, controller, previous, reason string) {
	c := h.c
	s := c.squatSession(session)
	if s == nil || c.host == nil {
		return
	}
	who := controller
	if who == "" {
		who = "this relay"
	}
	c.readerNote("Control of %s is now with %s.", s.World.Name, who)
	c.withWorld(s, func() { c.host.ControlChanged(controller, previous, reason) })
}

// controlSync makes the engine's pause follow the squatter's state for a session just linked (a
// restart gives a session back with the control a client held).
func (c *Client) controlSync(s *Session) {
	if c.sq == nil || s == nil || s.squatID == "" || c.in == nil {
		return
	}
	if want := c.sq.sq.ControlRemote(s.squatID); want || c.in.WorldAutomationPaused(s.World.Name) {
		c.in.SetWorldAutomationPaused(s.World.Name, want)
	}
}

// ControlOf answers lang/tf's ControlSource: who controls the world's session. A world nobody else
// controls answers as a client that shares nothing does ("" and mine): the relay's own scripts run.
func (c *Client) ControlOf(world string) (control.Info, bool) {
	own := control.Info{Mine: true}
	if c.sq == nil || !c.sq.active() {
		return own, true
	}
	if i := strings.LastIndexByte(world, '#'); i > 0 { // a socket address: name#2
		world = world[:i]
	}
	s := c.sess(world)
	if s == nil || s.squatID == "" {
		return own, true
	}
	v := c.sq.sq.ControlOf(s.squatID)
	if !v.Remote {
		return own, true
	}
	return control.Info{Controller: (control.Labels{}).For(v.Kind), Kind: v.Kind}, true
}

// enableControlHook turns the CONTROL hook event on (after the interpreter is made or loaded again).
func (c *Client) enableControlHook() {
	if c.host != nil {
		c.host.EnableControlHook()
	}
}

// controlTarget resolves the argument of /assume and /release to a shared session.
func (c *Client) controlTarget(cmd, arg string) (*Session, bool) {
	var s *Session
	if arg == "" {
		s = c.fg()
		if s == nil {
			c.out("% /" + cmd + ": no world is in the foreground (name one)")
			return nil, false
		}
	} else if s = c.sessionRef(arg); s == nil {
		c.out("% /" + cmd + ": no session or world named " + arg)
		return nil, false
	}
	if c.sq == nil || !c.sq.active() || s.squatID == "" {
		c.out("% /" + cmd + ": " + s.World.Name + " is not shared: turn the relay on with /relay on")
		return nil, false
	}
	return s, true
}

// controlAllowed is the guard of /assume and /release: only what the player typed at this keyboard.
func (c *Client) controlAllowed(args, name string) bool {
	if c.rc.injecting || c.capture != nil {
		return false
	}
	return tf.PlayerTyped(c, args, name)
}

// cmdAssume is /assume [session|world]: take control of the session from the client that holds it.
func (c *Client) cmdAssume(_ *gtfparser.Interp, args string) gtfparser.Value {
	if !c.controlAllowed(args, "assume") {
		c.echoLine(mpkg.NotTyped)
		return gtfparser.Int(0)
	}
	arg := strings.TrimSpace(args)
	if strings.ContainsAny(arg, " \t") {
		c.out(controlUsage)
		return gtfparser.Int(0)
	}
	s, ok := c.controlTarget("assume", arg)
	if !ok {
		return gtfparser.Int(0)
	}
	switch err := c.sq.sq.LocalAssume(s.squatID); {
	case err == nil:
		c.out("% You have taken control of " + s.World.Name + ". Its triggers and timers run here; /release gives it back.")
		return gtfparser.Int(1)
	case errors.Is(err, squatter.ErrAlreadyControl):
		c.out("% /assume: you already have control of " + s.World.Name + ".")
		return gtfparser.Int(1)
	case errors.Is(err, control.ErrHeld):
		c.out("% /assume: " + s.World.Name + ": control is held by another account.")
	default:
		c.out("% /assume: " + s.World.Name + ": " + err.Error())
	}
	return gtfparser.Int(0)
}

// cmdRelease is /release [session|world]: step down. Control returns to this relay.
func (c *Client) cmdRelease(_ *gtfparser.Interp, args string) gtfparser.Value {
	if !c.controlAllowed(args, "release") {
		c.echoLine(mpkg.NotTyped)
		return gtfparser.Int(0)
	}
	arg := strings.TrimSpace(args)
	if strings.ContainsAny(arg, " \t") {
		c.out(controlUsage)
		return gtfparser.Int(0)
	}
	s, ok := c.controlTarget("release", arg)
	if !ok {
		return gtfparser.Int(0)
	}
	switch err := c.sq.sq.LocalRelease(s.squatID); {
	case err == nil:
		c.out("% You have released control of " + s.World.Name + ". Control is back with this relay.")
		return gtfparser.Int(1)
	case errors.Is(err, squatter.ErrNothingToGive):
		c.out("% /release: no client holds control of " + s.World.Name + ": this relay's scripts run already.")
		return gtfparser.Int(1)
	case errors.Is(err, squatter.ErrControlledBy):
		c.out("% /release: a client holds control of " + s.World.Name + "; /assume takes it from there.")
	default:
		c.out("% /release: " + s.World.Name + ": " + err.Error())
	}
	return gtfparser.Int(0)
}

// ---- who controls ----

// controlWords says who controls a session in a sentence-ready phrase ("" when the holder does).
func controlWords(v squatter.ControlView) string {
	switch {
	case v.Remote && v.Kind == control.ActorAdmin:
		return "an admin"
	case v.Remote:
		return "another client"
	case v.Local:
		return "this terminal (taken with /assume)"
	}
	return ""
}

// controlWho adds the control lines to /relay who: for every session, who controls it.
func (c *Client) controlWho() {
	sq := c.sq.sq
	if sq.Control() == nil {
		return
	}
	var lines []string
	other := false
	for _, s := range c.order() {
		if s.squatID == "" {
			continue
		}
		v := sq.ControlOf(s.squatID)
		who := controlWords(v)
		if who == "" {
			who = "this relay (its triggers and timers run)"
		} else {
			other = true
		}
		lines = append(lines, fmt.Sprintf("  %-20s %s", s.World.Name, who))
	}
	if len(lines) == 0 || (!other && len(sq.Presence()) <= 1) {
		return // nobody is attached and nobody took control: the relay controls, as always
	}
	c.out("Control:")
	c.out(lines...)
}

// controlMarker adds the segment that says who controls the foreground session to the status line,
// when it is not this relay: a game cannot write it (it is drawn here, not by the game's text).
func (c *Client) controlMarker(u *ui.UI, rows [][]layout.Cell) [][]layout.Cell {
	s := c.fg()
	if c.sq == nil || s == nil || s.squatID == "" || !c.sq.active() {
		return rows
	}
	who := controlWords(c.sq.sq.ControlOf(s.squatID))
	if who == "" {
		return rows
	}
	text := " CONTROL: " + who + " "
	u.StatH = max(u.StatH, 1)
	if len(rows) == 0 {
		rows = [][]layout.Cell{ui.PlainCells(strings.Repeat(" ", u.W), layout.Attr{Reverse: true})}
	}
	mark := ui.PlainCells(text, layout.Attr{Bold: true})
	row := append([]layout.Cell(nil), rows[0]...)
	for len(row) < u.W {
		row = append(row, layout.Cell{R: ' '})
	}
	end := u.W - 1
	if c.rc.on { // left of the REMOTE marker (remotectl.go)
		end -= len(" REMOTE ACT ") + 8
	}
	at := max(end-len(mark), 0)
	copy(row[at:], mark)
	rows[0] = row
	return rows
}
