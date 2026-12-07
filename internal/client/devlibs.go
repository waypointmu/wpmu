// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// devlibs.go: libraries come from installed releases. A folder (named by the environment or a
// setting, or put beside the program unchecked) is used only in developer mode (waypointmu
// pkg/developer.go), and the start says so.

import (
	"path/filepath"

	"github.com/waypointmu/waypointmu/pkg"
)

// override is an override variable's folder, "" outside developer mode.
func override(home, name string) string { return pkg.Override(wpmuHome(home), name) }

func developer(home string) bool { return pkg.Developer(wpmuHome(home)) }

// besideDirs are the copies of a library beside the program: an installer's, and
// <exe>/../share/waypointmu/libs. None outside developer mode.
func besideDirs(home, id string) []string {
	if !developer(home) {
		return nil
	}
	var dirs []string
	if d, _, ok := installedLib(home); ok {
		dirs = append(dirs, filepath.Join(d, id))
	}
	if exe := exePath(); exe != "" {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "..", "share", "waypointmu", "libs", id))
	}
	return dirs
}
