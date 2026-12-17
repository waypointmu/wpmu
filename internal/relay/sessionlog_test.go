// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// memSink keeps events in memory.
type memSink struct {
	mu   sync.Mutex
	list []Event
}

func (m *memSink) Record(e Event) error {
	m.mu.Lock()
	m.list = append(m.list, e)
	m.mu.Unlock()
	return nil
}

func (m *memSink) of(kind string) []Event {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Event
	for _, e := range m.list {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

// loggedRelay is a bridge with an event sink, in front of a real TCP game.
type loggedRelay struct {
	t     *testing.T
	b     *Bridge
	sink  *memSink
	games chan net.Conn
	addr  string
	url   string
}

func newLoggedRelay(t *testing.T, mod func(*Config)) *loggedRelay {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	r := &loggedRelay{t: t, sink: &memSink{}, games: make(chan net.Conn, 8), addr: ln.Addr().String()}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			r.games <- c
		}
	}()
	cfg := DefaultConfig()
	cfg.Enabled, cfg.AllowAny, cfg.AllowLocal = true, true, true
	cfg.HoldTime = time.Minute
	if mod != nil {
		mod(&cfg)
	}
	r.b = NewBridge(cfg, nil)
	r.b.SetEventSink(r.sink)
	srv := httptest.NewServer(r.b.Handler())
	t.Cleanup(srv.Close)
	t.Cleanup(r.b.Shutdown)
	_, port, _ := net.SplitHostPort(r.addr)
	r.url = "ws" + strings.TrimPrefix(srv.URL, "http") + "/telnet?host=127.0.0.1&port=" + port + "&device="
	return r
}

func (r *loggedRelay) dial(query string) *websocket.Conn {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, r.url+query, &websocket.DialOptions{Subprotocols: []string{"telnet"}, HTTPHeader: http.Header{}})
	if err != nil {
		r.t.Fatalf("dial: %v", err)
	}
	r.t.Cleanup(func() { _ = c.CloseNow() })
	return c
}

func (r *loggedRelay) game() net.Conn {
	r.t.Helper()
	select {
	case g := <-r.games:
		r.t.Cleanup(func() { g.Close() })
		return g
	case <-time.After(5 * time.Second):
		r.t.Fatal("the game was not dialed")
		return nil
	}
}

// ended waits for n disconnected events and returns the last.
func (r *loggedRelay) ended(n int) Event {
	r.t.Helper()
	eventually(r.t, "the end of the session to be logged", func() bool { return len(r.sink.of("disconnected")) >= n })
	l := r.sink.of("disconnected")
	return l[n-1]
}

func (r *loggedRelay) connected() Event {
	r.t.Helper()
	eventually(r.t, "the session to be logged", func() bool { return len(r.sink.of("connected")) >= 1 && len(r.b.Sessions()) >= 1 })
	return r.sink.of("connected")[0]
}

func TestSessionEndIsLoggedOnce(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mod    func(*Config)
		end    func(r *loggedRelay, c *websocket.Conn, game net.Conn)
		reason string
	}{
		{"game closed", nil, func(_ *loggedRelay, _ *websocket.Conn, g net.Conn) { g.Close() }, "game closed: "},
		{"player closed", nil, func(_ *loggedRelay, c *websocket.Conn, _ net.Conn) { go c.Close(websocket.StatusNormalClosure, "") }, "closed by the player"},
		{"no hold", func(c *Config) { c.HoldTime = 0 }, func(_ *loggedRelay, c *websocket.Conn, _ net.Conn) { _ = c.CloseNow() }, "browser closed"},
		{"hold expired", func(c *Config) { c.HoldTime = time.Second }, func(_ *loggedRelay, c *websocket.Conn, _ net.Conn) { _ = c.CloseNow() }, "held connection expired"},
		{"kicked", nil, func(r *loggedRelay, _ *websocket.Conn, _ net.Conn) { r.b.Kick("d1") }, "closed by the administrator"},
		{"shutdown", nil, func(r *loggedRelay, _ *websocket.Conn, _ net.Conn) { r.b.Shutdown() }, "relay shutting down"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newLoggedRelay(t, tc.mod)
			c := r.dial("d1")
			game := r.game()
			start := r.connected()
			if len(start.Session) != 32 {
				t.Fatalf("session id %q", start.Session)
			}
			if start.IP != "127.0.0.1" || start.Game != r.addr || start.Local != game.RemoteAddr().String() || start.Device != DeviceHash("d1") {
				t.Fatalf("connected = %+v (game %s, relay end %s)", start, r.addr, game.RemoteAddr())
			}
			tc.end(r, c, game)
			end := r.ended(1)
			if end.Session != start.Session || end.Game != start.Game || end.Local != start.Local || end.IP != start.IP || end.Device != start.Device || end.Host != "127.0.0.1" {
				t.Fatalf("disconnected = %+v, connected = %+v", end, start)
			}
			if !strings.HasPrefix(end.Reason, tc.reason) {
				t.Fatalf("reason %q, want %q", end.Reason, tc.reason)
			}
			r.b.Shutdown()
			time.Sleep(100 * time.Millisecond)
			if n := len(r.sink.of("disconnected")); n != 1 {
				t.Fatalf("%d disconnected events for one session", n)
			}
		})
	}
}

func TestReplacedSessionIsLogged(t *testing.T) {
	r := newLoggedRelay(t, nil)
	r.dial("d1")
	r.game()
	first := r.connected()
	r.dial("d1&fresh=1")
	r.game()
	end := r.ended(1)
	if end.Session != first.Session || end.Reason != "logging in again" {
		t.Fatalf("%+v", end)
	}
	eventually(t, "the second session", func() bool { return len(r.sink.of("connected")) == 2 })
	if second := r.sink.of("connected")[1]; second.Session == first.Session {
		t.Fatal("two game sessions share an id")
	}
}

func TestResumeKeepsTheSessionID(t *testing.T) {
	_, loopback, _ := net.ParseCIDR("127.0.0.0/8")
	r := newLoggedRelay(t, func(c *Config) { c.TrustedProxies = []*net.IPNet{loopback} })
	c := r.dial("d1")
	game := r.game()
	start := r.connected()
	_ = c.CloseNow()
	eventually(t, "the session to be held", func() bool {
		s := r.b.Sessions()
		return len(s) == 1 && !s[0].Attached
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	again, _, err := websocket.Dial(ctx, r.url+"d1", &websocket.DialOptions{Subprotocols: []string{"telnet"}, HTTPHeader: http.Header{"X-Forwarded-For": {"203.0.113.9"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer again.CloseNow()
	eventually(t, "the resume to be logged", func() bool { return len(r.sink.of("resumed")) == 1 })
	if res := r.sink.of("resumed")[0]; res.Session != start.Session || res.IP != "203.0.113.9" {
		t.Fatalf("resumed = %+v", res)
	}
	if len(r.sink.of("disconnected")) != 0 {
		t.Fatal("a held session was logged as ended")
	}
	game.Close()
	if end := r.ended(1); end.Session != start.Session || end.IP != "203.0.113.9" {
		t.Fatalf("disconnected = %+v", end)
	}
}

func TestIdleExpiryLogsTheEndForAGuest(t *testing.T) {
	rig := newRig(t, nil)
	sink := &memSink{}
	rig.b.SetEventSink(sink)
	advance := rig.clock()
	code, c, _ := rig.guest(site, "human", "laptop")
	if code != 0 {
		t.Fatal(code)
	}
	echoes(t, c, "look\r\n")
	advance(61 * time.Minute)
	eventually(t, "the end to be logged", func() bool { return len(sink.of("disconnected")) == 1 })
	start, end, idle := sink.of("connected")[0], sink.of("disconnected")[0], sink.of("expired")[0]
	if !strings.HasPrefix(end.User, "guest:") || end.User != start.User || end.Session != start.Session || idle.Session != start.Session {
		t.Fatalf("connected %+v\nexpired %+v\ndisconnected %+v", start, idle, end)
	}
	if end.Reason != "closed after a while with no activity" {
		t.Fatalf("reason %q", end.Reason)
	}
}

func TestSessionEventsHoldNothingThatWasTyped(t *testing.T) {
	r := newLoggedRelay(t, nil)
	c := r.dial("d1")
	game := r.game()
	r.connected()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageBinary, []byte("connect alice hunter2\r\n")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64)
	_ = game.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := game.Read(buf); err != nil {
		t.Fatal(err)
	}
	if _, err := game.Write([]byte("a secret room\r\n")); err != nil {
		t.Fatal(err)
	}
	readText(t, c)
	game.Close()
	r.ended(1)
	raw, _ := json.Marshal(r.sink.list)
	for _, s := range []string{"hunter2", "alice", "secret room"} {
		if strings.Contains(string(raw), s) {
			t.Fatalf("the event log holds %q: %s", s, raw)
		}
	}
}

func TestSessionFieldsReachTheEventsMap(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ID = "r1"
	d := &eventDrain{b: NewBridge(cfg, nil)}
	rec := d.record(Event{Kind: "disconnected", IP: "198.51.100.7", Session: "abc", Game: "203.0.113.5:4201", Local: "192.0.2.2:" + strconv.Itoa(51234), Reason: "closed by the player", Host: "mud.example.org", Port: 4201}, []byte("x"))
	var got map[string]any
	if err := json.Unmarshal(rec["detail"].(json.RawMessage), &got); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]any{"ip": "198.51.100.7", "session": "abc", "game_addr": "203.0.113.5:4201", "local_addr": "192.0.2.2:51234", "reason": "closed by the player", "seconds": float64(0)} {
		if got[k] != want {
			t.Fatalf("detail[%q] = %v, want %v (%v)", k, got[k], want, got)
		}
	}
}
