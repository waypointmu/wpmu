//go:build !pkgbuild

// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package update

import (
	"os"
	"path/filepath"
	"runtime"
)

// EnsureAlias makes the program reachable under both names next to exePath: wpmu and gtf (its
// name before the rename), the one it was installed as pointing at the other. It is best effort:
// a real file already at the other name is left alone, and Windows (where updates are not
// installed in place) has no alias to keep.
func EnsureAlias(exePath string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	if real, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = real
	}
	base := filepath.Base(exePath)
	var alt string
	switch base {
	case "wpmu":
		alt = "gtf"
	case "gtf":
		alt = "wpmu"
	default:
		return nil
	}
	link := filepath.Join(filepath.Dir(exePath), alt)
	if fi, err := os.Lstat(link); err == nil {
		if fi.Mode()&os.ModeSymlink == 0 {
			return nil // a real file there (an install from before, or a copy): do not replace it
		}
		if err := os.Remove(link); err != nil {
			return err
		}
	}
	return os.Symlink(base, link)
}
