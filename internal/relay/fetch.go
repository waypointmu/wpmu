// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// Fetching a game's package for a browser that cannot reach it itself, with relay_auth=jwt:
// <bridge>?fetch=1&host=H&port=P&tls=1. The relay says it can with "fetch":1 in its sign-in reply.
// The socket carries one file and no game traffic: the client signs in as for a game, then sends
//
//	{"type":"fetch","url":"https://H:<webport>/gnext/blob/<sha256>.mudcpk?...","sha256":"...","size":N}
//
// and is answered {"type":"fetch","ok":true,"size":N,"self_signed":bool}, the bytes as binary
// messages, and {"type":"fetch","done":true}; or {"type":"fetch","ok":false,"error":"..."} at any
// point. Or it first asks
//
//	{"type":"probe","url":"https://H:<webport>/"}
//
// whether a browser can use that web server's certificate, answered {"type":"probe","ok":true,
// "trusted":bool}: the relay looks once for each game connection and port and remembers the answer
// with that connection, so a certificate installed since is seen at the next one. Both are only for a player who has a game open at that host, port and TLS setting, only from
// that host, at the address the game connection is to. The query of the URL is the player's signed
// link: it is never logged and never put in an error.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const fetchAnnounce = `,"fetch":1`

const (
	fetchChunk    = 32 << 10
	fetchMaxAsk   = 4 << 10
	fetchHeadWait = 10 * time.Second // connect, TLS and the answer's header
	fetchStall    = 30 * time.Second // one write to the client
	fetchTotal    = 2 * time.Minute
	fetchAskWait  = 10 * time.Second

	fetchBusy      = 8  // downloads at once on the relay
	fetchSockets   = 16 // fetch sockets open at once, signed in or not
	fetchSocketsIP = 4
	fetchFilesPer  = 10 * time.Minute
	fetchBytesPer  = time.Hour

	probePorts = 4 // web ports remembered for one game connection
)

type fetchCaps struct {
	busy, files int
	file, bytes int64
}

var (
	fetchUserCaps  = fetchCaps{busy: 2, files: 20, file: 16 << 20, bytes: 64 << 20}
	fetchGuestCaps = fetchCaps{busy: 1, files: 10, file: 8 << 20, bytes: 32 << 20}
)

type fetchUse struct {
	at   time.Time
	size int64
}

// fetchLimiter counts fetches. The zero value is ready.
type fetchLimiter struct {
	mu     sync.Mutex
	open   int
	openIP map[string]int
	busy   int
	busyBy map[string]int
	used   map[string][]fetchUse // the last hour's, oldest first
}

// socket takes a place for one fetch socket from ip.
func (l *fetchLimiter) socket(ip string) (release func(), ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.open >= fetchSockets || l.openIP[ip] >= fetchSocketsIP {
		return nil, false
	}
	if l.openIP == nil {
		l.openIP = map[string]int{}
	}
	l.open++
	l.openIP[ip]++
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.open--
		if l.openIP[ip]--; l.openIP[ip] <= 0 {
			delete(l.openIP, ip)
		}
	}, true
}

// start admits one download of size bytes for who. What is admitted counts against the file and
// byte limits whether or not it succeeds.
func (l *fetchLimiter) start(who string, size int64, caps fetchCaps, now time.Time) (release func(), why string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.used == nil {
		l.used, l.busyBy = map[string][]fetchUse{}, map[string]int{}
	}
	for k, list := range l.used { // the map stays as small as the last hour's players
		i := 0
		for i < len(list) && now.Sub(list[i].at) >= fetchBytesPer {
			i++
		}
		if i == len(list) {
			delete(l.used, k)
		} else {
			l.used[k] = list[i:]
		}
	}
	files, total := 0, int64(0)
	for _, u := range l.used[who] {
		total += u.size
		if now.Sub(u.at) < fetchFilesPer {
			files++
		}
	}
	switch {
	case l.busy >= fetchBusy:
		return nil, "the relay is busy with other downloads; try again shortly"
	case l.busyBy[who] >= caps.busy:
		return nil, "relay limit: too many downloads at once"
	case files >= caps.files:
		return nil, "relay limit: too many downloads; try again later"
	case total+size > caps.bytes:
		return nil, "relay limit: the download allowance for this hour is used up"
	}
	l.busy++
	l.busyBy[who]++
	l.used[who] = append(l.used[who], fetchUse{now, size})
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.busy--
		if l.busyBy[who]--; l.busyBy[who] <= 0 {
			delete(l.busyBy, who)
		}
	}, ""
}

type fetchAsk struct {
	Type   string `json:"type"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// checkFetch checks a request against the game it is for. It returns the address to get and the
// port to dial. Its errors never carry the URL.
func checkFetch(m fetchAsk, t target, caps fetchCaps) (u *url.URL, port int, err error) {
	if m.Type != "fetch" {
		return nil, 0, errors.New("send a fetch or a probe message")
	}
	sum := strings.ToLower(m.SHA256)
	if b, err := hex.DecodeString(sum); err != nil || len(b) != sha256.Size {
		return nil, 0, errors.New("the sha256 is not 64 hex digits")
	}
	if m.Size <= 0 {
		return nil, 0, errors.New("the size is missing")
	}
	if m.Size > caps.file {
		return nil, 0, errors.New("the file is larger than this relay fetches")
	}
	if u, port, err = checkAddress(m.URL, t); err != nil {
		return nil, 0, err
	}
	if u.EscapedPath() != "/gnext/blob/"+sum+".mudcpk" {
		return nil, 0, errors.New("the address is not a package of the game's with that hash")
	}
	return u, port, nil
}

// checkAddress checks that raw is https on the game's own host, and says which port.
func checkAddress(raw string, t target) (u *url.URL, port int, err error) {
	u, err = url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.User != nil || u.Fragment != "" || u.Host == "" {
		return nil, 0, errors.New("not a usable https address")
	}
	if normHost(u.Hostname()) != normHost(t.host) {
		return nil, 0, errors.New("the address is not on the game's host")
	}
	port = 443
	if p := u.Port(); p != "" {
		if port, err = strconv.Atoi(p); err != nil || port < 1 || port > 65535 {
			return nil, 0, errBadPort
		}
	}
	return u, port, nil
}

// certLook is what a probe found at one web port.
type certLook struct {
	trusted bool
	err     string
}

// gameSession is sub's newest live game session to t, and the IP it is connected to.
func (b *Bridge) gameSession(sub string, t target) (*bridgeSession, string) {
	b.mu.Lock()
	var list []*bridgeSession
	for _, s := range b.sessions {
		if s.user == sub && s.target.port == t.port && s.target.tls == t.tls && normHost(s.target.host) == normHost(t.host) {
			list = append(list, s)
		}
	}
	b.mu.Unlock()
	slices.SortFunc(list, func(x, y *bridgeSession) int { return y.created.Compare(x.created) })
	for _, s := range list {
		s.mu.Lock()
		closed := s.closed
		s.mu.Unlock()
		if ip, _, err := net.SplitHostPort(s.gameAddr); err == nil && !closed {
			return s, ip
		}
	}
	return nil, ""
}

// probe says whether the certificate of s's web server at port is one a browser takes, looking
// only if this connection has not been looked at there before.
func (b *Bridge) probe(ctx context.Context, s *bridgeSession, host, addr string, port int) certLook {
	s.mu.Lock()
	look, ok := s.certs[port]
	full := len(s.certs) >= probePorts
	s.mu.Unlock()
	switch {
	case ok:
		return look
	case full:
		return certLook{err: "relay limit: too many web ports for one game"}
	}
	ctx, cancel := context.WithTimeout(ctx, fetchHeadWait)
	defer cancel()
	selfSigned, unverified := false, false
	cfg := fetchTLS(host, b.fetchRoots, &selfSigned)
	verify := cfg.VerifyConnection
	cfg.VerifyConnection = func(cs tls.ConnectionState) error {
		err := verify(cs)
		unverified = err != nil
		return err
	}
	raw, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err == nil {
		tc := tls.Client(raw, cfg)
		err = tc.HandshakeContext(ctx)
		tc.Close()
	}
	switch {
	case err == nil:
		look.trusted = !selfSigned
	case !unverified: // nothing learned about a certificate
		look.err = "the game's web server cannot be reached"
	}
	if ctx.Err() == context.Canceled {
		return look // the client left: remember nothing
	}
	s.mu.Lock()
	if s.certs == nil {
		s.certs = map[int]certLook{}
	}
	if len(s.certs) < probePorts {
		s.certs[port] = look
	}
	s.mu.Unlock()
	return look
}

// serveFetch handles one fetch socket. It runs on the request's own goroutine and holds no lock
// while it reads or writes, so no game waits on it.
func (b *Bridge) serveFetch(w http.ResponseWriter, r *http.Request, ip string) {
	if !b.fromSite(r) && !b.cfg.Desktop {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}
	t, err := b.target(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !b.allowedTarget(t) {
		http.Error(w, "target is not allowed", http.StatusForbidden)
		return
	}
	leave, ok := b.fetches.socket(ip)
	if !ok {
		http.Error(w, "too many connections", http.StatusTooManyRequests)
		return
	}
	leave = sync.OnceFunc(leave)
	defer leave()
	origins := b.originPatterns()
	if b.cfg.Desktop {
		origins = []string{"*"} // checked above
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: b.cfg.Subprotocols, OriginPatterns: origins,
		CompressionMode: websocket.CompressionDisabled}) // a package is compressed already
	if err != nil {
		return
	}
	defer conn.CloseNow()

	g, no := b.fetchSignIn(r, conn, t, ip)
	if no != nil {
		_ = conn.Close(no.code, no.msg)
		return
	}
	if writeText(conn, []byte(`{"type":"auth","ok":true`+fetchAnnounce+`}`)) != nil {
		return
	}
	actx, cancel := context.WithTimeout(r.Context(), fetchAskWait)
	conn.SetReadLimit(fetchMaxAsk)
	typ, p, err := conn.Read(actx)
	cancel()
	var ask fetchAsk
	if err != nil || typ != websocket.MessageText || json.Unmarshal(p, &ask) != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "send a fetch message")
		return
	}
	done := func() {} // gives the download's place back; before the client hears how it ended
	fail := func(why string) {
		done()
		out, _ := json.Marshal(map[string]any{"type": "fetch", "ok": false, "error": why})
		if writeText(conn, out) == nil {
			leave() // the closing handshake waits for the client
			_ = conn.Close(websocket.StatusNormalClosure, "")
		}
	}
	caps, who := fetchUserCaps, g.sub
	if g.guest {
		caps, who = fetchGuestCaps, "guest "+ip // a new guest pass is no new allowance
	}
	var u *url.URL
	var port int
	if ask.Type == "probe" {
		u, port, err = checkAddress(ask.URL, t)
	} else {
		u, port, err = checkFetch(ask, t, caps)
	}
	if err != nil {
		fail(err.Error())
		return
	}
	if servicePorts[port] && !b.cfg.AllowLocal && !b.allowed[net.JoinHostPort(t.host, strconv.Itoa(port))] {
		fail("that port is not a web port")
		return
	}
	game, gameIP := b.gameSession(g.sub, t)
	if game == nil {
		fail("you have no game open at that address")
		return
	}
	if b.cfg.Policy().forbidden(net.ParseIP(gameIP)) {
		fail("the relay may not reach that address")
		return
	}
	addr := net.JoinHostPort(gameIP, strconv.Itoa(port))
	if ask.Type == "probe" {
		look := b.probe(conn.CloseRead(r.Context()), game, u.Hostname(), addr, port)
		if look.err != "" {
			fail(look.err)
			return
		}
		out, _ := json.Marshal(map[string]any{"type": "probe", "ok": true, "trusted": look.trusted})
		if writeText(conn, out) == nil {
			leave()
			_ = conn.Close(websocket.StatusNormalClosure, "")
		}
		return
	}
	release, why := b.fetches.start(who, ask.Size, caps, b.now())
	if why != "" {
		fail(why)
		return
	}
	done = sync.OnceFunc(release)
	defer done()

	// cancelled when the client goes away, or sends anything further
	ctx, stop := context.WithTimeout(conn.CloseRead(r.Context()), fetchTotal)
	defer stop()
	err = b.relayFile(ctx, conn, u, addr, ask)
	log := b.log.With("host", t.host, "port", port, "sha256", strings.ToLower(ask.SHA256)[:12], "size", ask.Size)
	if err != nil {
		log.Info("relay: fetch failed", "err", err)
		fail(err.Error())
		return
	}
	log.Info("relay: fetched a package")
	done() // before the client hears of it and asks for the next
	leave()
	if writeText(conn, []byte(`{"type":"fetch","done":true}`)) == nil {
		_ = conn.Close(websocket.StatusNormalClosure, "")
	}
}

// fetchSignIn is authenticate for a fetch socket: a token the player already has (no new guest
// pass), the same admission, bans and limits, and no sign of the player being active.
func (b *Bridge) fetchSignIn(r *http.Request, conn *websocket.Conn, t target, ip string) (*grant, *refusal) {
	msg, err := readAuth(r.Context(), conn)
	if err != nil || msg.Token == "" {
		return nil, refuse(StatusSignIn, "sign in to use this relay")
	}
	ctx, cancel := context.WithTimeout(context.Background(), lookupWait)
	defer cancel()
	claims, err := b.identify(ctx, msg.Token)
	switch {
	case errors.Is(err, ErrKeysUnavailable):
		return nil, tryLater
	case err != nil:
		return nil, refuse(StatusSignIn, clip(err.Error(), 100))
	}
	g, no := b.admit(ctx, claims, t, b.fromSite(r))
	if no == nil {
		no = b.banned(claims.Sub, ip)
	}
	if no == nil {
		no = b.applyLimits(ctx, g, t, "", true)
	}
	return g, no
}

// fetchTLS accepts a certificate that verifies for host, or one the game signed itself; which of
// the two is reported through selfSigned.
func fetchTLS(host string, roots *x509.CertPool, selfSigned *bool) *tls.Config {
	return &tls.Config{ServerName: host, InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("no certificate")
		}
		leaf, rest := cs.PeerCertificates[0], x509.NewCertPool()
		for _, c := range cs.PeerCertificates[1:] {
			rest.AddCert(c)
		}
		_, err := leaf.Verify(x509.VerifyOptions{DNSName: host, Roots: roots, Intermediates: rest})
		if err == nil {
			return nil
		}
		if bytes.Equal(leaf.RawIssuer, leaf.RawSubject) && leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature) == nil {
			*selfSigned = true
			return nil
		}
		return err
	}}
}

// relayFile gets u from addr and passes it on, checking size and hash. Writes block while the
// client is behind, so the game is read no faster than the client takes it.
func (b *Bridge) relayFile(ctx context.Context, conn *websocket.Conn, u *url.URL, addr string, ask fetchAsk) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	selfSigned := false
	d := &net.Dialer{Timeout: fetchHeadWait}
	tr := &http.Transport{
		Proxy:              nil,
		DialContext:        func(ctx context.Context, _, _ string) (net.Conn, error) { return d.DialContext(ctx, "tcp", addr) },
		TLSClientConfig:    fetchTLS(u.Hostname(), b.fetchRoots, &selfSigned),
		DisableKeepAlives:  true,
		DisableCompression: true,
	}
	defer tr.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return errors.New("not a usable https address")
	}
	req.Header.Set("User-Agent", "wpmu-relay")
	head := time.AfterFunc(fetchHeadWait, cancel)
	res, err := tr.RoundTrip(req) // follows no redirect
	if !head.Stop() && err == nil {
		res.Body.Close()
		err = context.DeadlineExceeded
	}
	if err != nil {
		var ue *url.Error // it would carry the signed query
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return errors.New("the game's web server cannot be reached: " + clip(strings.ReplaceAll(err.Error(), u.RawQuery+" ", ""), 200))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("the game's web server answered " + strconv.Itoa(res.StatusCode))
	}
	if res.ContentLength >= 0 && res.ContentLength != ask.Size {
		return errors.New("the size differs from the offer")
	}
	write := func(typ websocket.MessageType, p []byte) error {
		wctx, wcancel := context.WithTimeout(ctx, fetchStall)
		defer wcancel()
		return conn.Write(wctx, typ, p)
	}
	ok, _ := json.Marshal(map[string]any{"type": "fetch", "ok": true, "size": ask.Size, "self_signed": selfSigned})
	if err := write(websocket.MessageText, ok); err != nil {
		return errors.New("the client went away")
	}
	sum, buf, total := sha256.New(), make([]byte, fetchChunk), int64(0)
	for {
		n, err := 0, error(nil)
		for n < len(buf) && err == nil { // not io.ReadFull: it hides a broken answer behind a short last piece
			var m int
			m, err = res.Body.Read(buf[n:])
			n += m
		}
		if n > 0 {
			if total += int64(n); total > ask.Size {
				return errors.New("the size differs from the offer")
			}
			sum.Write(buf[:n])
			if werr := write(websocket.MessageBinary, buf[:n]); werr != nil {
				return errors.New("the client went away or stalled")
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return errors.New("the download from the game broke off")
		}
	}
	if total != ask.Size {
		return errors.New("the size differs from the offer")
	}
	if !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), ask.SHA256) {
		return errors.New("the bytes differ from the offer")
	}
	return nil
}

// hideQuery takes the signed query of u out of a message.
func hideQuery(msg string, u *url.URL) string {
	if u.RawQuery != "" {
		msg = strings.ReplaceAll(msg, u.RawQuery, "signed")
	}
	return msg
}
