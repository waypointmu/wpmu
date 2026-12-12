// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// RecordFile is written by install.sh (and kept by /update) in the library directory.
const RecordFile = "install.json"

// Record says how this copy of wpmu was installed.
type Record struct {
	Scope   string `json:"scope"`   // "user", "global", or "package" (installed by a deb/rpm)
	BinDir  string `json:"bindir"`  // where the wpmu binary lives (gtf is a symlink to it)
	LibDir  string `json:"libdir"`  // the library directory (contains tf/, gtf/, examples/)
	Version string `json:"version"` // the version installed
	Repo    string `json:"repo,omitempty"`
	// ManagedBy names the package manager that owns this copy: "package" (deb/rpm) or "brew". Such a
	// copy is never replaced by /update: only that package manager may change it.
	ManagedBy string `json:"managed_by,omitempty"`
	// TF says the player chose at install to have a tf link beside wpmu too (gtf is always there).
	TF bool `json:"tf,omitempty"`
}

// IsManaged reports whether the system package manager owns this installation.
func (r Record) IsManaged() bool { return r.Scope == "package" || r.ManagedBy != "" }

// IsBrewPath reports whether exe lives in a Homebrew Cellar (the resolved path of a brew-installed wpmu).
func IsBrewPath(exe string) bool {
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return strings.Contains(filepath.ToSlash(exe), "/Cellar/")
}

// IsSystemPath reports whether exe lives where a distribution's packages put programs. A binary
// there is treated as package-managed even without an install record, so /update never overwrites it.
func IsSystemPath(exe string) bool {
	switch filepath.Dir(exe) {
	case "/usr/bin", "/bin", "/usr/sbin", "/sbin":
		return true
	}
	return false
}

// LoadRecord reads <libdir>/install.json.
func LoadRecord(libDir string) (Record, error) {
	var r Record
	b, err := os.ReadFile(filepath.Join(libDir, RecordFile))
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(b, &r)
}

// Save writes the record into libDir.
func (r Record) Save(libDir string) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(libDir, RecordFile), append(b, '\n'), 0o644)
}
