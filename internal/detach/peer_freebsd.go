// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package detach

import (
	"errors"

	"golang.org/x/sys/unix"
)

// On FreeBSD the socket tells the user but not (through x/sys) the process, so detaching works and
// turning remote control on from outside is refused.
func peerCred(fd int) (uid, pid int, err error) {
	cred, err := unix.GetsockoptXucred(fd, 0 /* SOL_LOCAL */, unix.LOCAL_PEERCRED)
	if err != nil {
		return 0, 0, err
	}
	return int(cred.Uid), 0, nil
}

func process(int) (procInfo, error) { return procInfo{}, errors.New("not available on this system") }

func environment(int) ([]string, error) { return nil, errors.New("not available on this system") }

func flushInput(fd int) error { return unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, 1 /* FREAD */) }
