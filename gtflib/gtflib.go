// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package gtflib embeds wpmu's own scripts (wpmu/) that add commands and macros
// on top of the TinyFugue library. The unmodified TinyFugue library itself comes
// from github.com/itsnotyoutoday/waypointmu/lang/tf/tflib. Extracted copies also get
// gtf/, a copy of wpmu/, for scripts that /load %{GTFLIBDIR}/gtf/... from
// before the rename. Nothing here is part of the
// core TF language, and the scripting engine itself does not contain either.
package gtflib

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed wpmu
var embedded embed.FS

// FS is the embedded tree; paths look like "wpmu/layout.tf".
var FS fs.FS = embedded

// Version is a short content hash.
func Version() string {
	h := sha256.New()
	fs.WalkDir(embedded, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := fs.ReadFile(embedded, p)
			h.Write([]byte(p))
			h.Write(b)
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// Extract writes the embedded tree under dir (so the interpreter, which
// loads from disk, can /load it) and returns dir.
func Extract(dir string) (string, error) {
	err := fs.WalkDir(embedded, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dsts := []string{filepath.Join(dir, filepath.FromSlash(p))}
		if rest, ok := strings.CutPrefix(p, "wpmu"); ok { // the compatibility copy under gtf/
			dsts = append(dsts, filepath.Join(dir, "gtf"+filepath.FromSlash(rest)))
		}
		if d.IsDir() {
			for _, dst := range dsts {
				if err := os.MkdirAll(dst, 0o755); err != nil {
					return err
				}
			}
			return nil
		}
		b, err := fs.ReadFile(embedded, p)
		if err != nil {
			return err
		}
		for _, dst := range dsts {
			if old, err := os.ReadFile(dst); err == nil && string(old) == string(b) {
				continue
			}
			if err := os.WriteFile(dst, b, 0o644); err != nil {
				return err
			}
		}
		return nil
	})
	return dir, err
}

// CacheDir extracts to the user cache directory and returns it.
func CacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return Extract(filepath.Join(base, "wpmu", "gtflib-"+Version()))
}
