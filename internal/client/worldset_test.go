// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
)

func TestWorldsetSetListRemoveAndReload(t *testing.T) {
	c, scr, _ := newTestClient(t)
	var limits, other time.Duration
	var mem int64
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/worldset Nexus script_memory=128M script_deadline=2s notes="red alert"`)
		in.Exec(`/worldset Nexus script_memory=lots`)
		in.Exec(`/worldset Nexus`)
		l := c.WorldScriptLimits("nexus")
		limits, mem = time.Duration(l.Deadline), int64(l.Memory)
		other = time.Duration(c.WorldScriptLimits("moo").Deadline)
	})
	waitScreen(t, c, scr, `/worldset Nexus notes="red alert" script_deadline=2s script_memory=128M`)
	waitScreen(t, c, scr, "% /worldset: script_memory")
	if limits != 2*time.Second || mem != 128<<20 || other != time.Second {
		t.Fatalf("limits %v %d, other world %v", limits, mem, other)
	}
	text, err := os.ReadFile(c.worldsetsPath())
	if err != nil || !strings.Contains(string(text), `/worldset Nexus notes="red alert" script_deadline=2s script_memory=128M`) {
		t.Fatalf("file %q %v", text, err)
	}
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/worldset -r Nexus notes`)
		in.Exec(`/worldset -r Nexus notes`)
	})
	waitScreen(t, c, scr, "% /worldset: Nexus has no notes.")
	// A new client reads the file back through TF's loader without rewriting it line by line.
	c2, scr2, _ := newTestClient(t)
	os.MkdirAll(dataDir(c2.cfg.HomeDir), 0o700)
	text, _ = os.ReadFile(c.worldsetsPath())
	os.WriteFile(c2.worldsetsPath(), text, 0o600)
	c2.Do(func(in *gtfparser.Interp) {
		c2.loadWorldsets()
		in.Exec(`/worldset`)
	})
	waitScreen(t, c2, scr2, `/worldset Nexus script_deadline=2s script_memory=128M`)
}
