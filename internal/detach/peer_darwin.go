// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package detach

import (
	"bytes"
	"encoding/binary"
	"errors"

	"golang.org/x/sys/unix"
)

func peerCred(fd int) (uid, pid int, err error) {
	cred, err := unix.GetsockoptXucred(fd, unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	if err != nil {
		return 0, 0, err
	}
	// a peer that has already exited has no pid to give; the callers that need one refuse 0
	pid, perr := unix.GetsockoptInt(fd, unix.SOL_LOCAL, unix.LOCAL_PEERPID)
	if perr != nil {
		pid = 0
	}
	return int(cred.Uid), pid, nil
}

// process reads one process's parent and terminal.
func process(pid int) (procInfo, error) {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return procInfo{}, err
	}
	if int(k.Proc.P_pid) != pid {
		return procInfo{}, errors.New("no such process")
	}
	return procInfo{ppid: int(k.Eproc.Ppid), pgrp: int(k.Eproc.Pgid), tpgrp: int(k.Eproc.Tpgid),
		ttyMajor: unix.Major(uint64(k.Eproc.Tdev)), ttyMinor: unix.Minor(uint64(k.Eproc.Tdev))}, nil
}

// environment is a process's environment as it was started.
func environment(pid int) ([]string, error) {
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(raw) < 4 {
		return nil, errors.New("no environment")
	}
	argc := int(binary.LittleEndian.Uint32(raw))
	rest := raw[4:]
	i := bytes.IndexByte(rest, 0) // the program's path
	if i < 0 {
		return nil, errors.New("no environment")
	}
	rest = bytes.TrimLeft(rest[i:], "\x00")
	var out []string
	for n := 0; len(rest) > 0; n++ {
		i := bytes.IndexByte(rest, 0)
		if i <= 0 {
			break
		}
		if n >= argc {
			out = append(out, string(rest[:i]))
		}
		rest = rest[i+1:]
	}
	return out, nil
}

func flushInput(fd int) error { return unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, 1 /* FREAD */) }
