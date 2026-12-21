// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type modRig struct {
	*platformRig
	mu          sync.Mutex
	kicks, bans []string
	gone        bool
}

func newModRig(t *testing.T) *modRig {
	t.Helper()
	r := &modRig{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.gone || req.URL.Query().Get("name") != "r1" {
			http.Error(w, "down", 503)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"name": "r1", "kicks": r.kicks, "bans": r.bans})
	}))
	t.Cleanup(srv.Close)
	allow := strings.TrimPrefix(srv.URL, "http://")
	r.platformRig = newRig(t, func(c *Config) {
		c.ID = "r1"
		c.MapAllow = append(c.MapAllow, allow)
	})
	m, err := NewRoleMap(MapDecl{Name: "moderation", Kind: "rest", Method: "GET", Target: srv.URL + "/?name=%{key}", Allow: []string{allow}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.b.maps.Set(m)
	r.account("alice", "")
	r.account("bob", "")
	return r
}

func (r *modRig) say(kicks, bans []string) {
	r.mu.Lock()
	r.kicks, r.bans = append([]string{}, kicks...), append([]string{}, bans...)
	r.mu.Unlock()
	r.b.refreshModeration(context.Background())
}

func TestModerationKickOneSession(t *testing.T) {
	r := newModRig(t)
	tok := r.token("alice", nil)
	_, a := r.connect(site, tok, "laptop")
	// the list is not in the order the games were opened: ask after each connection, so the id is known to be a's
	first := r.listAtLeast(tok, 1)
	if len(first) != 1 {
		t.Fatalf("%v", first)
	}
	_, b := r.connect(site, tok, "phone")
	games := r.listAtLeast(tok, 2)
	if len(games) != 2 {
		t.Fatalf("%v", games)
	}
	kick := []string{"1|" + first[0].ID + "||too loud"}
	r.say(kick, nil)
	closedWith(t, a, StatusKicked, "You were disconnected by an administrator: too loud")
	echoes(t, b, "the other goes on\r\n")
	r.say(kick, nil) // done once
	echoes(t, b, "and on\r\n")
}

func TestModerationKickAllOfAnAccount(t *testing.T) {
	r := newModRig(t)
	tok := r.token("alice", nil)
	_, a := r.connect(site, tok, "laptop")
	_, b := r.connect(site, tok, "phone")
	_, other := r.connect(site, r.token("bob", nil), "bobs")
	r.say([]string{"2||alice|"}, nil)
	closedWith(t, a, StatusKicked, "You were disconnected by an administrator")
	closedWith(t, b, StatusKicked, "You were disconnected by an administrator")
	echoes(t, other, "bob is untouched\r\n")
	// a kick is not a ban, and it is not done again to what they open next
	code, again := r.connect(site, tok, "laptop")
	if code != 0 {
		t.Fatal(code)
	}
	r.say([]string{"2||alice|"}, nil)
	echoes(t, again, "back\r\n")
}

func TestModerationBanAccountAndUnban(t *testing.T) {
	r := newModRig(t)
	tok := r.token("alice", nil)
	_, a := r.connect(site, tok, "laptop")
	r.say(nil, []string{"account|alice|0|spam"})
	closedWith(t, a, StatusKicked, "You are banned from this service: spam")
	if code, _ := r.connect(site, tok, "laptop"); code != StatusKicked {
		t.Fatalf("a banned account: %v", code)
	}
	if code, _ := r.list(tok); code != StatusKicked {
		t.Fatalf("a banned account's list: %v", code)
	}
	if code, _ := r.connect(site, r.token("bob", nil), "bobs"); code != 0 {
		t.Fatalf("somebody else: %v", code)
	}
	r.say(nil, nil)
	if code, _ := r.connect(site, tok, "laptop"); code != 0 {
		t.Fatalf("after unban: %v", code)
	}
}

func TestModerationBanAddress(t *testing.T) {
	r := newModRig(t)
	code, g, _ := r.guest(site, "human", "guest")
	if code != 0 {
		t.Fatal(code)
	}
	_, a := r.connect(site, r.token("alice", nil), "laptop")
	r.say(nil, []string{"ip|127.0.0.0/8|0|"})
	closedWith(t, a, StatusKicked, "You are banned")
	closedWith(t, g, StatusKicked, "You are banned")
	if code, _ := r.connect(site, r.token("bob", nil), "bobs"); code != StatusKicked {
		t.Fatalf("an account from a banned address: %v", code)
	}
	if code, _, _ := r.guest(site, "human", "guest2"); code != StatusKicked {
		t.Fatalf("a guest from a banned address: %v", code)
	}
	r.say(nil, []string{"ip|127.0.0.1|1000|"}) // ran out long ago
	if code, _ := r.connect(site, r.token("bob", nil), "bobs"); code != 0 {
		t.Fatalf("after the ban ran out: %v", code)
	}
}

func TestModerationKeepsBansWhileTheMapIsAway(t *testing.T) {
	r := newModRig(t)
	r.say(nil, []string{"account|alice|0|"})
	r.mu.Lock()
	r.gone = true
	r.mu.Unlock()
	r.b.refreshModeration(context.Background())
	if code, _ := r.connect(site, r.token("alice", nil), "laptop"); code != StatusKicked {
		t.Fatalf("the ban was dropped: %v", code)
	}
}

func TestPublicAddressIsInTheEventLog(t *testing.T) {
	b := NewBridge(Config{PublicIP: "203.0.113.7"}, nil)
	var got []Event
	b.events = sinkFunc(func(e Event) error { got = append(got, e); return nil })
	for _, k := range []string{"connected", "disconnected", "resumed"} {
		b.record(Event{Kind: k})
	}
	if len(got) != 3 || got[0].Public != "203.0.113.7" || got[1].Public != "203.0.113.7" || got[2].Public != "" {
		t.Fatalf("%+v", got)
	}
	d := &eventDrain{b: b}
	raw, _ := json.Marshal(d.record(Event{Kind: "connected", Public: "203.0.113.7", Time: time.Now()}, nil))
	if !strings.Contains(string(raw), `"public_ip":"203.0.113.7"`) {
		t.Fatalf("%s", raw)
	}
}

type sinkFunc func(Event) error

func (f sinkFunc) Record(e Event) error { return f(e) }
