// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/core"
)

// engine runs the interpreter on waypointmu's core.Loop: one goroutine owns the interpreter and
// everything the client keeps (docs/ARCHITECTURE.md). It replaces gtfparser.Runner and fixes its
// three weaknesses: Post never blocks, Do called from the loop runs inline instead of deadlocking,
// and slow work runs on core.Async workers with the result posted back.
type engine struct {
	in      *gtfparser.Interp
	loop    *core.Loop
	done    chan struct{}
	started atomic.Bool
	busy    atomic.Int32 // interpreter work running on the loop (task)

	// the loop timer standing in for the interpreter's next /repeat or /quote due time
	timer   core.TimerID
	timerAt time.Time
	armed   bool
}

// Sources: work from one source runs in post order. Each connection gets its own (nextSource).
const (
	srcEngine core.Source = 1
	srcNet    core.Source = 2 // results of network work (update checks, CMCP downloads)
)

var lastSource atomic.Uint32

func init() { lastSource.Store(uint32(srcNet)) }

// nextSource returns a source for one connection's input.
func nextSource() core.Source { return core.Source(lastSource.Add(1)) }

// newEngine makes the loop without starting it: work posted before start waits in the queue, so
// the client can still set itself up (load the library) on the calling goroutine.
func newEngine(in *gtfparser.Interp) *engine {
	e := &engine{in: in, loop: core.NewLoop(core.LoopOptions{}), done: make(chan struct{})}
	e.loop.Post(srcEngine, e.rearm)
	return e
}

// start makes the loop the interpreter's owner. From here on only the loop touches it.
func (e *engine) start() {
	e.started.Store(true)
	go func() {
		defer close(e.done)
		_ = e.loop.Run(context.Background())
	}()
}

// Post queues fn on the loop and returns at once; after Close it drops fn.
func (e *engine) Post(fn func(*gtfparser.Interp)) {
	e.loop.Post(srcEngine, func() { e.task(fn) })
}

// Do runs fn on the loop and waits for it. Called on the loop it runs fn inline. After Close it
// returns at once without running fn.
func (e *engine) Do(fn func(*gtfparser.Interp)) {
	_ = e.loop.Do(context.Background(), func() { e.task(fn) })
}

// task runs one piece of interpreter work; busy says one is running ("Stop this script" for TF
// interrupts the interpreter only then, debugger.go).
func (e *engine) task(fn func(*gtfparser.Interp)) {
	e.busy.Add(1)
	defer e.busy.Add(-1)
	fn(e.in)
	e.rearm()
}

// OnLoop reports whether the caller is the loop goroutine.
func (e *engine) OnLoop() bool { return e.loop.OnLoop() }

// Close runs what is queued and stops the loop. Do not call it on the loop (it waits for the loop).
func (e *engine) Close() {
	if !e.started.Load() {
		_ = e.loop.Close() // never started: runs what was queued here
		return
	}
	// Wait until Run owns the loop before closing it: Close on a loop whose Run has not begun yet
	// would drain the queue on this goroutine while Run starts on its own.
	_ = e.loop.Do(context.Background(), func() {})
	_ = e.loop.Close()
	<-e.done
}

// rearm points the loop timer at the interpreter's next due time (/repeat, /quote). It runs after
// every piece of work, as gtfparser.Runner looked at NextDue after every call.
func (e *engine) rearm() {
	next, ok := e.in.NextDue()
	if !ok {
		if e.armed {
			e.loop.Stop(e.timer)
			e.armed = false
		}
		return
	}
	if e.armed && next.Equal(e.timerAt) {
		return
	}
	if e.armed {
		e.loop.Stop(e.timer)
	}
	d := max(next.Sub(e.loop.Clock().Now()), 0)
	e.timerAt, e.armed = next, true
	e.timer = e.loop.After(d, func() {
		e.armed = false
		e.in.RunDue()
		e.rearm()
	})
}

// async runs work on a network worker and posts done back to the loop, with the interpreter's
// timers rechecked afterwards. work must not touch client state; done may.
func asyncNet[T any](e *engine, work func(ctx context.Context) (T, error), done func(T, error)) {
	core.Async(e.loop, srcNet, work, func(v T, err error) { done(v, err); e.rearm() })
}
