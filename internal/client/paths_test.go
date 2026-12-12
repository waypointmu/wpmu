// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/paths"
)

func envMap(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

// A first run with no shared startup file creates ~/.wpmurc as the commented starter (examples
// only) and loads it; %wpmu_front is already "tui" while the startup files load. An existing
// ~/.wpmurc, or a ~/.gtfrc from before the rename, is left alone; -f creates nothing.
func TestSharedStartupStarter(t *testing.T) {
	home := t.TempDir()
	_ = os.WriteFile(filepath.Join(home, ".tfrc"), []byte("/eval /set front_in_tfrc=%{wpmu_front}\n"), 0o600)
	c, scr := startClient(t, home, false)
	b, err := os.ReadFile(filepath.Join(home, ".wpmurc"))
	if err != nil {
		t.Fatalf("no starter: %v\n%s", err, scr.Dump())
	}
	if string(b) != paths.Starter("shared") {
		t.Fatalf("starter:\n%s", b)
	}
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if !strings.HasPrefix(l, ";") {
			t.Fatalf("starter line is not a comment: %q", l)
		}
	}
	waitScreen(t, c, scr, "% Created ")
	var front string
	c.Do(func(in *gtfparser.Interp) { front = in.Var("front_in_tfrc") })
	if front != "tui" {
		t.Fatalf("%%wpmu_front in ~/.tfrc = %q", front)
	}

	mine := "/set mine=1\n"
	home2 := t.TempDir()
	_ = os.WriteFile(filepath.Join(home2, ".wpmurc"), []byte(mine), 0o600)
	startClient(t, home2, false)
	if b, _ := os.ReadFile(filepath.Join(home2, ".wpmurc")); string(b) != mine {
		t.Fatalf("an existing ~/.wpmurc was changed: %q", b)
	}
	home3 := t.TempDir()
	_ = os.WriteFile(filepath.Join(home3, ".gtfrc"), []byte(mine), 0o600)
	startClient(t, home3, false)
	if _, err := os.Stat(filepath.Join(home3, ".wpmurc")); err == nil {
		t.Fatal("a starter was created next to a ~/.gtfrc")
	}
	home4 := t.TempDir()
	startClient(t, home4, true)
	if _, err := os.Stat(filepath.Join(home4, ".wpmurc")); err == nil {
		t.Fatal("-f created a starter")
	}
}

// The owner's layout, from inputs that do not depend on the system the test runs on.
func TestPathsLayout(t *testing.T) {
	win := map[string]string{"APPDATA": `C:\Users\al\AppData\Roaming`, "USERPROFILE": `C:\Users\al`, "ProgramData": `C:\ProgramData`}
	for _, c := range []struct {
		name      string
		goos      string
		home, sys string
		vars      map[string]string
		data      string
		rcs       [][]string
	}{
		{"macOS", "darwin", "/Users/al", "/Users/al", nil, "/Users/al/.wpmu",
			[][]string{{"/etc/wpmu/common.rc", "/etc/wpmurc"}, {"/etc/wpmu/tui.rc"}, {"/Users/al/.tfrc", "/Users/al/tfrc", "./.tfrc", "./tfrc"}, {"/Users/al/.wpmurc", "/Users/al/.wpmu/common.rc"}, {"/Users/al/.wpmu/tui.rc"}}},
		{"Linux, home not given", "linux", "", "/home/al", nil, "/home/al/.wpmu",
			[][]string{{"/etc/wpmu/common.rc", "/etc/wpmurc"}, {"/etc/wpmu/tui.rc"}, {"/home/al/.tfrc", "/home/al/tfrc", "./.tfrc", "./tfrc"}, {"/home/al/.wpmurc", "/home/al/.wpmu/common.rc"}, {"/home/al/.wpmu/tui.rc"}}},
		{"Linux, WPMU_HOME", "linux", "/home/al", "/home/al", map[string]string{"WPMU_HOME": "/srv/wpmu"}, "/srv/wpmu",
			[][]string{{"/etc/wpmu/common.rc", "/etc/wpmurc"}, {"/etc/wpmu/tui.rc"}, {"/home/al/.tfrc", "/home/al/tfrc", "./.tfrc", "./tfrc"}, {"/home/al/.wpmurc", "/srv/wpmu/common.rc"}, {"/srv/wpmu/tui.rc"}}},
		{"Windows", "windows", `C:\Users\al`, `C:\Users\al`, win, `C:\Users\al\AppData\Roaming\WaypointMU`,
			[][]string{{`C:\ProgramData\WaypointMU\common.tf`}, {`C:\ProgramData\WaypointMU\tui.tf`}, {`C:\Users\al\.tfrc`, `C:\Users\al\tfrc`, "./.tfrc", "./tfrc"}, {`C:\Users\al\AppData\Roaming\WaypointMU\wpmurc.tf`, `C:\Users\al\AppData\Roaming\WaypointMU\common.tf`}, {`C:\Users\al\AppData\Roaming\WaypointMU\tui.tf`}}},
		{"Windows, another home stays inside it", "windows", `D:\t\h`, `C:\Users\al`, win, `D:\t\h\AppData\Roaming\WaypointMU`,
			[][]string{{`C:\ProgramData\WaypointMU\common.tf`}, {`C:\ProgramData\WaypointMU\tui.tf`}, {`D:\t\h\.tfrc`, `D:\t\h\tfrc`, "./.tfrc", "./tfrc"}, {`D:\t\h\AppData\Roaming\WaypointMU\wpmurc.tf`, `D:\t\h\AppData\Roaming\WaypointMU\common.tf`}, {`D:\t\h\AppData\Roaming\WaypointMU\tui.tf`}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.goos != "windows" && runtime.GOOS == "windows" {
				t.Skip("POSIX paths are joined with this system's separator")
			}
			e := pathsEnvFor(c.goos, c.home, c.sys, envMap(c.vars))
			if got := paths.DataDirFor(e); got != c.data {
				t.Errorf("data folder %q, want %q", got, c.data)
			}
			var got [][]string
			rcs := paths.RCFilesFor(e, paths.TUI)
			for _, rc := range rcs {
				got = append(got, rc.Paths)
			}
			if !reflect.DeepEqual(got, c.rcs) {
				t.Errorf("startup files %q, want %q", got, c.rcs)
			}
			for _, rc := range rcs {
				if (rc.Starter == "shared") != (rc.Name == "common" && !rc.System()) {
					t.Errorf("%s/%s has starter %q: only the user's shared file gets one", rc.Layer, rc.Name, rc.Starter)
				}
			}
		})
	}
}
