// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build !devbuild

package online

// Load is where Waypoint Online is. A released wpmu knows only the live service: nothing in the
// environment can send a sign-in elsewhere.
func Load() Config { return Production }
