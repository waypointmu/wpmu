// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/display"
	"github.com/itsnotyoutoday/waypointmu/head"
)

// The client's displays are heads in a waypointmu head.Hub (docs/design/05-forwarding.md): the
// terminal is the local head (none when headless) and every squatter peer is a remote head.
//
// The terminal still draws from the client's screens, and plain squatter peers are fed by
// internal/squatter over SWP. A peer that offers ext.head is a remote head (remoteheads.go): the
// hub forwards it the widget trees, the window-manager layouts and its input comes back through
// the hub; its output lines stay SWP entries from the squatter's ring.

// localHeadID is the terminal's head.
const localHeadID head.ID = "local"

// sinkHead is a head whose output is drawn elsewhere for now (see above).
type sinkHead struct {
	id   head.ID
	kind head.Kind
}

func (h sinkHead) ID() ID                             { return h.id }
func (h sinkHead) Kind() head.Kind                    { return h.kind }
func (h sinkHead) Deliver(batch []head.Message) error { return nil }
func (h sinkHead) Close(reason string)                {}

// ID is head.ID, for sinkHead's method set.
type ID = head.ID

// newHeads makes the hub; the terminal is attached as the local head unless headless.
func (c *Client) newHeads() {
	c.heads = head.NewHub(c.run.loop, nextSource(), head.Options{
		Snapshot: c.headSnapshot,
		OnInput:  c.headInput,
		OnDetach: c.headDetached,
	})
	if c.cfg.Headless {
		return
	}
	// New runs before the loop starts, so attaching here is still single-threaded
	c.heads.Attach(sinkHead{id: localHeadID, kind: head.TUI}, head.Info{
		Role:    head.Local,
		Display: display.Caps{Frontend: display.TUI, Depth: int(c.ui.Depth), Cols: c.ui.W, Rows: c.ui.H, UTF8: true},
	})
}

// headRole maps a squatter device role to a head role.
func headRole(role string) head.Role {
	switch role {
	case "owner", "admin":
		return head.Admin
	case "operator":
		return head.Operator
	}
	return head.Viewer
}

// HeadJoined (squatter.Host) attaches a squatter peer as a remote head. On the loop.
func (h *squatHost) HeadJoined(id, device, name, role string) {
	h.c.heads.Attach(sinkHead{id: head.ID(id), kind: head.Remote}, head.Info{
		Remote: true, Device: device, Name: name, Role: headRole(role),
		Display: display.Caps{Frontend: display.GUI},
	})
	h.c.cmcpDisplaysChanged() // a display the game hears of (hostdisplays.go)
}

// HeadLeft (squatter.Host) detaches it. On the loop.
func (h *squatHost) HeadLeft(id, reason string) { h.c.heads.Detach(head.ID(id), reason) }

// Heads lists the attached displays (tests, /squatter status later).
func (c *Client) Heads() []head.Info {
	var out []head.Info
	c.run.Do(func(*gtfparser.Interp) { out = c.heads.List() })
	return out
}
