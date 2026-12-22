// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/registry"
	"github.com/waypointmu/wpmu/internal/ui"
)

// The interpreter's host is waypointmu's lang/tf.Host: it keeps the decisions TinyFugue makes and
// reaches this client's screens and connections through the tf.Client primitives below. Everything
// here runs on the engine loop.
var _ tf.Client = (*Client)(nil)

// ---- tf.Output ----

// target is the screen a tf.Target names.
func (c *Client) target(t tf.Target) *ui.Screen {
	if t.World != "" {
		if s := c.sess(t.World); s != nil {
			return s.scr
		}
	}
	if t.Fg {
		return c.fgScreen()
	}
	return c.screenFor()
}

// PrintAttr implements tf.Output.
func (c *Client) PrintAttr(t tf.Target, s gtfparser.AttrString) bool {
	cells := c.attrCells(s)
	if c.addLine(c.target(t), cells) {
		return true
	}
	c.recallKeep(cells)
	return false
}

// PrintText implements tf.Output.
func (c *Client) PrintText(t tf.Target, attrs, text string) { c.echoTo(c.target(t), attrs, text) }

// WorldOutput implements tf.Output (tf: world_output): history, log, the screen, and the activity
// bookkeeping when the world is in the background. Triggers do not see it.
func (c *Client) WorldOutput(world string, t gtfparser.AttrString) {
	if s := c.sess(world); s != nil {
		c.showWorldLine(s, c.attrCells(t), t.Text, nil)
	}
}

// DisplayGameLine implements tf.Output (fake_recv after triggers).
func (c *Client) DisplayGameLine(world, line string) {
	s := c.sess(world)
	if s == nil {
		return
	}
	c.gameLine = true
	c.showWorldLine(s, c.decodeLine(s, line), line, nil)
	c.gameLine = false
}

// Alert implements tf.Output.
func (c *Client) Alert(text string) { c.raiseAlert(text) }

// MarkAlert implements tf.Output.
func (c *Client) MarkAlert(world string) {
	if s := c.sess(world); s != nil {
		s.alertID = c.alertSeq
	}
}

// CaptureFailed implements tf.Output.
func (c *Client) CaptureFailed() {
	if c.capture != nil { // a remote tf.exec: these events are failures of the command
		c.captureWarn = true
	}
}

// ScheduleRender implements tf.Output.
func (c *Client) ScheduleRender() { c.scheduleRender() }

// ---- tf.Sessions ----

// HasSession implements tf.Sessions.
func (c *Client) HasSession(world string) bool { return c.sess(world) != nil }

// SessionOpen implements tf.Sessions.
func (c *Client) SessionOpen(world string) bool {
	s := c.sess(world)
	return s != nil && s.open()
}

// ForegroundWorld implements tf.Sessions.
func (c *Client) ForegroundWorld() string {
	if c.fg() == nil {
		return ""
	}
	return c.fg().World.Name
}

// XWorld implements tf.Sessions.
func (c *Client) XWorld() string { return c.xworld }

// Send implements tf.Sessions.
func (c *Client) Send(world, text string) bool {
	s := c.pick(world)
	if s == nil || !s.open() {
		return false
	}
	text, ok := c.atSend(s.World.Name, text) // the send boundary: Lua aliases (decision C14)
	if !ok {
		return true
	}
	if s.sendLine(text) != nil {
		return false
	}
	c.gameTypeSent(s, text)
	return true
}

// IsForeground implements tf.Sessions.
func (c *Client) IsForeground(world string) bool {
	s := c.sess(world)
	return s != nil && s == c.fg()
}

// ConnectWorld implements tf.Sessions.
func (c *Client) ConnectWorld(w gtfparser.WorldInfo, o gtfparser.ConnectOptions) error {
	return c.connect(w, o)
}

// FlushPartial implements tf.Sessions.
func (c *Client) FlushPartial(world string) {
	if s := c.sess(world); s != nil {
		s.flushPartial()
	}
}

// Zombie implements tf.Sessions.
func (c *Client) Zombie(world, reason string) {
	if s := c.sess(world); s != nil {
		if s.remote != nil && !s.dead() {
			c.attachClose(s) // /dc in an attached world ends the game connection in the engine
		}
		s.endReason = reason
		c.zombie(s)
	}
}

// SetForeground implements tf.Sessions.
func (c *Client) SetForeground(world string, quiet bool) {
	if world == "" {
		c.foreground(nil, quiet)
		return
	}
	if s := c.sess(world); s != nil {
		c.foreground(s, quiet)
	}
}

// SocketFacts implements tf.Sessions.
func (c *Client) SocketFacts() []tf.SocketFacts {
	ss := c.socketSessions(registry.Sockets)
	out := make([]tf.SocketFacts, 0, len(ss))
	for _, s := range ss {
		out = append(out, tf.SocketFacts{
			World: s.World.Name, Host: s.World.Host, Port: s.World.Port, Addr: s.addr, State: s.state,
			SSL: s.World.SSL, NoLogin: s.opts.NoLogin, Held: s.scr.Held(), Unseen: s.scr.Unseen,
			Foreground: s == c.fg(), LastRecv: s.lastRecv, LastSend: s.lastSend,
		})
	}
	return out
}

// SetPrompt implements tf.Sessions.
func (c *Client) SetPrompt(world, text string) {
	if s := c.sess(world); s != nil {
		if s.prompt != text {
			s.promptCells = nil // a script changed the prompt: no colours to keep
		}
		s.prompt = text
	}
}

// RequestEcho implements tf.Sessions: TELNET ECHO negotiation, as tf does it. The interpreter
// recorded the request as the new state; the state is what the server agreed to, so put it back
// to that and let the server's answer (OptionChange) change it.
func (c *Client) RequestEcho(world string, on bool) {
	if s := c.sessionOf(world); s != nil && s.conn != nil {
		// The request changes the telnet negotiation state as it writes, and the state is read right
		// after, so it runs here, on the loop, as it always did. Text queued before it is written first.
		s.flushWrites(time.Second)
		s.conn.RequestEcho(on)
		c.in.SetLocalEcho(s.sockKey(), !s.conn.Enabled(telnet.OptEcho, telnet.Them))
	}
}

// WorldEvent implements tf.Sessions. A rename moves the world's state first (worldrename.go), then
// attached displays and peers with the worlds feature hear of it.
func (c *Client) WorldEvent(e gtfparser.Event) {
	if e.Kind == "renameworld" && len(e.Args) >= 2 {
		c.worldRenamed(e.Args[0], e.Args[1])
	}
	c.worldChanged(e)
	c.relayWorldEvent(e) // attached displays' world lists (relayworlds.go)
	c.squatWorldEvent(e)
}

// ---- tf.Terminal ----

// Started implements tf.Terminal.
func (c *Client) Started() time.Time { return c.started }

// TermSize implements tf.Terminal.
func (c *Client) TermSize() (int, int) { return c.ui.W, c.ui.H }

// WinLines implements tf.Terminal.
func (c *Client) WinLines() int { return c.ui.Winlines() }

func (c *Client) screenOf(world string) *ui.Screen {
	if world == "" {
		return c.ui.Scr
	}
	if s := c.sess(world); s != nil {
		return s.scr
	}
	return c.ui.Scr
}

// Paused implements tf.Terminal.
func (c *Client) Paused(world string) bool { return c.screenOf(world).Paused }

// Held implements tf.Terminal.
func (c *Client) Held(world string) int { return c.screenOf(world).Held() }

// ScrollMore implements tf.Terminal (morescroll).
func (c *Client) ScrollMore(n int) int {
	scr := c.ui.Scr
	before := scr.Vis()
	scr.Scroll(n, c.ui.Winlines())
	d := scr.Vis() - before
	// A scroll that was asked for stays, also with `more` off: /dokey pageback, TF's page keys,
	// morescroll() and the wheel all come here.
	c.wheelHold = scr.Paused
	if d < 0 {
		d = -d
	}
	return d
}

// Refilter implements tf.Terminal: a /limit filter changed.
func (c *Client) Refilter(world string) int {
	n := c.screenOf(world).Refilter()
	c.ui.Redraw()
	return n
}

// Beep implements tf.Terminal.
func (c *Client) Beep() { c.ui.Beep() }

// Suspend implements tf.Terminal.
func (c *Client) Suspend() bool {
	if c.cfg.Suspend == nil {
		return false
	}
	c.cfg.Suspend()
	c.ui.Resize()
	c.ui.Redraw()
	return true
}

// DoKey implements tf.Terminal.
func (c *Client) DoKey(op string) {
	win := c.ui.Winlines()
	switch op {
	case "REDRAW", "REFRESH":
		c.ui.Redraw()
	case "CLEAR":
		c.ui.Clear()
	case "PAUSE":
		c.ui.Scr.Pause()
	case "FLUSH", "SELFLUSH":
		c.ui.Scr.Flush(win)
	}
}

// ---- host methods the client itself still calls ----

// CurrentWorld is the world whose text or event is being processed.
func (c *Client) CurrentWorld() string { return c.host.CurrentWorld() }

// WorldExists reports whether a world is defined.
func (c *Client) WorldExists(world string) bool { return c.host.WorldExists(world) }

// Disconnect closes world's connection as /dc does.
func (c *Client) Disconnect(world string) error { return c.host.Disconnect(world) }

// MoreScroll scrolls the main screen as morescroll does.
func (c *Client) MoreScroll(n int) int { return c.host.MoreScroll(n) }

// Sockets is tf's socket list.
func (c *Client) Sockets() []gtfparser.SocketInfo { return c.eh.Sockets() }

// processLine is the pipeline for one line received from a world:
// triggers and gags, attributes, display, history and log. The line goes through the execution
// contexts' line sequencer (contexts.go): TF in the TF context (lineTF), Lua and JS in the world's
// context when it has scripts (luaLine), then display on main (lineCommit). A world's next line
// starts only after the previous one is committed, so a line a trigger causes for the same world
// is handled after the one that caused it.
func (c *Client) processLine(s *Session, line string) {
	cells := c.decodeLine(s, line)
	plain := ui.StripCells(cells)
	if c.captureOffer(s, plain) {
		return // a quiet read's marker or answer (capture.go): no triggers, display or history
	}
	if c.gameTypeLine(s, plain) {
		return // the game-type probe's answer (gametype.go)
	}
	if s.ansi.Bells > 0 {
		s.ansi.Bells = 0
		c.bell()
	}
	c.squatGame(s, cells) // the displays get the line as the game sent it, and run their own triggers
	l := &recvLine{s: s, cells: cells, plain: plain}
	s.lineSeq++
	c.cx.lines.Push(s.scriptWorld(), l, c.publishWorld(s, s.lineSeq))
}

// lineTF is the TF stage of a received line: triggers, hooks, gags and tf's watchdog.
func (c *Client) lineTF(l *recvLine) *gtfparser.LineResult {
	s := l.s
	var res *gtfparser.LineResult
	c.inLine = true
	c.withWorld(s, func() {
		res = c.in.ProcessText(gtfparser.LineInput{Text: l.plain, World: s.World.Name})
		// tf gags a line its watchdog or watchname catches, after the triggers ran
		if !res.Gag && c.in.CheckWatch(s.World.Name, res.Line.Text) {
			res.Gag = true
		}
	})
	c.inLine = false
	return res
}

// lineCommit shows (or gags) a received line once TF and the scripts have answered.
func (c *Client) lineCommit(l *recvLine, res *gtfparser.LineResult, lr luaResult) {
	if l.att != nil {
		c.attachCommit(l, res, lr) // an attached world's line: what the relay's display shows (attachlocal.go)
		return
	}
	s, cells, plain := l.s, l.cells, l.plain
	if res.Bell {
		c.bell()
	}
	if len(lr.after) > 0 {
		defer c.showAfter(s, lr.after)
	}
	c.bf.raw = cells // the line as received: kept beside a hilited or substituted one (buffer.go)
	defer func() { c.bf.raw = nil }()
	if lr.gag {
		c.bufGagged(s, cells)
		return
	} else if lr.changed && !res.Gag {
		c.showWorldLine(s, lr.cells, lr.text, res)
		return
	}
	if res.Gag || s.isQuiet(plain) {
		c.bufGagged(s, cells)
		return
	}
	c.showWorldLine(s, c.overlay(cells, plain, res), res.Line.Text, res)
}

func (c *Client) bell() {
	if c.in.TermSettings().Beep {
		c.ui.Beep()
	}
}

func (c *Client) showWorldLine(s *Session, cells []layout.Cell, plain string, res *gtfparser.LineResult) {
	attrs := ""
	noActive := false
	if res != nil {
		if res.NoHistory {
			attrs += "G"
		}
		if res.NoLog {
			attrs += "L"
		}
		noActive = res.NoActivity
	}
	fgNow := s == c.fg()
	if !fgNow && s.scr.Unseen == 0 && !noActive {
		c.withWorld(s, func() { c.in.FireHookArgs("PREACTIVITY", s.World.Name) })
	}
	c.tapGame = res != nil || c.gameLine
	if !c.addLine(s.scr, cells) {
		c.recallKeep(cells)
	}
	c.tapGame = false
	c.in.RecordWorldLineAttr(s.World.Name, plain, attrs)
	if !fgNow {
		if noActive {
			s.scr.Unseen = max(s.scr.Unseen-1, 0)
		}
		if s.scr.Unseen > 0 && !s.activeNotified {
			s.activeNotified = true
			c.readerNote("Activity in %s. /fg %s switches to it.", s.World.Name, s.World.Name)
			c.withWorld(s, func() { c.in.FireHookArgs("ACTIVITY", s.World.Name) })
		}
		c.withWorld(s, func() { c.in.FireHookArgs("BGTEXT", s.World.Name) })
		if res != nil && res.Count > 0 {
			c.withWorld(s, func() { c.in.FireHookArgs("BGTRIG", s.World.Name, plain) })
		}
	}
}

// pick resolves a world name ("" = the interpreter's current world, else the foreground one).
func (c *Client) pick(world string) *Session {
	if world == "" {
		world = c.in.CurrentWorld()
	}
	if world == "" {
		return c.fg()
	}
	if cs := c.curSock(); cs != nil && strings.EqualFold(cs.World.Name, world) {
		return cs // the session being handled (the second of a world, say), not the world's first
	}
	return c.sess(world)
}
