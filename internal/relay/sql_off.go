// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build !wpmu_postgres

package relay

import (
	"database/sql"
	"errors"
)

var errPostgresOff = errors.New("postgres maps are not in this build (rebuild with -tags wpmu_postgres)")

func fetchPostgres(dsn, query string) ([]Player, error) { return nil, errPostgresOff }

const postgresBuilt = false

func openPostgres(string) (*sql.DB, error) { return nil, errPostgresOff }
