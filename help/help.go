// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package help is wpmu's documentation: WaypointMU's shared help topics (the github.com/itsnotyoutoday/waypointmu/help module, the same
// pages the WaypointMU Client shows) together with the few topics only wpmu has, in topics/ here (its install steps, its screen and keys,
// /restart, the squatter, panels). The client renders the merged index as plain text for /help, and cmd/helpwiki turns it into the GitHub
// wiki. See README.md in this directory for the authoring rules.
package help

import (
	"embed"
	"io/fs"
	"sync"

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

var (
	once sync.Once
	ix   *Index
	err  error
)

// Default is the help /help shows: the shared topics, then wpmu's own (a wpmu topic with the same file name as a shared one replaces it).
func Default() (*Index, error) {
	once.Do(func() { ix, err = shared.Parse(shared.Files(), topicFS) })
	return ix, err
}
