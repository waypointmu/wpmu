// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || linux || freebsd

package detach

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// guard_unix.go: who may turn remote control on in a running client. The rule is that scripts
// never enable developer-level things, so a request from anything a client started is refused, and
// the yes is read by the client itself from the terminal the requester is in the foreground of.
//
// What this cannot stop is a program of the same user that sets out to hide where it came from
// (leaves the session, clears the environment, forks twice and makes its own terminal): such a
// program can already read the user's files.

type procInfo struct {
	ppid, pgrp, tpgrp  int
	ttyMajor, ttyMinor uint32
}

// StartedBy says why process pid counts as started by one of the clients, or "" when it does not.
// What cannot be checked counts as started by one.
func StartedBy(pid int, clients map[int]bool) string {
	if pid <= 1 {
		return "the system does not say which process asks"
	}
	for p, depth := pid, 0; p > 1; depth++ {
		if depth > 64 {
			return "the process has too many parents to check"
		}
		if clients[p] {
			return fmt.Sprintf("it was started from inside wpmu %d", p)
		}
		if sid, err := unix.Getsid(p); err == nil && clients[sid] {
			return fmt.Sprintf("it runs in the session of wpmu %d", sid)
		}
		env, err := environment(p)
		if err != nil && p == pid {
			return "the process asking cannot be checked: " + err.Error()
		}
		for _, e := range env {
			if strings.HasPrefix(e, EnvChild+"=") {
				return "it was started by a wpmu (a script, /sh or the like)"
			}
		}
		info, err := process(p)
		if err != nil {
			return "the process asking cannot be checked: " + err.Error()
		}
		p = info.ppid
	}
	return ""
}

// ForegroundOf says why tty is not the terminal that process pid is in the foreground of, or nil.
func ForegroundOf(tty *os.File, pid int) error {
	var st unix.Stat_t
	var isTTY bool
	rc, err := tty.SyscallConn()
	if err != nil {
		return err
	}
	if cerr := rc.Control(func(fd uintptr) {
		_, e := unix.IoctlGetWinsize(int(fd), unix.TIOCGWINSZ)
		isTTY = e == nil
		err = unix.Fstat(int(fd), &st)
	}); cerr != nil {
		return cerr
	}
	if err != nil || !isTTY {
		return errors.New("not a terminal")
	}
	info, err := process(pid)
	if err != nil {
		return err
	}
	if info.ttyMajor != unix.Major(uint64(st.Rdev)) || info.ttyMinor != unix.Minor(uint64(st.Rdev)) {
		return errors.New("that is not the terminal the request comes from")
	}
	if info.pgrp != info.tpgrp {
		return errors.New("the request is not in the foreground of its terminal")
	}
	return nil
}

// AskLine writes question to tty and reads the line typed there. What was typed before the
// question is thrown away. gone is polled so that an answer is not waited for once the requester
// has left.
func AskLine(tty *os.File, question string, wait time.Duration, gone func() bool) (string, error) {
	rc, err := tty.SyscallConn()
	if err != nil {
		return "", err
	}
	var fd int
	if err := rc.Control(func(f uintptr) { fd = int(f) }); err != nil {
		return "", err
	}
	if err := flushInput(fd); err != nil {
		return "", err
	}
	if _, err := unix.Write(fd, []byte(question)); err != nil {
		return "", err
	}
	var line []byte
	end := time.Now().Add(wait)
	for time.Now().Before(end) {
		if gone() {
			return "", errors.New("the request was withdrawn")
		}
		var set unix.FdSet
		if fd >= unix.FD_SETSIZE {
			return "", errors.New("too many open files to ask")
		}
		set.Set(fd)
		tv := unix.Timeval{Usec: 100_000}
		n, err := unix.Select(fd+1, &set, nil, nil, &tv)
		if errors.Is(err, unix.EINTR) || n == 0 && err == nil {
			continue
		}
		if err != nil {
			return "", err
		}
		var b [256]byte
		k, err := unix.Read(fd, b[:])
		if err != nil || k <= 0 {
			return "", errors.New("the terminal closed")
		}
		line = append(line, b[:k]...)
		if i := strings.IndexAny(string(line), "\r\n"); i >= 0 {
			return strings.TrimSpace(string(line[:i])), nil
		}
		if len(line) > 256 {
			return "", errors.New("too long")
		}
	}
	return "", errors.New("no answer in time")
}
