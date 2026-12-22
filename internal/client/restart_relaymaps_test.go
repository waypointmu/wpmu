// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu/internal/relay"
)

// The role maps an operator declared with /relaymap are declared again by the new process, so a
// multi-user relay does not refuse every player with "no accounts map is declared" after /restart.
// The key is carried by its variable's name, never as a value in the relay-maps section.
func TestRestartCarriesRelayMaps(t *testing.T) {
	stateOnly(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k-123" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{"sub":"u-77","status":"active"}`))
	}))
	defer srv.Close()
	r := newSqRig(t)
	r.connect("w", "4000")
	users := filepath.Join(t.TempDir(), "users.json")
	if _, err := relay.NewUsers(users).Create(relay.Player{Name: "alice", Enabled: true}, "pw1"); err != nil {
		t.Fatal(err)
	}
	exec(r.a, "/set members_key=k-123", "/set relay_map_allow="+strings.TrimPrefix(srv.URL, "http://"),
		"/relaymap -k members_key accounts rest:GET "+srv.URL+"/m?id=%{key} -H 'Authorization: Bearer %{members_key}' -r '{\"sub\":\"%{sub}\",\"status\":\"%{status}\"}' -x 'may_connect=$[status=~\"active\"]'",
		"/relaymap users json:"+users)
	var before string
	r.a.Do(func(*gtfparser.Interp) {
		if m := r.a.relayMaps.roles.Get("accounts"); m != nil {
			before = m.Describe()
		}
	})
	if before == "" {
		t.Fatal("the accounts map was not declared")
	}
	if err := r.restart(false); err != nil {
		t.Fatal(err)
	}
	nc := r.cur()
	if nc == r.a {
		t.Fatal("no new client")
	}
	var m *relay.RoleMap
	var nusers int
	nc.Do(func(*gtfparser.Interp) {
		m = nc.relayMaps.roles.Get("accounts")
		nusers = len(nc.relayMaps.set.Maps())
	})
	if m == nil {
		t.Fatal("the accounts map was lost in the restart")
	}
	if nusers != 1 {
		t.Fatalf("%d user-source maps after the restart, want 1", nusers)
	}
	rec, ans, err := m.Lookup(context.Background(), "42")
	if ans != relay.AnswerFound || err != nil || rec.Text("sub") != "u-77" {
		t.Fatalf("lookup after the restart (the -k variable did not come through?): %v %v %v", ans, err, rec)
	}
	// what this section writes: declarations, with the key's name and no value
	b, _ := json.Marshal(relayMapsSection{Decls: nc.relayDecls})
	if strings.Contains(string(b), "k-123") || !strings.Contains(string(b), "members_key") {
		t.Fatalf("the section: %s", b)
	}
}

// /relaymap -c is not undone by a restart, and a redeclared role is carried once.
func TestRestartRelayMapsClearedAndRedeclared(t *testing.T) {
	stateOnly(t)
	r := newSqRig(t)
	r.connect("w", "4000")
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.json"), filepath.Join(dir, "b.json")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte(`[]`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	exec(r.a, "/relaymap accounts json:"+a, "/relaymap accounts json:"+b, "/relaymap policy json:"+a, "/relaymap -c", "/relaymap accounts json:"+b)
	if err := r.restart(false); err != nil {
		t.Fatal(err)
	}
	nc := r.cur()
	var got []string
	nc.Do(func(*gtfparser.Interp) {
		for _, m := range nc.relayMaps.roles.All() {
			got = append(got, m.Name())
		}
	})
	if len(got) != 1 || got[0] != "accounts" {
		t.Fatalf("maps after the restart: %v, want [accounts]", got)
	}
}

// With no maps declared the restart writes the section empty and the new process has none.
func TestRestartWithoutRelayMapsDeclaresNone(t *testing.T) {
	stateOnly(t)
	r := newSqRig(t)
	r.connect("w", "4000")
	if err := r.restart(false); err != nil {
		t.Fatal(err)
	}
	nc := r.cur()
	nc.Do(func(*gtfparser.Interp) {
		if n := len(nc.relayMaps.roles.All()) + len(nc.relayMaps.set.Maps()); n != 0 {
			t.Errorf("%d maps appeared from nowhere", n)
		}
	})
}
