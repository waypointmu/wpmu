// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"

	"github.com/itsnotyoutoday/waypointmu/lang/js"
	"github.com/itsnotyoutoday/waypointmu/lang/lua"
	"github.com/itsnotyoutoday/waypointmu/perm"
)

// pkgsettings.go: a package's own settings (waypointmu docs/design/25 5.1, 6.1, phase H). The
// package manager keeps them (pkg/mpkg settings); scripts read and change them through
// wpmu.pkg.settings in Lua (lua.PkgSettingsHost) and JS (js.Options.PkgSettings), and the player
// through /package settings <pkg> (mpkg's command). wpmu has no settings page: the command is the
// Settings section. A secret is never shown or echoed, and a /package settings line that sets one
// does not enter the input history (secretInputLine, keys.go).

var _ lua.PkgSettingsHost = (*luaHost)(nil)

// PkgSettings implements lua.PkgSettingsHost: owner's ("pkg:<id>") settings in world.
func (h *luaHost) PkgSettings(world, owner string) (lua.PkgSettings, bool) {
	ps, ok := h.c.pkgManager().PackageSettings(world, owner)
	if !ok {
		return nil, false
	}
	return ps, true
}

// jsPkgSettings is js.Options.PkgSettings: the realm owner's settings in world.
func (c *Client) jsPkgSettings(world string, p perm.Principal) (js.PkgSettings, bool) {
	ps, ok := c.pkgManager().PackageSettings(world, "pkg:"+p.ID)
	if !ok {
		return nil, false
	}
	return ps, true
}

// secretInputLine reports whether line is a /package settings command (or /pkg's) that sets a
// secret setting, so it is kept out of the input history like a password. When the package's
// schema cannot be read, any line that sets a value counts, to be safe.
func (c *Client) secretInputLine(line string) bool {
	f := strings.Fields(line)
	if len(f) < 3 {
		return false
	}
	switch strings.ToLower(f[0]) {
	case "/package", "/pkg":
	default:
		return false
	}
	world, global := "", false
	if c.fg != nil {
		world = c.fg.scriptWorld()
	}
	// options before and after the subcommand: -w <world>, -g, -l
	rest := f[1:]
	var pos []string
	for i := 0; i < len(rest); i++ {
		switch a := rest[i]; {
		case a == "-w" && i+1 < len(rest):
			world = rest[i+1]
			i++
		case strings.HasPrefix(a, "-w") && len(a) > 2:
			world = a[2:]
		case a == "-g":
			global = true
		case strings.HasPrefix(a, "-") && len(pos) < 2:
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) < 3 || !strings.EqualFold(pos[0], "settings") || strings.EqualFold(pos[2], "reset") {
		return false
	}
	id, args := pos[1], pos[2:]
	var keys []string
	if strings.Contains(args[0], "=") {
		for _, a := range args {
			if k, _, ok := strings.Cut(a, "="); ok {
				keys = append(keys, k)
			}
		}
	} else if len(args) >= 2 {
		keys = []string{args[0]}
	}
	if len(keys) == 0 {
		return false // a read: secrets are never shown
	}
	if global {
		world = ""
	}
	v, err := c.pkgManager().Settings(c.scriptWorld(world), id)
	if err != nil {
		return true
	}
	for _, fl := range v.Fields {
		for _, k := range keys {
			if fl.Secret && strings.EqualFold(fl.Key, k) {
				return true
			}
		}
	}
	return false
}
