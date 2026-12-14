// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAdminAuthAndHealth(t *testing.T) {
	dir := t.TempDir()
	hash, err := HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}
	auth := filepath.Join(dir, "auth.json")
	if err := os.WriteFile(auth, []byte(`{"users":[{"name":"ops","role":"admin","passwordHash":"`+hash+`"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.AuthFile = auth

	a := NewAdmin(cfg, nil)
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()

	get := func(user, pass string) *http.Response {
		req, _ := http.NewRequest("GET", srv.URL+cfg.AdminPath+"/health", nil)
		req.SetBasicAuth(user, pass)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	if resp := get("ops", "secret"); resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("good creds: status %d body %s", resp.StatusCode, body)
	}
	if resp := get("ops", "wrong"); resp.StatusCode != http.StatusUnauthorized {
		resp.Body.Close()
		t.Fatalf("bad password: status %d", resp.StatusCode)
	}
	if resp := get("nobody", "secret"); resp.StatusCode != http.StatusUnauthorized {
		resp.Body.Close()
		t.Fatalf("bad user: status %d", resp.StatusCode)
	}
}

func TestAdminNoUsers(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	a := NewAdmin(cfg, nil)
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL + cfg.AdminPath)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("no users: status %d", resp.StatusCode)
	}
}
