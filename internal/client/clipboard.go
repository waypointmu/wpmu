// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// clipboard.go: the system clipboard for Mudlet scripts (getClipboardText, setClipboardText) in
// the player's own Mudlet scripts and the packages they installed. macOS uses pbcopy and pbpaste,
// Linux wl-copy/wl-paste under Wayland, else xclip or xsel, Windows the clipboard API
// (clipboard_windows.go). Over SSH (or when no local tool works) a copy is also sent to the
// terminal as OSC 52, which most terminals put on the clipboard of the machine the player sits
// at. Reading is local only: where nothing can read the clipboard, getClipboardText answers ""
// and the layer says so once.

import (
	"bytes"
	"errors"
	"io"
	"os"
	osexec "os/exec"
	"runtime"
	"time"
)

type osClipboard struct {
	c *Client
}

func (c *Client) clipboard() *osClipboard {
	if c.clip == nil {
		c.clip = &osClipboard{c: c}
	}
	return c.clip
}

func overSSH() bool { return os.Getenv("SSH_TTY") != "" || os.Getenv("SSH_CONNECTION") != "" }

// clipTools are the programs that read and write the clipboard here, in order of preference.
func clipTools() (get, set [][]string) {
	switch runtime.GOOS {
	case "darwin":
		return [][]string{{"pbpaste"}}, [][]string{{"pbcopy"}}
	case "windows":
		return nil, nil // clipboard_windows.go
	}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		get = append(get, []string{"wl-paste", "--no-newline"})
		set = append(set, []string{"wl-copy"})
	}
	if os.Getenv("DISPLAY") != "" {
		get = append(get, []string{"xclip", "-selection", "clipboard", "-o"}, []string{"xsel", "--clipboard", "--output"})
		set = append(set, []string{"xclip", "-selection", "clipboard"}, []string{"xsel", "--clipboard", "--input"})
	}
	return get, set
}

func runClip(args []string, in []byte) ([]byte, error) {
	if _, err := osexec.LookPath(args[0]); err != nil {
		return nil, err
	}
	cmd := osexec.Command(args[0], args[1:]...)
	if in != nil {
		cmd.Stdin = bytes.NewReader(in)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return out.Bytes(), err
	case <-time.After(2 * time.Second):
		_ = cmd.Process.Kill()
		return nil, errors.New("clipboard tool did not answer")
	}
}

// ClipboardText implements mudlet.Clipboard.
func (o *osClipboard) ClipboardText() (string, bool) {
	if s, ok := winClipboardText(); ok {
		return s, true
	}
	if overSSH() {
		return "", false // the clipboard that matters is on the player's machine
	}
	get, _ := clipTools()
	for _, args := range get {
		if b, err := runClip(args, nil); err == nil {
			return string(b), true
		}
	}
	return "", false
}

// SetClipboardText implements mudlet.Clipboard.
func (o *osClipboard) SetClipboardText(s string) error {
	local := false
	if !overSSH() {
		if winSetClipboardText(s) == nil {
			local = true
		} else {
			_, set := clipTools()
			for _, args := range set {
				if _, err := runClip(args, []byte(s)); err == nil {
					local = true
					break
				}
			}
		}
	}
	if inTmux() && tmuxCopy(s) { // tmux's buffer and the attached terminal's clipboard (tmuxclip.go)
		return nil
	}
	if overSSH() || !local {
		if w, ok := o.c.cfg.Term.(io.Writer); ok && w != nil {
			seq, _ := osc52(s)
			_, _ = io.WriteString(w, seq)
			return nil
		}
	}
	if !local {
		return errors.New("no clipboard here")
	}
	return nil
}
