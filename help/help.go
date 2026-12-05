// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package help loads wpmu's documentation: the help package (the "help" library of waypointmu-libs, installed like tf-lib), the same
// topics the WaypointMU Client shows. The topics only wpmu has (its install steps, its screen and keys, /restart, the squatter, panels)
// are in that package too, marked for the terminal front end; nothing of the help is compiled in. The client renders the index as
// terminal pages for /help, and cmd/helpwiki turns it into the GitHub wiki. See README.md in this directory.
package help

import (
	"os"

	shared "github.com/itsnotyoutoday/waypointmu/help"
)

// Index is the type of the help index.
type Index = shared.Index

// Topic is one page of it.
type Topic = shared.Topic

// Load is the help /help shows: the help package in dir (topics/*.md), as wpmu at version sees it (its front end's topics and blocks,
// and the topics for that version).
func Load(dir, version string) (*Index, error) {
	return shared.ParseFor(shared.Client{Name: shared.ClientWpmu, Version: version}, os.DirFS(dir))
}
