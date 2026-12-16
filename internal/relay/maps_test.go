// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMapDeclareAndLookup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "users.json")
	u := NewUsers(path)
	if _, err := u.Create(Player{Name: "alice", Group: "members", Enabled: true}, "pw1"); err != nil {
		t.Fatal(err)
	}
	m, err := DeclareMap("json:"+path, dir, DeclOpts{})
	if err != nil {
		t.Fatal(err)
	}
	set := NewMapSet("users")
	set.Add(m)

	if p, ans, from := set.Lookup("alice"); ans != AnswerFound || p.Name != "alice" || from != "json:"+path {
		t.Fatalf("alice: %+v %v %q", p, ans, from)
	}
	if _, ans, _ := set.Lookup("nobody"); ans != AnswerNotFound {
		t.Fatalf("nobody: %v", ans)
	}
	// A map with no store answers temporary failure, never not-found.
	bad := NewMapSet("users")
	bad.Add(Map{Spec: "json:gone"})
	if _, ans, _ := bad.Lookup("alice"); ans != AnswerTempFail {
		t.Fatalf("missing store: %v", ans)
	}
}

func TestMapDeclareRejects(t *testing.T) {
	for _, spec := range []string{"notatable", "json:", "http:https://x.example/relay", "ldap:whatever"} {
		if _, err := DeclareMap(spec, t.TempDir(), DeclOpts{}); err == nil {
			t.Fatalf("%q accepted", spec)
		}
	}
}

func TestMapRowsAndColumnsHideSecrets(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "users.json")
	u := NewUsers(path)
	if _, err := u.Create(Player{Name: "bob", Group: "g", Enabled: true, HoldTime: 60}, "secret"); err != nil {
		t.Fatal(err)
	}
	m, err := DeclareMap("json:"+path, dir, DeclOpts{})
	if err != nil {
		t.Fatal(err)
	}
	set := NewMapSet("users")
	set.Add(m)
	rows := set.Rows()
	if len(rows) != 1 {
		t.Fatalf("rows: %d", len(rows))
	}
	for _, col := range Columns {
		v, ok := Field(rows[0], col, time.Now())
		if !ok {
			t.Fatalf("column %s unknown", col)
		}
		if strings.Contains(v, "secret") || strings.HasPrefix(v, "$2") {
			t.Fatalf("column %s leaks: %q", col, v)
		}
	}
	if _, ok := Field(rows[0], "passwordHash", time.Now()); ok {
		t.Fatal("a secret column is exposed")
	}
	if v, _ := Field(rows[0], "hold", time.Now()); v != "60" {
		t.Fatalf("hold = %q", v)
	}
}

func TestMapFetchReadsFileAfresh(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "users.json")
	u := NewUsers(path)
	if _, err := u.Create(Player{Name: "a", Enabled: true}, "pw"); err != nil {
		t.Fatal(err)
	}
	m, err := DeclareMap("json:"+path, dir, DeclOpts{})
	if err != nil {
		t.Fatal(err)
	}
	// Another writer changes the file; Fetch sees it without a restart.
	if _, err := u.Create(Player{Name: "b", Enabled: true}, "pw"); err != nil {
		t.Fatal(err)
	}
	rows, err := m.Fetch()
	if err != nil || len(rows) != 2 || rows[1].Name != "b" {
		t.Fatalf("fetch: %v %+v", err, rows)
	}
}

// A deleted file is a failure, never an empty store.
func TestMapFetchMissingFileIsAFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gone.json")
	m := Map{Spec: "json:" + path, Kind: "json", Path: path}
	if _, err := m.Fetch(); err == nil {
		t.Fatal("a missing file read as success")
	}
}
