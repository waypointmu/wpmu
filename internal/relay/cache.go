// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"reflect"
	"sync"
	"time"
)

// State is how fresh a source's cache is.
type State int

const (
	StateFresh   State = iota // the last refresh succeeded and is within MaxAge
	StateStale                // the last refresh succeeded but is older than MaxAge
	StateFailing              // the last refresh failed; the rows are the last good ones
)

func (s State) String() string {
	switch s {
	case StateFresh:
		return "fresh"
	case StateStale:
		return "stale"
	default:
		return "failing"
	}
}

// Cache holds one source's rows as they were at the last good refresh. Reads never touch a map
// or the network; a refresh replaces the rows with Set (success) or records Fail (failure, rows
// kept). The version moves only when the rows actually change, so a no-op refresh fires no event.
type Cache struct {
	mu      sync.Mutex
	rows    []Player
	version uint64
	loaded  time.Time // when the rows last came from a successful refresh
	lastErr string    // the last refresh error, empty after a success
	failing bool
	maxAge  time.Duration
}

// NewCache is an empty cache; a successful refresh older than maxAge reads as stale.
func NewCache(maxAge time.Duration) *Cache { return &Cache{maxAge: maxAge} }

// Set stores rows from a successful refresh and reports whether they differ from before.
func (c *Cache) Set(rows []Player, at time.Time) (changed bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	changed = !reflect.DeepEqual(c.rows, rows) || c.version == 0
	if changed {
		c.rows = append([]Player(nil), rows...)
		c.version++
	}
	c.loaded = at
	c.lastErr = ""
	c.failing = false
	return changed
}

// Fail records a failed refresh. The last good rows stay.
func (c *Cache) Fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failing = true
	if err != nil {
		c.lastErr = err.Error()
	}
}

// Snapshot is the rows, their version, the state at time now, and the last error.
func (c *Cache) Snapshot(now time.Time) (rows []Player, version uint64, state State, age time.Duration, lastErr string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	rows = append([]Player(nil), c.rows...)
	if !c.loaded.IsZero() {
		age = now.Sub(c.loaded)
	}
	switch {
	case c.failing:
		state = StateFailing
	case c.loaded.IsZero() || (c.maxAge > 0 && age > c.maxAge):
		state = StateStale
	default:
		state = StateFresh
	}
	return rows, c.version, state, age, c.lastErr
}
