// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"slices"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
)

// A /package settings line that sets a value is kept out of the input history when it may set a
// secret (here the package is unknown, so the schema cannot say: kept out to be safe); a read,
// a reset and other commands are recorded as usual.
func TestSecretSettingLineNotInHistory(t *testing.T) {
	c, _, _ := newTestClient(t)
	var hist []string
	c.Do(func(*gtfparser.Interp) {
		for _, l := range []string{"/package settings nosuch token hunter2", "/pkg -g settings nosuch token=hunter2",
			"/package settings nosuch", "/package settings nosuch reset", "/echo hi"} {
			c.onKeys(l + "\r")
		}
		hist = c.in.InputHistory()
	})
	for _, h := range hist {
		if slices.Contains([]string{"/package settings nosuch token hunter2", "/pkg -g settings nosuch token=hunter2"}, h) {
			t.Fatalf("a secret line is in the history: %q", hist)
		}
	}
	for _, want := range []string{"/package settings nosuch", "/package settings nosuch reset", "/echo hi"} {
		if !slices.Contains(hist, want) {
			t.Fatalf("%q missing from the history %q", want, hist)
		}
	}
}

func TestSecretInputLineParsing(t *testing.T) {
	c, _, _ := newTestClient(t)
	c.Do(func(*gtfparser.Interp) {
		for line, want := range map[string]bool{
			"/package settings p k v":      true,
			"/package -w w settings p k=v": true,
			"/package settings p k":        false,
			"/package install p":           false,
			"say /package settings p k v":  false,
		} {
			if got := c.secretInputLine(line); got != want {
				t.Errorf("%q: %v, want %v", line, got, want)
			}
		}
	})
}
