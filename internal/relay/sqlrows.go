// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"
)

// sqlTimeout bounds one SQL fetch.
const sqlTimeout = 5 * time.Second

// sqlMaxRows caps a result; more is an error, never a truncated list.
const sqlMaxRows = 10000

// runSQL runs the operator's SELECT on db and maps its columns to a source. The columns, by name
// and in any order, are name, group, enabled, hold and expires (expires may be NULL). Only the
// operator writes the query, and it is run as given: the relay never builds SQL from input.
func runSQL(db *sql.DB, query string) ([]Player, error) {
	ctx, cancel := context.WithTimeout(context.Background(), sqlTimeout)
	defer cancel()
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("sql: %w", err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("sql: %w", err)
	}
	idx := map[string]int{}
	for i, c := range cols {
		idx[c] = i
	}
	for _, need := range []string{"name", "group", "enabled", "hold", "expires"} {
		if _, ok := idx[need]; !ok {
			return nil, fmt.Errorf("sql: the query has no %q column (it must give name, group, enabled, hold, expires)", need)
		}
	}
	var out []Player
	for rows.Next() {
		if len(out) >= sqlMaxRows {
			return nil, fmt.Errorf("sql: more than %d rows", sqlMaxRows)
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, fmt.Errorf("sql: %w", err)
		}
		p, err := playerFromSQL(vals, idx)
		if err != nil {
			return nil, err
		}
		if p.Name != "" {
			out = append(out, p)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sql: %w", err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// playerFromSQL converts one scanned row. Drivers return text, integers, booleans and times in
// different shapes, so each column is converted from what it is.
func playerFromSQL(vals []any, idx map[string]int) (Player, error) {
	var p Player
	p.Name = sqlText(vals[idx["name"]])
	p.Group = sqlText(vals[idx["group"]])
	switch v := vals[idx["enabled"]].(type) {
	case bool:
		p.Enabled = v
	case int64:
		p.Enabled = v != 0
	case string:
		p.Enabled = v == "1" || v == "true" || v == "t"
	case []byte:
		p.Enabled = string(v) == "1" || string(v) == "true" || string(v) == "t"
	default:
		return Player{}, fmt.Errorf("sql: enabled has type %T", v)
	}
	switch v := vals[idx["hold"]].(type) {
	case int64:
		p.HoldTime = int(v)
	case nil:
	default:
		n, err := parseIntText(sqlText(v))
		if err != nil {
			return Player{}, fmt.Errorf("sql: hold: %w", err)
		}
		p.HoldTime = n
	}
	switch v := vals[idx["expires"]].(type) {
	case nil:
	case time.Time:
		t := v
		p.Expires = &t
	case string:
		if v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return Player{}, fmt.Errorf("sql: expires: %w", err)
			}
			p.Expires = &t
		}
	default:
		return Player{}, fmt.Errorf("sql: expires has type %T", v)
	}
	return p, nil
}

func sqlText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case []byte:
		return string(t)
	default:
		return fmt.Sprint(t)
	}
}

func parseIntText(s string) (int, error) {
	n := 0
	neg := false
	for i, r := range s {
		if i == 0 && r == '-' {
			neg = true
			continue
		}
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%q is not a whole number", s)
		}
		n = n*10 + int(r-'0')
	}
	if neg {
		n = -n
	}
	return n, nil
}

func sqlKindBuilt(kind string) bool {
	return (kind == "postgres" && postgresBuilt) || (kind == "sqlite" && sqliteBuilt)
}

func openSQL(kind, dsn string) (*sql.DB, error) {
	if kind == "postgres" {
		return openPostgres(dsn)
	}
	return openSQLite(dsn)
}
