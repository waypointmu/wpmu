// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build devbuild

package online

import (
	"encoding/json"
	"os"
)

// Load is where Waypoint Online is. A development build (-tags devbuild) reads the file named by
// $WPMU_ONLINE, for a local stack. A file that is named and cannot be read leaves nothing to
// talk to, never the live service.
func Load() Config {
	path := os.Getenv("WPMU_ONLINE")
	if path == "" {
		return Production
	}
	var c Config
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &c) != nil {
		return Config{}
	}
	return c
}
