// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build !windows

package client

import "errors"

func winClipboardText() (string, bool) { return "", false }

func winSetClipboardText(string) error { return errors.New("not windows") }
