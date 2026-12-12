// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !unix

package client

import "errors"

// rootOwned: there is no root to elevate to here (Windows asks through its own installer).
func rootOwned(string) error { return errors.New("elevation is not available on this system") }
