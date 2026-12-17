// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build !unix

package relay

import "errors"

var startExe = ""

var execProgram = func(string, []string, []string) error { return errors.New("not supported here") }

// Handoff needs a system where a process can replace itself.
func (b *Bridge) Handoff(exe, command string) error {
	return errors.New("this relay cannot restart itself on this system")
}

func (b *Bridge) adoptHandoff() string { return "" }

func probeProgram(string) error {
	return errors.New("this relay cannot update itself on this system")
}
