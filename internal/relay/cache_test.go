// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"errors"
	"testing"
	"time"
)

func TestCacheVersionMovesOnlyOnChange(t *testing.T) {
	c := NewCache(time.Minute)
	t0 := time.Unix(1000, 0)
	rows := []Player{{Name: "a", Enabled: true}}
	if !c.Set(rows, t0) {
		t.Fatal("first set not a change")
	}
	_, v1, _, _, _ := c.Snapshot(t0)
	if c.Set(rows, t0.Add(time.Second)) {
		t.Fatal("same rows reported as a change")
	}
	_, v2, _, _, _ := c.Snapshot(t0)
	if v1 != v2 {
		t.Fatalf("version moved on a no-op refresh: %d -> %d", v1, v2)
	}
	c.Set([]Player{{Name: "a", Enabled: false}}, t0)
	if _, v3, _, _, _ := c.Snapshot(t0); v3 == v2 {
		t.Fatal("version did not move on a change")
	}
}

func TestCacheFailureKeepsLastGoodRows(t *testing.T) {
	c := NewCache(time.Minute)
	t0 := time.Unix(1000, 0)
	c.Set([]Player{{Name: "a"}}, t0)
	c.Fail(errors.New("backend timed out"))
	rows, _, state, _, lastErr := c.Snapshot(t0)
	if state != StateFailing || lastErr != "backend timed out" {
		t.Fatalf("state %v err %q", state, lastErr)
	}
	if len(rows) != 1 || rows[0].Name != "a" {
		t.Fatalf("failure dropped the last good rows: %+v", rows)
	}
	// A later success clears the failure.
	c.Set([]Player{{Name: "a"}}, t0.Add(time.Second))
	if _, _, state, _, lastErr := c.Snapshot(t0.Add(time.Second)); state != StateFresh || lastErr != "" {
		t.Fatalf("after success: %v %q", state, lastErr)
	}
}

func TestCacheStaleAfterMaxAge(t *testing.T) {
	c := NewCache(time.Minute)
	t0 := time.Unix(1000, 0)
	c.Set([]Player{{Name: "a"}}, t0)
	if _, _, state, age, _ := c.Snapshot(t0.Add(30 * time.Second)); state != StateFresh || age != 30*time.Second {
		t.Fatalf("30s: %v %v", state, age)
	}
	if _, _, state, _, _ := c.Snapshot(t0.Add(2 * time.Minute)); state != StateStale {
		t.Fatalf("2m: %v", state)
	}
	// Never loaded: stale, not fresh.
	if _, _, state, _, _ := NewCache(time.Minute).Snapshot(t0); state != StateStale {
		t.Fatalf("empty: %v", state)
	}
}
