// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// dialQuery opens the bridge with query as it is, signs in with token, and returns the close code
// the relay answered with, or 0 and the open socket.
func (rig *platformRig) dialQuery(query, token string) (websocket.StatusCode, *websocket.Conn) {
	rig.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	opts := &websocket.DialOptions{Subprotocols: []string{"telnet"}, HTTPHeader: http.Header{"Origin": {site}}}
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(rig.relay.URL, "http")+"/telnet?"+query, opts)
	if err != nil {
		rig.t.Fatal(err)
	}
	rig.t.Cleanup(func() { c.CloseNow() })
	if err := c.Write(ctx, websocket.MessageText, []byte(`{"type":"auth","token":"`+token+`"}`)); err != nil {
		rig.t.Fatal(err)
	}
	typ, p, err := c.Read(ctx)
	if err != nil {
		return websocket.CloseStatus(err), nil
	}
	if typ != websocket.MessageText || !strings.Contains(string(p), `"ok":true`) {
		rig.t.Fatalf("first answer: %v %q", typ, p)
	}
	return 0, c
}

func (rig *platformRig) list(token string) (websocket.StatusCode, []openGame) {
	rig.t.Helper()
	code, c := rig.dialQuery("sessions=1", token)
	if code != 0 {
		return code, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, p, err := c.Read(ctx)
	if err != nil {
		rig.t.Fatal(err)
	}
	var m struct {
		Type     string
		Sessions []map[string]any
	}
	if json.Unmarshal(p, &m) != nil || m.Type != "sessions" || m.Sessions == nil {
		rig.t.Fatalf("list answer: %q", p)
	}
	for _, s := range m.Sessions {
		var keys []string
		for k := range s {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if strings.Join(keys, " ") != "host id port since tls" {
			rig.t.Fatalf("a listed game has %v", keys)
		}
	}
	var out struct{ Sessions []openGame }
	_ = json.Unmarshal(p, &out)
	if _, _, err := c.Read(ctx); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
		rig.t.Fatalf("after the list: %v", err)
	}
	return 0, out.Sessions
}

func (rig *platformRig) attachTo(id, token, device, extra string) (websocket.StatusCode, *websocket.Conn) {
	rig.t.Helper()
	return rig.dialQuery("host=127.0.0.1&port="+strconv.Itoa(rig.port)+"&device="+device+"&session="+id+extra, token)
}

// heldReadUntil reads binary output until it contains want, and returns all of it.
func heldReadUntil(t *testing.T, c *websocket.Conn, want string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var got []byte
	for !strings.Contains(string(got), want) {
		_, p, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("waiting for %q, had %q: %v", want, got, err)
		}
		got = append(got, p...)
	}
	return string(got)
}

func (rig *platformRig) session(t *testing.T, id string) *bridgeSession {
	t.Helper()
	rig.b.mu.Lock()
	defer rig.b.mu.Unlock()
	for _, s := range rig.b.sessions {
		if s.sid == id {
			return s
		}
	}
	t.Fatalf("no session %s", id)
	return nil
}

func waitDetached(t *testing.T, s *bridgeSession) {
	t.Helper()
	for range 200 {
		s.mu.Lock()
		free := s.ws == nil
		s.mu.Unlock()
		if free {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("still attached")
}

func TestHeldGameIsListedAndTakenUpFromAnotherDevice(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	code, a := rig.connect(site, tok, "laptop")
	if code != 0 {
		t.Fatal(code)
	}
	echoes(t, a, "seen on the laptop\r\n")
	code, games := rig.list(tok)
	if code != 0 || len(games) != 1 || games[0].Host != "127.0.0.1" || games[0].Port != rig.port || games[0].TLS || games[0].Since.IsZero() {
		t.Fatalf("list: %v %+v", code, games)
	}
	id := games[0].ID

	if code, _ := rig.attachTo(id, tok, "phone", "&if=free"); code != StatusElsewhere {
		t.Fatalf("if=free while the laptop shows it: %v", code)
	}
	echoes(t, a, "still the laptop's\r\n")

	// without if=free the newest device wins, and is given the recent text when it asks
	code, p := rig.attachTo(id, tok, "phone", "&history=1")
	if code != 0 {
		t.Fatal(code)
	}
	got := heldReadUntil(t, p, "still the laptop's")
	if !strings.Contains(got, "seen on the laptop") {
		t.Fatalf("history: %q", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, _, err := a.Read(ctx); websocket.CloseStatus(err) != statusTakenOver {
		t.Fatalf("the laptop was told %v", err)
	}
	echoes(t, p, "from the phone\r\n")
	if _, again := rig.list(tok); len(again) != 1 || again[0].ID != id {
		t.Fatalf("a new game was dialed: %+v", again)
	}

	// it is the phone's now: the phone's own reload finds it under the game's address
	p.Close(websocket.StatusGoingAway, "")
	if code, _ := rig.connect(site, tok, "phone"); code != 0 {
		t.Fatal(code)
	}
	if _, again := rig.list(tok); len(again) != 1 || again[0].ID != id {
		t.Fatalf("the phone's reconnect dialed a new game: %+v", again)
	}
}

func TestHeldGameReplaysWhatWasHeld(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	_, a := rig.connect(site, tok, "laptop")
	echoes(t, a, "one\r\n")
	a.CloseNow()
	games := rig.listAtLeast(tok, 1)
	s := rig.session(t, games[0].ID)
	waitDetached(t, s)
	s.send([]byte("while away\r\n"))
	code, b := rig.attachTo(games[0].ID, tok, "phone", "&if=free")
	if code != 0 {
		t.Fatal(code)
	}
	if got := heldReadUntil(t, b, "while away"); strings.Contains(got, "one") {
		t.Fatalf("an ordinary resume replays only what was held: %q", got)
	}
}

func TestHeldGameSameDeviceMayTakeItsOwnStaleSocket(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	rig.connect(site, tok, "laptop")
	games := rig.listAtLeast(tok, 1)
	if code, _ := rig.attachTo(games[0].ID, tok, "laptop", "&if=free"); code != 0 {
		t.Fatal(code)
	}
}

func TestHeldGameIsOnlyItsOwners(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	rig.account("bob", "")
	tok := rig.token("alice", nil)
	_, a := rig.connect(site, tok, "laptop")
	games := rig.listAtLeast(tok, 1)
	id := games[0].ID
	bob := rig.token("bob", nil)
	if code, theirs := rig.list(bob); code != 0 || len(theirs) != 0 {
		t.Fatalf("bob was shown %v %v", code, theirs)
	}
	for _, device := range []string{"other", "laptop"} {
		if code, _ := rig.attachTo(id, bob, device, ""); code != StatusGone {
			t.Fatalf("bob from %s: %v", device, code)
		}
	}
	echoes(t, a, "untouched\r\n")

	code, _, pass := rig.guest(site, "human", "guest")
	if code != 0 || pass == "" {
		t.Fatal(code)
	}
	if code, _ := rig.list(pass); code != StatusNotAllowed {
		t.Fatalf("a guest asking for a list: %v", code)
	}
	if code, _ := rig.attachTo(id, pass, "guest", ""); code != StatusGone {
		t.Fatalf("a guest attaching: %v", code)
	}
	if code, _ := rig.list("nonsense"); code != StatusSignIn {
		t.Fatalf("no sign-in: %v", code)
	}
}

func TestHeldGameThatEndedIsNotDialedAgain(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	_, a := rig.connect(site, tok, "laptop")
	games := rig.listAtLeast(tok, 1)
	a.Close(websocket.StatusNormalClosure, "")
	for range 200 {
		if _, now := rig.list(tok); len(now) == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if code, _ := rig.attachTo(games[0].ID, tok, "phone", ""); code != StatusGone {
		t.Fatalf("attach to an ended game: %v", code)
	}
	if _, now := rig.list(tok); len(now) != 0 {
		t.Fatalf("a game was dialed for a session id: %v", now)
	}
}

func TestHeldGameAccountAndKickStillApply(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	rig.connect(site, tok, "laptop")
	games := rig.listAtLeast(tok, 1)
	rig.accounts.Store("alice", `{"sub":"alice","may_connect":false,"reason":"banned"}`)
	if code, _ := rig.list(tok); code != StatusNotAllowed {
		t.Fatalf("list for a blocked account: %v", code)
	}
	if code, _ := rig.attachTo(games[0].ID, tok, "phone", ""); code != StatusNotAllowed {
		t.Fatalf("attach for a blocked account: %v", code)
	}
	rig.account("alice", "")
	if rig.b.KickUser("alice") != 1 {
		t.Fatal("kick")
	}
	if code, _ := rig.attachTo(games[0].ID, tok, "phone", ""); code != StatusGone {
		t.Fatalf("attach after a kick: %v", code)
	}
}

func TestHeldGamePerDeviceLimit(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", `,"per_device":1`)
	tok := rig.token("alice", nil)
	rig.connect(site, tok, "laptop")
	games := rig.listAtLeast(tok, 1)
	first := games[0].ID
	rig.connect(site, tok, "phone")
	if code, _ := rig.attachTo(first, tok, "phone", ""); code != websocket.StatusTryAgainLater {
		t.Fatalf("a second game onto a device limited to one: %v", code)
	}
}

func TestHeldGameAskingIsNotActivity(t *testing.T) {
	rig := newRig(t, nil)
	advance := rig.clock()
	rig.account("alice", `,"idle":100`)
	tok := rig.token("alice", nil)
	rig.connect(site, tok, "laptop")
	advance(90 * time.Second)
	if _, games := rig.list(tok); len(games) != 1 {
		t.Fatalf("%v", games)
	}
	advance(20 * time.Second)
	if _, games := rig.list(tok); len(games) != 0 {
		t.Fatalf("asking kept an idle player's games: %v", games)
	}
}

func TestHeldGameLimitsStillApply(t *testing.T) {
	r := newLimitsRig(t, openLimits())
	r.account("alice", "")
	tok := r.token("alice", nil)
	if code, _ := r.user("alice", "laptop"); code != 0 {
		t.Fatal(code)
	}
	_, games := r.list(tok)
	id := games[0].ID
	// a game already open may be returned to from another device where only catalog games are new
	r.set(map[string]any{"user_games": "catalog"})
	r.poll()
	code, c := r.attachTo(id, tok, "phone", "")
	if code != 0 {
		t.Fatalf("catalog only, game already open: %v", code)
	}
	c.CloseNow()
	r.set(map[string]any{"blocked": []string{"127.0.0.1"}})
	r.poll()
	if code, _ := r.attachTo(id, tok, "phone", ""); code != StatusNotAllowed {
		t.Fatalf("a blocked game: %v", code)
	}
}

func TestHeldGameAnnouncesItsID(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	code, c := rig.dialQuery("host=127.0.0.1&port="+strconv.Itoa(rig.port)+"&device=laptop&announce=1", tok)
	if code != 0 {
		t.Fatal(code)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	typ, p, err := c.Read(ctx)
	games := rig.listAtLeast(tok, 1)
	if err != nil || typ != websocket.MessageText || len(games) != 1 || string(p) != `{"type":"session","id":"`+games[0].ID+`"}` {
		t.Fatalf("announcement: %v %q %v", typ, p, err)
	}
	// a guest is told nothing
	code, _, pass := rig.guest(site, "human", "guest")
	if code != 0 {
		t.Fatal(code)
	}
	code, gc := rig.dialQuery("host=127.0.0.1&port="+strconv.Itoa(rig.port)+"&device=guest2&announce=1", pass)
	if code != 0 {
		t.Fatal(code)
	}
	echoes(t, gc, "plain\r\n")
}

func TestHistoryKeepsTextWithoutTelnetCommands(t *testing.T) {
	var h history
	in := []byte("a\xff\xfb\xc9b\xff\xfa\xc9Char.Vitals {}\xff\xf0c\xff\xffd\xff\xf9e")
	for i := range in {
		h.feed(in[i : i+1])
	}
	if got := string(h.text); got != "abc\xff\xffde" {
		t.Fatalf("%q", got)
	}
	h = history{}
	line := []byte(strings.Repeat("x", 99) + "\n")
	for range 10000 {
		h.feed(line)
	}
	if len(h.text) > maxHistory+maxHistory/4 || h.text[0] != 'x' || h.text[len(h.text)-1] != '\n' || len(h.text)%100 != 0 {
		t.Fatalf("trimmed to %d", len(h.text))
	}
}

// join opens the bridge as a client does for a game the player asked to connect to, saying it may
// be given one they already have running.
func (rig *platformRig) join(token, device, as, extra string) (websocket.StatusCode, *websocket.Conn) {
	rig.t.Helper()
	return rig.dialQuery("host=127.0.0.1&port="+strconv.Itoa(rig.port)+"&device="+device+"&join=1&as="+as+extra, token)
}

// listAtLeast is the list once it has n games or more (a game is listed a moment after its connection is answered).
func (rig *platformRig) listAtLeast(token string, n int) []openGame {
	rig.t.Helper()
	var now []openGame
	for i := 0; i < 100; i++ {
		_, now = rig.list(token)
		if len(now) >= n {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return now
}

// listN is the list once it has n games: a game is listed a moment after its connection is answered.
func (rig *platformRig) listN(token string, n int) []openGame {
	rig.t.Helper()
	var now []openGame
	for i := 0; i < 50; i++ {
		_, now = rig.list(token)
		if len(now) == n {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return now
}

func TestJoinTakesUpTheRunningGame(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	rig.account("bob", "")
	tok := rig.token("alice", nil)
	code, a := rig.join(tok, "laptop", "main", "")
	if code != 0 {
		t.Fatal(code)
	}
	echoes(t, a, "seen on the laptop\r\n")
	games := rig.listAtLeast(tok, 1)
	if len(games) != 1 {
		t.Fatalf("list: %+v", games)
	}
	id := games[0].ID

	// a reload elsewhere may have it back only while nobody is showing it
	if code, _ := rig.join(tok, "phone", "main", "&if=free"); code != StatusElsewhere {
		t.Fatalf("if=free while the laptop shows it: %v", code)
	}
	if _, now := rig.list(tok); len(now) != 1 {
		t.Fatalf("after if=free: %+v", now)
	}
	echoes(t, a, "still the laptop's\r\n")

	code, p := rig.join(tok, "phone", "main", "")
	if code != 0 {
		t.Fatal(code)
	}
	if got := heldReadUntil(t, p, "still the laptop's"); !strings.Contains(got, "seen on the laptop") {
		t.Fatalf("history: %q", got)
	}
	if _, now := rig.list(tok); len(now) != 1 || now[0].ID != id {
		t.Fatalf("a second game was dialed: %+v", now)
	}

	// a client that names no character or saved world means the running game too
	if code, _ := rig.join(tok, "tablet", "", ""); code != 0 {
		t.Fatal(code)
	}
	if _, now := rig.list(tok); len(now) != 1 || now[0].ID != id {
		t.Fatalf("an unnamed connect dialed a second game: %+v", now)
	}

	// another character, a client that does not ask, and another player: each its own connection
	if code, _ := rig.join(tok, "desk", "alt", ""); code != 0 {
		t.Fatal(code)
	}
	if now := rig.listN(tok, 2); len(now) != 2 {
		t.Fatalf("an alt: %+v", now)
	}
	if code, _ := rig.connect(site, tok, "old"); code != 0 {
		t.Fatal(code)
	}
	if now := rig.listN(tok, 3); len(now) != 3 {
		t.Fatalf("a client that does not ask: %+v", now)
	}
	bob := rig.token("bob", nil)
	if code, _ := rig.join(bob, "bobs", "main", ""); code != 0 {
		t.Fatal(code)
	}
	if _, theirs := rig.list(bob); len(theirs) != 1 || theirs[0].ID == id {
		t.Fatalf("bob: %+v", theirs)
	}
}

func TestJoinDoesNotBringBackAGameThatEnded(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	_, a := rig.join(tok, "laptop", "main", "")
	games := rig.listAtLeast(tok, 1)
	id := games[0].ID
	a.Close(websocket.StatusNormalClosure, "")
	for range 200 {
		if _, now := rig.list(tok); len(now) == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if code, _ := rig.join(tok, "phone", "main", ""); code != 0 {
		t.Fatal(code)
	}
	if _, now := rig.list(tok); len(now) != 1 || now[0].ID == id {
		t.Fatalf("after the game ended: %+v", now)
	}
}
