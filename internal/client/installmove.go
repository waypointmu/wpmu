// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"os"
	"path/filepath"

	"github.com/waypointmu/wpmu/internal/update"
)

// bundledCopies are what releases once put beside wpmu's own scripts. The libraries are the signed
// downloads in the data folder's lib/ now; gtf/ was a second copy of wpmu/.
// bundledCopies are the library folders an install from before had inside wpmu's own folder (wpmu-ui is gone: cairn replaced it; its old copy is cleaned away with the rest).
// bundledCopies are the library folders an install from before had inside wpmu's own folder (wpmu-ui is gone, replaced by cairn; an old copy is cleaned away with the rest).
var bundledCopies = []string{"tf", "cairn-tf", "help", "wpmu-ui", "mudlet-lua", "gtf", "TF-NOTICE.md"}

// migrateInstallDir moves a personal install's files from ~/lib/wpmu to ~/.wpmu/lib/wpmu (an
// installer from before, or /update from such a version, leaves them in ~/lib). Only the install
// of the program at exe, and only into a place that is free. It returns a line to show, or "".
func migrateInstallDir(home, exe string) string {
	old, cur := filepath.Join(home, "lib", "wpmu"), filepath.Join(dataDir(home), "lib", "wpmu")
	if home == "" || exe == "" || dataDir(home) != filepath.Join(home, ".wpmu") {
		return ""
	}
	rec, err := update.LoadRecord(old)
	if err != nil || rec.Scope != "user" || !samePath(rec.BinDir, filepath.Dir(exe)) {
		return ""
	}
	if _, err := os.Lstat(cur); err == nil {
		return ""
	}
	if os.MkdirAll(filepath.Dir(cur), 0o755) != nil || os.Rename(old, cur) != nil {
		return ""
	}
	rec.LibDir = cur
	_ = rec.Save(cur)
	// the player's own site file, wherever it was, stays; an empty one is the release's
	if b, err := os.ReadFile(filepath.Join(cur, "tf", "local.tf")); err == nil && len(b) > 0 {
		if _, err := os.Lstat(filepath.Join(cur, "local.tf")); err != nil {
			_ = os.WriteFile(filepath.Join(cur, "local.tf"), b, 0o644)
		}
	}
	for _, name := range bundledCopies {
		_ = os.RemoveAll(filepath.Join(cur, name))
	}
	_ = os.RemoveAll(old + ".old")
	_ = os.Remove(filepath.Dir(old)) // ~/lib, only when empty
	return "% wpmu's own files moved from " + old + " to " + cur + "."
}

func samePath(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}
