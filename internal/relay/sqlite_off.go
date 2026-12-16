// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build !wpmu_sqlite

package relay

import (
	"database/sql"
	"errors"
)

var errSQLiteOff = errors.New("sqlite maps are not in this build (rebuild with -tags wpmu_sqlite)")

func fetchSQLite(path, query string) ([]Player, error) { return nil, errSQLiteOff }

const sqliteBuilt = false

func openSQLite(string) (*sql.DB, error) { return nil, errSQLiteOff }
