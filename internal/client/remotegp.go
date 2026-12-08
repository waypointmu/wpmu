// SPDX-License-Identifier: GPL-3.0-or-later

package client

// remotegp.go: the remote-control tool that says why a game's GMCP+ packages were or were not
// offered to the player: what stands at each step from the telnet option to the question.

import (
	"context"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/waypointmu/waypointmu/devtools"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/waypointmu/remotecontrol"
)

type rcWorldIn struct {
	World string `json:"world" jsonschema:"the world's name, as list_worlds gives it"`
}

func (h rcHost) gpStatusTool(s *remotecontrol.Server, srv *mcp.Server) {
	remotecontrol.AddTool(s, srv, "gmcpplus_status", "Why a world's GMCP+ packages were or were not offered: GMCP negotiated, settings in force, the game's welcome and offer, installed records, developer mode, waiting questions, the client's own messages and the GNext frames.", false,
		func(_ context.Context, in rcWorldIn) (*mcp.CallToolResult, error) {
			sc := s.Scrub()
			var out map[string]any
			if err := h.do(func() error {
				se, err := h.session(in.World)
				if err == nil {
					out = h.c.rcGplusStatus(se)
				}
				return err
			}); err != nil {
				return nil, err
			}
			return remotecontrol.Result(sc.Value(out))
		})
}

func (c *Client) rcGplusStatus(s *Session) map[string]any {
	name := s.World.Name
	world := s.scriptWorld()
	setting := func(n string) map[string]any {
		own, _ := c.ws.book.Setting(name, n)
		cur := c.in.Var(n)
		if strings.TrimSpace(own) != "" {
			cur = own
		}
		eff, held := c.choices.Effective(name, n, cur)
		return map[string]any{"set": c.in.Var(n), "worldset": own, "inForce": eff, "looserValueHeldBack": held}
	}
	host, port, addrOK := gpAddr(s)
	out := map[string]any{
		"world": name, "packageWorld": world, "host": host, "port": port, "addressUsable": addrOK,
		"connectedAddress": s.addr, "attachedThroughRelay": s.remote != nil, "connected": s.open(),
		"gmcpNegotiated":      s.conn != nil && s.conn.Enabled(telnet.OptGMCP, telnet.Them),
		"settings":            map[string]any{"gmcpplus": c.gpWorldVar(name, "gmcpplus"), "gmcpplus_packages": setting("gmcpplus_packages")},
		"presentationEnabled": c.gpEnabled(name), "presentationAttached": s.gpv != nil,
		"scriptsSwitchedOff": c.scriptsDisabled(world), "terminal": map[string]any{"cols": c.ui.W, "colorDepth": int(c.ui.Depth)},
		"oneKeyQuestionsWaiting": len(c.asks),
	}
	m := c.pkgManager()
	out["developerMode"] = m.Developer()
	if _, err := m.Std(); err != nil {
		out["packageStoreError"] = err.Error()
	}
	var records []map[string]any
	for _, r := range m.List(world) {
		records = append(records, map[string]any{"name": r.Name, "version": r.Version, "kind": r.Kind, "origin": r.Origin,
			"scope": r.Scope, "trust": r.Trust, "enabled": r.Enabled, "switchedOffForLimits": r.Breached})
	}
	out["installedRecords"] = records
	var presented []map[string]any
	for _, l := range m.Presented(world) {
		presented = append(presented, map[string]any{"id": l.Manifest.ID, "version": l.Manifest.Version, "fromGame": l.FromGame,
			"runsCode": l.RunsCode, "whyNot": l.Why, "folder": l.Dir})
	}
	out["presented"] = presented
	if c.gp.gnext != nil {
		if wl, ok := c.gp.gnext.Welcome(world); ok {
			out["gnextWelcome"] = map[string]any{"server": wl.Server, "packagesOffered": wl.Packages}
		} else {
			out["gnextWelcome"] = "no GNext welcome from the game"
		}
	}
	if s.gpv != nil {
		out["packagesOnScreen"] = s.gpv.world.Packages()
	}
	if con, ok := m.Commands().Pending(world); ok {
		out["packageCommandQuestion"] = con.Title
	}
	var said []string
	for i := s.scr.SB.Logical() - 1; i >= 0 && len(said) < 40; i-- {
		if t := s.scr.SB.Text(i); strings.HasPrefix(t, "%") {
			said = append([]string{t}, said...)
		}
	}
	out["clientMessages"] = said
	var frames []map[string]any
	if c.rc.hub != nil {
		all := c.rc.hub.Frames(name)
		for i := len(all) - 1; i >= 0 && len(frames) < 40; i-- {
			f := all[i]
			if f.Kind != devtools.KindSB || !strings.HasPrefix(f.Name, "GNext") && !strings.HasPrefix(f.Name, "Core.") {
				continue
			}
			v := map[string]any{"t": time.UnixMilli(f.T).Format("15:04:05.000"), "dir": f.Dir, "name": f.Name}
			if f.Name != "GNext.Package.Data" && len(f.Text) < 3000 {
				v["value"] = f.Value
			}
			frames = append([]map[string]any{v}, frames...)
		}
	}
	out["gnextFrames"] = frames
	if len(frames) == 0 {
		out["framesNote"] = "frames are recorded only while remote control is on: reconnect to capture the handshake"
	}
	return out
}
