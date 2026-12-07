// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import "os"

// The tests load libraries from testdata/libs, as a developer does.
func init() { os.Setenv("WPMU_DEVELOPER", "1") }
