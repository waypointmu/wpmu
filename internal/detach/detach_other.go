// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build !(darwin || linux || freebsd)

package detach

import "time"

// Supported says whether this system can detach.
const Supported = false

// RunDir is "" where detaching is not supported.
func RunDir(data string) string { return "" }

// List finds no other instances where detaching is not supported.
func List(dir string, self int, wait time.Duration) []Info { return nil }
