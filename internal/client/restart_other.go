// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build !(darwin || dragonfly || freebsd || netbsd || openbsd || linux)

package client

import (
	"errors"
	"os"
	"runtime"
)

// Environment variables that carry the handoff to the next process.
const (
	envState = "WPMU_RESTART_STATE"
	envFDs   = "WPMU_RESTART_FDS"
	envReady = "WPMU_RESTART_READY"
	envTerm  = "WPMU_RESTART_TERM"
)

func restartSupported() (bool, string) {
	if runtime.GOOS == "windows" {
		return false, "not supported on Windows (it needs POSIX exec and inherited sockets)"
	}
	return false, "not supported on this platform"
}

func restartEnv(env []string, _ string, _ []*os.File) []string { return env }
func prepareHandoverFiles([]*os.File) error                    { return errors.New("not supported on this platform") }
func undoHandoverFiles([]*os.File)                             {}
func closeOnExec(int)                                          {}
func execBinary(string, []string, []string) error {
	return errors.New("not supported on this platform")
}
func spawnProbe(ProbeRequest) error { return errors.New("not supported on this platform") }
