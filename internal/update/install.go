// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/waypointmu/waypointmu/paths"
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

// validLib reports whether dir looks like a wpmu library directory.
func validLib(dir string) bool {
	// wpmu's own scripts; releases before the signed library downloads also had tf/
	for _, f := range []string{filepath.Join("wpmu", "startup.tf"), filepath.Join("tf", "stdlib.tf")} {
		if st, err := os.Stat(filepath.Join(dir, f)); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}

// FindLibDir finds the installed library directory: the first of waypointmu/paths' ProgramLibs
// (beside the binary, then ~/.wpmu/lib/wpmu, ~/.local/lib/wpmu, ~/lib/wpmu, then the system's
// /usr/local/lib and /usr/lib) that holds wpmu's scripts. $WPMU_LIBDIR (or the older
// $GTF_LIBDIR) leads. It returns "" when none exists.
func FindLibDir(exe, home string, getenv func(string) string) string {
	e := paths.Env{GOOS: runtime.GOOS, Home: home, Getenv: getenv}
	if getenv != nil && getenv("WPMU_LIBDIR") == "" {
		if d := getenv("GTF_LIBDIR"); d != "" {
			e.Getenv = func(k string) string {
				if k == "WPMU_LIBDIR" {
					return d
				}
				return getenv(k)
			}
		}
	}
	if exe != "" {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		e.Exe = exe
	}
	if w, _ := e.ProgramLib(""); w != nil {
		return w.Dir
	}
	return ""
}
