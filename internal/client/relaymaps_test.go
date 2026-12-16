// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu/internal/relay"
)

// A json map feeds the users source: the count appears without a restart, follows edits made to
// the file, and when the file goes away the last good rows stay and the state reads failing.
func TestRelayMapRefreshesOffTheEngine(t *testing.T) {
	c, _, _ := newTestClient(t)
	path := filepath.Join(t.TempDir(), "users.json")
	store := relay.NewUsers(path)
	if _, err := store.Create(relay.Player{Name: "alice", Enabled: true}, "pw1"); err != nil {
		t.Fatal(err)
	}
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/relaymap users json:" + path)
		c.afterTask()
	})
	eventually(t, "first refresh", func() bool { return v(c, "relay_users_count") == "1" })

	if _, err := store.Create(relay.Player{Name: "bob", Enabled: true}, "pw2"); err != nil {
		t.Fatal(err)
	}
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/relaymap -r users")
		c.afterTask()
	})
	eventually(t, "count follows the file", func() bool { return v(c, "relay_users_count") == "2" })

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/relaymap -r users")
		c.afterTask()
	})
	eventually(t, "failing after the file is gone", func() bool {
		_, _, state, _, lastErr := c.relayMaps.cache.Snapshot(timeNowForTest())
		return state == relay.StateFailing && lastErr != ""
	})
	rows, _, _, _, _ := c.relayMaps.cache.Snapshot(timeNowForTest())
	if len(rows) != 2 {
		t.Fatalf("failure dropped the last good rows: %d", len(rows))
	}
}

func timeNowForTest() time.Time { return time.Now() }

// The plan's example, end to end: a recipe file loaded by TF declares a map for a source with its
// own shape, and a lookup comes back as the relay's fields, -x expressions included.
func TestRelayShapeFromARecipeFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k-123" || r.URL.Query().Get("discord") != "42" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{"data":{"items":[{"member_id":"u-77","status":"trial","tier":"gold",
			"limits":{"sessions":3,"hold_minutes":15},"paid_until":1767225600}]}}`))
	}))
	defer srv.Close()
	recipe := filepath.Join(t.TempDir(), "recipe.tf")
	lines := `/set members_key=k-123
/set relay_map_allow=` + strings.TrimPrefix(srv.URL, "http://") + `
/relaymap -k members_key -c 60 accounts rest:GET ` + srv.URL + `/api/v2/members?discord=%{key} \
  -H 'Authorization: Bearer %{members_key}' \
  -r '{"data":{"items":[{"member_id":"%{sub}","status":"%{status}","tier":"%{tier}","limits":{"sessions":"%{max_sessions}","hold_minutes":"%{hold_min}"},"paid_until":"%{expires}"}]}}' \
  -x 'may_connect=$[status=~"active" | status=~"trial"] hold=$[hold_min*60] group=$[tier=~"gold" ? "vip" : "player"]'
`
	if err := os.WriteFile(recipe, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	c, scr, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/load " + recipe)
		c.afterTask()
	})
	var m *relay.RoleMap
	c.Do(func(*gtfparser.Interp) { m = c.relayMaps.roles.Get("accounts") })
	if m == nil {
		t.Fatalf("the recipe declared no accounts map; screen:\n%s", scr.Text())
	}
	rec, ans, err := m.Lookup(context.Background(), "42")
	if ans != relay.AnswerFound || err != nil {
		t.Fatalf("lookup: %v %v", ans, err)
	}
	if rec.Text("sub") != "u-77" || !rec.Bool("may_connect") || rec.Int("max_sessions") != 3 ||
		rec.Int("hold") != 900 || rec.Text("group") != "vip" || rec.Time("expires").Unix() != 1767225600 {
		t.Fatalf("record: %#v", rec)
	}
	if strings.Contains(m.Describe(), "k-123") {
		t.Fatal("the key is shown in the description")
	}
	if left := v(c, "_relaymap_status") + v(c, "_relaymap_hold"); left != "" {
		t.Fatalf("temporary variables were left behind: %q", left)
	}
}

func TestRelayShapeValuesAreNotCode(t *testing.T) {
	c, _, _ := newTestClient(t)
	out, err := c.relayEval(context.Background(), map[string]string{"status": `"; /set pwned=1`},
		[]relay.ComputedField{{Name: "may_connect", Expr: `status=~"active"`}})
	if err != nil || out["may_connect"] != "0" || v(c, "pwned") != "" {
		t.Fatalf("out=%v err=%v pwned=%q", out, err, v(c, "pwned"))
	}
}
