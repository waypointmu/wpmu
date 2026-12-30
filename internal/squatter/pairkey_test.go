// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package squatter

import (
	"context"
	"crypto/ed25519"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/swp/wire"
)

// pairKey registers key with the relay at url using code, as a client's first connection does.
func pairKey(url string, key ed25519.PrivateKey, code, name string) error {
	if !strings.Contains(strings.TrimPrefix(url, "wss://"), "/") {
		url += "/tfsp"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := wire.Pair(ctx, url, wire.PairOptions{Key: key, Code: code, DeviceName: name})
	return err
}
