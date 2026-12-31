// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// glue.go gathers the pieces that exist only until the engine's triggers
// rewrite lands (see docs/ARCHITECTURE.md "merge checklist"): our own parsing
// of tf attribute strings (attrs.go) and the hand-made LOGIN (session.go).

import (
	"os"
	"path/filepath"

	"github.com/waypointmu/waypointmu/paths"
)

var cachedGtfLib string

// programEnv is the paths environment for finding the program's own files: the running binary,
// and $WPMU_LIBDIR only in developer mode (the other overrides are ignored outside it).
func programEnv(home string) paths.Env {
	e := pathsEnv(home)
	e.Exe = exePath()
	if real, err := filepath.EvalSymlinks(e.Exe); err == nil {
		e.Exe = real
	}
	get := e.Getenv
	e.Getenv = func(k string) string {
		if k == "WPMU_LIBDIR" {
			return override(home, k)
		}
		if get == nil {
			return ""
		}
		return get(k)
	}
	return e
}

// gtfLibDir is the directory holding wpmu's own scripts (a wpmu/ folder): the first of the places
// paths.ProgramLibs lists that has them and is this program's version (beside the program, the
// user's, the system's), "" when none is found (libs.go).
func gtfLibDir() string {
	if cachedGtfLib == "" {
		if w, _ := programEnv(os.Getenv("HOME")).ProgramLib(Version); w != nil {
			cachedGtfLib = w.Dir
		}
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

// sayGoneLibs explains a /require or /load of a file of TinyFugue's library that has no
// replacement. It adds a line to the engine's own error rather than gagging it (-ag), which would
// also hide the failure from /try.
func (c *Client) sayGoneLibs() {
	const gone = "changes|cylon|factoral|finger|hanoi|kb-old|kb-os2|kb_badterm|kbstack|local-eg|rwho|self|spc-page|spell|testcolor"
	c.in.Exec(`/def -i -F -q -mregexp -h'LOADFAIL ^(.*/tf-lib/)?(` + gone + `)[.]tf ' ~wpmu_gone_lib = ` +
		`/echo -e %% %{P2}.tf was part of TinyFugue's library: it is no longer used and has no replacement.`)
	c.in.Exec(`/def -i -F -q -mregexp -h'LOADFAIL ^(.*/tf-lib/)?psh[.]tf ' ~wpmu_gone_psh = ` +
		`/echo -e %% psh.tf was part of TinyFugue's library and is no longer used: /psh is built in.`)
}
