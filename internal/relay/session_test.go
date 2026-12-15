// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// heldRelay is a bridge that holds sessions, over pipes standing in for games.
func heldRelay(t *testing.T) (*Bridge, chan net.Conn, func(device string) *websocket.Conn) {
	t.Helper()
	cfg := DefaultConfig()
	cfg.Enabled, cfg.AllowAny = true, true
	cfg.HoldTime = time.Minute
	b := NewBridge(cfg, nil)
	games := make(chan net.Conn, 8)
	b.dial = func(context.Context, string, int, bool) (net.Conn, error) {
		relaySide, gameSide := net.Pipe()
		games <- gameSide
		return relaySide, nil
	}
	srv := httptest.NewServer(b.Handler())
	t.Cleanup(srv.Close)
	dial := func(device string) *websocket.Conn { // device may carry more of the query
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		u := "ws" + strings.TrimPrefix(srv.URL, "http") + "/telnet?host=mud.example.org&port=4201&device=" + device
		c, _, err := websocket.Dial(ctx, u, &websocket.DialOptions{Subprotocols: []string{"telnet"}})
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		t.Cleanup(func() { _ = c.CloseNow() })
		return c
	}
	return b, games, dial
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !cond(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func readText(t *testing.T, c *websocket.Conn) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, p, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(p)
}

func TestNormalCloseEndsTheGame(t *testing.T) {
	b, games, dial := heldRelay(t)
	c := dial("d1")
	game := <-games
	go c.Close(websocket.StatusNormalClosure, "")
	eventually(t, "the session to end", func() bool { return len(b.Sessions()) == 0 })
	_ = game.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := game.Read(make([]byte, 1)); err == nil {
		t.Fatal("the game connection is still open")
	}
}

func TestOtherClosesHoldAndResume(t *testing.T) {
	for name, drop := range map[string]func(*websocket.Conn){
		"reload":       func(c *websocket.Conn) { go c.Close(websocket.StatusGoingAway, "") },
		"network lost": func(c *websocket.Conn) { _ = c.CloseNow() },
	} {
		t.Run(name, func(t *testing.T) {
			b, games, dial := heldRelay(t)
			c := dial("d1")
			game := <-games
			drop(c)
			eventually(t, "the session to be held", func() bool {
				s := b.Sessions()
				return len(s) == 1 && !s[0].Attached
			})
			if _, err := game.Write([]byte("while away\n")); err != nil {
				t.Fatal(err)
			}
			again := dial("d1")
			if got := readText(t, again); got != "while away\n" {
				t.Fatalf("replayed %q", got)
			}
			if len(games) != 0 {
				t.Fatal("the game was dialed again")
			}
		})
	}
}

func TestSecondWindowTakesOver(t *testing.T) {
	b, games, dial := heldRelay(t)
	first := dial("d1")
	game := <-games
	lost := make(chan error, 1)
	go func() {
		_, _, err := first.Read(context.Background())
		lost <- err
	}()
	second := dial("d1")
	select {
	case err := <-lost:
		if websocket.CloseStatus(err) != statusTakenOver {
			t.Fatalf("first window closed with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the first window stayed open")
	}
	go game.Write([]byte("hello\n"))
	if got := readText(t, second); got != "hello\n" {
		t.Fatalf("second window read %q", got)
	}
	if n := len(b.Sessions()); n != 1 || len(games) != 0 {
		t.Fatalf("sessions = %d, extra dials = %d", n, len(games))
	}
}

func TestFreshDialsAgain(t *testing.T) {
	b, games, dial := heldRelay(t)
	_ = dial("d1")
	old := <-games
	_ = dial("d1&fresh=1")
	select {
	case <-games:
	case <-time.After(5 * time.Second):
		t.Fatal("the game was not dialed again")
	}
	_ = old.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := old.Read(make([]byte, 1)); err == nil {
		t.Fatal("the old game connection is still open")
	}
	eventually(t, "one session", func() bool { return len(b.Sessions()) == 1 })
}

func TestResumeRepeatsTheGamesOffers(t *testing.T) {
	b, games, dial := heldRelay(t)
	first := dial("d1")
	game := <-games
	go game.Write([]byte{iac, will, 201})
	if got := readText(t, first); got != string([]byte{iac, will, 201}) {
		t.Fatalf("first read %v", []byte(got))
	}
	_ = first.CloseNow()
	eventually(t, "the session to be held", func() bool {
		s := b.Sessions()
		return len(s) == 1 && !s[0].Attached
	})
	if got := readText(t, dial("d1")); got != string([]byte{iac, will, 201}) {
		t.Fatalf("the new page was told %v", []byte(got))
	}
}

func TestSetLimitsAppliesToNewConnections(t *testing.T) {
	b := NewBridge(DefaultConfig(), nil)
	l := b.Limits()
	l.MaxPerIP = 1
	b.SetLimits(l)
	if !b.acquire("192.0.2.1") || b.acquire("192.0.2.1") {
		t.Fatal("the new per-address limit was not applied")
	}
	l.MaxClients = 1
	b.SetLimits(l)
	if b.acquire("192.0.2.2") {
		t.Fatal("the new client limit was not applied")
	}
}

func TestClientIPBehindProxy(t *testing.T) {
	_, proxy, _ := net.ParseCIDR("127.0.0.1/32")
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Forwarded-For", "203.0.113.9, 198.51.100.7")
	r.RemoteAddr = "127.0.0.1:5000"
	if got := clientIP(r, []*net.IPNet{proxy}); got != "198.51.100.7" {
		t.Fatalf("behind the proxy: %s", got)
	}
	r.RemoteAddr = "192.0.2.5:5000"
	if got := clientIP(r, []*net.IPNet{proxy}); got != "192.0.2.5" {
		t.Fatalf("an untrusted peer chose its own address: %s", got)
	}
}

func TestThrottleRefusesAfterFailures(t *testing.T) {
	now := time.Unix(1000, 0)
	th := &throttle{now: func() time.Time { return now }}
	for range maxAuthFailures {
		if th.refuse(httptest.NewRecorder(), "a") {
			t.Fatal("refused too early")
		}
		th.failed("a")
	}
	w := httptest.NewRecorder()
	if !th.refuse(w, "a") || w.Code != http.StatusTooManyRequests {
		t.Fatal("not refused")
	}
	if th.refuse(httptest.NewRecorder(), "b") {
		t.Fatal("another address refused")
	}
	now = now.Add(authWindow)
	if th.refuse(httptest.NewRecorder(), "a") {
		t.Fatal("still refused after the window")
	}
}

// Closing the page logs the player out after the grace; a lost network keeps the whole hold time.
func TestClosedPageIsHeldOnlyForTheGrace(t *testing.T) {
	for name, tc := range map[string]struct {
		drop  func(*websocket.Conn)
		ended bool
	}{
		"page closed":  {func(c *websocket.Conn) { go c.Close(websocket.StatusGoingAway, "") }, true},
		"network lost": {func(c *websocket.Conn) { _ = c.CloseNow() }, false},
	} {
		t.Run(name, func(t *testing.T) {
			b, games, dial := heldRelay(t)
			b.leaveGrace = 50 * time.Millisecond
			c := dial("d1")
			<-games
			tc.drop(c)
			if tc.ended {
				eventually(t, "the session to end", func() bool { return len(b.Sessions()) == 0 })
				return
			}
			time.Sleep(10 * b.leaveGrace)
			if len(b.Sessions()) != 1 {
				t.Fatal("a lost network did not keep the session")
			}
		})
	}
}
