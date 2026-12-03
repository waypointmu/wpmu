// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// cmcpjs.go: CMCP screens presented by the cmcp-0.2 extension and drawn by the same screen code as
// wpmu's built-in screens (cmcpscreen.go). Both run over the one engine CMCP core (cmcp.go): the
// protocol state, the screen choice, notices, ambience and commands are the core's either way. The
// extension only presents: wpmu asks it to mount the screen it chose ("cmcp.mount", with $ctx) and
// it answers with the screen as a window whose ui tree holds the pack's nodes with their props
// bound, and each node's layout metadata ("cmcp.screen"; front/tui CmcpBound makes the bound tree
// wpmu's cell renderer draws). Widget events go back to the tree's owner, which runs the pack's
// actions: $ui writes ("cmcp.uistate"), a local screen ("cmcp.override") and commands, which reach
// the core through wpmu.cmcp.cmd.

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/ambient"
	"github.com/itsnotyoutoday/cmcp/sdks/go/notice"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pack"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
	"github.com/itsnotyoutoday/waypointmu/front/tui"
	wui "github.com/itsnotyoutoday/waypointmu/ui"

	"time"
)

// cmcpCore is what the screen code asks of the CMCP core (the SDK client inside waypointmu/cmcp).
type cmcpCore interface {
	UI() *session.UI
	Ambient(now time.Time) ambient.Look
	Shake(now time.Time) session.ShakeState
	Notice(now time.Time) *notice.Notice
	Notify(now time.Time, n notice.Notice)
	SetAmbient(cfg *session.AmbientConfig)
	SetShake(cfg *session.ShakeConfig)
	ShowScreen(now time.Time, id string) error
	NextScreen(now time.Time) (string, error)
	PrevScreen(now time.Time) (string, error)
	Command(now time.Time, name string, args map[string]any) (session.Ticket, error)
	CloseContext(now time.Time, reason string) (uint32, error)
}

// cmcore is the session's CMCP core for the screen code, nil when none runs.
func (s *Session) cmcore() cmcpCore {
	if s.cm == nil {
		return nil
	}
	return s.cm.Client
}

// jsMount is the screen the extension mounted for wpmu.
type jsMount struct {
	id, window, tree string
	meta             map[string]tui.CmcpNodeMeta
	ui               map[string]any // the screen's $ui as the extension holds it
}

// jsCore is the extension's presentation of one connection, as the screen code sees it.
type jsCore struct {
	mount jsMount
	asked string // the screen id last asked to mount ("" none)
	ctx   string // the $ctx last given to the mounted screen (JSON)
	req   string // the $ctx given with the last mount request (JSON)
}

func (s *Session) jsCoreGet() *jsCore {
	if s.jsc == nil {
		s.jsc = &jsCore{}
	}
	return s.jsc
}

func (c *Client) jsRaise(s *Session, name string, args ...any) {
	if st := c.js; st != nil && st.rs != nil {
		st.rs.Raise(s.World.Name, name, args...)
	}
}

// jsCmcpEvent takes an event the extension raised in world (the host bus sees every raise).
func (c *Client) jsCmcpEvent(world, name string, args []any) {
	s := c.sessions[world]
	if s == nil || !s.cmcpJS || !strings.HasPrefix(name, "cmcp.") {
		return
	}
	j := s.jsCoreGet()
	arg := func(i int) any {
		if i < len(args) {
			return args[i]
		}
		return nil
	}
	switch name {
	case "cmcp.screen":
		m, _ := arg(0).(map[string]any)
		j.mount, j.ctx = jsMount{}, j.req
		if m != nil && m["missing"] != true {
			j.mount.id, _ = m["id"].(string)
			j.mount.window, _ = m["window"].(string)
			j.mount.tree, _ = m["tree"].(string)
			j.mount.meta, _ = tui.DecodeCmcpMeta(m["meta"])
			j.mount.ui, _ = m["ui"].(map[string]any)
		}
	case "cmcp.uistate":
		if id, _ := arg(0).(string); id == j.mount.id {
			j.mount.ui, _ = arg(1).(map[string]any)
		}
	case "cmcp.override":
		if id, _ := arg(0).(string); id != "" {
			s.cmScr().override = id
		}
	default:
		return
	}
	c.scheduleRender()
}

// jsCmcpTree is the bound tree of screen id from the cmcp-0.2 extension: the extension is asked to
// mount it when it has another (with the screen's tree when it is not a pack's: a built-in std.*
// screen, the generic frame, a pane), and its window's tree is bound as the built-in screens bind
// a screen. nodes maps the tree's pack nodes to the ui nodes their events go to.
func (c *Client) jsCmcpTree(s *Session, u *session.UI, id string, scr *pack.Screen, p *pack.Pack) (*pack.BoundNode, map[*pack.Node]wui.NodeID) {
	j := s.jsCoreGet()
	st := c.js
	if st == nil {
		return nil, nil
	}
	ctx := c.cmcpCtxOf(s, u)
	if j.mount.id != id || j.mount.tree == "" {
		if j.asked != id {
			j.asked = id
			req := map[string]any{"id": id, "ctx": ctx}
			if b, err := json.Marshal(ctx); err == nil {
				j.req = string(b)
			}
			if p == nil || p.Builtin || !strings.Contains(id, "/") || p.Screens[strings.TrimPrefix(id, p.ID+"/")] != scr {
				if scr != nil && len(scr.Raw) > 0 {
					var root map[string]any
					if json.Unmarshal(scr.Raw, &root) == nil {
						req["root"] = root["root"]
					}
				}
			}
			c.jsRaise(s, "cmcp.mount", req)
		}
		if j.mount.id != id {
			return nil, nil
		}
	}
	// $ctx follows the active context (or the pane shown)
	if b, err := json.Marshal(ctx); err == nil && string(b) != j.ctx {
		c.jsRaise(s, "cmcp.ctx", ctx)
		j.ctx = string(b)
	}
	tr, ok := st.trees.Tree(j.mount.tree)
	if !ok || tr.Root == nil {
		return nil, nil
	}
	return tui.CmcpBound(tr.Root, j.mount.meta, u.CanSend)
}

// jsCmcpEmit sends a widget event of the drawn screen to the extension (the tree's owner runs the
// pack's actions there).
func (c *Client) jsCmcpEmit(s *Session, node wui.NodeID, ev string, value any) error {
	j := s.jsCoreGet()
	if c.js == nil || j.mount.tree == "" {
		return errors.New("cmcp-0.2: no screen mounted")
	}
	err := c.js.trees.Emit(j.mount.tree, node, ev, value)
	c.scheduleRender()
	return err
}
