// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build !(darwin || linux || freebsd)

package detach

// Supported says whether this system can detach.
const Supported = false
