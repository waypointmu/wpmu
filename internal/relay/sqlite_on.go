// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build wpmu_sqlite

package relay

import (
	"database/sql"

	_ "modernc.org/sqlite" // registers the "sqlite" driver (pure Go, no cgo)
)

// fetchSQLite opens the file read-only and runs the operator's query.
func fetchSQLite(path, query string) ([]Player, error) {
	db, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return runSQL(db, query)
}

const sqliteBuilt = true

func openSQLite(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}
