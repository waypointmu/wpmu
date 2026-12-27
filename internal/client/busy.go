// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/waypointmu/gtfparser"
)

// The busy indicator: one line at the bottom of the output (ui.UI.Busy) while something takes
// longer than half a second, updated in place and gone when done. The same wording and delay as
// the graphical client (waypointmu-client state/busy.ts).

const (
	busyDelay = 500 * time.Millisecond
	busyFrame = 100 * time.Millisecond
)

var (
	busyBraille = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	busyASCII   = []string{"|", "/", "-", `\`}
)

type busyTask struct {
	id, label string
	n, count  int
	since     time.Time
}

type busyState struct {
	mu      sync.Mutex
	tasks   []busyTask
	ticking bool
	queued  atomic.Bool      // a tick is waiting for the client goroutine
	now     func() time.Time // nil: time.Now (tests set it)
}

func (b *busyState) clock() time.Time {
	if b.now != nil {
		return b.now()
	}
	return time.Now()
}

func (b *busyState) index(id string) int {
	return slices.IndexFunc(b.tasks, func(t busyTask) bool { return t.id == id })
}

// BusyBegin reports work in progress: id names it until BusyEnd, label says what is happening
// ("Loading Typhon packages…"), count is how many items it has (0: unknown). The same id again
// replaces the label and count. Safe from any goroutine.
func (c *Client) BusyBegin(id, label string, count int) {
	b := &c.busy
	b.mu.Lock()
	defer b.mu.Unlock()
	if i := b.index(id); i >= 0 {
		b.tasks[i].label, b.tasks[i].count = label, count
		return
	}
	b.tasks = append(b.tasks, busyTask{id: id, label: label, count: count, since: b.clock()})
	if !b.ticking && !c.cfg.Headless {
		b.ticking = true
		go c.busyLoop()
	}
}

// BusyUpdate moves a task on: n is the item it is at (0: unchanged), label replaces the wording
// ("" unchanged). An unknown id changes nothing. Safe from any goroutine.
func (c *Client) BusyUpdate(id string, n int, label string) {
	b := &c.busy
	b.mu.Lock()
	defer b.mu.Unlock()
	if i := b.index(id); i >= 0 {
		if n > 0 {
			b.tasks[i].n = n
		}
		if label != "" {
			b.tasks[i].label = label
		}
	}
}

// BusyEnd removes a task, and the line with it. Safe from any goroutine.
func (c *Client) BusyEnd(id string) {
	b := &c.busy
	b.mu.Lock()
	i := b.index(id)
	if i >= 0 {
		b.tasks = slices.Delete(b.tasks, i, i+1)
	}
	b.mu.Unlock()
	if i >= 0 {
		c.scheduleRender()
	}
}

// BusyPaint draws the line now if it has changed, for work that holds the client goroutine (where
// no tick can get in): call it on that goroutine between the steps.
func (c *Client) BusyPaint() {
	if c.busyLine() != c.ui.Busy {
		c.Render()
	}
}

// busyLine is the line to show now ("" none): the newest task that has lasted busyDelay. The
// spinner is left out, so the line is still text, under /set reduced_motion=on, with a screen
// reader and in non-visual mode; non-visual mode leaves out the count too, so that only a new
// label rewrites the line. On the client goroutine.
func (c *Client) busyLine() string {
	if line := c.transferLine(c.ui.W); line != "" {
		return line // a download says more than the spinner would
	}
	b := &c.busy
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.clock()
	for i := len(b.tasks) - 1; i >= 0; i-- {
		t := b.tasks[i]
		age := now.Sub(t.since)
		if age < busyDelay {
			continue
		}
		line := t.label
		if c.ui.Visual && t.n > 0 && t.count > 0 {
			line = fmt.Sprintf("%s %d of %d", line, t.n, t.count)
		}
		if !c.term.caps.UTF8 {
			line = strings.ReplaceAll(line, "…", "...")
		}
		if !c.ui.Visual || c.term.caps.Reader || strings.EqualFold(strings.TrimSpace(c.in.Var("reduced_motion")), "on") {
			return line
		}
		frames := busyASCII
		// the Linux console says UTF-8 but its font has no braille
		if c.term.caps.Glyphs.Braille && os.Getenv("TERM") != "linux" {
			frames = busyBraille
		}
		return frames[int((age-busyDelay)/busyFrame)%len(frames)] + " " + line
	}
	return ""
}

// busyLoop repaints while there is work, and ends with it.
func (c *Client) busyLoop() {
	t := time.NewTicker(busyFrame)
	defer t.Stop()
	b := &c.busy
	for {
		select {
		case <-c.done:
			return
		case <-t.C:
		}
		b.mu.Lock()
		if len(b.tasks) == 0 {
			b.ticking = false
			b.mu.Unlock()
			return
		}
		b.mu.Unlock()
		if b.queued.CompareAndSwap(false, true) {
			c.Post(func(*gtfparser.Interp) {
				b.queued.Store(false)
				c.BusyPaint()
			})
		}
	}
}
