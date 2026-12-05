// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// extensions.go: /extensions (waypointmu pkg/mpkg, the same command and switches file the
// WaypointMU Client uses): the client extensions wpmu loads (cmcp-0.2, wpmu-ui), switched on or
// off globally or per world, reloaded, or loaded from a development folder.

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/itsnotyoutoday/waypointmu/pkg/mpkg"
)

// extensionIDs are the client extensions wpmu knows how to run.
var extensionIDs = []string{cmcpExtID, "wpmu-ui"}

var extensionAbout = map[string]string{
	cmcpExtID: "The CMCP 0.2 client: a game's CMCP screen (gauges, maps, panels) drawn above the text",
	"wpmu-ui": "The widget toolkit JavaScript and CMCP screens draw with",
}

func (c *Client) extSwitches() *mpkg.ExtSwitches {
	if c.exts == nil {
		c.cmcpMigrate()
		c.exts = mpkg.LoadExtSwitches(wpmuHome(c.cfg.HomeDir))
	}
	return c.exts
}

// ExtensionsCommand implements tf.Extensioner.
func (c *Client) ExtensionsCommand(world, args string) {
	mpkg.ExtensionsCommand(c.extSwitches(), extHost{c}, world, args, func(s string) { c.pkgOutput(world, s) })
}

type extHost struct{ c *Client }

func (h extHost) Extensions(world string) []mpkg.ExtInfo {
	c := h.c
	sw := c.extSwitches()
	lock, _ := newLibs(c.cfg.HomeDir).Lock()
	var out []mpkg.ExtInfo
	for _, id := range extensionIDs {
		e := mpkg.ExtInfo{ID: id, Description: extensionAbout[id], Global: sw.GlobalOn(id), Override: sw.Override(world, id), Enabled: sw.Enabled(world, id)}
		if dev := sw.Dev(id); dev != "" {
			e.Dir, e.Source, e.Dev = dev, "development folder", true
		} else if d, ok := findScriptLib(c.cfg.HomeDir, id); ok {
			e.Dir, e.Source = d, "library folder"
			if le, ok := lock.Libs[id]; ok && sameDir(le.Dir, d) {
				e.Version, e.Signed, e.Signer, e.Source = le.Version, true, "WaypointMU registry", "~/.wpmu/libs"
			}
		} else {
			e.Source = "not installed (wpmu --fetch-libs " + id + ")"
		}
		if id == cmcpExtID && world != "" {
			if s := c.sessions[world]; s != nil && s.cmcpJS && c.js != nil && c.js.cmcp[world] != nil {
				e.Running = true
				e.Grants = []string{"gmcp:Cobra", "gmcp:Sound", "gmcp:supports", "net:" + s.World.Host}
				for _, g := range c.js.auto[world] {
					e.Grants = append(e.Grants, string(g)+" (automatic)")
				}
			}
			if !e.Enabled {
				e.Note = "CMCP is off in " + world + ": no CMCP screen there."
			}
		}
		if id == "wpmu-ui" {
			e.Running = c.js != nil && e.Dir != ""
		}
		sort.Strings(e.Grants)
		out = append(out, e)
	}
	return out
}

func sameDir(a, b string) bool {
	ra, _ := filepath.EvalSymlinks(a)
	rb, _ := filepath.EvalSymlinks(b)
	return ra != "" && ra == rb
}

func (h extHost) ReloadExtension(world, id string) error {
	c := h.c
	if id != cmcpExtID {
		return errUnknownExt(id)
	}
	for name, s := range c.sessions {
		if isAlias(name, s) {
			continue
		}
		if world != "" && !strings.EqualFold(name, world) {
			continue
		}
		if s.cmcpJS {
			c.jsCmcpStop(name, "reload")
			c.jsCmcpStart(s)
		}
	}
	return nil
}

// ExtensionSwitched applies a switch made by /extensions or /package (which wrote it through its
// own view of the switches, so this one is read again): cmcp-0.2 declares or withdraws CMCP in each
// connected world it changed for (cmcppkg.go).
func (h extHost) ExtensionSwitched(world, id string, on bool) {
	c := h.c
	c.exts = nil
	if id != cmcpExtID {
		return
	}
	for name, s := range c.sessions {
		if isAlias(name, s) {
			continue
		}
		if world != "" && !strings.EqualFold(name, world) {
			continue
		}
		c.cmcpSwitched(s)
	}
}

type errUnknownExt string

func (e errUnknownExt) Error() string {
	return "no extension " + string(e) + " (" + strings.Join(extensionIDs, ", ") + ")"
}

// devLib is an extension's development folder when one is set and holds it.
func (c *Client) devLib(id string) (string, bool) {
	d := c.extSwitches().Dev(id)
	if d == "" {
		return "", false
	}
	if st, err := os.Stat(filepath.Join(d, id+".js")); err == nil && !st.IsDir() {
		return d, true
	}
	return "", false
}
