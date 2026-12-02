// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// glue.go gathers the pieces that exist only until the engine's triggers
// rewrite lands (see docs/ARCHITECTURE.md "merge checklist"): our own parsing
// of tf attribute strings (attrs.go) and the hand-made LOGIN (session.go).

import (
	"os"
	"path/filepath"

	"github.com/itsnotyoutoday/wpmu/gtflib"
)

var cachedGtfLib string

// gtfLibDir is the directory the gtf-only library was extracted to.
func gtfLibDir() string {
	if cachedGtfLib == "" {
		if d, rec, ok := installedLib(os.Getenv("HOME")); ok && rec.Version == Version {
			cachedGtfLib = d // the library an installer put next to this binary
			return d
		}
		d, err := gtflib.CacheDir()
		if err != nil {
			return ""
		}
		cachedGtfLib = d
	}
	return cachedGtfLib
}

// loadGtfLib loads the wpmu-only scripts layered on top of the tf library.
func (c *Client) loadGtfLib() {
	c.startUpdateCheck()
	d := gtfLibDir()
	if d == "" {
		return
	}
	c.in.SetVar("WPMULIBDIR", d)
	c.in.SetVar("GTFLIBDIR", d) // the name scripts used before the rename
	for _, f := range []string{"identity.tf", "layout.tf", "squatcap.tf", "startup.tf"} {
		p := filepath.Join(d, "wpmu", f)
		if _, err := os.Stat(p); err == nil {
			if err := c.in.LoadFile(p); err != nil {
				c.echoLine("% " + err.Error())
			}
		}
	}
}
