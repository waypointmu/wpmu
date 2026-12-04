// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// hostdisplays.go: what the game sees when wpmu is a host (waypointmu
// docs/design/05-forwarding.md, "What the game sees: one host, many displays"). wpmu --headless,
// or any wpmu with squatter=on, holds the one game connection for every display attached to it,
// so it describes the displays, not itself:
//
//   - CMCP: Cobra.Hello is the union of the displays (cmcp.HostConfig), re-sent when one attaches,
//     detaches or changes (Session.SetConfig re-Hellos only when the announcement changed);
//   - telnet: TTYPE/MTTS are a ceiling set at connect (squatter_caps), and each display
//     down-converts the same line for itself;
//   - ext.head wm: each display keeps its own panel layout and focus, kept per display per world
//     under the display's device id; ^X keys from a display act on its own layout;
//   - ext.head media: CMCP sound cues go to the displays that play sound.

import (
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
	"github.com/itsnotyoutoday/waypointmu/cmcp"
	"github.com/itsnotyoutoday/waypointmu/display"
	"github.com/itsnotyoutoday/waypointmu/front/remote"
	"github.com/itsnotyoutoday/waypointmu/head"
	"github.com/itsnotyoutoday/waypointmu/net/proto/ttype"
	"github.com/itsnotyoutoday/waypointmu/net/telnet"
	"github.com/itsnotyoutoday/waypointmu/ui/wm"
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

// hostFallback is the display class a host announces with no display attached (%headless_display).
func (c *Client) hostFallback() string {
	switch strings.ToLower(strings.TrimSpace(c.in.Var("headless_display"))) {
	case "headless", "none", "off":
		return cmcp.FrontHeadless
	case "tui":
		return cmcp.FrontTUI
	}
	return cmcp.FrontGUI
}

// cmcpRole is a head's role as CMCP's Hello.peers names it.
func cmcpRole(r head.Role) string {
	switch r {
	case head.Viewer:
		return cmcp.RoleViewer
	case head.Operator:
		return cmcp.RoleOperator
	}
	return cmcp.RoleAdmin
}

// hostDisplays are the remote displays CMCP counts: every remote head with a display record.
func (c *Client) hostDisplays() []cmcp.Display {
	if c.heads == nil {
		return nil
	}
	var out []cmcp.Display
	for _, in := range c.heads.List() {
		if !in.Remote || in.Display.Frontend == "" {
			continue
		}
		front := cmcp.FrontTUI
		if in.Display.Frontend == display.GUI {
			front = cmcp.FrontGUI
		}
		out = append(out, cmcp.Display{ID: string(in.ID), Front: front, Role: cmcpRole(in.Role), Sound: in.Display.Sound,
			Mouse: in.Display.Mouse == "sgr" || in.Display.Mouse == "sgr-pixel" || in.Display.Mouse == "native"})
	}
	return out
}

// cmcpHostConfig turns this client's own Hello into a host's (unchanged when not hosting).
func (c *Client) cmcpHostConfig(base session.Config) session.Config {
	if !c.hosting() {
		return base
	}
	own := cmcp.FrontTUI
	if c.cfg.Headless {
		own = ""
	}
	return cmcp.HostConfig(base, own, c.hostDisplays(), c.hostFallback())
}

// cmcpDisplaysChanged re-announces every CMCP connection after a display attached, detached or
// changed (a re-Hello only where the announcement changed). On the loop.
func (c *Client) cmcpDisplaysChanged() {
	for _, s := range c.order {
		if s.cm != nil {
			s.cm.SetConfig(c.cmcpConfig())
		}
	}
}

// hostCues relays a connection's checked sound requests to the displays that play sound.
func (c *Client) hostCues(s *Session, reqs []session.SoundRequest) {
	if c.heads == nil || !c.hosting() {
		return
	}
	now := time.Now()
	if c.cfg.Now != nil {
		now = c.cfg.Now()
	}
	id := s.World.Name
	if s.squatID != "" {
		id = s.squatID
	}
	for _, cue := range cmcp.Cues(id, now, reqs) {
		c.heads.Post(head.Message{Class: head.Cue, Session: id, At: now, Payload: cue, Size: 128})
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
		c.cmcpDebug("panel layout of %s: %v", in.Name, err)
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
		c.cmcpDebug("%s: window %s %s: %v", in.Name, op.Kind, op.Op, err)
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
