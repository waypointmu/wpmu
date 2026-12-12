// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || linux || freebsd

package detach

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Supported says whether this system can detach.
const Supported = true

// maxSockPath is the longest socket path every supported system takes (macOS: 104 with the NUL).
const maxSockPath = 103

// RunDir is the folder of running instances: run/ under the data folder, so each user's are their
// own whoever installed the program. When that path is too long for a Unix socket (a long or
// networked home folder), a short private folder is used instead: wpmu/ under $XDG_RUNTIME_DIR
// (/run/user/<uid>, private to the user and cleared at logout), else /tmp/wpmu-<uid>.
func RunDir(data string) string {
	dir := filepath.Join(data, "run")
	if len(SockPath(dir, 9999999)) <= maxSockPath {
		return dir
	}
	if x := os.Getenv("XDG_RUNTIME_DIR"); x != "" {
		if st, err := os.Stat(x); err == nil && st.IsDir() {
			if short := filepath.Join(x, "wpmu"); len(SockPath(short, 9999999)) <= maxSockPath {
				return short
			}
		}
	}
	return filepath.Join(os.TempDir(), "wpmu-"+strconv.Itoa(os.Getuid()))
}

// ownedByMe reports whether path is a folder of this user's that no one else can write to.
func ownedByMe(path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !st.IsDir() || !ok || int(sys.Uid) != os.Getuid() {
		return fmt.Errorf("%s is not a folder of this user's", path)
	}
	if st.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%s can be written to by other users", path)
	}
	return nil
}

// SockPath, InfoPath and ErrPath are an instance's files.
func SockPath(dir string, pid int) string { return filepath.Join(dir, strconv.Itoa(pid)+".sock") }
func InfoPath(dir string, pid int) string { return filepath.Join(dir, strconv.Itoa(pid)+".json") }
func ErrPath(dir string, pid int) string  { return filepath.Join(dir, strconv.Itoa(pid)+".err") }

// EnsureDir makes the folder, private to this user, and checks that sockets fit in it.
func EnsureDir(dir string) error {
	if n := len(SockPath(dir, 9999999)); n > maxSockPath {
		return fmt.Errorf("the path of %s is too long for a Unix socket (%d characters, %d allowed)", dir, n, maxSockPath)
	}
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	// the folder the sockets are in must be this user's alone: a shared one (a home folder or
	// $WPMU_HOME that two accounts use, `sudo` keeping another user's HOME) would let another
	// account put a socket there, or read what runs
	if parent != os.TempDir() {
		if err := ownedByMe(parent); err != nil {
			return fmt.Errorf("refusing to use it for running instances: %w", err)
		}
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); !st.IsDir() || !ok || int(sys.Uid) != os.Getuid() {
		return fmt.Errorf("%s is not a folder of this user's", dir)
	}
	return os.Chmod(dir, 0o700)
}

// Listen makes the instance's socket.
func Listen(dir string, pid int) (*net.UnixListener, error) {
	p := SockPath(dir, pid)
	_ = os.Remove(p) // a socket left by an earlier process with this number
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: p, Net: "unix"})
	if err != nil {
		return nil, err
	}
	l.SetUnlinkOnClose(false) // the file outlives a /restart; Remove deletes it
	if err := os.Chmod(p, 0o600); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

// Remove deletes an instance's files.
func Remove(dir string, pid int) {
	_ = os.Remove(SockPath(dir, pid))
	_ = os.Remove(InfoPath(dir, pid))
	_ = os.Remove(ErrPath(dir, pid))
}

// WriteInfo keeps the instance's description beside its socket.
func WriteInfo(dir string, in Info) {
	b, err := json.Marshal(in)
	if err != nil {
		return
	}
	tmp := InfoPath(dir, in.PID) + ".new"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, InfoPath(dir, in.PID))
	}
}

// Dial connects to an instance and checks that its process is this user's.
func Dial(dir string, pid int) (*Conn, error) {
	c, err := net.DialTimeout("unix", SockPath(dir, pid), 3*time.Second)
	if err != nil {
		return nil, err
	}
	conn := NewConn(c.(*net.UnixConn))
	uid, _, err := conn.Peer()
	if err != nil || uid != os.Getuid() {
		conn.Close()
		return nil, errors.New("the socket belongs to another user")
	}
	return conn, nil
}

// PIDs are the instances that answer. The files of those that do not are deleted: a process
// number alone proves nothing, since numbers are used again.
func PIDs(dir string) []int {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []int
	for _, e := range es {
		s, ok := strings.CutSuffix(e.Name(), ".sock")
		if !ok {
			continue
		}
		pid, err := strconv.Atoi(s)
		if err != nil {
			continue
		}
		c, err := net.DialTimeout("unix", SockPath(dir, pid), 3*time.Second)
		if err != nil {
			if errors.Is(err, syscall.ECONNREFUSED) {
				Remove(dir, pid)
			}
			continue
		}
		c.Close()
		out = append(out, pid)
	}
	sort.Ints(out)
	return out
}

// Query asks one instance what it is. One too busy to say is described from its file.
func Query(dir string, pid int, wait time.Duration) (Info, bool) {
	c, err := Dial(dir, pid)
	if err != nil {
		return Info{}, false
	}
	defer c.Close()
	_ = c.U.SetReadDeadline(time.Now().Add(wait))
	if c.Send(Msg{Op: "info"}) == nil {
		if m, _, err := c.Recv(); err == nil && m.Info != nil {
			return *m.Info, true
		}
	}
	var in Info
	if b, err := os.ReadFile(InfoPath(dir, pid)); err == nil && json.Unmarshal(b, &in) == nil {
		return in, true
	}
	return Info{PID: pid, State: "not answering"}, true
}

// List describes every running instance but self.
func List(dir string, self int, wait time.Duration) []Info {
	var out []Info
	for _, pid := range PIDs(dir) {
		if pid == self {
			continue
		}
		if in, ok := Query(dir, pid, wait); ok {
			out = append(out, in)
		}
	}
	return out
}

// Find is the instance named by a process number or a name.
func Find(list []Info, target string) (Info, error) {
	for _, in := range list {
		if strconv.Itoa(in.PID) == target || in.Alias != "" && strings.EqualFold(in.Alias, target) {
			return in, nil
		}
	}
	return Info{}, fmt.Errorf("there is no running wpmu %q", target)
}

// Table lays the instances out for a person.
func Table(list []Info) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-8s %-14s %-9s %-17s %s", "PID", "NAME", "STATE", "SINCE", "WORLDS")
	for _, in := range list {
		name, worlds, since := in.Alias, strings.Join(in.Worlds, " "), ""
		if name == "" {
			name = "-"
		}
		if worlds == "" {
			worlds = "-"
		}
		if !in.Since.IsZero() {
			since = in.Since.Local().Format("2006-01-02 15:04")
		}
		fmt.Fprintf(&b, "\n%-8d %-14s %-9s %-17s %s", in.PID, name, in.State, since, worlds)
	}
	return b.String()
}
