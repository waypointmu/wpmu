// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const restKey = "sb_secret_key_123"

func restServer(t *testing.T, check func(r *http.Request)) *httptest.Server {
	t.Helper()
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if check != nil {
			check(r)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"name":"alice","group":"members","enabled":true,"hold":60,"expires":null},` +
			`{"name":"bob","group":"guests","enabled":false,"hold":0,"expires":"2030-01-02T03:04:05Z"}]`))
	}))
}

// The REST map reads the table with the key in headers, parses the standard columns, and sorts.
func TestRESTMapFetch(t *testing.T) {
	var gotKey, gotBearer, gotSelect string
	srv := restServer(t, func(r *http.Request) {
		gotKey = r.Header.Get("apikey")
		gotBearer = r.Header.Get("Authorization")
		gotSelect = r.URL.Query().Get("select")
	})
	defer srv.Close()
	old := restClient
	restClient = srv.Client()
	defer func() { restClient = old }()

	m, err := DeclareMap("rest:"+srv.URL+"/rest/v1/users", "", DeclOpts{Key: restKey})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := m.Fetch()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Name != "alice" || rows[0].HoldTime != 60 || rows[1].Enabled {
		t.Fatalf("rows: %+v", rows)
	}
	if rows[1].Expires == nil {
		t.Fatal("expires not read")
	}
	if gotKey != restKey || gotBearer != "Bearer "+restKey {
		t.Fatalf("key not sent in headers: %q %q", gotKey, gotBearer)
	}
	if gotSelect != "name,group,enabled,hold,expires" {
		t.Fatalf("select = %q", gotSelect)
	}
	// The spec, which is shown to operators and logged, never carries the key.
	if strings.Contains(m.Spec, restKey) {
		t.Fatal("the key is in the spec")
	}
}

// A failure message never contains the key.
func TestRESTErrorsHideTheKey(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer srv.Close()
	old := restClient
	restClient = srv.Client()
	defer func() { restClient = old }()
	m, _ := DeclareMap("rest:"+srv.URL+"/rest/v1/users", "", DeclOpts{Key: restKey})
	_, err := m.Fetch()
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), restKey) {
		t.Fatal("the key leaked into an error")
	}
}

// Only https is accepted, and a loopback or private host is refused by the dial guard.
func TestRESTRefusesPlainAndPrivateHosts(t *testing.T) {
	if _, err := DeclareMap("rest:http://example.org/rest/v1/users", "", DeclOpts{}); err == nil {
		t.Fatal("plain http accepted")
	}
	if _, err := fetchREST("https://127.0.0.1:9/rest/v1/users", ""); err == nil {
		t.Fatal("loopback reached through the rest map")
	}
	if _, err := fetchREST("https://10.0.0.5/rest/v1/users", ""); err == nil {
		t.Fatal("private host reached through the rest map")
	}
}

// A SQL map must be given a SELECT, and the operator is told so when declaring it.
func TestSQLDeclareNeedsASelect(t *testing.T) {
	if _, err := DeclareMap("sqlite:/tmp/x.db", "", DeclOpts{Key: "/tmp/x.db"}); err == nil {
		t.Fatal("sqlite without a query accepted")
	}
	if _, err := DeclareMap("postgres:VAR", "", DeclOpts{Key: "dsn", Query: "delete from users"}); err == nil {
		t.Fatal("a non-SELECT query accepted")
	}
	if _, err := DeclareMap("postgres:VAR", "", DeclOpts{Key: "dsn", Query: "select name, \"group\", enabled, hold, expires from users"}); err != nil {
		t.Fatalf("a valid declaration refused: %v", err)
	}
}
