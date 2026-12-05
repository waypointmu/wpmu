// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/core"
	"github.com/itsnotyoutoday/waypointmu/line"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
)

// Execution contexts (waypointmu docs/design/24-execution-contexts.md, phase P2). Every context is
// inline: it shares the loop's goroutine and its work runs where it is called, so behaviour is as
// before. What the contexts add is the bookkeeping P3 builds on: TF runs in the "tf" context, each
// world's Lua state and JS realms in that world's "world:<name>" context (the user's global
// scripts in "user"), each with its accounting (the debugger reads it), and every script's way to
// main goes through its context's MainPort, which refuses a world a package is confined from or
// excluded from (doc 25 phase F, contexts' Excluded hook; packages.go).
type ctxState struct {
	cs      *core.Contexts
	tf      *core.Context       // the TF interpreter's context
	lines   *core.LineSequencer // each world's received lines: TF, then the world context, then display
	mirrors core.WorldMirrors   // each world's frozen state, published per line
}

// contextsInit opens the contexts on the client's loop and the TF context, and makes the line
// sequencer. Called in New right after the loop is made, before any script runtime exists.
func (c *Client) contextsInit() {
	cs, err := core.NewContexts(c.run.loop, core.ContextsOptions{Excluded: c.pkgExcluded})
	if err != nil { // only ContextsThreads is refused, and wpmu asks for inline
		panic(err)
	}
	x := &ctxState{cs: cs, tf: cs.Open(core.KindTF, "")}
	x.lines = core.NewLineSequencer(core.LineStages{
		PreMatch: func(*core.LineJob) bool { return true }, // luaLine passes a world without scripts at once
		TF:       func(j *core.LineJob, done func(any)) { done(c.lineTF(j.Line.(*recvLine))) },
		World: func(j *core.LineJob, done func(any)) {
			l := j.Line.(*recvLine)
			done(c.luaLine(j.World, l.plain, l.cells, j.TF.(*gtfparser.LineResult).Gag))
		},
		Commit: func(j *core.LineJob) {
			var lr luaResult
			if j.Final != nil {
				lr = j.Final.(luaResult)
			}
			c.lineCommit(j.Line.(*recvLine), j.TF.(*gtfparser.LineResult), lr)
		},
	}, core.LineSequencerOptions{
		Contexts: cs,
		TF:       func() *core.Context { return x.tf },
		World: func(world string) *core.Context {
			w, _ := cs.World(world)
			return w // nil when the world has no scripts' context: the stage runs on main
		},
	})
	c.cx = x
}

// recvLine is one received line as the sequencer carries it through its stages.
type recvLine struct {
	s     *Session
	cells []layout.Cell
	plain string
	att   *line.Line // an attached world's line as the relay sent it (attachlocal.go); nil for a direct one
}

// publishWorld freezes world's state into its mirror (read by contexts without asking main).
func (c *Client) publishWorld(s *Session, seq uint64) *core.WorldState {
	st := &core.WorldState{World: s.scriptWorld(), Seq: seq, Connected: !s.dead(), Prompt: s.prompt,
		LastInput: s.lastSend, LastRecv: s.lastRecv, At: c.cfg.Now()}
	c.cx.mirrors.Mirror(s.scriptWorld()).Publish(st)
	return st
}

// forgetWorldLines drops a closed session's line queue and mirror.
func (c *Client) forgetWorldLines(world string) {
	if c.cx == nil {
		return
	}
	c.cx.lines.Forget(world)
	c.cx.mirrors.Forget(world)
}
