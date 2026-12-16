// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build wpmu_postgres

package relay

import (
	"database/sql"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver
)

// fetchPostgres opens the connection string dsn (read from a TF variable at declaration) and runs
// the operator's query. The pool is kept small and closed after each fetch; a refresh is periodic,
// not per lookup.
func fetchPostgres(dsn, query string) ([]Player, error) {
	db, err := openPostgres(dsn)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return runSQL(db, query)
}

const postgresBuilt = true

func openPostgres(dsn string) (*sql.DB, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(2)
	return db, nil
}
