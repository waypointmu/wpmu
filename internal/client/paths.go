// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// paths.go: where wpmu keeps its files: waypointmu's paths package (shared with the
// WaypointMU Client) applied to the home folder wpmu runs with.
//
//	                 macOS and Linux        Windows
//	data folder      ~/.wpmu                %APPDATA%\WaypointMU
//	startup files    ~/.tfrc, ~/.wpmurc     %USERPROFILE%\.tfrc (or tfrc), %APPDATA%\WaypointMU\wpmurc.tf
//
// $WPMU_HOME overrides the data folder.

import (
	"os"
	"runtime"

	"github.com/waypointmu/waypointmu/paths"
	"github.com/waypointmu/wpmu/internal/relay"
	"github.com/waypointmu/wpmu/internal/squatter"
)

// pathsEnv is the paths environment for the home folder home ("" or the user's own: the system's).
// A home other than the user's own (tests, an embedding with its own folder) keeps everything
// inside it: %APPDATA% and %USERPROFILE% are then taken as home's own (home\AppData\Roaming,
// home) rather than the user's.
func pathsEnv(home string) paths.Env {
	return pathsEnvFor(runtime.GOOS, home, systemHome(), os.Getenv)
}

func systemHome() string {
	h, _ := os.UserHomeDir()
	return h
}

// the squatter's state folder follows the data folder
func init() { squatter.DataDir = dataDirFor; relay.DataDir = dataDirFor }

func pathsEnvFor(goos, home, sysHome string, getenv func(string) string) paths.Env {
	if home == "" {
		home = sysHome
	}
	e := paths.Env{GOOS: goos, Home: home, Getenv: getenv}
	if home != sysHome && getenv != nil {
		e.Getenv = func(k string) string {
			if k == "APPDATA" || k == "USERPROFILE" {
				return ""
			}
			return getenv(k)
		}
	}
	return e
}

// dataDirFor is wpmu's data folder for home: libs, packages.json, cache, layouts, lua, js,
// worldsets.tf, logs, squatter and the update settings live in it.
func dataDirFor(home string) string { return paths.DataDirFor(pathsEnv(home)) }

// rcFiles are wpmu's startup files for home, in the order they load: TinyFugue's (~/.tfrc or
// ~/tfrc; on Windows in %USERPROFILE%), then the startup file both clients share (~/.wpmurc;
// on Windows wpmurc.tf in the data folder).
func rcFiles(home string) []paths.RC { return paths.RCFilesFor(pathsEnv(home), paths.TUI) }

// rcFiles of this client: the administrator's folder can be moved for tests (Config.SystemDir).
func (c *Client) rcFiles() []paths.RC {
	e := pathsEnv(c.cfg.HomeDir)
	e.SystemDir = c.cfg.SystemDir
	return paths.RCFilesFor(e, paths.TUI)
}
