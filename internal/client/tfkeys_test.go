// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
)

// With tf-lib loaded, Shift-Tab and F2 to F6 print no "no such command or macro" error.
func TestKeyDefaultsKeepTFQuiet(t *testing.T) {
	c, scr, _ := newTestClientCfg(t, Config{LibDir: "../../testdata/libs/tf-lib"})
	for _, k := range []string{"\x1b[Z", "\x1bOQ", "\x1bOR", "\x1bOS", "\x1b[15~", "\x1b[17~"} {
		c.Do(func(*gtfparser.Interp) { c.onKeys(k) })
	}
	c.Flush()
	if text := scr.Text(); strings.Contains(text, "key_") || strings.Contains(text, "no such command or macro") {
		t.Fatalf("a key printed an error:\n%s", text)
	}
}
