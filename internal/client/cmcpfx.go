// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/ambient"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
	"github.com/itsnotyoutoday/cmcp/sdks/go/shake"
	cmcpui "github.com/itsnotyoutoday/waypointmu/front/tui/cmcpcell"
	clayout "github.com/itsnotyoutoday/waypointmu/front/tui/cmcpcell/layout"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
	"github.com/itsnotyoutoday/wpmu/internal/ui"
)

// cmcpFxConfig gives the core the settings of the alert ambience (spec 6.17.1) and the hit shake (6.18):
// the theme's alert_ambient and hit_shake, the player's %cmcp_alert_ambient and %cmcp_hit_shake
// (theme|on|off) and reduced motion (%cmcp_motion off). It only calls the core when something changed
// (every call marks the UI dirty).
func (c *Client) cmcpFxConfig(s *Session, cs *cmcpScr, th cmcpui.Theme) {
	player := func(n string) string { return strings.ToLower(strings.TrimSpace(c.in.Var(n))) }
	reduced := strings.TrimSpace(c.in.Var("cmcp_motion")) != "" && !onVar(c.in.Var("cmcp_motion"))
	mode := c.cmcpAlertRecolour(th)
	key := fmt.Sprint(th.Name, "|", player("cmcp_alert_ambient"), "|", player("cmcp_hit_shake"), "|", reduced, "|", mode)
	if key == cs.fxKey {
		return
	}
	cs.fxKey = key
	at, st := ambient.Default(), shake.Default()
	edge, yellow := "", ""
	if th.Pack != nil {
		at, st = th.Pack.AlertAmbient, th.Pack.HitShake
		if r := th.Pack.Pal["red"]; r != nil {
			edge = r["r"]
		}
		if y := th.Pack.Pal["yellow"]; y != nil {
			yellow = y["r"]
		}
	}
	s.cmcore().SetAmbient(&session.AmbientConfig{Tuning: at, Player: player("cmcp_alert_ambient"), RecolourMode: mode, ThemeEdge: edge, YellowR: yellow})
	s.cmcore().SetShake(&session.ShakeConfig{Class: "cell", Tuning: st, Player: player("cmcp_hit_shake"), Reduced: reduced})
}

// cmcpShake is the hit shake of this frame: the one-cell step along the hit axis, with a redraw
// scheduled for the next 100 ms step while it lasts.
func (c *Client) cmcpShake(s *Session, now time.Time) (dx, dy int) {
	st := s.cmcore().Shake(now)
	if !st.Active {
		return 0, 0
	}
	time.AfterFunc(shake.CellStepMS*time.Millisecond+5*time.Millisecond, c.scheduleRender)
	return st.Step[0], st.Step[1]
}

// cmcpAmbientFrame is what a room, a dock or an away scene shows while the ship is in alert: no console
// screen, only the alert edge, a strip at the top and the bottom of the area in the alert colour, with
// the text between them (spec 6.17.1; drawn by cmcpcell.AmbientFrame). It returns false when there is
// nothing to show.
func (c *Client) cmcpAmbientFrame(s *Session, u *session.UI, cs *cmcpScr, now time.Time) bool {
	core := s.cmcore()
	look := core.Ambient(now)
	hit := core.Shake(now).Active
	if look.Edge == "" && !hit {
		return false
	}
	am := cmcpui.Ambient{Edge: look.Edge, Label: strings.ToUpper(u.Alert) + " ALERT", Scrolled: c.scrolledBack()}
	if look.Edge == "" {
		// a hit with no alert: a room has no frame to shake, so the hit flashes the edge strips for the length of the shake
		am.Edge, am.Label = "#ff3b30", "HIT"
	}
	w, h := c.ui.W, c.ui.OutRows()
	if h < 8 {
		return false
	}
	if sp := c.cmcpPulse(s, cs, cmcpui.Theme{}, u.Alert, now); sp.Dim {
		am.Dim, am.Depth = true, sp.Depth
	}
	am.DX, am.DY = c.cmcpShake(s, now)
	if n := core.Notice(now); n != nil {
		am.Note = n.Line()
		time.AfterFunc(250*time.Millisecond, c.scheduleRender)
	}
	g, text := cmcpui.AmbientFrame(w, h, am)
	if g == nil {
		return false
	}
	cs.frame = &cmcpui.Frame{Grid: g, Text: text}
	c.ui.Surf = surface(g, text)
	return true
}

// surface is a drawn CMCP grid as wpmu's UI surface (the cell renderer's grid is waypointmu's
// front/tui/cmcpcell/layout, wpmu's screen is internal/layout).
func surface(g *clayout.Grid, text cmcpui.Rect) *ui.Surface {
	out := layout.NewGrid(g.W, g.H)
	for i, cl := range g.Cells {
		out.Cells[i] = layout.Cell{R: cl.R, A: layout.Attr{FG: surfColor(cl.A.FG), BG: surfColor(cl.A.BG),
			Bold: cl.A.Bold, Dim: cl.A.Dim, Italic: cl.A.Italic, Underline: cl.A.Underline, Reverse: cl.A.Reverse}}
	}
	return &ui.Surface{Grid: out, Text: layout.Rect{X: text.X, Y: text.Y, W: text.W, H: text.H}}
}

func surfColor(c clayout.Color) layout.Color {
	return layout.Color{Kind: layout.ColorKind(c.Kind), N: c.N, R: c.R, G: c.G, B: c.B}
}
