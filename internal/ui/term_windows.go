// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build windows

package ui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// CanSuspend: a Windows console has no job control, so /suspend is not offered.
const CanSuspend = false

// TTY is the Windows console: virtual terminal processing for output, VT input, raw mode, and
// the console's input records turned into the bytes a POSIX terminal sends (conin.go).
type TTY struct {
	in, out         windows.Handle
	inMode, outMode uint32 // the modes to restore
	rawIn           uint32 // the input mode while running (without the mouse bits)
	keys            *conKeys
	mouse           bool
	reports         string
	mu              sync.Mutex
	w, h            int
	done            chan struct{}
	closeOnce       sync.Once
	sig             chan os.Signal
	Resized         chan struct{}
}

// OpenTTY puts the console in raw VT mode. Close restores it.
func OpenTTY() (*TTY, error) {
	t := &TTY{Resized: make(chan struct{}, 1), done: make(chan struct{})}
	t.in = windows.Handle(os.Stdin.Fd())
	t.out = windows.Handle(os.Stdout.Fd())
	if err := windows.GetConsoleMode(t.in, &t.inMode); err != nil {
		return nil, fmt.Errorf("standard input is not a console: %w", err)
	}
	if err := windows.GetConsoleMode(t.out, &t.outMode); err != nil {
		return nil, fmt.Errorf("standard output is not a console: %w", err)
	}
	out := t.outMode | windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING | windows.DISABLE_NEWLINE_AUTO_RETURN
	if err := windows.SetConsoleMode(t.out, out); err != nil {
		// DISABLE_NEWLINE_AUTO_RETURN is newer than VT processing: try without it
		out &^= windows.DISABLE_NEWLINE_AUTO_RETURN
		if err := windows.SetConsoleMode(t.out, out); err != nil {
			return nil, errors.New("this console does not support virtual terminal sequences (Windows 10 version 1607 or later is needed)")
		}
	}
	vt := true
	t.rawIn = rawInputMode(t.inMode, true)
	if err := windows.SetConsoleMode(t.in, t.rawIn); err != nil {
		// a console without VT input: the key decoder encodes the keys itself
		vt = false
		t.rawIn = rawInputMode(t.inMode, false)
		if err := windows.SetConsoleMode(t.in, t.rawIn); err != nil {
			windows.SetConsoleMode(t.out, t.outMode)
			return nil, err
		}
	}
	k, err := newConKeys(t.in, vt, t.winTop, t.resized)
	if err != nil {
		t.restore()
		return nil, err
	}
	t.keys = k
	t.w, t.h = t.Size()
	// Ctrl+Break and closing the console window end the program: leave the console as it was found
	t.sig = make(chan os.Signal, 1)
	signal.Notify(t.sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		select {
		case <-t.sig:
			t.Close()
			os.Exit(1)
		case <-t.done:
		}
	}()
	go t.watchSize()
	return t, nil
}

// rawInputMode is the console input mode wpmu runs with: no line editing, echo or Ctrl+C
// processing (Ctrl+C is a key, as in a raw tty), window size events on, and VT input when vt.
func rawInputMode(orig uint32, vt bool) uint32 {
	m := orig &^ (windows.ENABLE_LINE_INPUT | windows.ENABLE_ECHO_INPUT | windows.ENABLE_PROCESSED_INPUT |
		windows.ENABLE_MOUSE_INPUT | windows.ENABLE_VIRTUAL_TERMINAL_INPUT)
	m |= windows.ENABLE_WINDOW_INPUT | windows.ENABLE_EXTENDED_FLAGS
	if vt {
		m |= windows.ENABLE_VIRTUAL_TERMINAL_INPUT
	}
	return m
}

// OpenTTYFrom is for a process started by /restart, which Windows does not have.
func OpenTTYFrom([]byte) (*TTY, error) {
	return nil, errors.New("/restart is not supported on Windows")
}

// State is empty: there is no /restart on Windows.
func (t *TTY) State() []byte { return nil }

// Write implements io.Writer.
func (t *TTY) Write(p []byte) (int, error) { return os.Stdout.Write(p) }

// Size returns the console window's size (80x24 if unknown).
func (t *TTY) Size() (int, int) {
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(t.out, &info); err != nil {
		return 80, 24
	}
	w := int(info.Window.Right-info.Window.Left) + 1
	h := int(info.Window.Bottom-info.Window.Top) + 1
	if w <= 0 || h <= 0 {
		return 80, 24
	}
	return w, h
}

// winTop is the buffer row at the top of the window (console mouse rows are buffer rows).
func (t *TTY) winTop() int {
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(t.out, &info); err != nil {
		return 0
	}
	return int(info.Window.Top)
}

// resized is called for a WINDOW_BUFFER_SIZE_EVENT and by the size watch: Resized is signalled
// when the window size really changed.
func (t *TTY) resized() {
	w, h := t.Size()
	t.mu.Lock()
	changed := w != t.w || h != t.h
	t.w, t.h = w, h
	t.mu.Unlock()
	if changed {
		select {
		case t.Resized <- struct{}{}:
		default:
		}
	}
}

// watchSize catches the resizes a console reports with no buffer size event (a conhost window
// whose buffer is taller than the window changes only its window rectangle).
func (t *TTY) watchSize() {
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-t.done:
			return
		case <-tick.C:
			t.resized()
		}
	}
}

// Input is the console's keys as POSIX terminal bytes, pausable like the Unix key reader.
func (t *TTY) Input() io.Reader { return t.keys }

// Suspend does nothing: a Windows console has no job control (CanSuspend is false).
func (t *TTY) Suspend() {}

// Mouse reporting: button events and the wheel with SGR (1006) coordinates.
const (
	mouseOn  = "\x1b[?1000h\x1b[?1002h\x1b[?1006h"
	mouseOff = "\x1b[?1006l\x1b[?1002l\x1b[?1000l"
)

// SetMouse turns mouse reporting on or off. Terminals with VT input report the mouse as SGR
// sequences; for the classic console the mouse input records are turned on too (and Quick Edit,
// which would take the clicks for selecting text, off) and the decoder encodes them.
func (t *TTY) SetMouse(on bool) {
	if on == t.mouse {
		return
	}
	t.mouse = on
	if on {
		windows.SetConsoleMode(t.in, (t.rawIn|windows.ENABLE_MOUSE_INPUT)&^windows.ENABLE_QUICK_EDIT_MODE)
		os.Stdout.WriteString(mouseOn)
	} else {
		os.Stdout.WriteString(mouseOff)
		windows.SetConsoleMode(t.in, t.rawIn)
	}
}

// Focus (1004) and theme (2031) reports, enabled when the probe found the terminal supports them.
const reportsOff = "\x1b[?1004l\x1b[?2031l"

// SetReports turns focus-in/out and light/dark theme reports on or off. Close turns them off.
func (t *TTY) SetReports(focus, theme bool) {
	var on, off strings.Builder
	if focus {
		on.WriteString("\x1b[?1004h")
	} else {
		off.WriteString("\x1b[?1004l")
	}
	if theme {
		on.WriteString("\x1b[?2031h")
	} else {
		off.WriteString("\x1b[?2031l")
	}
	t.reports = on.String()
	os.Stdout.WriteString(off.String() + on.String())
}

func (t *TTY) restore() {
	windows.SetConsoleMode(t.in, t.inMode)
	windows.SetConsoleMode(t.out, t.outMode)
}

// Close restores the console.
func (t *TTY) Close() error {
	t.closeOnce.Do(func() {
		os.Stdout.WriteString(mouseOff + reportsOff)
		close(t.done)
		signal.Stop(t.sig)
		t.restore()
		t.keys.close()
	})
	return nil
}

// Pause parks the key reader (see conKeys.Pause).
func (t *TTY) Pause(timeout time.Duration) bool { return t.keys.Pause(timeout) }

// Resume lets the key reader read again.
func (t *TTY) Resume() { t.keys.Resume() }

// conKeys reads console input records and hands out the bytes they stand for. A reader blocked
// waiting for input can be parked without taking a key (an event wakes the wait).
type conKeys struct {
	in       windows.Handle
	wake     windows.Handle // manual-reset event
	dec      conDecoder
	winTop   func() int
	onResize func()
	pending  []byte
	mu       sync.Mutex
	cond     *sync.Cond
	paused   bool
	parked   bool
}

var procReadConsoleInputW = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReadConsoleInputW")

func newConKeys(in windows.Handle, vt bool, winTop func() int, onResize func()) (*conKeys, error) {
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, err
	}
	k := &conKeys{in: in, wake: ev, dec: conDecoder{VT: vt}, winTop: winTop, onResize: onResize}
	k.cond = sync.NewCond(&k.mu)
	return k, nil
}

func (k *conKeys) close() { windows.CloseHandle(k.wake) }

// Read implements io.Reader.
func (k *conKeys) Read(b []byte) (int, error) {
	var recs [64 * conRecordSize]byte
	for {
		k.mu.Lock()
		for k.paused {
			k.parked = true
			k.cond.Broadcast()
			k.cond.Wait()
		}
		k.parked = false
		k.mu.Unlock()
		if len(k.pending) > 0 {
			n := copy(b, k.pending)
			k.pending = k.pending[n:]
			return n, nil
		}
		ev, err := windows.WaitForMultipleObjects([]windows.Handle{k.in, k.wake}, false, windows.INFINITE)
		if err != nil {
			return 0, err
		}
		if ev == windows.WAIT_OBJECT_0+1 {
			windows.ResetEvent(k.wake)
			continue
		}
		var avail uint32
		if err := windows.GetNumberOfConsoleInputEvents(k.in, &avail); err != nil {
			return 0, err
		}
		if avail == 0 {
			continue
		}
		var got uint32
		r, _, err := procReadConsoleInputW.Call(uintptr(k.in), uintptr(unsafe.Pointer(&recs[0])),
			uintptr(min(avail, 64)), uintptr(unsafe.Pointer(&got)))
		if r == 0 {
			return 0, err
		}
		out, resized := k.dec.decode(parseConRecords(recs[:got*conRecordSize]), k.winTop(), nil)
		if resized {
			k.onResize()
		}
		k.pending = append(k.pending, out...)
	}
}

// Pause parks the key reader: when it returns true no goroutine is waiting on the console and no
// key has been taken that was not delivered. It gives up after timeout and returns false (the
// reader is then resumed).
func (k *conKeys) Pause(timeout time.Duration) bool {
	k.mu.Lock()
	k.paused = true
	k.mu.Unlock()
	windows.SetEvent(k.wake)
	deadline := time.Now().Add(timeout)
	for {
		k.mu.Lock()
		ok := k.parked
		k.mu.Unlock()
		if ok {
			return true
		}
		if time.Now().After(deadline) {
			k.Resume()
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// Resume lets a paused key reader read again.
func (k *conKeys) Resume() {
	k.mu.Lock()
	k.paused = false
	k.cond.Broadcast()
	k.mu.Unlock()
}
