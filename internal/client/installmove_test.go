package client

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/waypointmu/wpmu/internal/update"
)

func TestInstallFilesMoveUnderTheDataFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WPMU_HOME", "")
	bin, old := filepath.Join(home, "bin"), filepath.Join(home, "lib", "wpmu")
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(bin, "wpmu"), "x")
	write(filepath.Join(old, "wpmu", "startup.tf"), "")
	write(filepath.Join(old, "tf", "local.tf"), "mine")
	write(filepath.Join(old, "help", "x.md"), "")
	rec := update.Record{Scope: "user", BinDir: bin, LibDir: old, Version: Version}
	if err := rec.Save(old); err != nil {
		t.Fatal(err)
	}
	// another program's install is left alone
	if note := migrateInstallDir(home, filepath.Join(t.TempDir(), "wpmu")); note != "" {
		t.Fatal(note)
	}
	if migrateInstallDir(home, filepath.Join(bin, "wpmu")) == "" {
		t.Fatal("not moved")
	}
	cur := filepath.Join(home, ".wpmu", "lib", "wpmu")
	if got, err := update.LoadRecord(cur); err != nil || got.LibDir != cur {
		t.Fatalf("record %+v %v", got, err)
	}
	if b, _ := os.ReadFile(filepath.Join(cur, "local.tf")); string(b) != "mine" {
		t.Fatalf("local.tf %q", b)
	}
	for _, gone := range []string{filepath.Join(cur, "help"), filepath.Join(cur, "tf"), filepath.Join(home, "lib")} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("%s is still there", gone)
		}
	}
}
