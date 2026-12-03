// SPDX-License-Identifier: GPL-3.0-or-later

package client

import "github.com/itsnotyoutoday/waypointmu/ui/wm"

// panelsAPI is wpmu.ui.panels() for Lua: the places of the ring (the world, DevTools, gtf panels)
// and the world's window-manager panels, as the terminal shows them (19-window-management.md §7.4).
func (c *Client) panelsAPI(world string) (any, error) {
	var out []any
	for i, p := range c.focusRing() {
		m := map[string]any{"key": placeKey(p), "id": p, "title": c.panelTitle(p), "number": i + 1, "state": "shown",
			"focused": p == c.focused(), "owner": "client"}
		if hl := c.hl; hl != nil {
			if pl := hl.res.Places[placeKey(p)]; pl != nil {
				m["edge"], m["float"], m["focus"], m["cycle"] = pl.Edge, pl.Float, string(pl.Focus), pl.Cycle
				m["box"] = map[string]any{"x": pl.Box.X, "y": pl.Box.Y, "w": pl.Box.W, "h": pl.Box.H}
			}
		}
		out = append(out, m)
	}
	if c.js != nil {
		if m := c.js.wms[world]; m != nil {
			for _, pi := range m.Panels("engine", tuiHead) {
				if pi.Key == wm.WorldKey {
					continue
				}
				out = append(out, map[string]any{"key": pi.Key, "id": pi.ID, "title": pi.Title, "owner": pi.Owner,
					"state": string(pi.State), "hiddenByUser": pi.HiddenByUser, "pinned": pi.Pinned, "edge": pi.Edge,
					"float": pi.Float, "focus": string(pi.Focus), "cycle": pi.Cycle, "attention": pi.Attention})
			}
		}
	}
	return out, nil
}
