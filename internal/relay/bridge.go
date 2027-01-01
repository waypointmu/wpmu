// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/waypointmu/waypointmu/head/control"
	"github.com/waypointmu/waypointmu/net/route"
	"github.com/waypointmu/waypointmu/swp/proto"
)

var (
	errNoHost  = errors.New("relay: missing host")
	errBadPort = errors.New("relay: port must be a number from 1 to 65535")
)

// Bridge serves the raw telnet-over-WebSocket endpoint: the browser dials
// /telnet?host=H&port=P&tls=1&device=ID with a mudstandards.org subprotocol, the bridge validates
// the target, dials the game, and pipes bytes. A session is keyed by the browser's device id and
// target; a reconnect with the same device reattaches a held one, replaying what the game sent
// meanwhile. How long it is held depends on how the browser went. A lost network is held for
// relay_hold_time. A page that was closed or reloaded ("going away") is held only for leaveGrace,
// long enough for a reload to come back, so that closing a tab logs the player out. The normal
// status (the player disconnected) ends the game connection at once. A hold time of "forever" is
// kept in every case but the last. A second attach for the same key takes the session over.
//
// MCCP ends at the relay: it accepts the game's compression and gives the browser plain telnet (see
// mccp.go), always: a client's &mccp=1 is ignored. Compression on the client leg is its own channel.
// The leg to the browser is compressed with permessage-deflate when offered; &compress=0 declines it.
// mccpIgnored logs once that a client asked for mccp=1.
var mccpIgnored sync.Once

type Bridge struct {
	gamesDue chan struct{} // the list of games has changed (spread.go)
	gamesMu  sync.Mutex    // one list is sent at a time
	gamesSeq int64         // under gamesMu: the last list's number
	cfg      Config
	log      *slog.Logger

	// dial opens the game connection; swapped in tests.
	dial func(ctx context.Context, host string, port int, useTLS bool) (net.Conn, error)

	allowed map[string]bool // host:port targets (cfg.Allow plus the allow file)
	fwd     map[string]bool // host:port games that get the player's address (relay_forward_targets)

	users  UserStore
	tokens *Tokens

	fetches    fetchLimiter   // package downloads (fetch.go)
	fetchRoots *x509.CertPool // what a game's web certificate is checked against; nil: the system's

	clients                                         atomic.Int64
	maxClients, maxPerIP, maxSessions, maxPerDevice atomic.Int64
	holdTime                                        atomic.Int64   // seconds a detached session is kept (-1: forever)
	leaveGrace                                      time.Duration  // the most a closed or reloaded page's session is kept
	caps                                            map[string]int // "u:<name>" / "d:<device>" → max sessions (0 = none)

	mu       sync.Mutex
	perIP    map[string]int
	kindIP   map[string]int              // relay_auth=jwt: connections by guest or not, and address
	limits   atomic.Pointer[relayLimits] // the last settings the limits map gave (limits.go)
	limitsMu sync.Mutex                  // one question to the limits map at a time
	sessions map[string]*bridgeSession
	events   EventSink          // the audit log; nil writes none
	lostHook lostHook           // who hears of a lost game (lostnotice.go)
	spills   *spillManager      // relay_history_spill=on: the disk spill of history (spill.go); nil when off
	uploads  *uploader          // relay_history_upload=on with the spill: sends sealed history to the data layer (historyup.go); nil when off
	mod      moderation         // kicks and bans, under mu (moderation.go)
	maps     *MapRegistry       // what /relaymap declared (platform.go)
	verifier *Verifier          // relay_auth=jwt
	guests   *Tokens            // relay_auth=jwt: the passes this relay has given to guests
	people   map[string]*person // relay_auth=jwt: when each player last did something (idle.go)
	now      func() time.Time
	stopping bool   // Shutdown has run, or a restart is under way: no new game sessions
	version  string // the program's version, under mu
	// doneCommand is the administrator's command a restart carried out by the client's /restart was
	// for; Start reports it done (restart_client.go).
	doneCommand string
	restarter   func(command string) error // set by the client: restart through /restart (restart_client.go)
}

// NewBridge builds the bridge from cfg, loading the allow list file if any.
func NewBridge(cfg Config, log *slog.Logger) *Bridge {
	if log == nil {
		log = slog.Default()
	}
	b := &Bridge{cfg: cfg, log: log, allowed: map[string]bool{}, fwd: map[string]bool{}, perIP: map[string]int{}, kindIP: map[string]int{}, sessions: map[string]*bridgeSession{}, caps: map[string]int{}, leaveGrace: defaultLeaveGrace, gamesDue: make(chan struct{}, 1)}
	b.maxClients.Store(int64(cfg.MaxClients))
	b.maxPerIP.Store(int64(cfg.MaxPerIP))
	b.maxSessions.Store(int64(cfg.MaxSessions))
	b.maxPerDevice.Store(int64(cfg.MaxPerDevice))
	b.holdTime.Store(int64(cfg.HoldTime.Seconds()))
	b.people, b.now = map[string]*person{}, time.Now
	b.spills = b.newSpillManager()
	b.uploads = b.newUploader()
	if cfg.Auth == AuthJWT {
		b.guests = NewTokens(0)
		if v, err := NewVerifier(cfg.JWKS, cfg.JWTAud, cfg.JWTIss, cfg.MapAllow); err != nil {
			log.Warn("relay: sign-ins cannot be checked, so no one will be admitted", "err", err)
		} else {
			b.verifier = v
		}
	}
	for _, a := range cfg.Allow {
		b.allowed[a] = true
	}
	for _, t := range cfg.ForwardTargets {
		b.fwd[strings.ToLower(t)] = true
	}
	if cfg.AllowFile != "" {
		if list, err := loadAllowFile(cfg.AllowFile); err != nil {
			log.Warn("relay: allow list file not loaded", "path", cfg.AllowFile, "err", err)
		} else {
			for _, a := range list {
				b.allowed[a] = true
			}
		}
	}
	return b
}

// SetAuth gives the bridge the player accounts and access tokens.
func (b *Bridge) SetAuth(users UserStore, tokens *Tokens) {
	b.mu.Lock()
	b.users, b.tokens = users, tokens
	b.mu.Unlock()
}

// dialTarget is the real dialer: resolve and check, then TCP or TLS with the original host as SNI.
func (b *Bridge) dialTarget(ctx context.Context, host string, port int, useTLS bool) (net.Conn, error) {
	ip, err := CheckHost(ctx, host, b.cfg.Policy())
	if err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(ip, strconv.Itoa(port))
	d := &net.Dialer{Timeout: 10 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if spec, ok := ctx.Value(fwdKey{}).(fwdSpec); ok {
		// The PROXY header goes before TLS: it is the first thing the game reads on this socket.
		hdr, err := proxyHeader(spec.mode, spec.ip, spec.port, conn.RemoteAddr())
		if err == nil {
			_, err = conn.Write(hdr)
		}
		if err != nil {
			conn.Close()
			return nil, fmt.Errorf("forward refused: %w", err)
		}
	}
	if !useTLS {
		return conn, nil
	}
	tc := tls.Client(conn, &tls.Config{ServerName: host})
	if err := tc.HandshakeContext(ctx); err != nil {
		conn.Close()
		return nil, err
	}
	return tc, nil
}

func loadAllowFile(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// Handler serves the bridge endpoint.
func (b *Bridge) Handler() http.Handler {
	return http.HandlerFunc(b.serve)
}

type target struct {
	host string
	port int
	tls  bool
}

func (b *Bridge) serve(w http.ResponseWriter, r *http.Request) {
	if !b.cfg.Bridge {
		http.Error(w, "relay bridge is off", http.StatusNotFound)
		return
	}
	ip := clientIP(r, b.cfg.TrustedProxies)
	if b.cfg.Auth == AuthJWT && b.cfg.Control && r.URL.Query().Get("admin") == "1" {
		b.serveAdmin(w, r, ip) // an admin's view is no connection of a player: no limit counts it (adminview.go)
		return
	}
	if b.cfg.Auth == AuthJWT && r.URL.Query().Get("fetch") == "1" {
		b.serveFetch(w, r, ip) // a package download, with limits of its own: no game connection (fetch.go)
		return
	}
	// A window that asks to join a game as a further head is counted against the address once it is
	// known whether the game already has a window (fanout.go); the first window of a game is a
	// connection like any other.
	q0 := r.URL.Query()
	asksHead := b.cfg.Auth == AuthJWT && (q0.Get("observe") == "1" || q0.Get("head") == "1")
	if !b.acquireFor(ip, !asksHead) {
		http.Error(w, "too many connections", http.StatusTooManyRequests)
		return
	}
	releaseIP := sync.OnceFunc(func() { b.release(ip) }) // a further head of a game is not another connection
	defer releaseIP()
	jwtMode := b.cfg.Auth == AuthJWT
	if jwtMode {
		// Only our pages, unless relay_desktop is on; a signed-in token is still required then.
		if !b.fromSite(r) && !b.cfg.Desktop {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
	} else if !b.originOK(r) {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}
	if jwtMode && r.URL.Query().Get("pass") == "1" {
		b.servePass(w, r, ip)
		return
	}
	if jwtMode && r.URL.Query().Get("suggest") == "1" {
		b.serveSuggest(w, r, ip)
		return
	}
	if jwtMode && r.URL.Query().Get("sessions") == "1" {
		b.serveSessions(w, r, ip)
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

	device := strings.TrimSpace(r.URL.Query().Get("device"))
	token := strings.TrimSpace(r.URL.Query().Get("access_token"))
	user, userMax := "", 0
	if jwtMode {
		// the token comes as the first WebSocket message, never in the URL
	} else if token != "" {
		b.mu.Lock()
		tokens := b.tokens
		b.mu.Unlock()
		if tokens == nil {
			http.Error(w, "access tokens are not configured", http.StatusUnauthorized)
			return
		}
		name, ok := tokens.Lookup(token)
		if !ok {
			http.Error(w, "invalid or expired access token", http.StatusUnauthorized)
			return
		}
		user = name
		userMax = b.capFor(device, name)
	} else if !b.cfg.Anonymous {
		http.Error(w, "an access token is required", http.StatusUnauthorized)
		return
	}

	origins := b.originPatterns()
	if jwtMode && b.cfg.Desktop {
		origins = []string{"*"} // checked above and, for guests, in admit
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		Subprotocols:    b.cfg.Subprotocols,
		OriginPatterns:  origins,
		CompressionMode: compressionFor(r.URL.Query()),
	})
	if err != nil {
		return
	}

	var g *grant
	var mode headMode // jwt: how the client asked to attach: more than one window to a game (fanout.go)
	releaseExtra := func() {}
	var resume *bridgeSession // a game of the player's: asked for by its session id, or joined
	joined := false           // the client asked to connect, and there is a game of theirs to give it
	if jwtMode {
		var ok bool
		var guestPass string
		if g, guestPass, ok = b.authenticate(conn, r, t, ip, device); !ok {
			return
		}
		user = g.sub
		var no *refusal
		mode = headModeOf(r.URL.Query(), g)
		if mode.on {
			if id := r.URL.Query().Get("session"); id != "" {
				if resume, no = b.headable(g, id, t); no != nil {
					if no == gameEnded && b.serveLost(conn, g, id, t, mode) {
						return
					}
					_ = conn.Close(no.code, no.msg)
					return
				}
			}
		}
		release := func() {}
		if shared := resume != nil && resume.hasWindow(); shared {
			releaseIP() // another window of a game the address already has: one game, counted once
		} else {
			if asksHead && !b.addressFits(ip) {
				_ = conn.Close(websocket.StatusTryAgainLater, "too many connections")
				return
			}
			var rel func()
			if rel, no = b.acquireKindIP(g.guest, ip); no != nil {
				_ = conn.Close(no.code, no.msg)
				return
			}
			release = sync.OnceFunc(rel)
		}
		defer release()
		releaseExtra = func() { releaseIP(); release() }
		if id := r.URL.Query().Get("session"); id != "" && !mode.on {
			if resume, no = b.claimable(g, id, t, device, r.URL.Query().Get("if") == "free"); no != nil {
				_ = conn.Close(no.code, no.msg)
				return
			}
		} else if q := r.URL.Query(); q.Get("join") == "1" && !g.guest && device != "" && !mode.on {
			if resume, joined, no = b.joinable(g, t, device, q); no != nil {
				_ = conn.Close(no.code, no.msg)
				return
			}
		}
		var err error
		if joined {
			err = b.writeAuthJoined(conn)
		} else {
			err = b.writeAuth(conn, guestPass, !g.guest)
		}
		if err != nil {
			_ = conn.CloseNow()
			return
		}
	}

	hold := b.holdFor(device, user)
	if g != nil {
		hold = g.hold
	}
	if device == "" {
		hold = 0
	}
	key := targetKey(device, t)
	if g != nil {
		key = sessionKey(g.sub, device, t) // a held session goes back only to the player who opened it
	}
	if r.URL.Query().Get("mccp") == "1" {
		mccpIgnored.Do(func() { b.log.Info("relay: mccp=1 ignored: the relay always decompresses") })
	}
	if device == "" {
		key = fmt.Sprintf("anon|%d", time.Now().UnixNano())
	}
	if g != nil && (g.maxUser == 0 || g.perDevice == 0) {
		conn.Close(StatusNotAllowed, "this account may not open game connections")
		return
	}

	b.mu.Lock()
	stopping := b.stopping
	b.mu.Unlock()
	if stopping {
		conn.Close(websocket.StatusServiceRestart, "the relay is restarting")
		return
	}

	done := make(chan struct{})
	opts := attachOptions{device: device, announce: g != nil && !g.guest && r.URL.Query().Get("announce") == "1"}
	opts.resume, opts.from, opts.oob = resumeQuery(r.URL.Query())
	if g != nil {
		opts.sub = g.sub
	}
	if resume != nil {
		opts.ip, opts.device = ip, device
		opts.ifFree = r.URL.Query().Get("if") == "free"
		opts.history = r.URL.Query().Get("history") == "1"
		if joined {
			resume.mu.Lock()
			opts.history = resume.device != device
			resume.mu.Unlock()
			if r.URL.Query().Get("fresh") == "1" {
				b.mu.Lock()
				own := b.sessions[key]
				b.mu.Unlock()
				if own != nil && own != resume {
					own.close("logging in again")
				}
			}
		}
		res, extra := resume.attachAny(conn, done, opts, mode)
		switch res {
		case attachBusy:
			_ = conn.Close(gameElsewhere.code, gameElsewhere.msg)
		case attachEnded:
			_ = conn.Close(gameEnded.code, gameEnded.msg)
		case attachFull:
			_ = conn.Close(websocket.StatusTryAgainLater, "too many windows on this game")
		default:
			if extra {
				releaseExtra()
			}
			if !mode.on {
				b.adopt(resume, device)
			}
			b.log.Info("relay: resumed", "ip", ip, "host", t.host, "port", t.port, "tls", t.tls)
			b.record(resume.event("resumed", ip))
			<-done
		}
		return
	}
	b.mu.Lock()
	s := b.sessions[key]
	b.mu.Unlock()
	if s != nil && r.URL.Query().Get("fresh") == "1" {
		// Logging in again: the old connection's close may still be on its way, so end it here.
		s.close("logging in again")
		s = nil
	}
	if s != nil {
		if res, extra := s.attachAny(conn, done, attachOptions{ip: ip, device: device, announce: opts.announce, sub: opts.sub, resume: opts.resume, from: opts.from, oob: opts.oob}, mode); res == attached {
			if extra {
				releaseExtra()
			}
			b.log.Info("relay: resumed", "ip", ip, "host", t.host, "port", t.port, "tls", t.tls)
			b.record(s.event("resumed", ip))
			<-done
			return
		} else if res == attachFull {
			_ = conn.Close(websocket.StatusTryAgainLater, "too many windows on this game")
			return
		}
	}

	if g != nil {
		userMax = max(g.maxUser, 0)
		if g.perDevice > 0 {
			if reason := b.playerDeviceLimit(g.sub, device, g.perDevice); reason != "" {
				conn.Close(websocket.StatusTryAgainLater, "relay limit: "+reason)
				return
			}
		}
		b.mu.Lock()
		reason := b.fullFor(g)
		b.mu.Unlock()
		if reason != "" {
			conn.Close(websocket.StatusTryAgainLater, reason)
			return
		}
	}
	if reason := b.limitReason(device, user, userMax); reason != "" {
		conn.Close(websocket.StatusTryAgainLater, "relay limit: "+reason)
		return
	}

	if g != nil {
		if no := b.claim(context.Background(), g, t, joinTag(r.URL.Query()), device); no != nil {
			_ = conn.Close(no.code, no.msg)
			return
		}
	}

	dial := b.dial
	if dial == nil {
		dial = b.dialTarget
	}
	fwdMode := b.forwardMode(t)
	wsPath := b.cfg.ForwardWSPath
	if g != nil && g.forward != "" {
		fwdMode = g.forward // the catalog entry says how this game takes the player's address
		if g.wsPath != "" {
			wsPath = g.wsPath
		}
	}
	spec := fwdSpec{mode: fwdMode, ip: ip, port: peerPort(r)}
	mode2 := connectMode(r.URL.Query())
	limit := 15 * time.Second
	if mode2 != "" {
		limit = 45 * time.Second // finding the kind out waits on a silent port
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	var game net.Conn
	var heard []byte
	var localAddr, gameAddr net.Addr
	kind := route.KindPlain
	if t.tls {
		kind = route.KindTLS
	}
	if fwdMode == ForwardXFF {
		game, err = b.dialXFF(ctx, t, ip, wsPath)
		kind = route.KindWS
		if t.tls {
			kind = route.KindWSS
		}
	} else {
		if fwdMode != ForwardOff {
			ctx = context.WithValue(ctx, fwdKey{}, spec)
		}
		if mode2 == "" {
			game, err = dial(ctx, t.host, t.port, t.tls)
		} else {
			var f found
			f, err = dialKind(ctx, t, mode2, r.URL.Query().Get("path"), dial)
			game, heard, kind, localAddr, gameAddr = f.Conn, f.Heard, f.Kind, f.local, f.remote
		}
	}
	cancel()
	if err != nil {
		b.log.Warn("relay: dial failed", "host", t.host, "port", t.port, "tls", t.tls, "forward", fwdMode, "err", err)
		b.record(Event{Kind: "dial_failed", IP: ip, Device: DeviceHash(device), User: user, Host: t.host, Port: t.port, TLS: t.tls, Forward: fwdMode, Detail: err.Error()})
		why := err.Error()
		if i := strings.Index(why, "tls: "); i > 0 { // a secure WebSocket's refused certificate, past the request it was part of
			why = why[i:]
		}
		conn.Close(websocket.StatusTryAgainLater, clip(why, 120)) // a longer reason is not sent at all
		return
	}

	if gameAddr == nil {
		localAddr, gameAddr = game.LocalAddr(), game.RemoteAddr()
	}

	if l := b.limits.Load(); g != nil && l != nil && b.roleMap("limits") != nil {
		if no := l.blocksGame(t, addrText(gameAddr)); no != nil {
			game.Close()
			b.record(Event{Kind: "refused", IP: ip, Device: DeviceHash(device), User: user, Host: t.host, Port: t.port, TLS: t.tls, Detail: no.msg})
			conn.Close(no.code, no.msg)
			return
		}
	}

	s = &bridgeSession{grant: g, tag: joinTag(r.URL.Query()), b: b, key: key, id: key, sid: newSessionID(), device: device, user: user, target: t, game: game, hold: hold, created: time.Now(), last: time.Now(),
		ip: ip, gameAddr: addrText(gameAddr), localAddr: addrText(localAddr)}
	if r.URL.Query().Get("say") == "1" {
		s.first = []byte(route.Line(kind) + "\r\n")
	}
	s.first = append(s.first, heard...)
	s.stream = &gameStream{}
	s.initLock()
	if g != nil && !g.guest {
		s.hist = &history{}
		if b.spills != nil {
			if s.spill = b.spills.open(s); s.spill != nil {
				s.hist.sink = s.spill.add
			}
		}
	}
	b.mu.Lock()
	if b.stopping {
		b.mu.Unlock()
		game.Close()
		conn.Close(websocket.StatusTryAgainLater, "the relay is shutting down; try again shortly")
		return
	}
	full := b.fullFor(g) // again: others may have come in while the game was being dialed
	b.mu.Unlock()
	if full != "" {
		game.Close()
		conn.Close(websocket.StatusTryAgainLater, full)
		return
	}
	// Recorded before anything can end the session, so its start is always first in the log.
	connected := s.event("connected", ip)
	connected.Forward = fwdMode
	b.record(connected)
	b.mu.Lock()
	prev := b.sessions[key]
	b.sessions[key] = s
	stopping = b.stopping
	b.mu.Unlock()
	if stopping {
		s.close("relay shutting down") // Shutdown ran while this was being set up
	}
	if prev != nil {
		prev.close("replaced by a newer connection") // never leave a session no one can list or kick
	}
	b.gamesChanged()
	go s.readGame()
	if res, _ := s.attachAny(conn, done, opts, mode); res != attached {
		conn.Close(websocket.StatusGoingAway, "the game connection ended") // it ended before it began
		return
	}
	b.log.Info("relay: connected", "ip", ip, "host", t.host, "port", t.port, "tls", t.tls, "forward", fwdMode)
	<-done
}

func targetKey(device string, t target) string {
	return device + "|" + t.host + ":" + strconv.Itoa(t.port) + ":" + strconv.FormatBool(t.tls)
}

func sessionKey(sub, device string, t target) string {
	return "sub:" + sub + "|" + targetKey(device, t)
}

// peerPort is the port of the browser's connection to the relay: a placeholder for the PROXY
// header's source port, since the player's own port is not known behind a proxy.
func peerPort(r *http.Request) int {
	_, p, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(p)
	return n
}

// compressionFor is whether permessage-deflate is accepted if the client offers it: yes, unless the
// URL says compress=0 (a browser always offers it, so the page asks here). Without context takeover
// a compressor is borrowed for each message; with it, every open page would cost about 1.2 MB.
func compressionFor(q url.Values) websocket.CompressionMode {
	if q.Get("compress") == "0" {
		return websocket.CompressionDisabled
	}
	return websocket.CompressionNoContextTakeover
}

// bridgeSession is one game connection and the browser currently attached to it (nil while held).
type bridgeSession struct {
	first   []byte // passed on before the first read of the game
	b       *Bridge
	grant   *grant // relay_auth=jwt: who opened it
	tag     string // what the client that opened it calls the character or world (&as=), for &join=1
	key     string
	id      string
	device  string
	user    string
	target  target
	game    net.Conn
	created time.Time
	last    time.Time

	// For the event log: the session's random id, the two ends of the game connection, and the
	// address the player last attached from (under mu).
	sid                 string
	gameAddr, localAddr string
	ip                  string

	stream *gameStream   // decodes the game's telnet, MCCP included
	hist   *history      // a signed-in player's game: its recent text, under mu
	spill  *sessionSpill // with relay_history_spill: the rest of it, on disk (spill.go); nil otherwise

	mu         sync.Mutex
	wmu        sync.Mutex // serialises writes to the WebSocket
	gwmu       sync.Mutex // serialises writes to the game
	ws         *websocket.Conn
	stale      *websocket.Conn   // a resumed client that has not been given the game's GMCP state yet
	markReplay bool              // the window of the old kind asked for replay marks (resume.go)
	done       chan struct{}     // closed when the attached WebSocket goes away; the handler waits on it
	buf        []byte            // game output while no browser is attached
	nawsOf     map[string][]byte // under mu: each head's last window size (NAWS subnegotiation), for a control change
	neg        negotiation       // the telnet options the game has turned on
	served     bool              // a browser has been attached before, so the next one is new to the game
	hold       time.Duration
	timer      *time.Timer
	closed     bool
	// handing is closed by the goroutine that reads the game when it has stopped for a restart
	handing chan struct{}

	// Fan-out (fanout.go), under mu unless said: the windows of the new mode, the id of the one in
	// control ("main" is the old kind of window), and the history offset each head had reached.
	heads      []*head
	controller string
	marks      map[string]int64
	// Control (lock.go), under mu: the lock (nil unless relay_control is on), the control records,
	// the head the game was told the display of, admin head ids, and until when a carried controller's
	// lease is kept fresh.
	lock       *control.Manager
	lockLog    []proto.ControlRecord
	told       string
	adminIDs   map[string]bool
	evicting   string // the admin head whose control the player is taking back right now
	carryUntil time.Time
	certs      map[int]certLook // under mu: what a probe found at each web port of this game connection (fetch.go)
	// under gwmu: the controller has sent part of a line, the lines a typing observer has waiting
	// for it to finish, and whether the controller changed since (so the half line is forgotten)
	ctlMid    bool
	pending   []byte
	gateReset atomic.Bool
}

func newSessionID() string {
	p := make([]byte, 16)
	if _, err := rand.Read(p); err != nil {
		panic("relay: no randomness for a session id: " + err.Error())
	}
	return hex.EncodeToString(p)
}

func addrText(a net.Addr) string {
	if a == nil {
		return ""
	}
	return a.String()
}

// event is an event about this session, from the player address ip.
func (s *bridgeSession) event(kind, ip string) Event {
	s.mu.Lock()
	device := s.device
	s.mu.Unlock()
	return Event{Kind: kind, Session: s.sid, IP: ip, Device: DeviceHash(device), User: s.user,
		Host: s.target.host, Port: s.target.port, TLS: s.target.tls, Game: s.gameAddr, Local: s.localAddr}
}

const maxHoldBuffer = 512 << 10 // keep the last 512 KiB while detached

// defaultLeaveGrace is the time a reloading page has to load again and take its session back.
const defaultLeaveGrace = 30 * time.Second

// statusTakenOver closes a socket whose session another window of the same browser attached to.
const statusTakenOver = websocket.StatusCode(4001)

const (
	writeTimeout     = 30 * time.Second
	replayChunk      = 64 << 10 // one frame of a marked replay
	maxClientMessage = 1 << 20
)

// write sends one frame. The caller holds wmu.
func write(ws *websocket.Conn, p []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	return ws.Write(ctx, websocket.MessageBinary, p)
}

// attach gives the session a browser connection and replays what the game sent while detached.
// A socket already attached is closed: the newest window wins. It reports false when the session
// has ended.
func (s *bridgeSession) attach(conn *websocket.Conn, done chan struct{}) bool {
	return s.attachWith(conn, done, attachOptions{}) == attached
}

type attachOptions struct {
	ip       string // where the browser is now, when it may have moved
	device   string
	ifFree   bool   // only if no other device is attached
	history  bool   // the browser has seen none of this game
	resume   bool   // &resume=1: replayed bytes are marked (resume.go)
	from     int64  // with resume: the text offset the client has seen up to; -1: not said
	oob      int64  // with resume: the last out-of-band message it has seen
	announce bool   // tell the browser the session's id
	sub      string // the signed-in player the window belongs to ("" for none)
}

type attachResult int

const (
	attached attachResult = iota
	attachEnded
	attachBusy
	attachFull // more windows than a game takes
)

// attachWith is attach with what the browser asked for.
func (s *bridgeSession) attachWith(conn *websocket.Conn, done chan struct{}, o attachOptions) attachResult {
	var pre []byte
	preStart := int64(-1)
	if o.resume && o.from >= 0 {
		pre, preStart = s.diskBefore("", headMode{from: o.from}) // read before the lock, as for a head
	}
	// wmu is taken before the socket is published, so held output is written before newer output.
	s.wmu.Lock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		s.wmu.Unlock()
		return attachEnded
	}
	if o.ifFree && s.ws != nil && s.device != o.device {
		s.mu.Unlock()
		s.wmu.Unlock()
		return attachBusy
	}
	old, oldDone := s.ws, s.done
	if o.ip != "" {
		s.ip = o.ip
	}
	s.ws = conn
	s.done = done
	s.last = time.Now()
	if s.lock == nil {
		s.takeControlLocked(mainHead, nil) // the newest window of the old kind takes the session, control too
	}
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	held := s.buf
	if o.history && s.served && s.hist != nil {
		held = slices.Clone(s.hist.text) // all of the recent text, what was held included
	}
	// a client that asked for marks is told what of this is old, and where the stream stands
	var prefix []byte
	var mark *resumeFrame
	var marked []byte
	if o.resume {
		f := resumeFrame{Type: "replay", Kind: "history", To: -1}
		switch {
		case s.hist != nil && s.served && (o.from >= 0 || o.history):
			from := o.from
			if from < 0 {
				from = -1
			}
			marked, f = s.replayFromLocked(pre, preStart, from, o.oob)
			held = nil
		default:
			if s.hist != nil {
				text, oob := streamCount(held)
				f.To, f.OOB = s.hist.total()-text, s.hist.oob.seq-oob
				f.From = f.To
			}
			if s.served { // what a game has said to nobody is old; a new game's first words are not
				marked, held = held, nil
				f.Bytes = len(marked)
				if s.hist != nil {
					f.To, f.OOB = s.hist.total(), s.hist.oob.seq
				}
			}
		}
		mark = &f
	}
	s.buf = nil
	s.stale = nil
	s.markReplay = o.resume
	if s.served {
		prefix = s.neg.replay()
		if s.stream != nil {
			s.stale = conn
		}
	}
	if mark == nil {
		held, prefix = append(prefix, held...), nil
	}
	s.served = true
	s.noteSpillLocked()
	s.mu.Unlock()

	if old != nil {
		if oldDone != nil {
			close(oldDone)
		}
		go old.Close(statusTakenOver, "opened in another window")
	}
	var err error
	if o.announce {
		err = writeText(conn, []byte(`{"type":"session","id":"`+s.sid+`"}`))
	}
	if err == nil && len(prefix) > 0 {
		err = write(conn, prefix)
	}
	if err == nil && mark != nil {
		err = writeText(conn, frame(mark))
		// in pieces: what came off disk can be large, and each piece has writeTimeout of its own
		// (one frame on a slow link would time out, and the next attach would do the same)
		for part := range slices.Chunk(marked, replayChunk) {
			if err != nil {
				break
			}
			err = write(conn, part)
		}
	}
	if err == nil && len(held) > 0 {
		err = write(conn, held)
	}
	s.wmu.Unlock()
	s.lockAttachMain() // the newest window of the old kind takes the session, control too (lock.go)
	if err != nil {
		s.detach(conn, false)
		return attached
	}
	go s.readClient(conn)
	return attached
}

// detach drops the browser connection; the game is held for hold (or closed at once without a device).
// leaving says the page itself was closed or reloaded, which shortens the hold to the bridge's grace.
func (s *bridgeSession) detach(conn *websocket.Conn, leaving bool) {
	s.mu.Lock()
	if s.closed || s.ws != conn {
		s.mu.Unlock()
		return
	}
	s.ws = nil
	done := s.done
	s.done = nil
	if done != nil {
		close(done)
	}
	defer s.lockLeave(mainHead)
	s.reassignLocked(mainHead)
	s.noteSpillLocked()
	if s.attachedLocked() {
		s.mu.Unlock() // a full head is still there: the game is not held
		return
	}
	s.settleLocked(leaving)
}

// expire ends a held session, unless a browser attached while the timer was firing.
func (s *bridgeSession) expire() {
	s.mu.Lock()
	attached := s.attachedLocked()
	s.mu.Unlock()
	if !attached {
		s.close("held connection expired")
	}
}

// readClient copies the browser's bytes to the game. How the socket closes decides what happens to
// the game: the normal status is the player disconnecting; anything else (a reload or closed tab
// sends "going away", a lost network sends nothing) holds the session for a resume.
func (s *bridgeSession) readClient(conn *websocket.Conn) {
	conn.SetReadLimit(maxClientMessage)
	var cs clientStream
	for {
		typ, p, err := conn.Read(context.Background())
		if err == nil && s.grant != nil && typ == websocket.MessageText {
			if isActivity(p) {
				s.b.active(s.grant.sub)
				continue
			}
			if s.refreshToken(conn, p) {
				continue
			}
			s.detach(conn, false)
			return
		}
		if err == nil {
			supports := false
			if s.stream != nil {
				p, supports, err = cs.feed(p)
				if err == nil {
					s.noteNAWS(mainHead, cs.naws)
				}
			}
			if err == nil && len(p) > 0 && s.isController(mainHead) {
				err = s.writeController(p, cs.tail, cs.hasTail)
				if s.lock != nil {
					s.lock.Touch(s.sid, mainHead)
				}
			}
			if err == nil && supports {
				err = s.replayState(conn)
			}
		}
		if err == nil {
			continue
		}
		if websocket.CloseStatus(err) == websocket.StatusNormalClosure {
			s.mu.Lock()
			current := s.ws == conn
			s.mu.Unlock()
			if current {
				s.close("closed by the player")
				return
			}
		}
		leaving := websocket.CloseStatus(err) == websocket.StatusGoingAway
		_ = conn.CloseNow()
		s.detach(conn, leaving)
		return
	}
}

func (s *bridgeSession) writeGame(p []byte) error {
	s.gwmu.Lock()
	defer s.gwmu.Unlock()
	_, err := s.game.Write(p)
	return err
}

// replayState gives a resumed client the last of the game's state messages, once, when it says
// which GMCP packages it supports: a game sends those only when they change.
func (s *bridgeSession) replayState(conn *websocket.Conn) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	s.mu.Lock()
	var p []byte
	mark := s.markReplay
	if s.ws == conn && s.stale == conn {
		s.stale = nil
		p = s.neg.stateReplay()
	}
	s.mu.Unlock()
	if len(p) == 0 {
		return nil
	}
	if mark {
		if err := writeText(conn, frame(map[string]any{"type": "replay", "kind": "state", "bytes": len(p)})); err != nil {
			return err
		}
	}
	return write(conn, p)
}

// send writes game output to the attached browser, or keeps it while there is none. It reports
// whether the session took it.
func (s *bridgeSession) send(p []byte) bool {
	s.wmu.Lock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		s.wmu.Unlock()
		return false
	}
	s.neg.feed(p)
	if s.hist != nil {
		s.hist.feed(p)
	}
	ws := s.ws
	var slow []*head
	if len(s.heads) > 0 {
		end := int64(0)
		if s.hist != nil {
			end = s.hist.total()
		}
		slow = s.fanOutLocked(p, end)
	}
	if ws == nil && !s.attachedLocked() {
		s.buf = append(s.buf, p...)
		switch {
		case s.stream != nil:
			s.buf = trimHeld(s.buf, maxHoldBuffer)
		case len(s.buf) > maxHoldBuffer:
			s.buf = s.buf[len(s.buf)-maxHoldBuffer:]
		}
	}
	s.mu.Unlock()
	var err error
	if ws != nil {
		err = write(ws, p)
	}
	s.wmu.Unlock()
	for _, h := range slow {
		s.dropHead(h, StatusHeadSlow, "too slow for the game's output")
	}
	if err != nil {
		s.detach(ws, false)
		return false
	}
	return true
}

func (s *bridgeSession) readGame() {
	buf := make([]byte, 4096)
	for {
		var n int
		var err error
		if len(s.first) > 0 { // what was read while connecting, and what the page is told
			n = copy(buf, s.first)
			s.first = s.first[n:]
		} else {
			n, err = s.game.Read(buf)
		}
		if n > 0 {
			s.mu.Lock()
			s.last = time.Now()
			s.mu.Unlock()
			if s.stream == nil {
				s.send(buf[:n])
			} else if gameErr := s.decode(buf[:n]); gameErr != nil {
				s.b.log.Warn("relay: game stream", "host", s.target.host, "port", s.target.port, "err", gameErr)
				s.send([]byte("\r\n*** RELAY: the game's compressed output could not be read; disconnected ***\r\n"))
				s.close(gameErr.Error())
				return
			}
		}
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				s.mu.Lock()
				handing := s.handing
				s.mu.Unlock()
				if handing != nil {
					close(handing)
					return
				}
			}
			reason := "game closed: " + err.Error()
			var ce websocket.CloseError
			if errors.As(err, &ce) {
				reason = "game closed" // the close frame's text is the game's own output
			}
			s.close(reason)
			return
		}
	}
}

// decode passes on one read from the game as plain telnet and answers its compression offers.
func (s *bridgeSession) decode(p []byte) error {
	out, reply, err := s.stream.feed(p)
	if len(reply) > 0 {
		_ = s.writeGame(reply) // a game that is gone is noticed by the next read
	}
	if len(out) > 0 {
		s.send(out)
	}
	return err
}

func (s *bridgeSession) close(reason string) { s.closeWith(websocket.StatusGoingAway, reason) }

// closeWith ends the session and tells an attached client why.
func (s *bridgeSession) closeWith(code websocket.StatusCode, reason string) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	ws := s.ws
	s.ws = nil
	done := s.done
	s.done = nil
	if done != nil {
		close(done)
	}
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	ip := s.ip
	heads := s.takeHeadsLocked()
	s.mu.Unlock()
	closeHeads(heads, code, reason)

	// Every way a game session ends comes through here, once.
	ended := s.event("disconnected", ip)
	ended.Seconds, ended.Reason = int64(time.Since(s.created).Round(time.Second)/time.Second), clip(reason, 300)
	s.b.record(ended)

	s.game.Close()
	s.endSpill() // the game is over: so is its history on disk
	if ws != nil {
		go ws.Close(code, clip(reason, 120)) // the handshake waits on the browser; we do not
	}
	s.b.mu.Lock()
	if s.b.sessions[s.key] == s {
		delete(s.b.sessions, s.key)
	}
	s.b.mu.Unlock()
	s.b.gamesChanged()
}

// Shutdown ends every game session, so that each one's end is in the event log, and admits no new
// ones. It is for a relay that is about to exit.
func (b *Bridge) Shutdown() {
	b.mu.Lock()
	b.stopping = true
	list := make([]*bridgeSession, 0, len(b.sessions))
	for _, s := range b.sessions {
		list = append(list, s)
	}
	b.mu.Unlock()
	for _, s := range list {
		s.close("relay shutting down")
	}
	if b.uploads != nil {
		b.uploads.wait(5 * time.Second) // the last text of the games that just ended
	}
	if b.spills != nil {
		b.spills.wait(5 * time.Second)
		b.spills.release()
	}
}

func (b *Bridge) target(r *http.Request) (target, error) {
	q := r.URL.Query()
	host := strings.TrimSpace(q.Get("host"))
	if host == "" {
		return target{}, errNoHost
	}
	port := 0
	if p := strings.TrimSpace(q.Get("port")); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return target{}, errBadPort
		}
		port = n
	}
	if servicePorts[port] && !b.cfg.AllowLocal && !b.allowed[net.JoinHostPort(host, strconv.Itoa(port))] {
		return target{}, fmt.Errorf("relay: port %d is not a game port", port)
	}
	tlsOn := false
	if v := strings.ToLower(strings.TrimSpace(q.Get("tls"))); v == "1" || v == "true" || v == "on" {
		tlsOn = true
	}
	return target{host: host, port: port, tls: tlsOn}, nil
}

// servicePorts are never dialed for a player, whatever relay_allow says: a relay that will open
// raw TCP to them can be used to send spam or to probe other people's servers. An operator who
// really wants one lists the exact host:port in relay_allow. A local dev relay is exempt.
var servicePorts = map[int]bool{
	22: true, 25: true, 53: true, 110: true, 135: true, 139: true, 143: true, 389: true, 445: true,
	465: true, 587: true, 636: true, 993: true, 995: true, 1433: true, 1521: true, 2375: true, 2376: true,
	2525: true, 3306: true, 3389: true, 5432: true, 5900: true, 5984: true, 6379: true, 9200: true,
	11211: true, 27017: true,
}

func (b *Bridge) allowedTarget(t target) bool {
	if b.cfg.AllowAny || b.cfg.AllowCatalog { // catalog targets are checked against the worlds map, after sign-in
		return true
	}
	return b.allowed[net.JoinHostPort(t.host, strconv.Itoa(t.port))]
}

// originPatterns converts the configured page origins to the host patterns the WebSocket
// handshake checks. No configured origins (development) accepts any origin.
func (b *Bridge) originPatterns() []string {
	if len(b.cfg.Origins) == 0 {
		return []string{"*"}
	}
	out := make([]string, 0, len(b.cfg.Origins))
	for _, o := range b.cfg.Origins {
		if o == "*" {
			return []string{"*"}
		}
		if u, err := url.Parse(o); err == nil && u.Host != "" {
			out = append(out, u.Host)
		} else {
			out = append(out, o)
		}
	}
	return out
}

func (b *Bridge) originOK(r *http.Request) bool {
	if len(b.cfg.Origins) == 0 {
		return true
	}
	o := r.Header.Get("Origin")
	if o == "" {
		return false
	}
	for _, allowed := range b.cfg.Origins {
		if o == allowed {
			return true
		}
	}
	return false
}

// clientIP is the address used for the per-IP limits: the peer, or, when the peer is a trusted
// reverse proxy, the last address that proxy added to X-Forwarded-For.
func clientIP(r *http.Request, trusted []*net.IPNet) string {
	peer := r.RemoteAddr
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		peer = host
	}
	ip := net.ParseIP(peer)
	for _, n := range trusted {
		if ip != nil && n.Contains(ip) {
			list := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
			if last := strings.TrimSpace(list[len(list)-1]); net.ParseIP(last) != nil {
				return last
			}
			break
		}
	}
	return peer
}

func (b *Bridge) acquire(ip string) bool { return b.acquireFor(ip, true) }

// acquireFor counts a connection; checkIP false leaves the per-address limit for later.
func (b *Bridge) acquireFor(ip string, checkIP bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if max := b.maxClients.Load(); max > 0 && b.clients.Load() >= max {
		return false
	}
	if max := b.maxPerIP.Load(); checkIP && max > 0 && int64(b.perIP[ip]) >= max {
		return false
	}
	b.clients.Add(1)
	b.perIP[ip]++
	return true
}

func (b *Bridge) release(ip string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.clients.Add(-1)
	if b.perIP[ip] > 0 {
		b.perIP[ip]--
	}
}

func (b *Bridge) count() int { return int(b.clients.Load()) }

// SessionInfo is one game session as an administrator sees it.
type SessionInfo struct {
	ID       string    `json:"id"`
	Device   string    `json:"device,omitempty"`
	User     string    `json:"user,omitempty"`
	Host     string    `json:"host"`
	Port     int       `json:"port"`
	TLS      bool      `json:"tls"`
	Attached bool      `json:"attached"`
	Heads    int       `json:"heads,omitempty"` // windows of the new mode (fanout.go)
	Limit    int       `json:"limit"`
	Created  time.Time `json:"created"`
	Last     time.Time `json:"last"`
}

// Sessions returns a snapshot of every live game session.
func (b *Bridge) Sessions() []SessionInfo {
	b.mu.Lock()
	list := make([]*bridgeSession, 0, len(b.sessions))
	for _, s := range b.sessions {
		list = append(list, s)
	}
	b.mu.Unlock()
	out := make([]SessionInfo, 0, len(list))
	for _, s := range list {
		s.mu.Lock()
		if !s.closed {
			out = append(out, SessionInfo{
				ID: s.id, Device: s.device, User: s.user, Host: s.target.host, Port: s.target.port,
				TLS: s.target.tls, Attached: s.attachedLocked(), Heads: s.playerHeadsLocked(), Limit: b.capFor(s.device, s.user), Created: s.created, Last: s.last,
			})
		}
		s.mu.Unlock()
	}
	return out
}

// Limits are the relay's runtime caps.
type Limits struct {
	MaxClients   int `json:"maxClients"`
	MaxPerIP     int `json:"maxPerIP"`
	MaxSessions  int `json:"maxSessions"`
	MaxPerDevice int `json:"maxPerDevice"`
	HoldTime     int `json:"holdTime"` // seconds (-1: forever)
}

func (b *Bridge) Limits() Limits {
	return Limits{
		MaxClients: int(b.maxClients.Load()), MaxPerIP: int(b.maxPerIP.Load()),
		MaxSessions: int(b.maxSessions.Load()), MaxPerDevice: int(b.maxPerDevice.Load()),
		HoldTime: int(b.holdTime.Load()),
	}
}

func (b *Bridge) SetLimits(l Limits) {
	b.maxClients.Store(int64(l.MaxClients))
	b.maxPerIP.Store(int64(l.MaxPerIP))
	b.maxSessions.Store(int64(l.MaxSessions))
	b.maxPerDevice.Store(int64(l.MaxPerDevice))
	b.holdTime.Store(int64(l.HoldTime))
}

// holdFor is the session preservation time for an identity: the account's, then its group's, then
// the relay's; 0 means close on detach and a negative value means keep it until it ends (forever).
func (b *Bridge) holdFor(device, user string) time.Duration {
	if user != "" {
		b.mu.Lock()
		users := b.users
		b.mu.Unlock()
		if users != nil {
			if h := users.HoldTime(user); h != 0 {
				return time.Duration(h) * time.Second
			}
			if p, ok := users.Get(user); ok && p.Group != "" {
				if h := users.GroupHold(p.Group); h != 0 {
					return time.Duration(h) * time.Second
				}
			}
		}
	}
	return time.Duration(b.holdTime.Load()) * time.Second
}

// Kick closes every session of a device (all its worlds at once).
func (b *Bridge) Kick(device string) int {
	b.mu.Lock()
	var list []*bridgeSession
	for _, s := range b.sessions {
		if s.device == device {
			list = append(list, s)
		}
	}
	b.mu.Unlock()
	for _, s := range list {
		s.close("closed by the administrator")
	}
	return len(list)
}

// KickID closes one session.
func (b *Bridge) KickID(id string) bool {
	b.mu.Lock()
	s := b.sessions[id]
	b.mu.Unlock()
	if s == nil {
		return false
	}
	s.close("closed by the administrator")
	return true
}

// KickUser closes every session of an account.
func (b *Bridge) KickUser(user string) int {
	if user == "" {
		return 0
	}
	b.mu.Lock()
	var list []*bridgeSession
	for _, s := range b.sessions {
		if s.user == user {
			list = append(list, s)
		}
	}
	b.mu.Unlock()
	for _, s := range list {
		s.close("closed by the administrator")
	}
	return len(list)
}

// SetCap sets an identity's own session cap: "u:<account>" or "d:<device>"; 0 clears it.
func (b *Bridge) SetCap(identity string, max int) {
	if identity == "" {
		return
	}
	b.mu.Lock()
	if max > 0 {
		b.caps[identity] = max
	} else {
		delete(b.caps, identity)
	}
	b.mu.Unlock()
}

// capFor is the effective session cap for an identity (the individual cap, then the account's,
// then the relay's per-device default).
func (b *Bridge) capFor(device, user string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if user != "" {
		if c := b.caps["u:"+user]; c > 0 {
			return c
		}
		if b.users != nil {
			if m := b.users.MaxSessions(user); m > 0 {
				return m
			}
			if p, ok := b.users.Get(user); ok && p.Group != "" {
				if g := b.users.GroupMax(p.Group); g > 0 {
					return g
				}
			}
		}
	}
	if device != "" {
		if c := b.caps["d:"+device]; c > 0 {
			return c
		}
	}
	return int(b.maxPerDevice.Load())
}

// playerDeviceLimit is the account's own limit on sessions from one device.
func (b *Bridge) playerDeviceLimit(sub, device string, limit int) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := 0
	for _, s := range b.sessions {
		if s.user == sub && s.device == device {
			n++
		}
	}
	if n >= limit {
		return "this device already has the most sessions it may have"
	}
	return ""
}

// limitReasonDevice is the relay's own limit on sessions from one device.
func (b *Bridge) limitReasonDevice(device string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	lim := b.maxPerDevice.Load()
	if c := b.caps["d:"+device]; c > 0 {
		lim = int64(c)
	}
	n := int64(0)
	for _, s := range b.sessions {
		if s.device == device {
			n++
		}
	}
	if lim > 0 && n >= lim {
		return "this device already has the most sessions it may have"
	}
	return ""
}

func (b *Bridge) limitReason(device, user string, userMax int) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if max := b.maxSessions.Load(); max > 0 && int64(len(b.sessions)) >= max {
		return "the relay is full right now; try again shortly"
	}
	if device != "" {
		lim := b.maxPerDevice.Load()
		if c := b.caps["d:"+device]; c > 0 {
			lim = int64(c)
		}
		if lim > 0 {
			n := 0
			for _, s := range b.sessions {
				if s.device == device {
					n++
				}
			}
			if int64(n) >= lim {
				return "this device already has the most sessions it may have"
			}
		}
	}
	if user != "" {
		lim := userMax
		if c := b.caps["u:"+user]; c > 0 {
			lim = c
		}
		if lim > 0 {
			n := 0
			for _, s := range b.sessions {
				if s.user == user {
					n++
				}
			}
			if n >= lim {
				return "this account already has the most sessions it may have"
			}
		}
	}
	return ""
}

// Wall sends an announcement line to every session: attached browsers get it on their WebSocket,
// held sessions have it buffered for the reconnect. It is the relay's /wall.
func (b *Bridge) Wall(text string) int {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0
	}
	line := []byte("\r\n*** RELAY: " + text + " ***\r\n")
	b.mu.Lock()
	list := make([]*bridgeSession, 0, len(b.sessions))
	for _, s := range b.sessions {
		list = append(list, s)
	}
	b.mu.Unlock()
	n := 0
	for _, s := range list {
		if s.send(line) {
			n++
		}
	}
	return n
}
