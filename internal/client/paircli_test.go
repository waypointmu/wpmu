// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"bytes"
	"strings"
	"testing"
)

func TestPairMain(t *testing.T) {
	dir := t.TempDir()
	var out, errw bytes.Buffer
	if n := PairMain([]string{"operator", "--dir", dir}, &out, &errw); n != 0 {
		t.Fatalf("exit %d: %s", n, errw.String())
	}
	s := out.String()
	if !strings.Contains(s, "Pairing code:") || !strings.Contains(s, "(role: operator)") || !strings.Contains(s, "No wpmu is listening") {
		t.Fatalf("output %q", s)
	}
	out.Reset()
	if n := PairMain([]string{"--bogus"}, &out, &errw); n != 2 {
		t.Fatalf("bad option exit %d", n)
	}
	if n := PairMain([]string{"--help"}, &out, &errw); n != 0 || !strings.Contains(out.String(), "usage: wpmu --pair") {
		t.Fatalf("help %d %q", n, out.String())
	}
}
