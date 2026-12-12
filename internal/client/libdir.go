// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"path/filepath"
	"runtime"

	"github.com/waypointmu/waypointmu/paths"
)

// findLibDir finds the installed library directory: the first of waypointmu/paths' ProgramLibs
// (beside the binary, then ~/.wpmu/lib/wpmu, ~/.local/lib/wpmu, ~/lib/wpmu, then the system's
// /usr/local/lib and /usr/lib) that holds wpmu's scripts. $WPMU_LIBDIR (or the older $GTF_LIBDIR)
// leads. It returns "" when none exists.
func findLibDir(exe, home string, getenv func(string) string) string {
	e := paths.Env{GOOS: runtime.GOOS, Home: home, Getenv: getenv}
	if getenv != nil && getenv("WPMU_LIBDIR") == "" {
		if d := getenv("GTF_LIBDIR"); d != "" {
			e.Getenv = func(k string) string {
				if k == "WPMU_LIBDIR" {
					return d
				}
				return getenv(k)
			}
		}
	}
	if exe != "" {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		e.Exe = exe
	}
	if w, _ := e.ProgramLib(""); w != nil {
		return w.Dir
	}
	return ""
}
