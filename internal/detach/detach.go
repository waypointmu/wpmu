// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package detach is what lets a wpmu go to the background and come back, as tmux does it: the
// client runs in its own session, and the command in the shell is a thin doorway that hands its
// terminal's descriptors to the client over a Unix socket, passes on window size changes and job
// control, and exits when the client lets the terminal go. Nothing of the client is serialised.
//
// This package holds the doorway, the socket protocol, the folder of running instances and the
// checks made on whoever connects. The client's side is in internal/client (detach*.go).
//
// The protocol is one JSON object per line. The first message of a connection says what it is for:
//
//	attach  (with the terminal's input and output descriptors)  -> attached | busy | error,
//	        then, from the doorway: resize, tstp, cont, hup, term, fds
//	        and from the client:    stop, resend, detached, taken, exit
//	info    -> info
//	remote  (with the requester's terminal when a question must be asked) -> say..., done
package detach

import (
	"errors"
	"strings"
	"time"
)

// Environment variables.
const (
	// EnvServer tells a new process that it is the background client and which descriptor its
	// doorway is on. It is removed at once.
	EnvServer = "WPMU_DOOR"
	// EnvRunning names the process that is a background client; it stays through /restart's exec.
	EnvRunning = "WPMU_DOOR_PID"
	// EnvChild is set by a running client for everything it starts, so that a program started by
	// a script is recognised as one (guard_unix.go).
	EnvChild = "WPMU_CHILD_OF"
)

// Msg is one message.
type Msg struct {
	Op     string   `json:"op,omitempty"` // from the connecting side
	Ev     string   `json:"ev,omitempty"` // from the client
	FDs    int      `json:"fds,omitempty"`
	Take   bool     `json:"take,omitempty"`
	Env    []string `json:"env,omitempty"` // the terminal's environment (TerminalEnv)
	TTY    string   `json:"tty,omitempty"`
	Note   string   `json:"note,omitempty"`
	Msg    string   `json:"msg,omitempty"`
	Status int      `json:"status,omitempty"`
	Mode   string   `json:"mode,omitempty"` // remote: inspect, act or off
	Port   int      `json:"port,omitempty"`
	Info   *Info    `json:"info,omitempty"`
}

// The states of an instance.
const (
	Attached = "attached"
	Detached = "detached"
	Stopped  = "stopped" // attached to a terminal where it is suspended (Ctrl-Z)
)

// Info describes a running instance. It is also kept beside its socket.
type Info struct {
	PID     int       `json:"pid"`
	Alias   string    `json:"alias,omitempty"`
	Worlds  []string  `json:"worlds,omitempty"`
	State   string    `json:"state"`
	Since   time.Time `json:"since"` // when it came into that state
	TTY     string    `json:"tty,omitempty"`
	Version string    `json:"version,omitempty"`
}

// ValidAlias says why s cannot name an instance, or nil.
func ValidAlias(s string) error {
	if len(s) == 0 || len(s) > 32 {
		return errors.New("a name has 1 to 32 characters")
	}
	digits := true
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_', r == '.', r == '-':
			digits = false
		default:
			return errors.New("a name has only letters, digits, _ . and -")
		}
	}
	if digits {
		return errors.New("a name of digits only would be taken for a process number")
	}
	if s[0] == '-' || s[0] == '.' {
		return errors.New("a name starts with a letter, a digit or _")
	}
	return nil
}

// terminalVars are the variables that describe the terminal a doorway is in. Only these cross the
// socket.
var terminalVars = []string{"TERM", "COLORTERM", "TERM_PROGRAM", "TERM_PROGRAM_VERSION", "LC_TERMINAL",
	"LC_TERMINAL_VERSION", "LANG", "LC_ALL", "LC_CTYPE", "TMUX", "TMUX_PANE", "STY", "SSH_CONNECTION", "SSH_CLIENT",
	"SSH_TTY", "SSH_AUTH_SOCK", "DISPLAY", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR", "KITTY_WINDOW_ID", "WEZTERM_PANE",
	"WT_SESSION", "VTE_VERSION", "KONSOLE_VERSION", "XTERM_VERSION", "ITERM_SESSION_ID", "TERMINAL_EMULATOR",
	"GHOSTTY_RESOURCES_DIR", "ALACRITTY_WINDOW_ID", "NO_COLOR", "CLICOLOR", "CLICOLOR_FORCE", "FORCE_COLOR"}

// TerminalEnv is the part of environ that describes the terminal.
func TerminalEnv(environ []string) []string {
	var out []string
	for _, e := range environ {
		k, _, ok := strings.Cut(e, "=")
		if !ok {
			continue
		}
		for _, v := range terminalVars {
			if k == v {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

// ApplyTerminalEnv makes the process's terminal variables those of env: the ones it lacks are
// removed.
func ApplyTerminalEnv(env []string, set func(string, string) error, unset func(string) error) {
	have := map[string]string{}
	for _, e := range TerminalEnv(env) {
		k, v, _ := strings.Cut(e, "=")
		have[k] = v
	}
	for _, k := range terminalVars {
		if v, ok := have[k]; ok {
			_ = set(k, v)
		} else {
			_ = unset(k)
		}
	}
}
