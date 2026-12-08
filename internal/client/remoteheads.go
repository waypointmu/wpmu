// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/waypointmu/front/gui"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	wui "github.com/waypointmu/waypointmu/ui"
	"github.com/waypointmu/waypointmu/ui/wm"
)

// Remote heads (docs/design/05-forwarding.md; waypointmu front/remote): a squatter peer that offers
// SWP's ext.head (the WaypointMU Client attached to `wpmu --headless`, or another wpmu after
// /attach) is a head on the hub. It is sent what an in-process GUI head is posted:
//
//   - the widget trees: a ui.Snapshot when it attaches or resyncs, then every ui.Update;
//   - each world's window-manager arrangement for that head (gui.Layout), once its display
//     record says what it is: every world's window manager has the head attached at its size;
//
// and its input comes back through the hub (headInput): keys run the key bindings, clicks run the
// widgets' actions, telnet.echo is /localecho. Its output lines and typed lines stay SWP's (the
// squatter's ring and send).

// remoteHeadServer is the ext.head side the squatter serves.
func (c *Client) remoteHeadServer() *remote.Server {
	return &remote.Server{
		Post:    func(f func()) { c.Post(func(*gtfparser.Interp) { f(); c.afterRemote() }) },
		Hub:     func() *head.Hub { return c.heads },
		Debug:   c.debugServerForHeads, // ext.head devtools while %devtools_remote allows it (debugger.go)
		Pkg:     c.packageHost(),       // package management for attached displays (packages.go)
		Capture: c.relayCapture,        // quiet reads for an attached display's extension (capture.go)
		Worlds:  c.relayWorldsHost(),   // the world list, read by every display, edited by admins (relayworlds.go)
		GPlus:   c.gpRelayHost(),       // a game's GMCP+ passed to the displays (gmcpplusrelay.go)
	}
}

// afterRemote is the bookkeeping after remote input ran (timers, screen).
func (c *Client) afterRemote() { c.scheduleRender() }

// headSnapshot makes a head whole: the trees and its layouts. On the loop.
func (c *Client) headSnapshot(in head.Info) []head.Message {
	snap := wui.Snapshot{Trees: []wui.TreeSnapshot{}}
	if c.js != nil && c.js.trees != nil {
		snap = c.js.trees.Snapshot("")
	}
	out := []head.Message{{Class: head.Reply, Payload: snap}}
	return append(out, c.layoutsFor(in.ID)...)
}

// remoteHeadIDs are the attached remote heads with a display record (the ones window managers know).
func (c *Client) remoteHeadIDs() []head.ID {
	var out []head.ID
	for _, in := range c.heads.List() {
		if in.Remote && in.Display.Frontend != "" {
			out = append(out, in.ID)
		}
	}
	return out
}

// layoutsFor is every world's arrangement for one remote head.
func (c *Client) layoutsFor(id head.ID) []head.Message {
	if c.js == nil {
		return nil
	}
	var out []head.Message
	for w, m := range c.js.wms {
		if !wmHasHead(m, string(id)) {
			continue
		}
		if l, err := gui.LayoutFromWM(m, w, string(id)); err == nil {
			out = append(out, head.Message{Class: head.State, Session: w, Key: "layout", Payload: l})
		}
		out = append(out, panelsFor(m, w, id)) // its panel list, badges, attention and focus (ext.head wm)
	}
	return out
}

func wmHasHead(m *wm.WM, id string) bool {
	for _, h := range m.Heads() {
		if h.ID == id {
			return true
		}
	}
	return false
}

// postRemoteLayouts sends each remote head its arrangements (the newest per world wins).
func (c *Client) postRemoteLayouts() {
	for _, id := range c.remoteHeadIDs() {
		for _, m := range c.layoutsFor(id) {
			c.heads.PostTo(id, m)
		}
	}
}

// postTreeUpdate forwards one tree update to the heads (from the trees' subscription, on the loop).
func (c *Client) postTreeUpdate(u wui.Update) {
	c.heads.Post(head.Message{Class: head.Entry, Payload: u, Size: 256})
	c.postRemoteLayouts()
}

// wmHeadInfo is a remote head as a window manager sees it.
func wmHeadInfo(id head.ID, caps display.Caps) wm.HeadInfo {
	return wm.HeadInfo{ID: string(id), Front: string(caps.Frontend), W: float64(caps.Cols), H: float64(caps.Rows),
		CellW: float64(caps.Cell.PxW), CellH: float64(caps.Cell.PxH), // its cell in px, as its display reported (0: 8 x 16)
		Supports: func(f string) bool {
			return caps.Supports(f, display.SupportOptions{JS: true, Session: true}) != display.None
		}}
}

// attachRemoteToWMs (re)attaches a remote head to every world's window manager at its size.
func (c *Client) attachRemoteToWMs(id head.ID, caps display.Caps) {
	if c.js == nil {
		return
	}
	for w, m := range c.js.wms {
		fresh := !wmHasHead(m, string(id))
		m.AttachHead(wmHeadInfo(id, caps))
		if fresh {
			c.loadHeadProfile(m, w, id) // this display's own layout of the world (hostdisplays.go)
		}
	}
}

// attachRemotesTo gives a new window manager the remote heads that are attached now.
func (c *Client) attachRemotesTo(m *wm.WM, world string) {
	for _, in := range c.heads.List() {
		if in.Remote && in.Display.Frontend != "" {
			m.AttachHead(wmHeadInfo(in.ID, in.Display))
			c.loadHeadProfile(m, world, in.ID)
		}
	}
}

// headDetached forgets a head in the window managers and re-announces the displays. On the loop.
func (c *Client) headDetached(in head.Info, _ string) {
	if !in.Remote {
		return
	}
	delete(c.hxPrefix, in.ID)
	defer c.cmcpDisplaysChanged()
	if c.js == nil {
		return
	}
	for _, m := range c.js.wms {
		if wmHasHead(m, string(in.ID)) {
			m.DetachHead(string(in.ID))
		}
	}
}

// headInput is a head's input after the hooks. On the loop.
func (c *Client) headInput(in head.Info, x head.Input) {
	switch x.Kind {
	case head.Caps:
		if x.Caps != nil && in.Remote {
			c.attachRemoteToWMs(in.ID, *x.Caps)
			for _, m := range c.layoutsFor(in.ID) {
				c.heads.PostTo(in.ID, m)
			}
			c.cmcpDisplaysChanged() // the game hears of the display (a re-Hello when it changes the union)
		}
	case head.Window:
		c.headWindow(in, x) // its own layout and focus (hostdisplays.go)
	case head.Key:
		if in.Remote && c.headWindowKey(in, x) {
			return // a window key acts on that display's layout, never this terminal's
		}
		if s := c.sessions[x.Session]; s != nil && s != c.fg {
			c.foreground(s, true)
		}
		if b := keyBytes(x.Key); b != "" {
			c.in.KeyPressed(b)
		}
	case head.Click:
		a, ok := x.Data.(gui.Activation)
		if !ok || c.js == nil || c.js.trees == nil {
			return
		}
		if err := c.js.trees.Emit(a.Tree, wui.NodeID(a.Node), a.Event, a.Value); err != nil {
			c.echoLine("% " + in.Name + ": " + err.Error())
		}
	case head.Telnet:
		local, ok := x.Data.(bool)
		s := c.sessions[x.Session]
		if !ok || s == nil {
			return
		}
		if s != c.fg {
			c.foreground(s, true)
		}
		if local {
			c.in.Exec("/localecho on")
		} else {
			c.in.Exec("/localecho off")
		}
	}
}

// keyBytes turns TF's /bind notation (^X for a control character, ^[ for Escape, \ooo octal) into
// the bytes the key sends.
func keyBytes(n string) string {
	var b strings.Builder
	for i := 0; i < len(n); i++ {
		ch := n[i]
		switch {
		case ch == '^' && i+1 < len(n):
			i++
			c := n[i]
			if c == '?' {
				b.WriteByte(0x7f)
			} else {
				b.WriteByte(c & 0x1f)
			}
		case ch == '\\' && isOctal(n[i+1:min(i+4, len(n))]):
			v := (n[i+1]-'0')*64 + (n[i+2]-'0')*8 + (n[i+3] - '0')
			b.WriteByte(v)
			i += 3
		default:
			b.WriteByte(ch)
		}
	}
	return b.String()
}

func isOctal(s string) bool {
	if len(s) != 3 {
		return false
	}
	for i := 0; i < 3; i++ {
		if s[i] < '0' || s[i] > '7' {
			return false
		}
	}
	return true
}

// scriptDisplay is what wpmu.display() answers for a world's scripts (05: the session's primary
// head). With a terminal it is the terminal. Headless, it is the primary remote head (the one
// viewing the world, else the first with a display record); with none attached yet it follows
// %headless_display: "gui" (the default: a headless engine draws for the WaypointMU Client, so a
// CMCP game's screens exist before the first window attaches), "tui", or "headless" (no screens).
func (c *Client) scriptDisplay(world string) display.Caps {
	if !c.cfg.Headless {
		return c.jsCaps()
	}
	var caps display.Caps
	found := false
	if id, ok := c.heads.Primary(world); ok {
		if in, ok := c.heads.Info(id); ok && in.Display.Frontend != "" {
			caps, found = in.Display, true
		}
	}
	if !found {
		for _, in := range c.heads.List() {
			if in.Remote && in.Display.Frontend != "" {
				caps, found = in.Display, true
				break
			}
		}
	}
	if !found {
		switch strings.ToLower(strings.TrimSpace(c.in.Var("headless_display"))) {
		case "headless", "none", "off":
			return c.jsCaps()
		case "tui":
			caps = display.Caps{Frontend: display.TUI, Depth: display.Depth24, Cols: headlessCols, Rows: headlessRows, UTF8: true}
		default:
			caps = display.GUICaps(headlessCols, headlessRows, false)
		}
	}
	caps.Client.Name, caps.Client.Version = WireName, Version
	return caps
}
