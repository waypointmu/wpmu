// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build wpmu_sqlite

package relay

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

// The SQLite map reads an operator's SELECT from a real file, read-only, and maps the columns.
func TestSQLiteMapFetch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "relay.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`create table users (name text, grp text, enabled integer, hold integer, expires text)`,
		`insert into users values ('carol', 'members', 1, 120, null)`,
		`insert into users values ('dave', 'guests', 0, 0, '2031-05-06T07:08:09Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	query := `select name, grp as "group", enabled, hold, expires from users`
	m, err := DeclareMap("sqlite:"+path, "", DeclOpts{Key: path, Query: query})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := m.Fetch()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Name != "carol" || rows[0].HoldTime != 120 || !rows[0].Enabled {
		t.Fatalf("rows: %+v", rows)
	}
	if rows[1].Enabled || rows[1].Expires == nil || rows[1].Group != "guests" {
		t.Fatalf("second row: %+v", rows[1])
	}
}

// A query without the standard columns is refused with the missing name.
func TestSQLiteQueryNeedsTheColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "relay.db")
	db, _ := sql.Open("sqlite", path)
	db.Exec(`create table users (name text)`)
	db.Exec(`insert into users values ('x')`)
	db.Close()
	m, _ := DeclareMap("sqlite:"+path, "", DeclOpts{Key: path, Query: "select name from users"})
	if _, err := m.Fetch(); err == nil || !strings.Contains(err.Error(), "group") {
		t.Fatalf("err = %v", err)
	}
}

// A SQL role map binds the key as $1 and takes field names from the SELECT's AS.
func TestSQLiteRoleMapLookup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.db")
	db, _ := sql.Open("sqlite", path)
	for _, q := range []string{`create table members (id text, status text, n integer)`, `insert into members values ('u-1','active',4)`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	m, err := NewRoleMap(MapDecl{Name: "accounts", Kind: "sqlite", Target: path,
		Query: `select id as sub, status = 'active' as may_connect, n as max_sessions from members where id = $1`}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec, ans, err := m.Lookup(context.Background(), "u-1")
	if ans != AnswerFound || !rec.Bool("may_connect") || rec.Int("max_sessions") != 4 {
		t.Fatalf("%v %v %#v", ans, err, rec)
	}
	if _, ans, _ := m.Lookup(context.Background(), "u-1' or '1'='1"); ans != AnswerNotFound {
		t.Fatalf("the key was not bound as a parameter: %v", ans)
	}
}
