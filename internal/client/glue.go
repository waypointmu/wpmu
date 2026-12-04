// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// glue.go gathers the pieces that exist only until the engine's triggers
// rewrite lands (see docs/ARCHITECTURE.md "merge checklist"): our own parsing
// of tf attribute strings (attrs.go) and the hand-made LOGIN (session.go).

import (
	"os"
	"path/filepath"
)

var cachedGtfLib string

// gtfLibDir is the directory holding wpmu's own scripts (wpmu-lib, a wpmu/ folder): $WPMU_LIBDIR,
// the library an installer put next to this binary, or <exe>/../share/waypointmu/libs/wpmu-lib.
// "" when none is found (libs.go).
func gtfLibDir() string {
	if cachedGtfLib == "" {
		var cands []string
		if d := os.Getenv("WPMU_LIBDIR"); d != "" {
			cands = append(cands, d)
		}
		if d, rec, ok := installedLib(os.Getenv("HOME")); ok && rec.Version == Version {
			cands = append(cands, d)
		}
		if exe := exePath(); exe != "" {
			if real, err := filepath.EvalSymlinks(exe); err == nil {
				exe = real
			}
			cands = append(cands, filepath.Join(filepath.Dir(exe), "..", "share", "waypointmu", "libs", "wpmu-lib"))
		}
		for _, d := range cands {
			if st, err := os.Stat(filepath.Join(d, "wpmu")); err == nil && st.IsDir() {
				cachedGtfLib = d
				break
			}
		}
	}
	return cachedGtfLib
}

// loadGtfLib loads the wpmu-only scripts layered on top of the tf library.
func (c *Client) loadGtfLib() {
	c.startUpdateCheck()
	c.adoptAddworld() // addworld.go: stdlib's /addworld becomes wpmu's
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
