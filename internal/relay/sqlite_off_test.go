// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build !wpmu_sqlite

package relay

import (
	"strings"
	"testing"
)

// Without the sqlite tag, a sqlite map says so and names the tag.
func TestSQLiteOffSaysSo(t *testing.T) {
	_, err := fetchSQLite("x.db", "select 1")
	if err == nil || !strings.Contains(err.Error(), "wpmu_sqlite") {
		t.Fatalf("err = %v", err)
	}
}
