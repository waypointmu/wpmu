// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package squatter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/waypointmu/swp/auth"
)

// TestPairOfflineForARunningSquatter is `wpmu --pair` against a listening squatter: the endpoint
// record is published, a code made from another process's view of the folder pairs a device with
// the running squatter, and the record goes when the squatter stops.
func TestPairOfflineForARunningSquatter(t *testing.T) {
	r := newRig(t, func(c *Config) { c.PairRole = "operator" })
	ep, err := ReadEndpoint(r.cfg.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if !ep.Alive() || ep.Fingerprint != r.fp || ep.Addr != r.sq.Addr() || !strings.HasPrefix(ep.URL, "wss://localhost:") {
		t.Fatalf("endpoint %+v (fp %s, addr %s)", ep, r.fp, r.sq.Addr())
	}
	if st, _ := os.Stat(filepath.Join(r.cfg.Dir, EndpointFile)); st == nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("endpoint file mode %v", st)
	}
	info, running, err := PairOffline(r.cfg.Dir, "", 0)
	if err != nil || !running {
		t.Fatalf("pair: %v running=%v", err, running)
	}
	if info.Role != "operator" || info.Fingerprint != r.fp || info.URL != ep.URL || info.Code == "" {
		t.Fatalf("info %+v", info)
	}
	k, _ := auth.GenerateKey()
	c, err := r.dial(k, info.Code, "client")
	if err != nil {
		t.Fatalf("the code from --pair was refused: %v", err)
	}
	if c.Role() != "operator" {
		t.Fatalf("role %q", c.Role())
	}
	c.Close()
	if _, _, err := PairOffline(r.cfg.Dir, "root", 0); err == nil {
		t.Fatal("a bad role was accepted")
	}
	r.sq.Stop()
	if _, err := ReadEndpoint(r.cfg.Dir); !os.IsNotExist(err) {
		t.Fatalf("endpoint left behind: %v", err)
	}
}

// TestPairOfflineWithoutAnEngine makes a code for a folder no squatter is listening with: it says
// so and still shows the fingerprint the next start will use.
func TestPairOfflineWithoutAnEngine(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := PairOffline(filepath.Join(dir, "missing"), "", 0); err == nil {
		t.Fatal("a missing folder was accepted")
	}
	info, running, err := PairOffline(dir, "viewer", 0)
	if err != nil || running {
		t.Fatalf("pair: %v running=%v", err, running)
	}
	if info.Code == "" || info.URL != "" || info.Role != "viewer" {
		t.Fatalf("info %+v", info)
	}
	for _, l := range info.Lines() {
		if strings.HasPrefix(l, "Connect to:") {
			t.Fatalf("an address without an engine: %q", l)
		}
	}
	// a stale record (its process is gone) is not a running engine
	stale := Endpoint{PID: 999999, URL: "wss://x:1/tfsp"}
	_ = os.WriteFile(filepath.Join(dir, EndpointFile), []byte(`{"pid":999999,"url":"`+stale.URL+`"}`), 0o600)
	if _, running, _ := PairOffline(dir, "", 0); running {
		t.Fatal("a stale endpoint counted as running")
	}
}
