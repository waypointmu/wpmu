// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// hostdisplays.go: what the game sees when wpmu is a host (waypointmu
// docs/design/05-forwarding.md, "What the game sees: one host, many displays"). wpmu --headless,
// or any wpmu with squatter=on, holds the one game connection for every display attached to it,
// so it describes the displays, not itself:
//
//   - telnet: TTYPE/MTTS are a ceiling set at connect (squatter_caps), and each display
//     down-converts the same line for itself;
//   - ext.head wm: each display keeps its own panel layout and focus, kept per display per world
//     under the display's device id; ^X keys from a display act on its own layout.

import (
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/net/proto/ttype"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/waypointmu/ui/wm"
)

// varSquatterCaps is the TTYPE/MTTS ceiling a host advertises (ttype.Caps*).
const varSquatterCaps = "squatter_caps"

// hosting reports whether wpmu presents for displays: headless, or the squatter is on.
func (c *Client) hosting() bool {
	return c.cfg.Headless || (c.sq != nil && c.sq.active())
}

// hostTelnet is the terminal the game is told at connect: a host's ceiling, else the terminal's own.
func (c *Client) hostTelnet(e *telnet.EnvInfo) {
	if c.hosting() {
		*e = ttype.Ceiling(c.in.Var(varSquatterCaps), *e, c.cfg.Headless)
	}
}

// hostDebug records what went wrong with a display's window requests, in the diagnostics log.
func (c *Client) hostDebug(f string, a ...any) {
	if l := c.diag(); l != nil {
		l.Warnf("display", "", f, a...)
	}
}

// ---- window management per display ----

// wmWorld is the world a display names in its window input: the world itself, or the squatter
// session id the display knows it by.
func (c *Client) wmWorld(session string) (string, *wm.WM) {
	if c.js == nil {
		return "", nil
	}
	if m := c.js.wms[session]; m != nil {
		return session, m
	}
	if s := c.squatSession(session); s != nil {
		return s.World.Name, c.js.wms[s.World.Name]
	}
	if s := c.sessionRef(session); s != nil { // the registry's session id, or the name in another case
		return s.World.Name, c.js.wms[s.World.Name]
	}
	return "", nil
}

// loadHeadProfile gives a display its saved layout of a world, keyed by its device id (a display
// with no device keeps one in memory for the run).
func (c *Client) loadHeadProfile(m *wm.WM, world string, id head.ID) {
	in, ok := c.heads.Info(id)
	if !ok || in.Device == "" {
		return
	}
	m.SetProfile(string(id), wm.LoadProfile(c.layoutsPath(world), wm.DefaultProfile, wm.HeadFront(in.Device)))
}

// saveHeadProfile writes a display's layout of a world after its user changed it.
func (c *Client) saveHeadProfile(world, headID string) {
	if c.heads == nil || c.js == nil {
		return
	}
	in, ok := c.heads.Info(head.ID(headID))
	m := c.js.wms[world]
	if !ok || in.Device == "" || m == nil {
		return
	}
	if err := wm.SaveProfile(c.layoutsPath(world), world, wm.DefaultProfile, wm.HeadFront(in.Device), m.Profile(headID), nil, time.Now()); err != nil {
		c.hostDebug("panel layout of %s: %v", in.Name, err)
	}
}

// panelsFor is a world's panel list for one display (wm.panels).
func panelsFor(m *wm.WM, world string, id head.ID) head.Message {
	return head.Message{Class: head.State, Session: world, Key: "panels", Payload: remote.PanelsOf(m, world, string(id))}
}

// headWindow applies a display's window input to its own layout and focus, then sends it what
// changed. On the loop.
func (c *Client) headWindow(in head.Info, x head.Input) {
	op, ok := x.Data.(head.WindowOp)
	if !ok {
		return
	}
	world, m := c.wmWorld(x.Session)
	if m == nil {
		return
	}
	if err := m.HeadOp(string(in.ID), op.Kind, op.Window, op.Op, op.Arg); err != nil {
		c.hostDebug("%s: window %s %s: %v", in.Name, op.Kind, op.Op, err)
		return
	}
	for _, msg := range c.layoutsFor(in.ID) {
		if msg.Session == world {
			c.heads.PostTo(in.ID, msg)
		}
	}
}

// headWindowKey runs a window key a remote display sent (^O, ^X n, ^X 3 ...) on that display's
// own layout instead of the host's terminal. A lone ^X waits for the next key from the same head.
// It reports whether the key was taken.
func (c *Client) headWindowKey(in head.Info, x head.Input) bool {
	if c.hxPrefix == nil {
		c.hxPrefix = map[head.ID]bool{}
	}
	key := x.Key
	if c.hxPrefix[in.ID] {
		delete(c.hxPrefix, in.ID)
		key = "^X" + key
	} else if key == "^X" {
		if _, m := c.wmWorld(x.Session); m != nil {
			c.hxPrefix[in.ID] = true
			return true
		}
		return false
	}
	op, arg, ok := wm.WindowKey(key)
	if !ok {
		if strings.HasPrefix(key, "^X") && key != x.Key {
			// not a window key after all: the host's bindings get both keys, as typed
			c.in.KeyPressed(keyBytes("^X"))
			c.in.KeyPressed(keyBytes(x.Key))
			return true
		}
		return false
	}
	if _, m := c.wmWorld(x.Session); m == nil {
		return false
	}
	c.headWindow(in, head.Input{Head: in.ID, Session: x.Session, Kind: head.Window, Data: head.WindowOp{Kind: wm.OpNav, Op: op, Arg: arg}})
	return true
}
