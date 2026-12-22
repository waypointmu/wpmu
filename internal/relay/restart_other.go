// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build !unix

package relay

import (
	"errors"
	"os"
)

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

// HandoffItem is one game session as a restart sees it.
type HandoffItem struct{ Name, Kind, Reason string }

func (b *Bridge) HandoffPlan() (carried, ends []HandoffItem) { return nil, nil }

func (b *Bridge) HandoffSave(command string, add func(name string, fd int) int) ([]byte, func(), error) {
	return nil, nil, errors.New("this relay cannot restart itself on this system")
}

func CheckHandoffData([]byte) error { return errors.New("not supported here") }

func (b *Bridge) HandoffAdopt([]byte, func(int) (*os.File, error)) (int, error) {
	return 0, errors.New("not supported here")
}
