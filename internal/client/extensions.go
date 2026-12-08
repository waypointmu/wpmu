// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// extensions.go: /extensions (waypointmu pkg/mpkg, the same command and switches file the
// WaypointMU Client uses): the client extensions wpmu loads (wpmu-ui), switched on or
// off globally or per world, reloaded, or loaded from a development folder.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/waypointmu/waypointmu/pkg/mpkg"
)

// extensionIDs are the client extensions wpmu knows how to run.
var extensionIDs = []string{"wpmu-ui"}

var extensionAbout = map[string]string{
	"wpmu-ui": "The widget toolkit JavaScript draws with",
}

func (c *Client) extSwitches() *mpkg.ExtSwitches {
	if c.exts == nil {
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
		if id == "wpmu-ui" {
			e.Running = c.js != nil && e.Dir != ""
		}
		out = append(out, e)
	}
	return out
}

func sameDir(a, b string) bool {
	ra, _ := filepath.EvalSymlinks(a)
	rb, _ := filepath.EvalSymlinks(b)
	return ra != "" && ra == rb
}

// ReloadExtension: wpmu runs no extension of its own, and a library is read by whatever loads it.
func (h extHost) ReloadExtension(_, id string) error {
	for _, k := range extensionIDs {
		if strings.EqualFold(k, id) {
			return errors.New(k + " is a library: the next script that loads it reads it again")
		}
	}
	return errUnknownExt(id)
}

// ExtensionSwitched applies a switch made by /extensions or /package (which wrote it through its
// own view of the switches, so this one is read again).
func (h extHost) ExtensionSwitched(string, string, bool) { h.c.exts = nil }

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
