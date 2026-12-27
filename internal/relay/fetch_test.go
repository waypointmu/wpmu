// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuf) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

const signedQuery = "e=1&u=2&k=SECRETSIGNATURE"

// fetchAnswer is what one fetch socket gave: the bytes, and the error it ended with ("" done).
type fetchAnswer struct {
	data       []byte
	selfSigned bool
	err        string
}

func (rig *platformRig) dialFetch(token string) (*websocket.Conn, error) {
	return rig.dialFetchFrom(token, "")
}

// dialFetchFrom is dialFetch from another address, on a relay that trusts its proxy.
func (rig *platformRig) dialFetchFrom(token, from string) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u := "ws" + strings.TrimPrefix(rig.relay.URL, "http") + "/telnet?fetch=1&host=127.0.0.1&port=" + strconv.Itoa(rig.port)
	c, _, err := websocket.Dial(ctx, u, &websocket.DialOptions{Subprotocols: []string{"telnet"}, HTTPHeader: http.Header{"Origin": {site}, "X-Forwarded-For": {from}}})
	if err != nil {
		return nil, err
	}
	rig.t.Cleanup(func() { c.CloseNow() })
	c.SetReadLimit(1 << 20)
	if err := c.Write(ctx, websocket.MessageText, []byte(`{"type":"auth","token":"`+token+`"}`)); err != nil {
		return nil, err
	}
	_, p, err := c.Read(ctx)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(string(p), `"fetch":1`) {
		rig.t.Fatalf("auth answer %s", p)
	}
	return c, nil
}

func (rig *platformRig) fetch(token, address, sum string, size int) fetchAnswer {
	rig.t.Helper()
	c, err := rig.dialFetch(token)
	if err != nil {
		return fetchAnswer{err: err.Error()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ask, _ := json.Marshal(fetchAsk{"fetch", address, sum, int64(size)})
	if err := c.Write(ctx, websocket.MessageText, ask); err != nil {
		rig.t.Fatal(err)
	}
	var a fetchAnswer
	for {
		typ, p, err := c.Read(ctx)
		if err != nil {
			a.err = err.Error()
			return a
		}
		if typ == websocket.MessageBinary {
			if len(p) > fetchChunk {
				rig.t.Fatalf("a frame of %d", len(p))
			}
			a.data = append(a.data, p...)
			continue
		}
		var m struct {
			OK         *bool  `json:"ok"`
			Done       bool   `json:"done"`
			SelfSigned bool   `json:"self_signed"`
			Error      string `json:"error"`
		}
		if err := json.Unmarshal(p, &m); err != nil {
			rig.t.Fatal(err)
		}
		switch {
		case m.Done:
			return a
		case m.OK != nil && !*m.OK:
			a.err = m.Error
			return a
		}
		a.selfSigned = m.SelfSigned
	}
}

type webGame struct {
	srv  *httptest.Server
	blob []byte
	sum  string
	// hold, when set, stops the answer after the first chunk until it is closed
	hold, gone chan struct{}
	redirect   bool
	seen       http.Header
}

func newWebGame(t *testing.T) *webGame {
	g := &webGame{blob: bytes.Repeat([]byte("package!"), 20000)}
	s := sha256.Sum256(g.blob)
	g.sum = hex.EncodeToString(s[:])
	g.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.seen = r.Header.Clone()
		if g.redirect {
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(g.blob)))
		if g.hold != nil {
			w.Write(g.blob[:fetchChunk])
			w.(http.Flusher).Flush()
			select {
			case <-g.hold:
			case <-r.Context().Done():
				g.gone <- struct{}{}
				return
			}
			w.Write(g.blob[fetchChunk:])
			return
		}
		w.Write(g.blob)
	}))
	t.Cleanup(g.srv.Close)
	return g
}

func (g *webGame) url() string {
	return g.srv.URL + "/gnext/blob/" + g.sum + ".mudcpk?" + signedQuery
}

// playing is a rig with a signed-in player who has a game open.
func playing(t *testing.T, logs ...*syncBuf) (*platformRig, string, *websocket.Conn) {
	rig := newRig(t, nil)
	for _, l := range logs { // before anything connects
		rig.b.log = slog.New(slog.NewTextHandler(l, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	rig.account("p1", "")
	tok := rig.token("p1", nil)
	code, game := rig.connect(site, tok, "dev1")
	if code != 0 {
		t.Fatal("not admitted", code)
	}
	return rig, tok, game
}

func TestFetch(t *testing.T) {
	logs := &syncBuf{}
	rig, tok, _ := playing(t, logs)
	g := newWebGame(t)

	a := rig.fetch(tok, g.url(), g.sum, len(g.blob))
	if a.err != "" || !bytes.Equal(a.data, g.blob) || !a.selfSigned {
		t.Fatalf("err %q, %d bytes, self signed %v", a.err, len(a.data), a.selfSigned)
	}
	for _, h := range []string{"Cookie", "Authorization", "X-Forwarded-For", "Origin", "Accept-Encoding"} {
		if g.seen.Get(h) != "" {
			t.Errorf("sent %s", h)
		}
	}

	other := "https://example.org/gnext/blob/" + g.sum + ".mudcpk?" + signedQuery
	bad := []struct{ name, url, sum, want string }{
		{"host", other, g.sum, "not on the game's host"},
		{"http", "http" + strings.TrimPrefix(g.url(), "https"), g.sum, "https"},
		{"path", g.srv.URL + "/gnext/blob/../x?" + signedQuery, g.sum, "not a package"},
		{"hash in path", g.url(), strings.Repeat("0", 64), "not a package"},
		{"escaped", g.srv.URL + "/gnext%2Fblob/" + g.sum + ".mudcpk", g.sum, "not a package"},
		{"user", "https://u:p@127.0.0.1/gnext/blob/" + g.sum + ".mudcpk", g.sum, "https"},
	}
	for _, c := range bad {
		if a := rig.fetch(tok, c.url, c.sum, len(g.blob)); !strings.Contains(a.err, c.want) || len(a.data) != 0 {
			t.Errorf("%s: %q", c.name, a.err)
		}
	}
	if a := rig.fetch(tok, g.url(), g.sum, len(g.blob)+1); !strings.Contains(a.err, "size differs") {
		t.Errorf("size: %q", a.err)
	}
	wrong := strings.Repeat("a", 64)
	if a := rig.fetch(tok, g.srv.URL+"/gnext/blob/"+wrong+".mudcpk", wrong, len(g.blob)); !strings.Contains(a.err, "bytes differ") {
		t.Errorf("hash: %q", a.err)
	}
	g.redirect = true
	if a := rig.fetch(tok, g.url(), g.sum, len(g.blob)); !strings.Contains(a.err, "302") {
		t.Errorf("redirect: %q", a.err)
	}
	g.redirect = false

	gone := httptest.NewTLSServer(http.NotFoundHandler())
	address := gone.URL + "/gnext/blob/" + g.sum + ".mudcpk?" + signedQuery
	gone.Close()
	if a := rig.fetch(tok, address, g.sum, len(g.blob)); a.err == "" || strings.Contains(a.err, "SECRET") {
		t.Errorf("unreachable: %q", a.err)
	}
	if s := logs.String(); strings.Contains(s, "SECRET") || strings.Contains(s, "k=") || !strings.Contains(s, "fetched a package") {
		t.Errorf("log: %s", s)
	}

	rig.account("p2", "")
	if a := rig.fetch(rig.token("p2", nil), g.url(), g.sum, len(g.blob)); !strings.Contains(a.err, "no game open") {
		t.Errorf("no session: %q", a.err)
	}
	if a := rig.fetch("nonsense", g.url(), g.sum, len(g.blob)); a.err == "" {
		t.Error("a bad token was taken")
	}
}

// A download that is stuck holds up no game text, and ends when the client leaves.
func TestFetchDoesNotBlockAndCancels(t *testing.T) {
	rig, tok, game := playing(t)
	g := newWebGame(t)
	g.hold, g.gone = make(chan struct{}), make(chan struct{}, 4)
	defer close(g.hold)
	ask, _ := json.Marshal(fetchAsk{"fetch", g.url(), g.sum, int64(len(g.blob))})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var open []*websocket.Conn
	for range 2 {
		c, err := rig.dialFetch(tok)
		if err != nil {
			t.Fatal(err)
		}
		c.Write(ctx, websocket.MessageText, ask)
		c.Read(ctx) // ok
		if typ, _, err := c.Read(ctx); err != nil || typ != websocket.MessageBinary {
			t.Fatal("no first chunk", err)
		}
		open = append(open, c)
	}
	if a := rig.fetch(tok, g.url(), g.sum, len(g.blob)); !strings.Contains(a.err, "at once") {
		t.Errorf("third at once: %q", a.err)
	}
	echoes(t, game, "look\r\n")
	for _, c := range open {
		c.CloseNow()
	}
	for range 2 {
		select {
		case <-g.gone:
		case <-time.After(5 * time.Second):
			t.Fatal("the download went on after the client left")
		}
	}
}

func TestFetchLimits(t *testing.T) {
	var l fetchLimiter
	now := time.Now()
	take := func(who string, size int64, caps fetchCaps) string {
		done, why := l.start(who, size, caps, now)
		if done != nil {
			done()
		}
		return why
	}
	for i := range fetchGuestCaps.files {
		if why := take("g", 1, fetchGuestCaps); why != "" {
			t.Fatal(i, why)
		}
	}
	if take("g", 1, fetchGuestCaps) == "" {
		t.Error("the file limit")
	}
	for range 4 {
		take("u", 16<<20, fetchUserCaps)
	}
	if !strings.Contains(take("u", 1, fetchUserCaps), "hour") {
		t.Error("the byte limit")
	}
	now = now.Add(fetchBytesPer)
	if why := take("u", 1, fetchUserCaps); why != "" {
		t.Error("after an hour:", why)
	}
	var held []func()
	for i := range fetchBusy {
		done, why := l.start(fmt.Sprint("p", i), 1, fetchUserCaps, now)
		if why != "" {
			t.Fatal(why)
		}
		held = append(held, done)
	}
	if !strings.Contains(take("one more", 1, fetchUserCaps), "busy") {
		t.Error("the relay's limit")
	}
	for _, f := range held {
		f()
	}
	u, _ := url.Parse("https://x/?" + signedQuery)
	if strings.Contains(hideQuery("get "+u.String(), u), "SECRET") {
		t.Error("query shown")
	}
}

// A guest may fetch too, and every admitting answer says the relay can.
func TestFetchGuestAndAnnounce(t *testing.T) {
	rig := newRig(t, nil)
	g := newWebGame(t)
	code, _, pass := rig.guest(site, "human", "dev9")
	if code != 0 || pass == "" {
		t.Fatal("no guest", code)
	}
	if a := rig.fetch(pass, g.url(), g.sum, len(g.blob)); a.err != "" || len(a.data) != len(g.blob) {
		t.Fatal(a.err)
	}
}

// The certificate is looked at once for a game connection, and again for the next one.
func TestFetchProbe(t *testing.T) {
	rig, tok, game := playing(t)
	g := newWebGame(t)
	probe := func(address string) string {
		c, err := rig.dialFetch(tok)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ask, _ := json.Marshal(fetchAsk{Type: "probe", URL: address})
		c.Write(ctx, websocket.MessageText, ask)
		_, p, err := c.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return string(p)
	}
	want := func(address, part string) {
		t.Helper()
		if got := probe(address); !strings.Contains(got, part) {
			t.Errorf("%s: %s", address, got)
		}
	}
	want(g.srv.URL+"/", `"trusted":false`)
	roots := x509.NewCertPool()
	roots.AddCert(g.srv.Certificate())
	rig.b.fetchRoots = roots
	want(g.srv.URL+"/", `"trusted":false`) // the same connection: not looked at again
	want("https://example.org/", "not on the game's host")
	echoes(t, game, "look\r\n")

	game.Close(websocket.StatusNormalClosure, "")
	time.Sleep(200 * time.Millisecond)
	want(g.srv.URL+"/", "no game open")
	code, again := rig.connect(site, tok, "dev1")
	if code != 0 {
		t.Fatal(code)
	}
	echoes(t, again, "look\r\n")
	want(g.srv.URL+"/", `"trusted":true`)
}

// With every download stuck at the caps, and probes of a web server that never answers on every
// other fetch socket, a new player still signs in, connects and trades text at once, and one
// download too many is refused at once, not queued.
func TestFetchStallsBlockNobody(t *testing.T) {
	rig := newRig(t, func(c *Config) {
		_, local, _ := net.ParseCIDR("127.0.0.1/32")
		c.TrustedProxies = []*net.IPNet{local}
		c.MaxPerIP = 100 // the games all come from this one address
	})
	g := newWebGame(t)
	g.hold, g.gone = make(chan struct{}), make(chan struct{}, 32)
	defer close(g.hold)
	silent, err := net.Listen("tcp", "127.0.0.1:0") // takes connections and says nothing
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	var mu sync.Mutex
	var taken []net.Conn
	go func() {
		for {
			c, err := silent.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			taken = append(taken, c)
			mu.Unlock()
		}
	}()
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range taken {
			c.Close()
		}
	}()

	player := func(i int) (string, *websocket.Conn) {
		sub := fmt.Sprint("p", i)
		rig.account(sub, "")
		tok := rig.token(sub, nil)
		code, game := rig.connect(site, tok, fmt.Sprint("dev", i))
		if code != 0 {
			t.Fatal("not admitted", code)
		}
		return tok, game
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	start := func(tok, from string, ask fetchAsk) *websocket.Conn {
		c, err := rig.dialFetchFrom(tok, from)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(ask)
		if err := c.Write(ctx, websocket.MessageText, b); err != nil {
			t.Fatal(err)
		}
		return c
	}
	var tokens []string
	var games []*websocket.Conn
	for i := range fetchBusy {
		tok, game := player(i)
		tokens, games = append(tokens, tok), append(games, game)
	}
	get := fetchAsk{"fetch", g.url(), g.sum, int64(len(g.blob))}
	for i := range fetchBusy { // two each for four players: every place taken, none of it read
		start(tokens[i/2], fmt.Sprintf("10.0.0.%d", i/2), get)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		rig.b.fetches.mu.Lock()
		busy := rig.b.fetches.busy
		rig.b.fetches.mu.Unlock()
		if busy == fetchBusy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("downloads running:", busy)
		}
		time.Sleep(10 * time.Millisecond)
	}
	probe := fetchAsk{Type: "probe", URL: "https://" + silent.Addr().String() + "/"}
	for i := range fetchSockets - fetchBusy - 2 { // two sockets stay for the refusals below
		start(tokens[i%fetchBusy], fmt.Sprintf("10.0.1.%d", i%4), probe)
	}

	at := time.Now()
	_, game := player(100)
	echoes(t, game, "look\r\n")
	echoes(t, games[0], "say still here\r\n")
	fresh := time.Since(at)
	at = time.Now()
	c := start(tokens[7], "10.0.2.1", get)
	_, p, err := c.Read(ctx)
	if err != nil || !strings.Contains(string(p), "busy") {
		t.Fatalf("one too many: %s %v", p, err)
	}
	refused := time.Since(at)
	t.Logf("sign in, connect and two round trips: %v; refusal: %v", fresh, refused)
	if fresh > 2*time.Second || refused > 2*time.Second {
		t.Errorf("held up: %v, %v", fresh, refused)
	}
}
