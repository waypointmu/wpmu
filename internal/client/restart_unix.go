// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package client

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	osexec "os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Environment variables that carry the handoff to the next process.
const (
	envState = "WPMU_RESTART_STATE" // path of the state file
	envFDs   = "WPMU_RESTART_FDS"   // inherited descriptor numbers, in slot order
	envReady = "WPMU_RESTART_READY" // probe only: descriptor to report on
	envTerm  = "WPMU_RESTART_TERM"  // the terminal settings to restore at exit (base64)
)

func restartSupported() (bool, string) { return true, "" }

// restartEnv is env with the handoff variables for the exec'd process.
func restartEnv(env []string, statePath string, files []*os.File) []string {
	out := stripRestartEnv(env)
	nums := make([]string, len(files))
	for i, f := range files {
		nums[i] = strconv.Itoa(int(f.Fd()))
	}
	return append(out, envState+"="+statePath, envFDs+"="+strings.Join(nums, ","))
}

func stripRestartEnv(env []string) []string {
	var out []string
	for _, e := range env {
		if hasEnvKey(e, envState) || hasEnvKey(e, envFDs) || hasEnvKey(e, envReady) || hasEnvKey(e, envTerm) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// prepareHandoverFiles clears close-on-exec on the descriptors that must
// survive the exec (the terminal's 0, 1 and 2 never have it).
func prepareHandoverFiles(files []*os.File) error {
	for _, f := range files {
		if _, err := unix.FcntlInt(f.Fd(), unix.F_SETFD, 0); err != nil {
			return fmt.Errorf("clearing close-on-exec: %v", err)
		}
	}
	return nil
}

// undoHandoverFiles puts close-on-exec back after a failed exec.
func undoHandoverFiles(files []*os.File) {
	for _, f := range files {
		unix.CloseOnExec(int(f.Fd()))
	}
	restoreNonblocking(files)
}

// restoreNonblocking puts the descriptors back in non-blocking mode. File.Fd
// switches a descriptor to blocking mode, and a duplicate shares that flag with
// the socket the old process is still reading through the network poller:
// left blocking, a deadline could no longer wake its reader.
func restoreNonblocking(files []*os.File) {
	for _, f := range files {
		unix.SetNonblock(int(f.Fd()), true)
	}
}

// closeOnExec keeps an inherited descriptor away from the programs this process starts (/sh,
// /quote !): a game connection must end when wpmu ends it.
func closeOnExec(fd int) { unix.CloseOnExec(fd) }

// execBinary replaces the process. It returns only on failure.
func execBinary(exe string, argv, env []string) error {
	return syscall.Exec(exe, argv, env)
}

// spawnProbe starts the binary as a rehearsal child: descriptor 3 is the pipe
// it reports on, 4.. are the handed-over files. It must say "ok" (it has read
// the state file, validated everything and adopted the sockets paused, then
// let them go) within the timeout; anything else is a failure and the child is
// killed. The child has no terminal (its own session, no stdin).
func spawnProbe(req ProbeRequest) (err error) {
	defer restoreNonblocking(req.Files) // handing a file to a child (File.Fd) makes the shared socket blocking
	rd, wr, err := os.Pipe()
	if err != nil {
		return err
	}
	defer rd.Close()
	nums := make([]string, len(req.Files))
	for i := range req.Files {
		nums[i] = strconv.Itoa(4 + i)
	}
	env := append(stripRestartEnv(req.Env), envState+"="+req.StatePath, envFDs+"="+strings.Join(nums, ","), envReady+"=3")
	cmd := osexec.Command(req.Exe)
	cmd.Args = req.Argv
	cmd.Env = env
	cmd.ExtraFiles = append([]*os.File{wr}, req.Files...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &limitWriter{b: &out, n: 4096}, &limitWriter{b: &out, n: 4096}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	// a program it started (a wrapper script's) can hold the output pipes open: do not wait for it
	cmd.WaitDelay = time.Second
	if err = cmd.Start(); err != nil {
		wr.Close()
		return err
	}
	wr.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	line := make(chan string, 1)
	go func() {
		s, _ := bufio.NewReader(rd).ReadString('\n')
		line <- strings.TrimSpace(s)
	}()
	tail := func() string {
		if t := strings.TrimSpace(out.String()); t != "" {
			if len(t) > 300 {
				t = t[len(t)-300:]
			}
			return ": " + strings.ReplaceAll(t, "\n", " | ")
		}
		return ""
	}
	kill := func() {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // its session: what it started goes too
		cmd.Process.Kill()
		<-done
	}
	timer := time.NewTimer(req.Timeout)
	defer timer.Stop()
	select {
	case l := <-line:
		switch {
		case l == "ok":
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				kill()
			}
			return nil
		case l == "":
			// closed without a word: it died or exited
			select {
			case err := <-done:
				return fmt.Errorf("it exited (%v) without reporting ready%s", err, tail())
			case <-time.After(time.Second):
				kill()
				return fmt.Errorf("it closed its report pipe without reporting ready%s", tail())
			}
		default:
			kill()
			return errors.New(strings.TrimPrefix(l, "error: "))
		}
	case err := <-done:
		// It may have reported just before exiting, and Wait can return before the reader has passed
		// the line on: wait for the reader. The child is gone, so its end of the pipe is closed and
		// the read ends at once with the report or at EOF. (A non-blocking look here missed a report
		// on a loaded machine, and /restart was abandoned with a ready new binary.)
		select {
		case l := <-line:
			if l == "ok" {
				return nil
			}
			if l != "" {
				return errors.New(strings.TrimPrefix(l, "error: "))
			}
		case <-time.After(2 * time.Second): // a grandchild holding the pipe open: do not hang /restart on it
		}
		return fmt.Errorf("it exited (%v) before reporting ready%s", err, tail())
	case <-timer.C:
		kill()
		return fmt.Errorf("it did not report ready within %v (killed)", req.Timeout)
	}
}

type limitWriter struct {
	b *bytes.Buffer
	n int
}

func (w *limitWriter) Write(p []byte) (int, error) {
	if w.b.Len() < w.n {
		w.b.Write(p[:min(len(p), w.n-w.b.Len())])
	}
	return len(p), nil
}
