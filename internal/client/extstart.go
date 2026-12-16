// SPDX-License-Identifier: GPL-3.0-or-later

package client

// extstart.go: the order of starting. An extension adds its hooks from its start(), so a world is
// not dialled until every enabled client-level extension, and every package of that world, has
// been loaded and has finished its start(). That includes a start() waiting for the player to
// answer a permission question: the connection waits with it. A start() that waits for anything
// else holds a connection for extensionStartWait at most. The desktop client does the same.

import (
	"time"

	"github.com/waypointmu/gtfparser"
)

const (
	extensionStartWait = 5 * time.Second
	extensionStartPoll = 20 * time.Millisecond
)

// whenExtensionsReady starts what s's world needs and calls fn once it has all started, at once
// when nothing has to be waited for. It does not call fn for a session that ended meanwhile. On
// the loop.
func (c *Client) whenExtensionsReady(s *Session, fn func()) {
	world := s.World.Name
	c.packagesStart(world)
	var waited time.Duration
	var check func()
	check = func() {
		if s.dead() || c.closed.Load() {
			return
		}
		if !c.extensionsStarting(world) || waited >= extensionStartWait {
			fn()
			return
		}
		if len(c.asks) == 0 {
			waited += extensionStartPoll
		}
		time.AfterFunc(extensionStartPoll, func() {
			c.closeMu.RLock()
			defer c.closeMu.RUnlock()
			if c.closed.Load() {
				return
			}
			c.Post(func(*gtfparser.Interp) { check(); c.afterTask() })
		})
	}
	check()
}

func (c *Client) extensionsStarting(world string) bool {
	if c.js == nil || c.js.rs == nil || c.scriptsDisabled(world) {
		return false
	}
	return c.js.rs.Starting("") || c.js.rs.Starting(world)
}
