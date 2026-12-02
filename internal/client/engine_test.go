// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
)

// gtfparser.Runner's channel held 256 items and Post blocked when it was full. On core.Loop a
// flood of posts while the loop is busy returns at once.
func TestPostNeverBlocksWhileTheLoopIsBusy(t *testing.T) {
	c, _, _ := newTestClient(t)
	release := make(chan struct{})
	busy := make(chan struct{})
	c.Post(func(*gtfparser.Interp) { close(busy); <-release })
	<-busy
	posted := make(chan struct{})
	go func() {
		for range 100000 {
			c.Post(func(*gtfparser.Interp) {})
		}
		close(posted)
	}()
	select {
	case <-posted:
	case <-time.After(5 * time.Second):
		t.Fatal("Post blocked while the loop was busy")
	}
	close(release)
	c.Do(func(*gtfparser.Interp) {}) // everything queued runs
}

// gtfparser.Runner's Do called from its own goroutine waited forever. Now it runs inline.
func TestDoFromTheLoopRunsInline(t *testing.T) {
	c, _, _ := newTestClient(t)
	done := make(chan bool, 1)
	go c.Do(func(*gtfparser.Interp) {
		ran := false
		c.Do(func(*gtfparser.Interp) { ran = true })
		done <- ran
	})
	select {
	case ran := <-done:
		if !ran {
			t.Fatal("nested Do did not run")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Do from the loop deadlocked")
	}
}

// Slow work (an update check, a CMCP download) runs on a worker: while it waits, the loop keeps
// handling everyone else, and its result comes back on the loop.
func TestSlowWorkDoesNotStallTheLoop(t *testing.T) {
	c, _, _ := newTestClient(t)
	block := make(chan struct{})
	result := make(chan bool, 1)
	c.Do(func(*gtfparser.Interp) {
		asyncNet(c.run, func(context.Context) (int, error) { <-block; return 42, nil },
			func(v int, err error) { result <- c.run.OnLoop() && v == 42 && err == nil })
	})
	other := make(chan struct{})
	c.Post(func(*gtfparser.Interp) { close(other) })
	select {
	case <-other:
	case <-time.After(2 * time.Second):
		t.Fatal("the loop stalled behind slow work")
	}
	close(block)
	select {
	case ok := <-result:
		if !ok {
			t.Fatal("the result did not come back on the loop")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no result")
	}
}
