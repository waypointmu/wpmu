// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"bytes"
	"testing"
)

func TestNegotiationReplaysStandingOffers(t *testing.T) {
	var n negotiation
	stream := []byte{'h', 'i', iac, will, 201, iac, do, 31, iac, will, 1, iac, iac, // text with a literal 255
		iac, sb, 201, 'a', iac, iac, iac, will, 'x', iac, se, // inside a subnegotiation: not an offer
		iac, wont, 1, iac, do, 24, iac, dont, 24}
	for _, b := range stream { // split at every byte
		n.feed([]byte{b})
	}
	want := []byte{iac, do, 31, iac, will, 201}
	// the escaped IAC inside the subnegotiation must not have ended or confused it
	if got := n.replay(); !bytes.Equal(got, want) {
		t.Fatalf("replay = %v, want %v", got, want)
	}
}
