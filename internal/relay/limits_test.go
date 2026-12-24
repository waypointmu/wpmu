// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// limitsRig is a platformRig with a fake limits map whose answer the test changes.
type limitsRig struct {
	*platformRig
	lmu    sync.Mutex
	answer map[string]any
	lDown  bool
}

func openLimits() map[string]any {
	a := map[string]any{"name": "r1", "configured": true, "guests": true, "user_access": "everyone", "user_groups": []string{}, "blocked": []string{}}
	for _, k := range []string{"guest_", "user_"} {
		a[k+"players"], a[k+"games"], a[k+"sessions"], a[k+"per_ip"], a[k+"idle"], a[k+"hold"] = 0, "any", 0, 0, 0, -1
	}
	a["guest_idle"] = 3600
	return a
}

func newLimitsRig(t *testing.T, answer map[string]any) *limitsRig {
	t.Helper()
	r := &limitsRig{answer: answer}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.lmu.Lock()
		defer r.lmu.Unlock()
		if r.lDown || req.URL.Query().Get("name") != "r1" {
			http.Error(w, "down", 503)
			return
		}
		json.NewEncoder(w).Encode(r.answer)
	}))
	t.Cleanup(srv.Close)
	r.platformRig = newRig(t, func(c *Config) {
		c.ID = "r1"
		c.MapAllow = append(c.MapAllow, strings.TrimPrefix(srv.URL, "http://"))
	})
	m, err := NewRoleMap(MapDecl{Name: "limits", Kind: "rest", Method: "GET", Target: srv.URL + "/?name=%{key}", Allow: []string{strings.TrimPrefix(srv.URL, "http://")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.b.maps.Set(m)
	r.account("alice", `,"group":"members"`)
	r.account("bob", `,"group":"members"`)
	return r
}

// set changes the answer and has the relay notice, as its timer would.
func (r *limitsRig) set(changes map[string]any) {
	r.lmu.Lock()
	for k, v := range changes {
		r.answer[k] = v
	}
	r.lmu.Unlock()
	r.poll()
}

func (r *limitsRig) poll() {
	r.b.refreshLimits(context.Background())
	r.b.enforceLimits()
}

func (r *limitsRig) user(sub, device string) (websocket.StatusCode, *websocket.Conn) {
	return r.connect(site, r.token(sub, nil), device)
}

func closedWith(t *testing.T, c *websocket.Conn, code websocket.StatusCode, say string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		_, _, err := c.Read(ctx)
		if err == nil {
			continue
		}
		if websocket.CloseStatus(err) != code || !strings.Contains(err.Error(), say) {
			t.Fatalf("closed with %v, want %d %q", err, code, say)
		}
		return
	}
}

func (r *limitsRig) only(t *testing.T) *bridgeSession {
	t.Helper()
	r.b.mu.Lock()
	defer r.b.mu.Unlock()
	if len(r.b.sessions) != 1 {
		t.Fatalf("%d sessions", len(r.b.sessions))
	}
	for _, s := range r.b.sessions {
		return s
	}
	return nil
}

func TestLimitsNoMapChangesNothing(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	if code, _ := rig.connect(site, rig.token("alice", nil), "d1"); code != 0 {
		t.Fatalf("refused with %d", code)
	}
}

func TestLimitsUnconfiguredRelayServesNobody(t *testing.T) {
	r := newLimitsRig(t, map[string]any{"name": "r1", "configured": false})
	if code, _ := r.user("alice", "d1"); code != StatusNotAllowed {
		t.Fatalf("signed in: %d", code)
	}
	if code, _, _ := r.guest(site, "human", "d2"); code != StatusNotAllowed {
		t.Fatalf("guest: %d", code)
	}
	if code, _, _ := r.pass(); code != StatusNotAllowed {
		t.Fatalf("guest pass: %d", code)
	}
	r.set(openLimits())
	if code, c := r.user("alice", "d1"); code != 0 {
		t.Fatalf("after setup: %d", code)
	} else {
		echoes(t, c, "hi")
		r.set(map[string]any{"configured": false})
		closedWith(t, c, StatusNotAllowed, "not been set up")
	}
}

func (r *limitsRig) pass() (websocket.StatusCode, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(r.relay.URL, "http")+"/telnet?pass=1", &websocket.DialOptions{Subprotocols: []string{"telnet"}, HTTPHeader: http.Header{"Origin": {site}}})
	if err != nil {
		return 0, "", err
	}
	defer c.CloseNow()
	if err := c.Write(ctx, websocket.MessageText, []byte(`{"type":"auth","guest":true,"captcha":"human"}`)); err != nil {
		return 0, "", err
	}
	_, p, err := c.Read(ctx)
	if err != nil {
		return websocket.CloseStatus(err), "", nil
	}
	return 0, string(p), nil
}

func TestLimitsBackendDown(t *testing.T) {
	r := newLimitsRig(t, openLimits())
	r.lDown = true
	if code, _ := r.user("alice", "d1"); code != websocket.StatusTryAgainLater {
		t.Fatalf("before any answer: %d", code)
	}
	r.lDown = false
	code, c := r.user("alice", "d1")
	if code != 0 {
		t.Fatalf("with an answer: %d", code)
	}
	r.lmu.Lock()
	r.lDown = true
	r.lmu.Unlock()
	r.poll()
	echoes(t, c, "still here")
	if code, _ := r.user("bob", "d2"); code != 0 {
		t.Fatalf("last known settings not kept: %d", code)
	}
}

func TestLimitsIncompleteAnswerIsNotUsed(t *testing.T) {
	r := newLimitsRig(t, map[string]any{"name": "r1", "configured": true, "guests": true})
	if code, _ := r.user("alice", "d1"); code != websocket.StatusTryAgainLater {
		t.Fatalf("%d", code)
	}
}

func TestLimitsGuestsOff(t *testing.T) {
	r := newLimitsRig(t, openLimits())
	code, c, _ := r.guest(site, "human", "g1")
	if code != 0 {
		t.Fatalf("guest: %d", code)
	}
	ucode, uc := r.user("alice", "d1")
	if ucode != 0 {
		t.Fatal(ucode)
	}
	r.set(map[string]any{"guests": false})
	closedWith(t, c, StatusNotAllowed, "does not take guests")
	echoes(t, uc, "members stay")
	if code, _, _ := r.guest(site, "human", "g2"); code != StatusNotAllowed {
		t.Fatalf("new guest: %d", code)
	}
}

func TestLimitsSelectedGroups(t *testing.T) {
	r := newLimitsRig(t, openLimits())
	r.account("vera", `,"group":"staff"`)
	_, c := r.user("alice", "d1")
	_, vc := r.user("vera", "d2")
	r.set(map[string]any{"user_access": "groups", "user_groups": []string{"staff"}})
	closedWith(t, c, StatusNotAllowed, "not open to your account")
	echoes(t, vc, "staff stay")
	if code, _ := r.user("bob", "d3"); code != StatusNotAllowed {
		t.Fatalf("bob: %d", code)
	}
}

func TestLimitsPlayersPerKind(t *testing.T) {
	a := openLimits()
	a["user_players"], a["guest_players"] = 1, 1
	r := newLimitsRig(t, a)
	if code, c := r.user("alice", "d1"); code != 0 {
		t.Fatal(code)
	} else {
		echoes(t, c, "in")
	}
	_, c := r.user("bob", "d2")
	closedWith(t, c, websocket.StatusTryAgainLater, "all the players it takes")
	if code, c := r.user("alice", "d3"); code != 0 {
		t.Fatal(code)
	} else {
		echoes(t, c, "a second game for someone already here")
	}
	code, gc, _ := r.guest(site, "human", "g1")
	if code != 0 {
		t.Fatalf("guests are counted apart: %d", code)
	}
	echoes(t, gc, "guest in")
	_, gc2, _ := r.guest(site, "human", "g2")
	closedWith(t, gc2, websocket.StatusTryAgainLater, "all the guests it takes")
	if g, u := r.b.playerCounts(); g != 1 || u != 1 {
		t.Fatalf("counts: %d guests, %d users", g, u)
	}
}

func TestLimitsGamesPerPersonStricterWins(t *testing.T) {
	for _, tc := range []struct {
		name           string
		relay, account int
	}{{"the relay's", 1, 3}, {"the account's", 3, 1}} {
		a := openLimits()
		a["user_sessions"] = tc.relay
		r := newLimitsRig(t, a)
		r.account("alice", `,"max_sessions":`+strconv.Itoa(tc.account))
		if code, c := r.user("alice", "d1"); code != 0 {
			t.Fatal(tc.name, code)
		} else {
			echoes(t, c, "one")
		}
		_, c := r.user("alice", "d2")
		closedWith(t, c, websocket.StatusTryAgainLater, "most sessions it may have")
	}
}

func TestLimitsPerIPByKind(t *testing.T) {
	a := openLimits()
	a["guest_per_ip"] = 1
	r := newLimitsRig(t, a)
	code, c, _ := r.guest(site, "human", "g1")
	if code != 0 {
		t.Fatal(code)
	}
	echoes(t, c, "one")
	if code, _, _ := r.guest(site, "human", "g2"); code != websocket.StatusTryAgainLater {
		t.Fatalf("second guest from the same address: %d", code)
	}
	if code, _ := r.user("alice", "d1"); code != 0 {
		t.Fatalf("a member from the same address: %d", code)
	}
}

func TestLimitsCatalogByKind(t *testing.T) {
	a := openLimits()
	r := newLimitsRig(t, a)
	code, c := r.user("alice", "d1")
	if code != 0 {
		t.Fatal(code)
	}
	r.set(map[string]any{"user_games": "catalog"})
	echoes(t, c, "a game already open carries on")
	if code, _ := r.user("alice", "d2"); code != StatusNotAllowed {
		t.Fatalf("a new game outside the catalog: %d", code)
	}
	if code, _ := r.user("alice", "d1"); code != 0 {
		t.Fatalf("going back to the open game: %d", code)
	}
	if code, _, _ := r.guest(site, "human", "g1"); code != 0 {
		t.Fatalf("guests still go anywhere: %d", code)
	}
	r.worlds.Store(`[{"id":"w1","host":"127.0.0.1","port":` + strconv.Itoa(r.port) + `}]`)
	if code, _ := r.user("bob", "d3"); code != 0 {
		t.Fatalf("a catalog game: %d", code)
	}
}

func TestLimitsBlockedGames(t *testing.T) {
	r := newLimitsRig(t, openLimits())
	code, c := r.user("alice", "d1")
	if code != 0 {
		t.Fatal(code)
	}
	r.set(map[string]any{"blocked": []string{"other.example.org", "127.0.0.1:1"}})
	echoes(t, c, "another port is not this game")
	r.set(map[string]any{"blocked": []string{"127.0.0.1:" + strconv.Itoa(r.port)}})
	closedWith(t, c, StatusNotAllowed, "blocked on this relay")
	if code, _ := r.user("alice", "d2"); code != StatusNotAllowed {
		t.Fatalf("new connection: %d", code)
	}
}

func TestLimitsBlockedMatching(t *testing.T) {
	l := &relayLimits{blocked: []string{"Bad.Example.org", "two.example.org:4201", "2001:db8::1", "[2001:db8::2]:23"}}
	for _, tc := range []struct {
		host string
		port int
		want bool
	}{{"bad.example.org.", 1, true}, {"two.example.org", 4201, true}, {"two.example.org", 4202, false},
		{"2001:DB8:0::1", 9, true}, {"2001:db8::2", 23, true}, {"2001:db8::2", 24, false}, {"fine.example.org", 23, false}} {
		if got := l.blocks(tc.host, tc.port); got != tc.want {
			t.Errorf("%s:%d: %v", tc.host, tc.port, got)
		}
	}
	// A name that resolves to a blocked address is that game.
	if l.blocksGame(target{host: "alias.example.org", port: 7}, "[2001:db8::1]:7") == nil {
		t.Error("the dialed address was not checked")
	}
}

func TestLimitsIdleStricterWins(t *testing.T) {
	for _, tc := range []struct {
		account string
		relay   int
		want    time.Duration
	}{{`,"idle":7200`, 600, 10 * time.Minute}, {`,"idle":300`, 600, 5 * time.Minute}, {`,"idle":0`, 600, 10 * time.Minute}, {`,"idle":300`, 0, 5 * time.Minute}, {`,"idle":0`, 0, 0}} {
		a := openLimits()
		a["user_idle"] = tc.relay
		r := newLimitsRig(t, a)
		r.account("alice", tc.account)
		if code, _ := r.user("alice", "d1"); code != 0 {
			t.Fatal(code)
		}
		r.b.mu.Lock()
		got := r.b.people["alice"].idle
		r.b.mu.Unlock()
		if got != tc.want {
			t.Errorf("account %s, relay %d: idle %v, want %v", tc.account, tc.relay, got, tc.want)
		}
		r.b.recheckSessions(context.Background())
		r.b.mu.Lock()
		got = r.b.people["alice"].idle
		r.b.mu.Unlock()
		if got != tc.want {
			t.Errorf("account %s, relay %d, after a recheck: idle %v, want %v", tc.account, tc.relay, got, tc.want)
		}
	}
}

func TestLimitsGuestIdle(t *testing.T) {
	a := openLimits()
	a["guest_idle"] = 120
	r := newLimitsRig(t, a)
	code, c, _ := r.guest(site, "human", "g1")
	if code != 0 {
		t.Fatal(code)
	}
	echoes(t, c, "in")
	s := r.only(t)
	r.b.mu.Lock()
	defer r.b.mu.Unlock()
	if got := r.b.people[s.grant.sub].idle; got != 2*time.Minute {
		t.Fatalf("idle %v", got)
	}
}

func TestLimitsHold(t *testing.T) {
	for _, tc := range []struct {
		account string
		relay   int
		want    time.Duration
		keep    bool
	}{
		{`,"idle":7200`, 900, 15 * time.Minute, true}, // kept until idle before; now for the relay's time
		{`,"idle":7200`, -1, -1, false},
		{`,"hold":60`, 900, time.Minute, false},
		{`,"hold":500`, 120, 2 * time.Minute, false},
	} {
		a := openLimits()
		a["user_hold"] = tc.relay
		r := newLimitsRig(t, a)
		r.account("alice", tc.account)
		if code, c := r.user("alice", "d1"); code != 0 {
			t.Fatal(code)
		} else {
			echoes(t, c, "in")
		}
		s := r.only(t)
		if s.hold != tc.want || s.grant.keep != tc.keep {
			t.Errorf("account %s, relay %d: hold %v keep %v, want %v %v", tc.account, tc.relay, s.hold, s.grant.keep, tc.want, tc.keep)
		}
	}
}

func TestLimitsHoldOutlastsTheReloadGrace(t *testing.T) {
	a := openLimits()
	a["user_hold"] = 2
	r := newLimitsRig(t, a)
	r.b.leaveGrace = 20 * time.Millisecond
	r.account("alice", `,"idle":7200`)
	_, c := r.user("alice", "d1")
	echoes(t, c, "in")
	_ = c.Close(websocket.StatusGoingAway, "")
	time.Sleep(500 * time.Millisecond)
	r.only(t)
	time.Sleep(2500 * time.Millisecond)
	r.b.mu.Lock()
	defer r.b.mu.Unlock()
	if len(r.b.sessions) != 0 {
		t.Fatal("still held after the relay's time")
	}
}

// user_games=permitted: the catalog for an account without play.any, any game for one with it; guests are
// untouched by it (their setting is any or catalog).
func TestLimitsPermittedByAccount(t *testing.T) {
	r := newLimitsRig(t, openLimits())
	r.account("alice", `,"group":"members"`)
	r.account("bob", `,"group":"members","play_any":true`)
	r.set(map[string]any{"user_games": "permitted"})
	if code, _ := r.user("alice", "d1"); code != StatusNotAllowed {
		t.Fatalf("an account without play.any, a game outside the catalog: %d", code)
	}
	if code, c := r.user("bob", "d2"); code != 0 {
		t.Fatalf("an account with play.any, a game outside the catalog: %d", code)
	} else {
		echoes(t, c, "any game")
	}
	r.worlds.Store(`[{"id":"w1","host":"127.0.0.1","port":` + strconv.Itoa(r.port) + `}]`)
	if code, _ := r.user("alice", "d3"); code != 0 {
		t.Fatalf("an account without play.any, a catalog game: %d", code)
	}
	r.worlds.Store(`[]`)
	if code, _, _ := r.guest(site, "human", "g1"); code != 0 {
		t.Fatalf("guests follow guest_games, which is any: %d", code)
	}
	// Taking the capability away takes effect on the next connection; the grant is read each time.
	r.account("bob", `,"group":"members","play_any":false`)
	if code, _ := r.user("bob", "d4"); code != StatusNotAllowed {
		t.Fatalf("play.any taken away: %d", code)
	}
	// any and catalog are unchanged by the capability.
	r.set(map[string]any{"user_games": "any"})
	if code, _ := r.user("alice", "d5"); code != 0 {
		t.Fatalf("any: %d", code)
	}
	r.set(map[string]any{"user_games": "catalog"})
	r.account("alice", `,"group":"members","play_any":true`)
	if code, _ := r.user("alice", "d6"); code != StatusNotAllowed {
		t.Fatalf("catalog ignores play.any: %d", code)
	}
}

func TestLimitsPermittedParse(t *testing.T) {
	a := openLimits()
	a["user_games"] = "permitted"
	rec := Record{}
	for k, v := range a {
		switch x := v.(type) {
		case int:
			rec[k] = int64(x)
		case []string:
			rec[k] = x
		default:
			rec[k] = v
		}
	}
	if l, err := parseLimits(rec); err != nil || !l.user.permitted || l.user.catalog {
		t.Fatalf("user permitted: %+v %v", l, err)
	}
	rec["guest_games"] = "permitted"
	if _, err := parseLimits(rec); err == nil {
		t.Fatal("guest_games=permitted must be refused")
	}
	rec["guest_games"], rec["user_games"] = "any", "nonsense"
	if _, err := parseLimits(rec); err == nil {
		t.Fatal("an unknown value must be refused")
	}
}
