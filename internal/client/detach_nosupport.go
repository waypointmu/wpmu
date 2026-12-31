// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build !(darwin || linux || freebsd)

package client

import (
	"errors"
	"fmt"
	"os"
)

const noDetach = "detaching is not available on this system"

// secDoor names a section only a background client registers (detach_restart.go); restart.go looks
// for it on every system.
const secDoor = "door"

func launchSplit(Config) (int, error) { return 0, errors.New(noDetach) }

func reattachMain([]string) int {
	fmt.Fprintln(os.Stderr, "wpmu:", noDetach)
	return 1
}

func remoteMain([]string) int {
	fmt.Fprintln(os.Stderr, "wpmu:", noDetach+"; use --remote-inspect or --remote-act at start, or /remote")
	return 1
}

func serverMode(*Restoration) bool { return false }

func runServer(Config, *Restoration) int { return 1 }
