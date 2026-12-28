// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const site = "https://play.example.org"

// platformRig is a relay in jwt mode with a fake auth server, a fake backend and an echo game.
type platformRig struct {
	t        *testing.T
	priv     ed25519.PrivateKey
	b        *Bridge
	relay    *httptest.Server
	port     int
	accounts sync.Map // sub -> JSON row
	mode     atomic.Value
	worlds   atomic.Value // JSON answer for any worlds lookup
	group    atomic.Value // JSON answer for any groups lookup
	down     atomic.Bool
}

func newRig(t *testing.T, mod func(*Config)) *platformRig {
	t.Helper()
	rig := &platformRig{t: t}
	rig.mode.Store("anonymous")
	rig.worlds.Store(`[]`)
	rig.group.Store(`[]`)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	rig.priv = priv
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rig.down.Load() {
			http.Error(w, "down", 503)
			return
		}
		switch r.URL.Path {
		case "/jwks":
			json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{"kty": "OKP", "crv": "Ed25519", "kid": "k1", "x": base64.RawURLEncoding.EncodeToString(pub)}}})
		case "/account":
			if row, ok := rig.accounts.Load(r.URL.Query().Get("sub")); ok {
				w.Write([]byte("[" + row.(string) + "]"))
			} else {
				w.Write([]byte("[]"))
			}
		case "/setting":
			json.NewEncoder(w).Encode([]any{map[string]string{"name": "access_mode", "value": rig.mode.Load().(string)}})
		case "/world":
			w.Write([]byte(rig.worlds.Load().(string)))
		case "/group":
			w.Write([]byte(rig.group.Load().(string)))
		case "/captcha":
			ok := r.FormValue("secret") == "turnstile-secret" && r.FormValue("response") == "human"
			json.NewEncoder(w).Encode(map[string]bool{"success": ok})
		}
	}))
	t.Cleanup(backend.Close)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				buf := make([]byte, 256)
				for {
					n, err := c.Read(buf)
					if err != nil {
						return
					}
					c.Write(buf[:n])
				}
			}()
		}
	}()
	rig.port = ln.Addr().(*net.TCPAddr).Port

	allow := []string{strings.TrimPrefix(backend.URL, "http://")}
	cfg := DefaultConfig()
	cfg.Enabled, cfg.AllowAny, cfg.AllowLocal = true, true, true
	cfg.Auth, cfg.JWKS, cfg.MapAllow, cfg.Origins = AuthJWT, backend.URL+"/jwks", allow, []string{site}
	cfg.CaptchaSecret, cfg.CaptchaURL = "turnstile-secret", backend.URL+"/captcha"
	if mod != nil {
		mod(&cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	reg := NewMapRegistry()
	for role, path := range map[string]string{"accounts": "/account?sub=%{key}", "policy": "/setting?name=%{key}", "worlds": "/world?addr=%{key}", "groups": "/group?name=%{key}"} {
		m, err := NewRoleMap(MapDecl{Name: role, Kind: "rest", Method: "GET", Target: backend.URL + path, TTL: time.Millisecond, Allow: allow}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var tick atomic.Int64 // each reading of the clock is an hour later, so every lookup asks the backend
		m.now = func() time.Time { return time.Now().Add(time.Duration(tick.Add(1)) * time.Hour) }
		reg.Set(m)
	}
	rig.b = NewBridge(cfg, nil)
	rig.b.SetMaps(reg)
	rig.relay = httptest.NewServer(rig.b.Handler())
	t.Cleanup(rig.relay.Close)
	return rig
}

func (rig *platformRig) account(sub, extra string) {
	rig.accounts.Store(sub, `{"sub":"`+sub+`","may_connect":true,"enabled":true`+extra+`}`)
}

func (rig *platformRig) token(sub string, mod func(map[string]any)) string {
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	claims := map[string]any{"sub": sub, "aud": "authenticated", "role": "authenticated", "exp": time.Now().Add(time.Hour).Unix()}
	if mod != nil {
		mod(claims)
	}
	body := enc(map[string]string{"alg": "EdDSA", "kid": "k1"}) + "." + enc(claims)
	return body + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(rig.priv, []byte(body)))
}

// connect opens the bridge from origin ("" sends none, as a desktop does), sends token, and
// reports the close code the relay answered with, or 0 and the open socket if it was admitted.
func (rig *platformRig) connect(origin, token, device string) (websocket.StatusCode, *websocket.Conn) {
	rig.t.Helper()
	code, c, _ := rig.open(origin, `{"type":"auth","token":"`+token+`"}`, device)
	return code, c
}

// guest asks for a new guest pass with the given CAPTCHA answer.
func (rig *platformRig) guest(origin, captcha, device string) (websocket.StatusCode, *websocket.Conn, string) {
	rig.t.Helper()
	return rig.open(origin, `{"type":"auth","guest":true,"captcha":"`+captcha+`"}`, device)
}

func (rig *platformRig) open(origin, first, device string) (websocket.StatusCode, *websocket.Conn, string) {
	rig.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	opts := &websocket.DialOptions{Subprotocols: []string{"telnet"}, HTTPHeader: http.Header{}}
	if origin != "" {
		opts.HTTPHeader.Set("Origin", origin)
	}
	u := "ws" + strings.TrimPrefix(rig.relay.URL, "http") + "/telnet?host=127.0.0.1&port=" + strconv.Itoa(rig.port) + "&device=" + device
	c, resp, err := websocket.Dial(ctx, u, opts)
	if err != nil {
		if resp != nil {
			return websocket.StatusCode(resp.StatusCode), nil, ""
		}
		rig.t.Fatal(err)
	}
	rig.t.Cleanup(func() { c.CloseNow() })
	if err := c.Write(ctx, websocket.MessageText, []byte(first)); err != nil {
		rig.t.Fatal(err)
	}
	typ, p, err := c.Read(ctx)
	if err != nil {
		return websocket.CloseStatus(err), nil, ""
	}
	var ok struct {
		Type  string
		OK    bool
		Guest string `json:"guest_token"`
	}
	if typ != websocket.MessageText || json.Unmarshal(p, &ok) != nil || ok.Type != "auth" || !ok.OK {
		rig.t.Fatalf("first answer: %v %q", typ, p)
	}
	return 0, c, ok.Guest
}

func echoes(t *testing.T, c *websocket.Conn, text string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageBinary, []byte(text)); err != nil {
		t.Fatal(err)
	}
	_, p, err := c.Read(ctx)
	if err != nil || string(p) != text {
		t.Fatalf("echo: %q %v", p, err)
	}
}

func TestJWTWhoMayConnect(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	rig.accounts.Store("banned", `{"sub":"banned","may_connect":false,"reason":"banned"}`)
	rig.account("old", `,"expires":"2001-01-01T00:00:00Z"`)
	cases := []struct {
		name, origin, token string
		want                websocket.StatusCode
	}{
		{"signed in, on the site", site, rig.token("alice", nil), 0},
		{"a GoTrue anonymous token", site, rig.token("g1", func(c map[string]any) { c["is_anonymous"] = true }), StatusSignIn},
		{"a made-up guest pass", site, "wpg_0123456789", StatusSignIn},
		{"no token", site, "", StatusSignIn},
		{"garbage", site, "a.b.c", StatusSignIn},
		{"expired token", site, rig.token("alice", func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }), StatusSignIn},
		{"token for another service", site, rig.token("alice", func(c map[string]any) { c["aud"] = "other" }), StatusSignIn},
		{"a service role token", site, rig.token("alice", func(c map[string]any) { c["role"] = "service_role" }), StatusSignIn},
		{"account may not connect", site, rig.token("banned", nil), StatusNotAllowed},
		{"account expired", site, rig.token("old", nil), StatusNotAllowed},
		{"no such account", site, rig.token("nobody", nil), StatusNotAllowed},
		{"desktop is off, no origin", "", rig.token("alice", nil), 403},
		{"desktop is off, another site", "https://evil.example", rig.token("alice", nil), 403},
	}
	for i, tc := range cases {
		if got, _ := rig.connect(tc.origin, tc.token, "d"+strconv.Itoa(i)); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestJWTSignatureMustBeOurs(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	good := rig.token("alice", nil)
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	body := good[:strings.LastIndex(good, ".")]
	forged := body + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(other, []byte(body)))
	none := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`)) + "." + strings.Split(good, ".")[1] + "."
	for _, tok := range []string{forged, none} {
		if got, _ := rig.connect(site, tok, "d"); got != StatusSignIn {
			t.Errorf("%s...: %d", tok[:20], got)
		}
	}
}

func TestJWTAccessModeRequired(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	rig.mode.Store("required")
	if got, _, _ := rig.guest(site, "human", "d1"); got != StatusSignIn {
		t.Fatalf("guest in required mode: %d", got)
	}
	if got, _ := rig.connect(site, rig.token("alice", nil), "d2"); got != 0 {
		t.Fatalf("account in required mode: %d", got)
	}
}

func TestJWTDesktopSwitch(t *testing.T) {
	rig := newRig(t, func(c *Config) { c.Desktop = true })
	rig.account("alice", "")
	if got, c := rig.connect("", rig.token("alice", nil), "d1"); got != 0 {
		t.Fatalf("signed-in desktop with the switch on: %d", got)
	} else {
		echoes(t, c, "look\r\n")
	}
	if got, _, _ := rig.guest("", "human", "d2"); got != StatusNotAllowed {
		t.Fatalf("a new guest off the site: %d", got)
	}
	code, _, pass := rig.guest(site, "human", "d4")
	if code != 0 {
		t.Fatalf("a guest on the site: %d", code)
	}
	if got, _ := rig.connect("", pass, "d5"); got != StatusNotAllowed {
		t.Fatalf("a guest pass used off the site: %d", got)
	}
	if got, _ := rig.connect("", "", "d3"); got != StatusSignIn {
		t.Fatalf("a desktop with no token: %d", got)
	}
}

func TestJWTBackendDownRefusesNewButKeepsSessions(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	got, c := rig.connect(site, rig.token("alice", nil), "d1")
	if got != 0 {
		t.Fatal(got)
	}
	rig.down.Store(true)
	if got, _ := rig.connect(site, rig.token("alice", nil), "d2"); got != websocket.StatusTryAgainLater {
		t.Fatalf("new connection with the backend down: %d", got)
	}
	rig.b.recheckSessions(context.Background())
	echoes(t, c, "still here\r\n")
}

func TestJWTRecheckEndsADisabledAccount(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	got, c := rig.connect(site, rig.token("alice", nil), "d1")
	if got != 0 {
		t.Fatal(got)
	}
	echoes(t, c, "hi\r\n")
	rig.accounts.Store("alice", `{"sub":"alice","may_connect":false,"reason":"disabled by an admin"}`)
	rig.b.recheckSessions(context.Background())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, _, err := c.Read(ctx); websocket.CloseStatus(err) != StatusNotAllowed {
		t.Fatalf("after being disabled: %v", err)
	}
	if n := len(rig.b.Sessions()); n != 0 {
		t.Fatalf("%d sessions left", n)
	}
}

func TestJWTAccountLimits(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("one", `,"max_sessions":1`)
	rig.account("zero", `,"max_sessions":0`)
	if got, _ := rig.connect(site, rig.token("one", nil), "d1"); got != 0 {
		t.Fatal(got)
	}
	if got, _ := rig.connect(site, rig.token("one", nil), "d2"); got != 0 {
		// admitted by sign-in; the session limit answers next
		t.Fatalf("second: %d", got)
	}
	time.Sleep(200 * time.Millisecond)
	if n := len(rig.b.Sessions()); n != 1 {
		t.Fatalf("max_sessions=1 gave %d sessions", n)
	}
	rig.connect(site, rig.token("zero", nil), "d3")
	time.Sleep(200 * time.Millisecond)
	if n := len(rig.b.Sessions()); n != 1 {
		t.Fatalf("max_sessions=0 opened a session")
	}
}

func TestJWTAnotherPlayerCannotResumeASession(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	rig.account("mallory", "")
	_, a := rig.connect(site, rig.token("alice", nil), "shared")
	echoes(t, a, "hi\r\n")
	_, m := rig.connect(site, rig.token("mallory", nil), "shared")
	echoes(t, m, "mine\r\n")
	if n := len(rig.b.Sessions()); n != 2 {
		t.Fatalf("same device id, two players: %d sessions, want 2", n)
	}
	echoes(t, a, "still alice\r\n")
}

func TestJWTTokenRefreshMustBeTheSamePlayer(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	_, c := rig.connect(site, rig.token("alice", nil), "d1")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c.Write(ctx, websocket.MessageText, []byte(`{"type":"auth","token":"`+rig.token("alice", nil)+`"}`))
	echoes(t, c, "after refresh\r\n")
	c.Write(ctx, websocket.MessageText, []byte(`{"type":"auth","token":"`+rig.token("mallory", nil)+`"}`))
	if _, _, err := c.Read(ctx); websocket.CloseStatus(err) != StatusSignIn {
		t.Fatalf("a refresh with another player's token: %v", err)
	}
}

func TestJWTCatalogOnly(t *testing.T) {
	rig := newRig(t, func(c *Config) { c.AllowAny, c.AllowCatalog = false, true })
	rig.account("alice", "")
	if got, _ := rig.connect(site, rig.token("alice", nil), "d1"); got != StatusNotAllowed {
		t.Fatalf("a game that is not listed: %d", got)
	}
	rig.worlds.Store(`[{"id":"w1","host":"127.0.0.1","port":` + strconv.Itoa(rig.port) + `,"forward":"off"}]`)
	if got, c := rig.connect(site, rig.token("alice", nil), "d2"); got != 0 {
		t.Fatalf("a listed game: %d", got)
	} else {
		echoes(t, c, "look\r\n")
	}
}

func TestJWTGuestsCatalogOnlySetting(t *testing.T) {
	rig := newRig(t, func(c *Config) { c.AnonCatalogOnly = true })
	rig.account("alice", "")
	if got, _, _ := rig.guest(site, "human", "d1"); got != StatusNotAllowed {
		t.Fatalf("guest, unlisted game: %d", got)
	}
	if got, _ := rig.connect(site, rig.token("alice", nil), "d2"); got != 0 {
		t.Fatalf("an account is not held to the guest setting: %d", got)
	}
}

func TestEventDrainWaitsForTheBackendAndResumes(t *testing.T) {
	var down atomic.Bool
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down.Load() {
			http.Error(w, "down", 503)
			return
		}
		var b struct{ Kind string }
		json.NewDecoder(r.Body).Decode(&b)
		mu.Lock()
		got = append(got, b.Kind)
		mu.Unlock()
	}))
	defer srv.Close()
	m, err := NewRoleMap(MapDecl{Name: "events", Kind: "rest", Method: "POST", Target: srv.URL, Write: true,
		Body: `{"kind":"%{kind}"}`, Allow: []string{strings.TrimPrefix(srv.URL, "http://")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "events.jsonl")
	sink, err := OpenEventLog(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.EventLog, cfg.ID = path, "eu-1"
	b := NewBridge(cfg, nil)
	reg := NewMapRegistry()
	reg.Set(m)
	b.SetMaps(reg)
	b.SetEventSink(sink)
	d := &eventDrain{b: b, path: path}

	b.record(Event{Kind: "connected"})
	down.Store(true)
	d.run(context.Background())
	if _, err := os.Stat(path + ".sent"); err == nil {
		t.Fatal("the position moved although nothing was sent")
	}
	b.record(Event{Kind: "refused"})
	down.Store(false)
	d.run(context.Background())
	b.record(Event{Kind: "kicked"})
	d.run(context.Background())
	d.run(context.Background())
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(got, ",") != "connected,refused,kicked" {
		t.Fatalf("sent %v", got)
	}
}

func TestJWTConfigFailsClosed(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"a typo in relay_auth": {"relay": "on", "relay_allow": "any", "relay_auth": "jtw"},
		"jwt without keys":     {"relay": "on", "relay_allow": "any", "relay_auth": "jwt", "relay_origin_allow": site},
		"jwt without a site":   {"relay": "on", "relay_allow": "any", "relay_auth": "jwt", "relay_jwks": "https://a.example/jwks"},
		"catalog without jwt":  {"relay": "on", "relay_allow": "catalog"},
	} {
		c, _ := ConfigFromVarsMap(vars)
		if c.Validate() == nil {
			t.Errorf("%s: the relay would start", name)
		}
	}
}

func TestGuestNeedsToPassTheCaptcha(t *testing.T) {
	rig := newRig(t, nil)
	for captcha, want := range map[string]websocket.StatusCode{"": StatusSignIn, "robot": StatusSignIn, "human": 0} {
		if got, _, _ := rig.guest(site, captcha, "d-"+captcha); got != want {
			t.Errorf("captcha %q: %d, want %d", captcha, got, want)
		}
	}
}

func TestGuestCaptchaFailsClosed(t *testing.T) {
	rig := newRig(t, func(c *Config) { c.CaptchaSecret = "" })
	if got, _, _ := rig.guest(site, "human", "d1"); got != websocket.StatusTryAgainLater {
		t.Fatalf("no secret configured: %d", got)
	}
	rig = newRig(t, nil)
	rig.b.cfg.CaptchaURL = "http://127.0.0.1:1/nowhere"
	if got, _, _ := rig.guest(site, "human", "d1"); got != websocket.StatusTryAgainLater {
		t.Fatalf("the verifier cannot be reached: %d", got)
	}
	rig = newRig(t, func(c *Config) { c.Captcha = false })
	if got, _, _ := rig.guest(site, "", "d1"); got != 0 {
		t.Fatalf("relay_captcha=off: %d", got)
	}
}

func TestGuestPassResumesTheSameSession(t *testing.T) {
	rig := newRig(t, nil)
	code, c, pass := rig.guest(site, "human", "laptop")
	if code != 0 || !strings.HasPrefix(pass, "wpg_") {
		t.Fatalf("%d %q", code, pass)
	}
	echoes(t, c, "look\r\n")
	id := rig.b.Sessions()[0].ID
	c.CloseNow() // the lid closes
	time.Sleep(300 * time.Millisecond)
	code, c2 := rig.connect(site, pass, "laptop")
	if code != 0 {
		t.Fatalf("coming back with the pass: %d", code)
	}
	echoes(t, c2, "still me\r\n")
	if list := rig.b.Sessions(); len(list) != 1 || list[0].ID != id {
		t.Fatalf("not the same game session: %+v", list)
	}
	code, c3, other := rig.guest(site, "human", "laptop")
	if code != 0 || other == pass {
		t.Fatalf("second guest: %d", code)
	}
	echoes(t, c3, "someone else\r\n")
	if n := len(rig.b.Sessions()); n != 2 {
		t.Fatalf("another guest with the same device id got the first one's session (%d sessions)", n)
	}
}

func TestGuestLimitsComeFromTheAnonymousGroup(t *testing.T) {
	rig := newRig(t, nil)
	rig.group.Store(`[{"name":"anonymous","max_sessions":0}]`)
	_, _, _ = rig.guest(site, "human", "d1")
	time.Sleep(200 * time.Millisecond)
	if n := len(rig.b.Sessions()); n != 0 {
		t.Fatalf("max_sessions=0 for guests opened %d sessions", n)
	}
	rig.group.Store(`[{"name":"anonymous","max_sessions":2,"idle":7}]`)
	rig.b.mu.Lock()
	rig.b.people = map[string]*person{}
	rig.b.mu.Unlock()
	if code, c, _ := rig.guest(site, "human", "d2"); code != 0 {
		t.Fatal(code)
	} else {
		echoes(t, c, "hi\r\n")
	}
	rig.b.mu.Lock()
	defer rig.b.mu.Unlock()
	for _, p := range rig.b.people {
		if p.idle != 7*time.Second {
			t.Fatalf("idle = %v, want the group's 7s", p.idle)
		}
	}
}

// clock lets a test move the relay's idea of the time.
func (rig *platformRig) clock() (advance func(time.Duration)) {
	var offset atomic.Int64
	rig.b.mu.Lock()
	rig.b.now = func() time.Time { return time.Now().Add(time.Duration(offset.Load())) }
	rig.b.mu.Unlock()
	return func(d time.Duration) {
		offset.Add(int64(d))
		rig.b.expireIdle()
	}
}

func TestIdleGuestIsClosedAndTheirPassDies(t *testing.T) {
	rig := newRig(t, nil)
	advance := rig.clock()
	code, c, pass := rig.guest(site, "human", "laptop")
	if code != 0 {
		t.Fatal(code)
	}
	echoes(t, c, "look\r\n")
	advance(59 * time.Minute)
	echoes(t, c, "still on\r\n")
	advance(2 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, _, err := c.Read(ctx); websocket.CloseStatus(err) != StatusIdle {
		t.Fatalf("after an hour with no typing: %v", err)
	}
	if n := len(rig.b.Sessions()); n != 0 {
		t.Fatalf("%d games left open", n)
	}
	if got, _ := rig.connect(site, pass, "laptop"); got != StatusSignIn {
		t.Fatalf("the pass still works: %d", got)
	}
}

func TestTypingKeepsAGuestAliveButTrafficDoesNot(t *testing.T) {
	rig := newRig(t, nil)
	advance := rig.clock()
	_, c, _ := rig.guest(site, "human", "laptop")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for i := 0; i < 3; i++ {
		advance(50 * time.Minute)
		if err := c.Write(ctx, websocket.MessageText, []byte(`{"type":"active"}`)); err != nil {
			t.Fatal(err)
		}
		echoes(t, c, "still here\r\n") // also waits until the relay has read the ping
	}
	advance(50 * time.Minute)
	echoes(t, c, "bytes the client sent by itself, and the game answering\r\n")
	advance(15 * time.Minute)
	if _, _, err := c.Read(ctx); websocket.CloseStatus(err) != StatusIdle {
		t.Fatalf("game traffic kept the player alive: %v", err)
	}
}

func TestClosedTabKeepsItsGamesUntilIdle(t *testing.T) {
	rig := newRig(t, nil)
	rig.b.leaveGrace = 50 * time.Millisecond
	advance := rig.clock()
	_, c, pass := rig.guest(site, "human", "laptop")
	echoes(t, c, "look\r\n")
	id := rig.b.Sessions()[0].ID
	go c.Close(websocket.StatusGoingAway, "tab closed")
	time.Sleep(500 * time.Millisecond)
	advance(45 * time.Minute)
	code, c2 := rig.connect(site, pass, "laptop")
	if code != 0 {
		t.Fatalf("back after 45 minutes: %d", code)
	}
	echoes(t, c2, "same game\r\n")
	if list := rig.b.Sessions(); len(list) != 1 || list[0].ID != id {
		t.Fatalf("not the same game connection: %+v", list)
	}
	advance(45 * time.Minute) // coming back counted as doing something
	echoes(t, c2, "still on\r\n")
}

func TestAccountWithNoIdleLimitStaysForever(t *testing.T) {
	rig := newRig(t, nil)
	advance := rig.clock()
	rig.account("bot", `,"idle":0`)
	rig.account("alice", `,"idle":28800`)
	_, bot := rig.connect(site, rig.token("bot", nil), "d1")
	_, alice := rig.connect(site, rig.token("alice", nil), "d2")
	echoes(t, bot, "hello\r\n")
	echoes(t, alice, "hello\r\n")
	advance(9 * time.Hour)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, _, err := alice.Read(ctx); websocket.CloseStatus(err) != StatusIdle {
		t.Fatalf("alice after 9 hours of an 8 hour limit: %v", err)
	}
	advance(24 * 365 * time.Hour)
	echoes(t, bot, "a year later\r\n")
}

func TestGuestPassWithoutOpeningAGame(t *testing.T) {
	rig := newRig(t, nil)
	ask := func(origin, first string) (websocket.StatusCode, string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(rig.relay.URL, "http")+"/telnet?pass=1",
			&websocket.DialOptions{Subprotocols: []string{"telnet"}, HTTPHeader: http.Header{"Origin": {origin}}})
		if err != nil {
			if resp != nil {
				return websocket.StatusCode(resp.StatusCode), ""
			}
			t.Fatal(err)
		}
		defer c.CloseNow()
		c.Write(ctx, websocket.MessageText, []byte(first))
		_, p, err := c.Read(ctx)
		if err != nil {
			return websocket.CloseStatus(err), ""
		}
		var ok struct {
			Guest string `json:"guest_token"`
		}
		json.Unmarshal(p, &ok)
		return 0, ok.Guest
	}
	if code, _ := ask("https://evil.example", `{"type":"auth","guest":true,"captcha":"human"}`); code != 403 {
		t.Fatalf("another website: %d", code)
	}
	if code, _ := ask(site, `{"type":"auth","guest":true,"captcha":"robot"}`); code != StatusSignIn {
		t.Fatalf("a robot: %d", code)
	}
	code, pass := ask(site, `{"type":"auth","guest":true,"captcha":"human"}`)
	if code != 0 || !strings.HasPrefix(pass, "wpg_") {
		t.Fatalf("%d %q", code, pass)
	}
	if n := len(rig.b.Sessions()); n != 0 {
		t.Fatalf("asking for a pass opened %d games", n)
	}
	for _, device := range []string{"a", "b"} {
		if code, c := rig.connect(site, pass, device); code != 0 {
			t.Fatalf("using the pass: %d", code)
		} else {
			echoes(t, c, "look\r\n")
		}
	}
}

// A signed-in player's idle limit starts again when their window goes, so a game left after a long
// quiet spell is still kept for the whole time; a limit made shorter closes nothing on the spot.
func TestAwayTimeCountsFromLeaving(t *testing.T) {
	rig := newRig(t, nil)
	rig.b.leaveGrace = 50 * time.Millisecond
	advance := rig.clock()
	rig.account("alice", `,"idle":28800`)
	_, c := rig.connect(site, rig.token("alice", nil), "d1")
	echoes(t, c, "look\r\n")
	advance(7 * time.Hour)
	go c.Close(websocket.StatusGoingAway, "tab closed")
	time.Sleep(500 * time.Millisecond)
	advance(6 * time.Hour)
	if n := len(rig.b.Sessions()); n != 1 {
		t.Fatalf("6 hours after leaving: %d games", n)
	}
	rig.b.setIdleFor("alice", time.Hour)
	rig.b.expireIdle()
	if n := len(rig.b.Sessions()); n != 1 {
		t.Fatalf("closed as soon as the limit was shortened")
	}
	advance(2 * time.Hour)
	if n := len(rig.b.Sessions()); n != 0 {
		t.Fatalf("%d games left after the shorter limit", n)
	}
}
