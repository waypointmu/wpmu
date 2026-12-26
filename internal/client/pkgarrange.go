// SPDX-License-Identifier: GPL-3.0-or-later

package client

// pkgarrange.go: wpmu.ui.arrangement in the terminal. A package's starting layout is kept and
// undone by the engine's own logic (ui/pkglayout), over the terminal's arrangement of the world
// (the profile's "widgets" member, snaptree.go). The player's arrangement wins; switching the
// package off puts the old places back.

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/waypointmu/waypointmu/ui/pkglayout"
	"github.com/waypointmu/waypointmu/ui/wm"
)

func (c *Client) pkgLayouts() pkglayout.Host {
	return pkglayout.Host{
		RecordPath: func(world string) string {
			return strings.TrimSuffix(c.layoutsPath(world), ".json") + ".tui.pkg"
		},
		Widgets: func(world string) string { return string(c.profileFor(world).Widgets) },
		Write: func(world string, raw json.RawMessage) error {
			c.profileFor(world).Widgets = raw
			c.saveProfileFor(world)
			c.arrangementChanged(world)
			c.afterTask()
			return nil
		},
		Owns: func(world, owner string) bool {
			id, ok := strings.CutPrefix(owner, "pkg:")
			if !ok || strings.Contains(owner, "~") {
				return true
			}
			k := c.pkgManager().PackageKind(world, id)
			return k == "" || k == "world"
		},
		Enabled: func(world, id string) bool {
			r, ok := c.pkgManager().Get(world, id)
			return ok && r.Enabled
		},
		TabsFree: true,
		Kept: func(world, id string) {
			c.echoLine("% " + id + " has its own panel layout; yours was kept (/winnav menu → Use the package's layout).")
		},
	}
}

// pkgLayoutDefault is abi.Hosts.ArrangementDefault.
func (c *Client) pkgLayoutDefault(world, owner string, arrangement []byte) (bool, error) {
	return c.pkgLayouts().Default(world, owner, arrangement)
}

// arrangementChanged tells the world's scripts that the arrangement is another now (a package
// follows which tab is in front).
func (c *Client) arrangementChanged(world string) {
	if c.ls != nil && c.luaActive(world) {
		if rt, ok := c.ls.worlds.Lookup(world); ok {
			rt.FireEventFor(world, "arrangement.changed", map[string]any{"world": world}, true)
		}
	}
	if c.js != nil {
		c.js.rs.ArrangementChanged(world)
	}
}

// adoptArrangement takes a profile a script replaced (wpmu.ui.arrangement.set writes the window
// manager's) as the one wpmu draws.
func (c *Client) adoptArrangement(world string) {
	if c.js == nil {
		return
	}
	m, p := c.js.wms[world], c.wprof[world]
	if m == nil || p == nil || !slices.ContainsFunc(m.Heads(), headIsTUI) {
		return
	}
	if now := m.Profile(tuiHead); now != p {
		c.wprof[world] = now
		c.saveProfileFor(world)
	}
}

// checkPkgLayout undoes a layout whose package went, when the world's widgets are other ones.
func (c *Client) checkPkgLayout(world string, widgets []snapWidget) {
	var sig strings.Builder
	sig.WriteString(world)
	for _, w := range widgets {
		sig.WriteString("\x00" + w.key)
	}
	if s := sig.String(); s != c.pkgLayoutSig {
		c.pkgLayoutSig = s
		c.pkgLayouts().Check(world)
	}
}

func headIsTUI(h wm.HeadInfo) bool { return h.ID == tuiHead }
