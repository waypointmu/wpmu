// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build !wpmu_postgres

package relay

import (
	"strings"
	"testing"
)

// Without the postgres tag, a postgres map says so and names the tag.
func TestPostgresOffSaysSo(t *testing.T) {
	_, err := fetchPostgres("dsn", "select 1")
	if err == nil || !strings.Contains(err.Error(), "wpmu_postgres") {
		t.Fatalf("err = %v", err)
	}
}
