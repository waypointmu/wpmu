// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package help is wpmu's documentation: the help package (the "help" library of waypointmu-libs, installed like tf-lib: the same topics
// the WaypointMU Client shows) together with the few topics only wpmu has, in topics/ here (its install steps, its screen and keys,
// /restart, the squatter, panels). The client renders the merged index as terminal pages for /help, and cmd/helpwiki turns it into the
// GitHub wiki. See README.md in this directory for the authoring rules.
package help

import (
	"embed"
	"io/fs"
	"os"

	shared "github.com/itsnotyoutoday/waypointmu/help"
)

//go:embed topics
var topicFS embed.FS

// Files is wpmu's own topics: a file system holding topics/*.md.
func Files() fs.FS { return topicFS }

// Index is the type of the merged help index.
type Index = shared.Index

// Topic is one page of it.
type Topic = shared.Topic

// Load is the help /help shows: the help package in dir (topics/*.md), for wpmu at version, then wpmu's own topics (a wpmu topic with
// the same file name as a package one replaces it).
func Load(dir, version string) (*Index, error) {
	return shared.ParseFor(shared.Client{Name: shared.ClientWpmu, Version: version}, os.DirFS(dir), topicFS)
}
