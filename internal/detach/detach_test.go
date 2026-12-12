// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || linux

package detach

import (
	"net"
	"os"
	osexec "os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestNamesAndEnvironment(t *testing.T) {
	for s, ok := range map[string]bool{"main": true, "a.b-c_1": true, "": false, "123": false, "-x": false, ".x": false, "a b": false,
		"a/b": false, strings.Repeat("a", 33): false} {
		if (ValidAlias(s) == nil) != ok {
			t.Errorf("ValidAlias(%q) = %v", s, ValidAlias(s))
		}
	}
	got := TerminalEnv([]string{"TERM=x", "AWS_SECRET_ACCESS_KEY=s", "LANG=en", "PATH=/bin"})
	if !slices.Equal(got, []string{"TERM=x", "LANG=en"}) {
		t.Errorf("only the terminal's variables cross the socket: %v", got)
	}
}

func TestRunFolder(t *testing.T) {
	base, err := os.MkdirTemp("/tmp", "wpd")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)
	dir := RunDir(base)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := EnsureDir(dir); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(dir); st.Mode().Perm() != 0o700 {
		t.Errorf("mode %v", st.Mode())
	}
	if EnsureDir(filepath.Join(base, strings.Repeat("long", 30), "run")) == nil {
		t.Error("a path too long for a socket was accepted")
	}
	// a socket nobody answers is deleted with its files, whatever process has its number now
	l, err := Listen(dir, os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	WriteInfo(dir, Info{PID: os.Getpid(), State: Detached})
	if got := PIDs(dir); !slices.Equal(got, []int{os.Getpid()}) {
		t.Errorf("listening: %v", got)
	}
	l.Close()
	if got := PIDs(dir); len(got) != 0 {
		t.Errorf("stale: %v", got)
	}
	if es, _ := os.ReadDir(dir); len(es) != 0 {
		t.Errorf("left: %v", es)
	}
}

func TestPeerAndStartedBy(t *testing.T) {
	base, err := os.MkdirTemp("/tmp", "wpd")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(base, "s"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := net.Dial("unix", filepath.Join(base, "s"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s, err := l.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	uid, pid, err := NewConn(s).Peer()
	if err != nil || uid != os.Getuid() || pid != os.Getpid() {
		t.Fatalf("peer %d %d %v", uid, pid, err)
	}
	child := osexec.Command("sleep", "30")
	child.Env = []string{}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer child.Process.Kill()
	if StartedBy(child.Process.Pid, map[int]bool{os.Getpid(): true}) == "" {
		t.Error("a child was not recognised")
	}
	if StartedBy(child.Process.Pid, map[int]bool{os.Getppid(): true}) == "" {
		t.Error("a grandchild was not recognised")
	}
	if StartedBy(0, nil) == "" {
		t.Error("an unknown process was let through")
	}
}

// A data folder whose path is too long for a socket does not break /detach: the run folder moves to
// a short private one under $XDG_RUNTIME_DIR.
func TestRunDirFallsBackForALongHome(t *testing.T) {
	xdg, err := os.MkdirTemp("/tmp", "xdg")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(xdg)
	t.Setenv("XDG_RUNTIME_DIR", xdg)
	short, err := os.MkdirTemp("/tmp", "wps")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(short)
	if got := RunDir(short); got != filepath.Join(short, "run") {
		t.Errorf("a short home keeps run/ in the data folder: %s", got)
	}
	long := filepath.Join(short, strings.Repeat("long", 30))
	got := RunDir(long)
	if got != filepath.Join(xdg, "wpmu") {
		t.Fatalf("long home: %s", got)
	}
	if err := EnsureDir(got); err != nil {
		t.Fatalf("the fallback must be usable: %v", err)
	}
	if st, _ := os.Stat(got); st.Mode().Perm() != 0o700 {
		t.Errorf("mode %v", st.Mode())
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	if got := RunDir(long); !strings.HasPrefix(got, os.TempDir()) || !strings.Contains(got, "wpmu-") {
		t.Errorf("no runtime dir: %s", got)
	}
}

// Two accounts sharing one data folder (a shared $WPMU_HOME, or sudo keeping another user's HOME)
// would share the sockets: a folder others can write to is refused.
func TestRunFolderRefusesASharedDataFolder(t *testing.T) {
	base, err := os.MkdirTemp("/tmp", "wpd")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)
	if err := os.Chmod(base, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := EnsureDir(RunDir(base)); err == nil || !strings.Contains(err.Error(), "written to by other users") {
		t.Fatalf("a world-writable data folder was accepted: %v", err)
	}
	os.Chmod(base, 0o700)
	if err := EnsureDir(RunDir(base)); err != nil {
		t.Fatalf("a private one is fine: %v", err)
	}
}
