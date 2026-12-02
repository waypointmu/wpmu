// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
)

// The first run after the rename moves ~/.gtf to ~/.wpmu; later runs, or a home that already has
// ~/.wpmu, leave everything alone.
func TestMigrateDataDir(t *testing.T) {
	home := t.TempDir()
	if m := migrateDataDir(home); m != "" {
		t.Fatalf("nothing to move, got %q", m)
	}
	_ = os.MkdirAll(filepath.Join(home, ".gtf", "layouts"), 0o755)
	_ = os.WriteFile(filepath.Join(home, ".gtf", "layouts", "a.layout"), []byte("x"), 0o644)
	if m := migrateDataDir(home); !strings.Contains(m, "Moved") {
		t.Fatalf("got %q", m)
	}
	if _, err := os.Stat(filepath.Join(home, ".wpmu", "layouts", "a.layout")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".gtf")); !os.IsNotExist(err) {
		t.Fatalf(".gtf still there: %v", err)
	}
	_ = os.MkdirAll(filepath.Join(home, ".gtf"), 0o755)
	if m := migrateDataDir(home); m != "" {
		t.Fatalf("~/.wpmu exists, nothing should move: %q", m)
	}
}

func TestLegacyEnvNames(t *testing.T) {
	t.Setenv("WPMU_UPDATE_REPO", "")
	t.Setenv("GTF_UPDATE_REPO", "old/repo")
	if got := getenv("WPMU_UPDATE_REPO"); got != "old/repo" {
		t.Fatalf("fallback: %q", got)
	}
	t.Setenv("WPMU_UPDATE_REPO", "new/repo")
	if got := getenv("WPMU_UPDATE_REPO"); got != "new/repo" {
		t.Fatalf("new name wins: %q", got)
	}
	if !hasEnvKey("GTF_RESTART_STATE=/x", envState) || !hasEnvKey("WPMU_RESTART_STATE=/x", envState) {
		t.Fatal("restart variables under both names")
	}
	spec, err := RestoreSpecFromEnv([]string{"GTF_RESTART_STATE=/tmp/s"})
	if err != nil || spec == nil || spec.Path != "/tmp/s" {
		t.Fatalf("a wpmu from before the rename hands over: %+v %v", spec, err)
	}
}

// ~/.tfrc loads as in tf, then ~/.wpmurc; a ~/.gtfrc stands in for a missing ~/.wpmurc, with a note.
func TestRCFiles(t *testing.T) {
	val := func(c *Client, name string) string {
		var v string
		c.Do(func(in *gtfparser.Interp) { v = in.Var(name) })
		return v
	}
	home := t.TempDir()
	_ = os.WriteFile(filepath.Join(home, ".tfrc"), []byte("/set from_tfrc=1\n"), 0o600)
	_ = os.WriteFile(filepath.Join(home, ".gtfrc"), []byte("/set from_gtfrc=1\n"), 0o600)
	c, _ := startClient(t, home, false)
	if val(c, "from_tfrc") != "1" || val(c, "from_gtfrc") != "1" {
		t.Fatalf("tfrc %q gtfrc %q", val(c, "from_tfrc"), val(c, "from_gtfrc"))
	}
	home2 := t.TempDir()
	_ = os.WriteFile(filepath.Join(home2, ".wpmurc"), []byte("/set from_wpmurc=1\n"), 0o600)
	_ = os.WriteFile(filepath.Join(home2, ".gtfrc"), []byte("/set from_gtfrc=1\n"), 0o600)
	c2, _ := startClient(t, home2, false)
	if val(c2, "from_wpmurc") != "1" || val(c2, "from_gtfrc") == "1" {
		t.Fatalf("wpmurc %q gtfrc %q", val(c2, "from_wpmurc"), val(c2, "from_gtfrc"))
	}
}
