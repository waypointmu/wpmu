// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package ui

import (
	"encoding/json"
	"io"
	"os"
	"os/signal"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// term_door.go: a terminal that is not this process's own, for a client in the background whose
// doorway passed it the descriptors (internal/detach). The process has no job control with it:
// window size changes and Ctrl-Z come from the doorway.

// OpenTTYOn puts the terminal behind in and out in raw mode. Everything written goes through w.
// orig, from State of an earlier TTY of the same terminal, is what Close restores; nil takes the
// settings the terminal has now.
func OpenTTYOn(in, out *os.File, w io.Writer, orig []byte) (*TTY, error) {
	var o *unix.Termios
	if len(orig) > 0 {
		o = new(unix.Termios)
		if err := json.Unmarshal(orig, o); err != nil {
			return nil, err
		}
	}
	t := &TTY{in: in, out: out, w: w, Resized: make(chan struct{}, 1)}
	return t.setup(o)
}

// Release hands the terminal back to the shell for a while (Ctrl-Z): no mouse or report modes, the
// shell's settings. Hold the input first.
func (t *TTY) Release() {
	t.w.Write([]byte(mouseOff + reportsOff))
	unix.IoctlSetTermios(int(t.in.Fd()), ioctlWriteTermios, t.orig)
}

// Reclaim takes it again after Release.
func (t *TTY) Reclaim() {
	term.MakeRaw(int(t.in.Fd()))
	if t.mouse {
		t.w.Write([]byte(mouseOn))
	}
	if t.reports != "" {
		t.w.Write([]byte(t.reports))
	}
}

// Hold stops the key reader and keeps it stopped until Resume, even when it did not stop within
// timeout.
func (t *TTY) Hold(timeout time.Duration) {
	r := t.keys
	r.mu.Lock()
	r.paused = true
	r.mu.Unlock()
	unix.Write(r.wakeW, []byte{0})
	r.waitParked(timeout)
}

// StopInput ends the key reader: its Read returns ErrInputStopped. It reports whether no Read is
// using the terminal any more, so that its descriptors may be closed.
func (t *TTY) StopInput(timeout time.Duration) bool {
	r := t.keys
	r.mu.Lock()
	wasHeld := r.paused && r.parked
	r.stopped = true
	r.cond.Broadcast()
	r.mu.Unlock()
	unix.Write(r.wakeW, []byte{0})
	return wasHeld || r.waitParked(timeout)
}

// Dispose frees what the TTY holds besides the terminal, after StopInput, without touching the
// terminal.
func (t *TTY) Dispose() {
	signal.Stop(t.winch)
	unix.Close(t.keys.wakeR)
	unix.Close(t.keys.wakeW)
}

func (r *keyReader) waitParked(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		r.mu.Lock()
		ok := r.parked
		r.mu.Unlock()
		if ok {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
}
