// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || linux || freebsd

package detach

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// Door is the foreground command: the terminal of the shell, shown to a client in the background.
type Door struct {
	Conn *Conn
	Take bool   // take the client over from the terminal that has it
	Note string // a line for the client to show (the data folder was moved, ...)
	// Died says what a client that ended without a word left behind (its crash output), and its
	// exit status when this doorway started it.
	Died func() (text string, status int)
	// Redial connects again to the client PID, for a connection that ended while that process lives
	// on: it was in the middle of a /restart, or could not carry the connection through one.
	Redial func() (*Conn, error)
	PID    int
}

// leaveTerminal undoes what the client may have switched on, for a client that could not.
const leaveTerminal = "\x1b[?1003l\x1b[?1006l\x1b[?1002l\x1b[?1000l\x1b[?1004l\x1b[?2031l\x1b[?2004l\x1b[0m\x1b[?25h"

func foreground() (bool, error) {
	pgrp, err := unix.IoctlGetInt(int(os.Stdin.Fd()), unix.TIOCGPGRP)
	if err != nil {
		var errno syscall.Errno
		if errors.As(err, &errno) && errno == syscall.ENOTTY {
			return true, nil // not our controlling terminal: no job control to respect
		}
		return false, err
	}
	return pgrp == unix.Getpgrp(), nil
}

// Run shows the client in this terminal until it lets it go, and returns the exit status.
func (d *Door) Run() int {
	defer func() { d.Conn.Close() }()
	// as a program that sets up the terminal would be: not before it is in the foreground
	for {
		fg, err := foreground()
		if err != nil || fg {
			break
		}
		_ = syscall.Kill(syscall.Getpid(), syscall.SIGTTOU)
		time.Sleep(100 * time.Millisecond)
	}
	fd := int(os.Stdin.Fd())
	saved, err := term.GetState(fd)
	if err != nil {
		fmt.Fprintln(os.Stderr, "wpmu:", err)
		return 1
	}
	sigs := make(chan os.Signal, 16)
	signal.Notify(sigs, syscall.SIGWINCH, syscall.SIGTSTP, syscall.SIGCONT, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer signal.Stop(sigs)
	hello := Msg{Op: "attach", Take: d.Take, Env: TerminalEnv(os.Environ()), TTY: ttyName(os.Stdin), Note: d.Note}
	if err := d.Conn.Send(hello, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "wpmu: cannot reach the client:", err)
		return 1
	}
	msgs := make(chan Msg)
	lost := make(chan error, 1)
	read := func(conn *Conn) {
		for {
			m, files, err := conn.Recv()
			for _, f := range files {
				f.Close()
			}
			if err != nil {
				lost <- err
				return
			}
			msgs <- m
		}
	}
	go read(d.Conn)
	tries := 0
	attached := false
	restore := func() {
		_ = term.Restore(fd, saved)
	}
	say := func(s string) {
		if s != "" {
			fmt.Fprint(os.Stdout, s+"\r\n")
		}
	}
	var killedBy syscall.Signal
	var giveUp <-chan time.Time
	end := func(status int) int {
		if killedBy != 0 { // end as the signal asked, so the shell sees it
			signal.Reset(killedBy)
			_ = syscall.Kill(syscall.Getpid(), killedBy)
			time.Sleep(200 * time.Millisecond)
			return 128 + int(killedBy)
		}
		return status
	}
	for {
		select {
		case m := <-msgs:
			switch m.Ev {
			case "attached":
				attached, tries = true, 0
			case "busy", "error":
				if attached {
					restore()
				}
				fmt.Fprintln(os.Stderr, "wpmu: "+m.Msg)
				return end(1)
			case "stop": // the client has let the terminal go for job control
				_ = syscall.Kill(0, syscall.SIGSTOP)
			case "resend": // a client that restarted needs the terminal again
				_ = d.Conn.Send(Msg{Op: "fds", Env: hello.Env, TTY: hello.TTY}, os.Stdin, os.Stdout)
			case "detached", "taken":
				restore()
				say(m.Msg)
				return end(0)
			case "exit":
				restore()
				say(m.Msg)
				return end(m.Status)
			}
		case <-lost:
			if d.Redial != nil && tries < 20 {
				tries++
				time.Sleep(500 * time.Millisecond)
				if syscall.Kill(d.PID, 0) == nil {
					if attached {
						hello.Take = false
					}
					if conn, err := d.Redial(); err == nil {
						d.Conn.Close()
						d.Conn = conn
						restore() // the client takes the settings it finds for the ones to put back
						if conn.Send(hello, os.Stdin, os.Stdout) == nil {
							attached = false
							go read(conn)
							continue
						}
					}
					lost <- nil // try again
					continue
				}
			}
			restore()
			fmt.Fprint(os.Stdout, leaveTerminal+"\r\n")
			text, status := "", 0
			if d.Died != nil {
				text, status = d.Died()
			}
			if text != "" {
				fmt.Fprintln(os.Stderr, text)
			}
			fmt.Fprintln(os.Stderr, "wpmu: the client ended unexpectedly")
			if status <= 0 {
				status = 2
			}
			return end(status)
		case <-giveUp:
			restore()
			say("wpmu: the client did not answer; it may still be running (wpmu -r)")
			return end(1)
		case s := <-sigs:
			switch s {
			case syscall.SIGWINCH:
				_ = d.Conn.Send(Msg{Op: "resize"})
			case syscall.SIGTSTP:
				_ = d.Conn.Send(Msg{Op: "tstp"}) // it answers "stop" once the terminal is the shell's
			case syscall.SIGCONT:
				fg, err := foreground()
				switch {
				case err != nil: // the terminal is gone
					_ = d.Conn.Send(Msg{Op: "hup"})
				case !fg: // bg: stay stopped, the terminal is the shell's
					_ = syscall.Kill(0, syscall.SIGSTOP)
				default:
					_ = d.Conn.Send(Msg{Op: "cont"})
				}
			case syscall.SIGTERM, syscall.SIGINT:
				killedBy = s.(syscall.Signal)
				_ = d.Conn.Send(Msg{Op: "term"})
				giveUp = time.After(15 * time.Second)
			case syscall.SIGHUP: // the window closed: the client carries on without it
				_ = d.Conn.Send(Msg{Op: "hup"})
				select {
				case <-msgs:
				case <-lost:
				case <-time.After(2 * time.Second):
				}
				return 0
			}
		}
	}
}

// ttyName is the terminal's device, for telling the user where a client is attached.
func ttyName(f *os.File) string {
	var st unix.Stat_t
	if unix.Fstat(int(f.Fd()), &st) != nil {
		return ""
	}
	es, err := os.ReadDir("/dev")
	if err != nil {
		return ""
	}
	match := func(path string) bool {
		var s unix.Stat_t
		return unix.Stat(path, &s) == nil && s.Rdev == st.Rdev && s.Mode&unix.S_IFMT == unix.S_IFCHR
	}
	if ps, err := os.ReadDir("/dev/pts"); err == nil {
		for _, e := range ps {
			if p := "/dev/pts/" + e.Name(); match(p) {
				return p
			}
		}
	}
	for _, e := range es {
		if n := e.Name(); len(n) > 3 && n[:3] == "tty" {
			if p := "/dev/" + n; match(p) {
				return p
			}
		}
	}
	return ""
}
