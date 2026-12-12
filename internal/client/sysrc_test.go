package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

func startWithSystem(t *testing.T, home, sys string, noRC, noSys bool) *Client {
	t.Helper()
	t.Setenv("HOME", home)
	c, err := New(Config{Term: vt.New(100, 30), HomeDir: home, NoRC: noRC, NoSystemRC: noSys, Quiet: true, Interactive: true,
		NoUpdateCheck: true, SystemDir: sys, SystemOwner: os.Getuid()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func writeRC(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func vars(c *Client, names ...string) map[string]string {
	out := map[string]string{}
	c.Do(func(in *gtfparser.Interp) {
		for _, n := range names {
			out[n] = in.Var(n)
		}
	})
	return out
}

// The administrator's startup files run first and the user's change what they set: the overlay.
func TestSystemRCRunsFirstAndUserOverlays(t *testing.T) {
	home, sys := t.TempDir(), t.TempDir()
	os.Chmod(sys, 0o755)
	writeRC(t, filepath.Join(sys, "common.rc"), "/set who=system\n/set only_system=1\n/set order=s1\n")
	writeRC(t, filepath.Join(sys, "tui.rc"), "/eval /set order=%{order}s2\n")
	writeRC(t, filepath.Join(home, ".wpmurc"), "/set who=user\n/eval /set order=%{order}u1\n")
	writeRC(t, filepath.Join(home, ".wpmu", "tui.rc"), "/eval /set order=%{order}u2\n")

	v := vars(startWithSystem(t, home, sys, false, false), "who", "only_system", "order")
	if v["who"] != "user" || v["only_system"] != "1" {
		t.Fatalf("the user overlays the system but does not remove it: %v", v)
	}
	if v["order"] != "s1s2u1u2" {
		t.Fatalf("order of running = %q, want system common, system tui, user common, user tui", v["order"])
	}
}

// -f and --no-rc skip the user's files, not the administrator's: a /restrict there stays in force.
func TestSystemRCSurvivesNoRCAndKeepsItsRestriction(t *testing.T) {
	home, sys := t.TempDir(), t.TempDir()
	writeRC(t, filepath.Join(sys, "common.rc"), "/set from_system=yes\n/restrict shell\n")
	writeRC(t, filepath.Join(home, ".wpmurc"), "/set from_user=yes\n")

	c := startWithSystem(t, home, sys, true, false) // -f
	v := vars(c, "from_system", "from_user")
	if v["from_system"] != "yes" || v["from_user"] != "" {
		t.Fatalf("-f skips the user's files only: %v", v)
	}
	var level int
	var after string
	c.Do(func(in *gtfparser.Interp) {
		level = in.Restriction()
		var out []string
		c.capture = &out
		in.Exec("/restrict none")
		c.capture = nil
		after = strings.Join(out, "\n")
	})
	if level < 1 {
		t.Fatalf("the administrator's /restrict is not in force: level %d", level)
	}
	_ = after
	c.Do(func(in *gtfparser.Interp) {
		if in.Restriction() < 1 {
			t.Fatal("the user lowered the administrator's restriction")
		}
	})
}

// A file anyone could have changed is not run, and the user is told why.
func TestSystemRCSkipsAnUnsafeFile(t *testing.T) {
	home, sys := t.TempDir(), t.TempDir()
	writeRC(t, filepath.Join(sys, "common.rc"), "/set from_system=yes\n")
	if err := os.Chmod(filepath.Join(sys, "common.rc"), 0o666); err != nil {
		t.Fatal(err)
	}
	c := startWithSystem(t, home, sys, false, false)
	if v := vars(c, "from_system"); v["from_system"] != "" {
		t.Fatalf("a world-writable system file was run: %v", v)
	}
}

// Only a caller that asked to may skip the system layer.
func TestNoSystemRCSkipsIt(t *testing.T) {
	home, sys := t.TempDir(), t.TempDir()
	writeRC(t, filepath.Join(sys, "common.rc"), "/set from_system=yes\n")
	if v := vars(startWithSystem(t, home, sys, false, true), "from_system"); v["from_system"] != "" {
		t.Fatalf("--no-system-rc did not skip it: %v", v)
	}
}
