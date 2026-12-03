// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"runtime/debug"

	"github.com/itsnotyoutoday/wpmu"
)

// Identity: the single source of truth for the program's name, version and
// notices. Everything user-visible (banner, -v, the version variable,
// /help copyright, telnet client version) is derived from these.
const (
	Name      = "WaypointMU"
	ShortName = "wpmu"
	// WireName is the client name told to games: GMCP Core.Hello, NEW-ENVIRON CLIENT_NAME and
	// CMCP's Cobra.Hello ("GTF" before the rename). TTYPE's last answer is its upper-case form.
	WireName = "wpmu"
	// TFVersion is the TinyFugue release wpmu is compatible with.
	TFVersion = "5.0 beta 8"

	Holder    = "Rick Bird"
	Year      = "2026"
	License   = "GPL-3.0-or-later"
	ClientURL = "https://github.com/itsnotyoutoday/wpmu"
	EngineURL = "https://github.com/itsnotyoutoday/gtfparser"
)

// Version is the release string. It comes from the VERSION file at the repository root, embedded at
// compile time (package gtf), so every build, `go build` and `go run` included, says the right number.
// versionOverride exists only for the packaging tests, which build one tree as several versions.
var Version = pickVersion(versionOverride, wpmu.Version())

var versionOverride string // set with -ldflags "-X ...client.versionOverride=..." (tests only)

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

// VersionVar is the value of the tf `version' variable (what /version
// prints): it names us and states the tf release we are compatible with.
func VersionVar() string {
	return VersionLine() + ", compatible with TinyFugue " + TFVersion
}

// CopyrightLine is the second banner line.
func CopyrightLine() string {
	return "Copyright (C) " + Year + " " + Holder + ". Compatible with TinyFugue " + TFVersion + "."
}

// EngineVersion reports the linked gtfparser module version, if known.
func EngineVersion() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, d := range bi.Deps {
		if d.Path == "github.com/itsnotyoutoday/gtfparser" {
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
