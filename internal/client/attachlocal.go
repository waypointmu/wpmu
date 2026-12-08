// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"encoding/json"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/line"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

// attachlocal.go: an attached world's scripts run in this wpmu (waypointmu docs/design/25 5.3,
// 05 "Attached worlds' scripts run on the display"). The relay holds the game connection; the
// link's sink is a front/remote Local whose runner is this file's: each live game line of an
// attached world runs through TF's triggers and the world's Lua and JS here, as a direct
// connection's line does, and what they leave (gagged, substituted, hilited, lines added after)
// is what the world shows. GMCP and MSDP feed the world's tables, hooks and events. The world's
// packages start when its session is first seen. What the user types always goes to the relay;
// automatic sends (triggers, timers, events) go only while this display holds the session's
// scripts focus (head.scripts auto), else the Local drops them and says so once. Replayed lines
// (an attach's backlog) are shown as they are. Live lines go through the line sequencer and are
// kept in the global history (/recall -g; an attached world is not a TF-defined world, so it has no
// world history). The world's scripts, packages and data are keyed by its relay identity,
// "host:port @relay" (relayworld.go); TF and the status line call it <world>@<host>.

// attachRunner is remote.LocalRunner and LocalSessions for one attach. Every call is on the loop.
type attachRunner struct {
	c  *Client
	st *attachState
}

var (
	_ remote.LocalRunner   = attachRunner{}
	_ remote.LocalSessions = attachRunner{}
)

// nameFor is the local world of one of the engine's sessions: <world>@<host>, or with the session
// id when a world of this computer already has that name. It is kept per session.
func (c *Client) attachNameFor(st *attachState, info proto.SessionInfo) string {
	if n, ok := st.names[info.ID]; ok {
		return n
	}
	name := attachWorldName(info.Name, st.host)
	if old := c.sessions[name]; old != nil && old.remote == nil {
		name = attachWorldName(info.Name+"-"+info.ID, st.host)
	}
	if st.names == nil {
		st.names = map[string]string{}
	}
	st.names[info.ID] = name
	return name
}

// Session implements remote.LocalSessions: the world's session appeared, changed or ended.
func (r attachRunner) Session(world string, info proto.SessionInfo) {
	c, st := r.c, r.st
	if c.att != st {
		return
	}
	c.attachSession(st, info)
	if st.open == nil {
		st.open = map[string]bool{}
	}
	was, seen := st.open[world]
	open := info.State != proto.StateEnded
	st.open[world] = open
	defer c.gpAttachedJoin(st, world, info) // its screens, if the relay passes GMCP+ on
	switch {
	case open && !seen:
		c.packagesConnect(world) // its packages start (the relay's session may be hours old)
	case open && !was:
		c.packagesConnect(world)
		c.luaEvent(world, "connect", map[string]any{"world": world})
	case !open && was:
		c.luaEvent(world, "disconnect", map[string]any{"world": world})
		c.gm.Disable(world)
		delete(st.gmcp, world)
	}
}

// Line implements remote.LocalRunner: a live game line goes through the line sequencer as a
// direct connection's does (contexts.go): TF in the TF context, Lua and JS in the world's context,
// then attachCommit, which hands back what to show and keeps it in the world's history (/recall).
func (r attachRunner) Line(world string, l line.Line, live bool) []line.Line {
	c := r.c
	s := c.sessions[world]
	if s == nil || s.remote == nil || !live || l.Prompt || c.att != r.st {
		return []line.Line{l}
	}
	s.lastRecv = c.cfg.Now()
	cells := spansToCells(protoSpans(l.Spans))
	rl := &recvLine{s: s, cells: cells, plain: ui.StripCells(cells), att: &l}
	var out []line.Line
	prev := r.st.collect
	r.st.collect = &out
	s.lineSeq++
	c.cx.lines.Push(s.scriptWorld(), rl, c.publishWorld(s, s.lineSeq))
	r.st.collect = prev
	return out // a line queued behind an earlier one of the world is shown by attachCommit itself
}

// attachCommit is the sequencer's last stage for an attached world's line: the line as TF and the
// scripts left it (gagged, substituted, hilited) and the lines they added, recorded in the world's
// history; handed to Line when it waits for them, else shown at once.
func (c *Client) attachCommit(l *recvLine, res *gtfparser.LineResult, lr luaResult) {
	s, cells, plain, src := l.s, l.cells, l.plain, *l.att
	world := s.scriptWorld()
	if res.Bell {
		c.bell()
	}
	var out []line.Line
	shown := func(cs []layout.Cell, text string) {
		src.Spans = c.lineSpans(cs)
		out = append(out, src)
		attrs := ""
		if res.NoHistory {
			attrs += "G"
		}
		if res.NoLog {
			attrs += "L"
		}
		c.in.RecordWorldLineAttr(s.World.Name, text, attrs)
	}
	switch {
	case lr.gag:
	case lr.changed && !res.Gag:
		shown(lr.cells, lr.text)
	case res.Gag || s.isQuiet(plain):
	default:
		shown(c.overlay(cells, plain, res), res.Line.Text)
	}
	for _, a := range lr.after {
		out = append(out, line.Line{Session: src.Session, Origin: line.Script, Time: src.Time, Spans: c.lineSpans(c.mudletLinkCells(world, a))})
	}
	if st := c.att; st != nil && st.collect != nil {
		*st.collect = append(*st.collect, out...)
		return
	}
	for _, o := range out {
		c.ui.AddLine(s.scr, spansToCells(protoSpans(o.Spans)))
	}
	c.scheduleRender()
}

// Data implements remote.LocalRunner: GMCP and MSDP of an attached world, live only (a replayed
// message's events would repeat what already ran).
func (r attachRunner) Data(world string, msg any, live bool) {
	c := r.c
	s := c.sessions[world]
	if s == nil || s.remote == nil || !live || c.att != r.st {
		return
	}
	switch m := msg.(type) {
	case proto.GmcpMsg:
		if r.st.gmcp == nil {
			r.st.gmcp = map[string]bool{}
		}
		if !r.st.gmcp[world] {
			r.st.gmcp[world] = true
			c.gm.Resume(world) // negotiated by the relay: nothing is sent from here
		}
		raw := string(m.Data)
		p := m.Package // the world's GMCP tree and Lua's gmcp event, under its relay identity
		if raw != "" {
			p += " " + raw
		}
		_, _ = c.gm.Feed(world, []byte(p))
		c.luaGMCP(world, m.Package, raw)
		var v any
		_ = json.Unmarshal(m.Data, &v)
		s.store.SetGMCP(m.Package, v, raw)
		c.dataChanged(s, "gmcp:"+m.Package)
		arg := m.Package
		if raw != "" {
			arg += " " + raw
		}
		c.withWorld(s, func() { c.in.FireHook("GMCP", arg) })
	case proto.MsdpMsg:
		for k, v := range m.Vars {
			s.store.SetMSDP(k, v)
			c.dataChanged(s, "msdp:"+k)
			c.withWorld(s, func() { c.in.FireHook("MSDP", k+"="+flatten(v)) })
		}
	}
}

// attachTyped runs fn as the handling of a line typed in an attached world: its sends are the
// user's and always go to the relay.
func (c *Client) attachTyped(s *Session, fn func()) {
	if s == nil || s.remote == nil || c.att == nil || c.att.local == nil {
		fn()
		return
	}
	c.att.local.Typed(s.scriptWorld(), fn)
}

// attachSendGMCP is a script's sendGMCP in an attached world, under the automatic-send rule.
func (c *Client) attachSendGMCP(s *Session, pkg, data string) error {
	if c.att == nil || c.att.local == nil {
		return remote.ErrNotAttached
	}
	return c.att.local.SendGMCP(s.scriptWorld(), pkg, data)
}
