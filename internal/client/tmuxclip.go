// SPDX-License-Identifier: GPL-3.0-or-later

package client

// tmuxclip.go: wpmu inside tmux. Two things depend on tmux's own settings, so wpmu asks tmux:
//
//   - the mouse: with tmux's `mouse` off the player selects with the terminal (a plain drag, Cmd+C)
//     in every tmux window, so %mouse auto leaves the mouse alone over plain output as the other
//     windows do; with tmux's `mouse` on a plain drag is tmux's anyway, so wpmu takes the mouse and
//     the wheel scrolls its history (wheel.go plainMouse).
//   - the clipboard: a copy wpmu makes (its own selection, /copy) goes to tmux with
//     `tmux load-buffer -w -`, which puts it in tmux's paste buffer and on the clipboard of the
//     terminal tmux is attached to (OSC 52 sent by tmux itself, needs tmux 3.2 and set-clipboard
//     external or on: tmux's default). Older tmux gets OSC 52 from wpmu, plain (tmux takes it with
//     set-clipboard on) and wrapped in a DCS passthrough (taken with allow-passthrough on).
//
// A one-time hint names the setting when tmux's set-clipboard is off.

import (
	"encoding/base64"
	"os"
	osexec "os/exec"
	"runtime"
	"strings"
	"time"
)

// tmuxRun runs a tmux command (stdin may be nil) and returns its output; tests replace it.
var tmuxRun = func(stdin []byte, args ...string) (string, error) {
	b, err := runClip(append([]string{"tmux"}, args...), stdin)
	return strings.TrimSpace(string(b)), err
}

func inTmux() bool { return os.Getenv("TMUX") != "" }

// tmuxOption reads a tmux option as the current pane sees it: the session's own value, else the
// global one. scope is "" for a session option, "-s" for a server option.
func tmuxOption(scope, name string) string {
	if scope == "" {
		if v, err := tmuxRun(nil, "show-options", "-v", name); err == nil && v != "" {
			return v
		}
		scope = "-g"
	}
	v, _ := tmuxRun(nil, "show-options", scope+"v", name)
	return v
}

// tmuxState caches what tmux said; the mouse is asked again after tmuxTTL (the player may turn it on
// in tmux while wpmu runs).
type tmuxState struct {
	away, watching bool // whether the pane is out of sight, and asked about (watched.go)
	mouseAt        time.Time
	mouse          bool
	hinted         bool // the set-clipboard hint was shown
}

const tmuxTTL = 15 * time.Second

// tmuxMouseOn says whether tmux's `mouse` option is on for this pane's session.
func (c *Client) tmuxMouseOn() bool {
	t := &c.tmux
	now := c.cfg.Now()
	if t.mouseAt.IsZero() || now.Sub(t.mouseAt) > tmuxTTL {
		t.mouseAt, t.mouse = now, tmuxOption("", "mouse") == "on"
	}
	return t.mouse
}

// tmuxCopy puts s in tmux's paste buffer and, through tmux, on the attached terminal's clipboard. It
// reports false when this tmux cannot (before 3.2 load-buffer has no -w).
func tmuxCopy(s string) bool {
	_, err := tmuxRun([]byte(s), "load-buffer", "-w", "-")
	return err == nil
}

// tmuxClipHint is shown once, at the first copy wpmu makes inside tmux, when tmux's set-clipboard is
// off: then neither tmux nor wpmu can reach the clipboard of the machine the player sits at.
func (c *Client) tmuxClipHint() {
	if c.tmux.hinted || !inTmux() {
		return
	}
	c.tmux.hinted = true
	if v := tmuxOption("-s", "set-clipboard"); v == "off" {
		c.termNote("% tmux's set-clipboard is off, so copies cannot reach your computer's clipboard: add " +
			"`set -g set-clipboard on` to ~/.tmux.conf (and allow clipboard access in your terminal). See /help mouse.")
	}
}

// osc52 is the OSC 52 sequence that sets the clipboard to s: plain, and for a terminal
// multiplexer also wrapped for passthrough (tmux: allow-passthrough on; GNU screen).
func osc52(s string) (seq, path string) {
	plain := "\x1b]52;c;" + b64(s) + "\x07"
	switch {
	case inTmux():
		// both: tmux takes the plain one with set-clipboard on, the wrapped one with allow-passthrough
		return plain + "\x1bPtmux;" + strings.ReplaceAll(plain, "\x1b", "\x1b\x1b") + "\x1b\\", "osc52 via tmux"
	case os.Getenv("STY") != "":
		return "\x1bP" + plain + "\x1b\\", "osc52 via screen"
	}
	return plain, "osc52"
}

// localClipboard says whether a program (or the system call on Windows) can set the clipboard of
// this machine, the one the player sits at when not over SSH. Tests replace it.
var localClipboard = func() bool {
	if runtime.GOOS == "windows" {
		return true
	}
	_, set := clipTools()
	for _, args := range set {
		if _, err := osexec.LookPath(args[0]); err == nil {
			return true
		}
	}
	return false
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
