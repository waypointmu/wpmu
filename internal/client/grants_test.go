// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"os"
	"strings"
	"testing"

	"github.com/waypointmu/waypointmu/perm"
)

// A permission allowed "always" is written to grants.tf and holds in the next run; revoking it
// takes it out; a file that cannot be read is left as it is.
func TestGrantsPersist(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WPMU_HOME", home)
	p := perm.Principal{Kind: perm.WorldPkg, ID: "mapper", World: "My Game", Hash: "sha256:ab"}
	c := &Client{cfg: Config{HomeDir: home}}
	var pm *perm.Manager
	pm = perm.NewManager(perm.Options{Changed: func() { c.saveGrants(pm) }})
	if err := pm.Grant(p, perm.Notify, true); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(c.grantsFile())
	if err != nil || !strings.Contains(string(b), `"My Game"`) {
		t.Fatalf("%v %s", err, b)
	}
	next := perm.NewManager(perm.Options{})
	next.Load(c.loadGrants())
	if next.Check(p, perm.Notify) != perm.Allow {
		t.Fatal("not remembered")
	}
	if err := pm.Revoke(p, perm.Notify); err != nil {
		t.Fatal(err)
	}
	if got := c.loadGrants(); len(got) != 0 {
		t.Fatalf("still there: %+v", got)
	}
	if err := os.WriteFile(c.grantsFile(), []byte("nonsense\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	broken := &Client{cfg: Config{HomeDir: home}}
	broken.grantsBroken = true // as loadGrants sets it (its notice needs a running client)
	broken.saveGrants(pm)
	if b, _ := os.ReadFile(c.grantsFile()); string(b) != "nonsense\n" {
		t.Fatalf("written over: %s", b)
	}
}
