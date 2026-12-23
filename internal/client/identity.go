// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"cmp"
	"runtime/debug"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu"
)

// Identity: the single source of truth for the program's name, version and
// notices. Everything user-visible (banner, -v, the version variable,
// /help copyright, telnet client version) is derived from these.
const (
	Name      = "WaypointMU"
	ShortName = "wpmu"
	// WireName is the client name told to games: GMCP Core.Hello, NEW-ENVIRON CLIENT_NAME
	// ("GTF" before the rename). TTYPE's last answer is its upper-case form.
	WireName = "wpmu"
	// TFVersion is the TinyFugue release wpmu is compatible with.
	TFVersion = "5.0 beta 8"

	Holder    = "Rick Bird"
	Year      = "2026"
	License   = "GPL-3.0-or-later"
	ClientURL = "https://github.com/waypointmu/wpmu"
	EngineURL = "https://github.com/waypointmu/gtfparser"
)

// Version is the release string, "0.2.0-alpha.12": the build scripts count it (scripts/version.sh)
// and set versionOverride; a plain `go build` says the declared number and stage (package wpmu).
var Version = pickVersion(versionOverride, wpmu.Version())

// set by the build scripts with -ldflags "-X ...client.<name>=..."
var (
	versionOverride string
	buildSource     string // "main:758bb3d*", the commit built; * for uncommitted changes
	engineSource    string // the same of a local engine checkout (go.work)
)

func pickVersion(override, file string) string {
	if override != "" {
		return override
	}
	return file
}

// VersionLine is "WaypointMU version 0.0.1 (wpmu)".
func VersionLine() string {
	return Name + " version " + Version + " (" + ShortName + ")"
}

// identity is what /version and the version variable report: wpmu's own version and the commit built,
// with the engine under it. Never TinyFugue's: %TFVERSION is the engine version, /ver is /version.
func identity() gtfparser.Identity {
	id := gtfparser.Identity{Name: Name, Version: Version, Variant: ShortName, Source: cmp.Or(buildSource, stampedSource())}
	if v := coreVersion(); v != "" {
		id.Engine, id.EngineVersion = "waypointmu "+v, v
	}
	return id
}

// stampedSource is the commit Go recorded, for a build made without the scripts.
func stampedSource() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	rev, mod := "", ""
	for _, s := range bi.Settings {
		switch {
		case s.Key == "vcs.revision" && len(s.Value) >= 7:
			rev = s.Value[:7]
		case s.Key == "vcs.modified" && s.Value == "true":
			mod = "*"
		}
	}
	if rev == "" {
		return ""
	}
	return rev + mod
}

// CopyrightLine is the second banner line.
func CopyrightLine() string {
	return "Copyright (C) " + Year + " " + Holder + ". Compatible with TinyFugue " + TFVersion + "."
}

// EngineVersion reports the linked gtfparser module version, if known.
func EngineVersion() string { return moduleVersion("github.com/waypointmu/gtfparser") }

// coreVersion is the linked engine: its tag, or the branch and commit of a local checkout.
func coreVersion() string {
	v := moduleVersion("github.com/waypointmu/waypointmu")
	if v == "(devel)" {
		return cmp.Or(engineSource, "local")
	}
	return v
}

func moduleVersion(path string) string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, d := range bi.Deps {
		if d.Path == path {
			if d.Replace != nil && d.Replace.Version == "" {
				return d.Version + " (local)"
			}
			return d.Version
		}
	}
	return ""
}

// ownNotice is shown first by /help copyright; the original TinyFugue
// notice follows it unchanged.
var ownNotice = []string{
	Name + " (" + ShortName + ") " + Version,
	"Copyright (C) " + Year + " " + Holder,
	"",
	"This program is free software: you can redistribute it and/or modify it",
	"under the terms of the GNU General Public License as published by the Free",
	"Software Foundation, either version 3 of the License, or (at your option)",
	"any later version.",
	"",
	"This program is distributed in the hope that it will be useful, but",
	"WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY",
	"or FITNESS FOR A PARTICULAR PURPOSE.  See the GNU General Public License",
	"for more details.",
	"",
	"  " + ClientURL,
	"  " + EngineURL,
	"",
	"The notice above covers wpmu's own code.  wpmu is not TinyFugue: it is a",
	"separate program, compatible with TinyFugue and its scripting language, and",
	"not affiliated with TinyFugue's authors.  The tf-lib library, which wpmu",
	"downloads separately (it is not part of the wpmu program), holds",
	"TinyFugue's standard library and its manual, unmodified; those are",
	"TinyFugue's, and TinyFugue's original copyright and license notice, which",
	"applies to them, follows.",
	"",
}
