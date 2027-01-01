// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// relay_auth=jwt: who may use this relay and for what. The client opens the bridge and says who it
// is in its first message. A signed-in player sends the token from the sign-in server:
//
//	{"type":"auth","token":"<jwt>"}
//
// A guest on an allowed website sends a CAPTCHA answer the first time, and is given a pass of this
// relay's own to use from then on (the sign-in server never hears about guests):
//
//	{"type":"auth","guest":true,"captcha":"<turnstile response>"}
//	{"type":"auth","token":"wpg_..."}
//
// The relay answers {"type":"auth","ok":true}, with "guest_token" when it has just made a pass,
// and then speaks telnet in binary frames as always.
// A later text frame of the same form replaces the token when the client has refreshed it, and
// {"type":"active"} says the person at the keyboard did something (idle.go). Who the player is
// comes from the token; what they may do comes from the accounts, groups, policy and worlds maps,
// within the relay's own settings from the limits map, if there is one (limits.go).

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// Close codes a client can act on.
const (
	StatusSignIn     = websocket.StatusCode(4401) // no token, or one that is not valid: sign in again
	StatusNotAllowed = websocket.StatusCode(4403) // signed in, but this is not allowed
)

// guestPrefix marks a token as one of this relay's guest passes.
const guestPrefix = "wpg_"

const (
	authWait     = 10 * time.Second
	maxAuthBytes = 16 << 10
	lookupWait   = 6 * time.Second
)

// grant is what an admitted connection may do.
type grant struct {
	sub       string
	guest     bool
	group     string        // a signed-in player's group, from the accounts map; under Bridge.mu once admitted
	playAny   bool          // the account holds play.any: a relay whose user_games is permitted lets it connect to any game
	keep      bool          // hold is a time the limits map gave: a closed page's games are kept for all of it
	maxUser   int           // game sessions this player may hold at once; -1: the relay's default
	perDevice int           // per device for this player; -1: the relay's default
	hold      time.Duration // how long a detached session is kept
	idle      time.Duration // how long without input before everything of theirs ends; 0 never
	forward   string        // the game's forwarding mode, when a worlds map decided it
	wsPath    string
}

// refusal is why a connection was not admitted: what the client is told and with which code.
type refusal struct {
	code websocket.StatusCode
	msg  string
}

func refuse(code websocket.StatusCode, msg string) *refusal { return &refusal{code, msg} }

var tryLater = refuse(websocket.StatusTryAgainLater, "the relay cannot check this right now; try again shortly")

// SetMaps gives the bridge the maps /relaymap declares.
func (b *Bridge) SetMaps(m *MapRegistry) {
	b.mu.Lock()
	b.maps = m
	b.mu.Unlock()
}

func (b *Bridge) roleMap(role string) *RoleMap {
	b.mu.Lock()
	m := b.maps
	b.mu.Unlock()
	return m.Get(role)
}

// fromSite reports whether the request comes from one of our pages (relay_origin_allow).
func (b *Bridge) fromSite(r *http.Request) bool {
	o := r.Header.Get("Origin")
	return o != "" && (slices.Contains(b.cfg.Origins, o) || slices.Contains(b.cfg.Origins, "*"))
}

// guestsAllowed reads access_mode from the policy map; without one, relay_anonymous decides.
func (b *Bridge) guestsAllowed(ctx context.Context) (bool, *refusal) {
	m := b.roleMap("policy")
	if m == nil {
		return b.cfg.Anonymous, nil
	}
	rec, ans, _ := m.Lookup(ctx, "access_mode")
	if ans != AnswerFound {
		return false, tryLater
	}
	return rec.Text("value") == "anonymous", nil
}

// account looks a signed-in player up and returns their record if they may connect.
// errNoAccount is the refusal for a sign-in that has no account (the accounts map says not found).
var errNoAccount = refuse(StatusNotAllowed, "there is no account for this sign-in")

func (b *Bridge) account(ctx context.Context, sub string) (Record, *refusal) {
	m := b.roleMap("accounts")
	if m == nil {
		b.log.Warn("relay: relay_auth is jwt but no accounts map is declared")
		return nil, tryLater
	}
	rec, ans, _ := m.Lookup(ctx, sub)
	switch {
	case ans == AnswerTempFail:
		return nil, tryLater
	case ans == AnswerNotFound:
		return nil, errNoAccount
	case rec.Text("sub") != sub && b.cfg.StrictSub:
		return nil, tryLater
	case !rec.Bool("may_connect") || (rec.Has("enabled") && !rec.Bool("enabled")):
		msg := rec.Text("reason")
		if msg == "" {
			msg = "this account may not use the relay"
		}
		return nil, refuse(StatusNotAllowed, clip(msg, 100))
	case rec.Has("expires") && time.Now().After(rec.Time("expires")):
		return nil, refuse(StatusNotAllowed, "this account has expired")
	}
	return rec, nil
}

func clip(s string, n int) string {
	if len(s) > n {
		return strings.ToValidUTF8(s[:n], "")
	}
	return s
}

// admit decides whether verified claims may open target t, and with what limits.
func (b *Bridge) admit(ctx context.Context, c Claims, t target, site bool) (*grant, *refusal) {
	g := &grant{sub: c.Sub, guest: c.Anonymous, maxUser: -1, perDevice: -1, hold: time.Duration(b.holdTime.Load()) * time.Second}
	var worlds []string
	if c.Anonymous {
		if !site {
			return nil, refuse(StatusNotAllowed, "guests can play on the website only")
		}
		ok, no := b.guestsAllowed(ctx)
		if no != nil {
			return nil, no
		}
		if !ok {
			return nil, refuse(StatusSignIn, "sign in to play")
		}
	} else {
		rec, no := b.account(ctx, c.Sub)
		if no != nil {
			return nil, no
		}
		g.group = rec.Text("group")
		g.playAny = rec.Bool("play_any")
		// The account's limits apply below this relay's own ceilings, never above them.
		if rec.Has("max_sessions") {
			g.maxUser = max(rec.Int("max_sessions"), 0)
		}
		if rec.Has("per_device") {
			g.perDevice = max(rec.Int("per_device"), 0)
		}
		if rec.Has("hold") {
			h := time.Duration(max(rec.Int("hold"), 0)) * time.Second
			if ceiling := g.hold; ceiling < 0 || h < ceiling {
				g.hold = h
			}
		}
		g.setIdle(rec)
		worlds = rec.List("worlds")
	}
	if c.Anonymous {
		g.idle, g.hold = b.cfg.GuestIdle, -1
		if no := b.guestLimits(ctx, g); no != nil {
			return nil, no
		}
	}

	needCatalog := b.cfg.AllowCatalog || (c.Anonymous && b.cfg.AnonCatalogOnly) || len(worlds) > 0
	if needCatalog {
		m := b.roleMap("worlds")
		if m == nil {
			b.log.Warn("relay: a worlds map is needed for this connection and none is declared")
			return nil, tryLater
		}
		rec, ans, _ := m.Lookup(ctx, strings.ToLower(net.JoinHostPort(t.host, strconv.Itoa(t.port))))
		switch {
		case ans == AnswerTempFail:
			return nil, tryLater
		case ans == AnswerNotFound:
			return nil, refuse(StatusNotAllowed, "that game is not in the world catalog")
		case !strings.EqualFold(rec.Text("host"), t.host) || rec.Int("port") != t.port:
			return nil, tryLater
		case len(worlds) > 0 && !slices.Contains(worlds, rec.Text("id")):
			return nil, refuse(StatusNotAllowed, "this account may not connect to that game")
		}
		if fw := rec.Text("forward"); fw == ForwardOff || fw == ForwardProxy1 || fw == ForwardProxy2 || fw == ForwardXFF {
			g.forward, g.wsPath = fw, rec.Text("forward_ws_path")
		}
	}
	return g, nil
}

// guestLimits applies the "anonymous" group from the groups map, if there is one, below this
// relay's own ceilings. Without a groups map the relay's own limits are the guest limits.
func (b *Bridge) guestLimits(ctx context.Context, g *grant) *refusal {
	m := b.roleMap("groups")
	if m == nil {
		return nil
	}
	rec, ans, _ := m.Lookup(ctx, "anonymous")
	switch ans {
	case AnswerTempFail:
		return tryLater
	case AnswerNotFound:
		return nil
	}
	if rec.Has("max_sessions") {
		g.maxUser = max(rec.Int("max_sessions"), 0)
	}
	if rec.Has("per_device") {
		g.perDevice = max(rec.Int("per_device"), 0)
	}
	g.setIdle(rec)
	return nil
}

// setIdle takes the idle limit from an accounts or groups answer. A player with one keeps their
// games while their browser is away, until the limit is up, so the hold time no longer applies.
func (g *grant) setIdle(rec Record) {
	if rec.Has("idle") {
		g.idle, g.hold = time.Duration(max(rec.Int("idle"), 0))*time.Second, -1
	}
}

type authMessage struct {
	Type    string `json:"type"`
	Token   string `json:"token"`
	Guest   bool   `json:"guest"`
	Captcha string `json:"captcha"`
	Reason  string `json:"reason"` // an admin's reason for looking (adminview.go); only read there
}

// readAuth reads the client's first message.
func readAuth(ctx context.Context, conn *websocket.Conn) (authMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, authWait)
	defer cancel()
	conn.SetReadLimit(maxAuthBytes)
	typ, p, err := conn.Read(ctx)
	if err != nil {
		return authMessage{}, err
	}
	if typ != websocket.MessageText {
		return authMessage{}, errors.New("the first message was not an auth message")
	}
	return parseAuthMessage(p)
}

func parseAuthMessage(p []byte) (authMessage, error) {
	var m authMessage
	if json.Unmarshal(p, &m) != nil || m.Type != "auth" || (m.Token == "" && !m.Guest) {
		return m, errors.New("the first message was not an auth message")
	}
	return m, nil
}

// identify turns a token into who holds it: a guest pass of ours, or a sign-in server token.
func (b *Bridge) identify(ctx context.Context, token string) (Claims, error) {
	b.mu.Lock()
	v, guests := b.verifier, b.guests
	b.mu.Unlock()
	if strings.HasPrefix(token, guestPrefix) {
		if guests != nil {
			if sub, ok := guests.Lookup(token); ok && b.stillHere(sub) {
				return Claims{Sub: sub, Anonymous: true}, nil
			}
		}
		return Claims{}, errors.New("that guest pass is no longer valid")
	}
	if v == nil {
		return Claims{}, ErrKeysUnavailable
	}
	return v.Verify(ctx, token)
}

// newGuest checks that a new guest may have a pass at all: on an allowed website, guests switched on, and
// the CAPTCHA passed. It returns the pass.
func (b *Bridge) newGuest(ctx context.Context, r *http.Request, captcha, ip string) (string, Claims, *refusal) {
	if !b.fromSite(r) {
		return "", Claims{}, refuse(StatusNotAllowed, "guests can play on the website only")
	}
	ok, no := b.guestsAllowed(ctx)
	if no != nil {
		return "", Claims{}, no
	}
	if !ok {
		return "", Claims{}, refuse(StatusSignIn, "sign in to play")
	}
	if b.cfg.Captcha {
		if b.cfg.CaptchaSecret == "" {
			b.log.Warn("relay: guests are on but " + VarCaptchaKey + " is not set, so no guest can be let in (or set " + VarCaptcha + "=off)")
			return "", Claims{}, tryLater
		}
		if captcha == "" {
			return "", Claims{}, refuse(StatusSignIn, "the check that you are not a bot did not run; reload the page")
		}
		passed, err := b.verifyCaptcha(ctx, captcha, ip)
		if err != nil {
			b.log.Warn("relay: the CAPTCHA could not be verified", "err", err)
			return "", Claims{}, tryLater
		}
		if !passed {
			return "", Claims{}, refuse(StatusSignIn, "the check that you are not a bot did not pass; reload the page")
		}
	}
	token, sub := b.guests.issueGuest()
	return token, Claims{Sub: sub, Anonymous: true}, nil
}

// servePass gives a guest their pass without opening a game: <bridge>?pass=1, then the same guest
// message as a game connection. The page does this once, so however many worlds it then opens or
// reconnects at the same time, the CAPTCHA runs once.
func (b *Bridge) servePass(w http.ResponseWriter, r *http.Request, ip string) {
	if !b.fromSite(r) {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: b.cfg.Subprotocols, OriginPatterns: b.originPatterns()})
	if err != nil {
		return
	}
	msg, err := readAuth(r.Context(), conn)
	if err != nil || !msg.Guest || msg.Token != "" {
		_ = conn.Close(StatusSignIn, "ask for a guest pass")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), lookupWait)
	defer cancel()
	var token string
	var claims Claims
	no := b.banned("", ip)
	if no == nil {
		token, claims, no = b.newGuest(ctx, r, msg.Captcha, ip)
	}
	if no == nil {
		g := &grant{sub: claims.Sub, guest: true, idle: b.cfg.GuestIdle}
		var l *relayLimits
		if l, no = b.currentLimits(ctx); no == nil && l != nil {
			no = l.mayPlay(true, "")
		}
		if no == nil {
			no = b.guestLimits(ctx, g)
		}
		if no == nil {
			g.idle = b.idleLimitFor(true, g.idle)
			b.arrived(g.sub, g.idle)
		} else {
			b.guests.Revoke(claims.Sub)
		}
	}
	if no != nil {
		_ = conn.Close(no.code, no.msg)
		return
	}
	if writeAuthOK(conn, token) != nil {
		b.guests.Revoke(claims.Sub)
		_ = conn.CloseNow()
		return
	}
	_ = conn.Close(websocket.StatusNormalClosure, "")
}

func (b *Bridge) verifyCaptcha(ctx context.Context, response, ip string) (bool, error) {
	if err := checkMapURL(b.cfg.CaptchaURL, b.cfg.MapAllow); err != nil {
		return false, err
	}
	form := url.Values{"secret": {b.cfg.CaptchaSecret}, "response": {response}}
	if ip != "" {
		form.Set("remoteip", ip)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.cfg.CaptchaURL, strings.NewReader(form.Encode()))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := newMapClient(b.cfg.MapAllow).Do(req)
	if err != nil {
		return false, errors.New("the verification request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, &HTTPStatusError{Status: resp.StatusCode}
	}
	var out struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, mapMaxBody)).Decode(&out); err != nil {
		return false, err
	}
	return out.Success, nil
}

// authenticate runs the sign-in part of a new connection. On refusal it has closed conn. minted is
// the guest pass made for this connection, if one was.
func (b *Bridge) authenticate(conn *websocket.Conn, r *http.Request, t target, ip, device string) (g *grant, minted string, admitted bool) {
	deny := func(no *refusal, sub string) (*grant, string, bool) {
		b.record(Event{Kind: "refused", IP: ip, Device: DeviceHash(device), User: sub, Host: t.host, Port: t.port, TLS: t.tls, Detail: no.msg})
		_ = conn.Close(no.code, no.msg)
		return nil, "", false
	}
	msg, err := readAuth(r.Context(), conn)
	if err != nil {
		return deny(refuse(StatusSignIn, "sign in to use this relay"), "")
	}
	ctx, cancel := context.WithTimeout(context.Background(), lookupWait)
	defer cancel()
	var claims Claims
	if msg.Token == "" {
		var no *refusal
		if minted, claims, no = b.newGuest(ctx, r, msg.Captcha, ip); no != nil {
			return deny(no, "")
		}
	} else {
		claims, err = b.identify(ctx, msg.Token)
		switch {
		case errors.Is(err, ErrKeysUnavailable):
			return deny(tryLater, "")
		case err != nil:
			return deny(refuse(StatusSignIn, err.Error()), "")
		}
	}
	g, no := b.admit(ctx, claims, t, b.fromSite(r))
	if no == nil {
		no = b.banned(claims.Sub, ip)
	}
	if no == nil {
		no = b.applyLimits(ctx, g, t, device, r.URL.Query().Get("session") != "")
	}
	if no != nil {
		if minted != "" {
			b.guests.Revoke(claims.Sub) // they never received it
		}
		return deny(no, claims.Sub)
	}
	b.arrived(g.sub, g.idle)
	return g, minted, true
}

func writeAuthOK(conn *websocket.Conn, guestToken string) error {
	return writeAuthMsg(conn, guestToken, false, false, false, false)
}

// writeAuth is writeAuthMsg for this relay: it adds "lock":1 when relay_control is on (lock.go), and the history announcement when the upload is on. It says that the relay fetches packages (fetch.go).
func (b *Bridge) writeAuth(conn *websocket.Conn, guestToken string, control bool) error {
	return writeAuthMsg(conn, guestToken, control, control && b.uploads != nil, control && b.cfg.Control, true)
}

// writeAuth admits a client. control says the relay takes the fan-out frames of fanout.go from a
// head that attached in the new mode, which a client may rely on only when it saw "control":1.
// history says the relay will send the account's own history key to a head that attached in the new
// mode (the history_key frame, fanout.go): it is on only with relay_history_upload. lock says the relay
// takes the lock frames of lock.go.
func writeAuthMsg(conn *websocket.Conn, guestToken string, control, history, lock, fetch bool) error {
	msg := `{"type":"auth","ok":true`
	if control {
		msg += controlAnnounce
		if history {
			msg += historyAnnounce
		}
	}
	if lock {
		msg += lockAnnounce
	}
	if fetch {
		msg += fetchAnnounce
	}
	if guestToken != "" {
		msg += `,"guest_token":"` + guestToken + `"`
	}
	return writeText(conn, []byte(msg+`}`))
}

// writeAuthJoined admits a client that asked to connect and is being given a game the player
// already has running: it is told before any output, so that it sends no login.
func (b *Bridge) writeAuthJoined(conn *websocket.Conn) error {
	ann := controlAnnounce + fetchAnnounce
	if b.cfg.Control {
		ann += lockAnnounce
	}
	return writeText(conn, []byte(`{"type":"auth","ok":true`+ann+`,"joined":true}`))
}

// refreshToken handles a text frame on an admitted session. It reports false, having closed the
// socket, if the frame is not a valid token for the same player.
func (s *bridgeSession) refreshToken(conn *websocket.Conn, p []byte) bool {
	msg, err := parseAuthMessage(p)
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), lookupWait)
		var c Claims
		c, err = s.b.identify(ctx, msg.Token)
		cancel()
		if errors.Is(err, ErrKeysUnavailable) {
			return true
		}
		if err == nil && c.Sub != s.grant.sub {
			err = errors.New("that token is for another account")
		}
	}
	if err != nil {
		_ = conn.Close(StatusSignIn, clip(err.Error(), 100))
		return false
	}
	return true
}

// recheckSessions asks again about every signed-in session, and ends those that are no longer
// allowed. A backend that cannot answer ends nothing.
func (b *Bridge) recheckSessions(ctx context.Context) {
	b.mu.Lock()
	var list []*bridgeSession
	for _, s := range b.sessions {
		if s.grant != nil {
			list = append(list, s)
		}
	}
	b.mu.Unlock()
	for _, s := range list {
		lctx, cancel := context.WithTimeout(ctx, lookupWait)
		var no *refusal
		if s.grant.guest {
			var ok bool
			if ok, no = b.guestsAllowed(lctx); no == nil && !ok {
				no = refuse(StatusSignIn, "guest play has been turned off")
			}
		} else {
			var rec Record
			if rec, no = b.account(lctx, s.grant.sub); no == nil {
				b.mu.Lock()
				s.grant.group = rec.Text("group") // enforceLimits looks at it
				b.mu.Unlock()
				if rec.Has("idle") {
					b.setIdleFor(s.grant.sub, b.idleLimitFor(false, time.Duration(max(rec.Int("idle"), 0))*time.Second)) // an admin may have changed it
				}
			}
		}
		cancel()
		if no == nil || no == tryLater {
			continue
		}
		if no == errNoAccount && !s.grant.guest {
			b.accountEnded(s.grant.sub) // removed, not just disabled: its history key goes with it
		}
		b.record(Event{Kind: "kicked", Session: s.sid, Device: DeviceHash(s.device), User: s.grant.sub, Host: s.target.host, Port: s.target.port, TLS: s.target.tls, Detail: no.msg})
		s.closeWith(no.code, no.msg)
	}
}

// Start runs the bridge's background work (re-checks, heartbeats, the event log drain) until the
// returned function is called.
func (b *Bridge) Start() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	every := func(d time.Duration, fn func(context.Context)) {
		go func() {
			t := time.NewTicker(d)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					fn(ctx)
				}
			}
		}()
	}
	if b.cfg.Auth == AuthJWT {
		done := b.adoptHandoff()
		if done == "" {
			done = b.takeDoneCommand() // a restart through the client's /restart
		}
		if id := os.Getenv(envForced); id != "" {
			_ = os.Unsetenv(envForced)
			done = id
		}
		if done != "" {
			go func() {
				for tries := 0; tries < 30 && ctx.Err() == nil; tries++ {
					if b.report(ctx, done, "done", "now running "+b.programVersion()) == nil {
						return
					}
					time.Sleep(2 * time.Second)
				}
			}()
		}
		every(limitsPoll, b.runCommands)
		every(b.cfg.Recheck, b.recheckSessions)
		every(time.Second, func(context.Context) { b.expireIdle() })
		if b.cfg.Control {
			every(time.Second, func(context.Context) { b.sweepLocks() })
		}
		every(limitsPoll, func(ctx context.Context) {
			b.refreshLimits(ctx)
			b.enforceLimits()
		})
		go b.refreshModeration(ctx)
		every(limitsPoll, b.refreshModeration)
	}
	b.startSpill(ctx.Done()) // after a restart's games are adopted: what no game owns is lost or orphaned
	b.startUploads(ctx.Done())
	if b.cfg.Heartbeat > 0 {
		every(b.cfg.Heartbeat, b.sendHeartbeat)
		every(b.cfg.Heartbeat, b.sendGames)
	}
	go b.watchGames(ctx)
	if b.cfg.EventLog != "" {
		d := &eventDrain{b: b, path: b.cfg.EventLog}
		every(2*time.Second, d.run)
	}
	return cancel
}

func (b *Bridge) sendHeartbeat(ctx context.Context) {
	m := b.roleMap("heartbeat")
	if m == nil {
		return
	}
	var live, held int64
	for _, s := range b.Sessions() {
		if s.Attached {
			live++
		} else {
			held++
		}
	}
	guests, users := b.playerCounts()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	fds := int64(0)
	if d, err := os.ReadDir("/dev/fd"); err == nil {
		fds = int64(len(d))
	}
	err := m.Send(ctx, Record{"relay_id": b.cfg.ID, "at": time.Now(), "live": live, "held": held,
		"mem_bytes": int64(ms.Sys), "fds": fds, "cpu_pct": int64(0), "draining": false, "guest_players": guests, "user_players": users, "version": b.programVersion()})
	if err != nil && ctx.Err() == nil {
		b.log.Warn("relay: heartbeat not sent", "err", err)
	}
}

// eventDrain sends the lines of the local event log to the events map, in order, remembering how
// far it got in <log>.sent. While the backend is down the lines wait in the file.
type eventDrain struct {
	b    *Bridge
	path string
}

func (d *eventDrain) run(ctx context.Context) {
	m := d.b.roleMap("events")
	if m == nil {
		return
	}
	posFile := d.path + ".sent"
	var pos int64
	if raw, err := os.ReadFile(posFile); err == nil {
		pos, _ = strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	}
	f, err := os.Open(d.path)
	if err != nil {
		return
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || st.Size() == pos {
		return
	} else if st.Size() < pos {
		pos = 0 // the log was rotated
	}
	if _, err := f.Seek(pos, io.SeekStart); err != nil {
		return
	}
	start := pos
	rd := bufio.NewReader(f)
	for n := 0; n < 500 && ctx.Err() == nil; n++ {
		line, err := rd.ReadBytes('\n')
		if err != nil {
			break // a line still being written waits for the next round
		}
		var e Event
		if json.Unmarshal(line, &e) == nil {
			if err := m.Send(ctx, d.record(e, line)); err != nil {
				var he *HTTPStatusError
				if !errors.As(err, &he) || (he.Status != 400 && he.Status != 409 && he.Status != 422) {
					break // try again later, from this line
				}
				d.b.log.Warn("relay: the events map refused a line; skipping it", "kind", e.Kind, "err", err)
			}
		}
		pos += int64(len(line))
	}
	if pos != start {
		tmp := posFile + ".tmp"
		if os.WriteFile(tmp, []byte(strconv.FormatInt(pos, 10)), 0o600) == nil {
			_ = os.Rename(tmp, posFile)
		}
	}
}

func (d *eventDrain) record(e Event, line []byte) Record { return d.b.eventRecord(e, line) }

// eventRecord is an event as the events map (or the history map's event call) takes it.
func (b *Bridge) eventRecord(e Event, line []byte) Record {
	sum := sha256.Sum256(append([]byte(b.cfg.ID+"\x00"), line...))
	detail := map[string]any{"tls": e.TLS}
	if e.IP != "" {
		detail["ip"] = e.IP
	}
	if e.Forward != "" {
		detail["forward"] = e.Forward
	}
	if e.Detail != "" {
		detail["detail"] = e.Detail
	}
	if e.Session != "" {
		detail["session"] = e.Session
	}
	if e.Game != "" {
		detail["game_addr"] = e.Game
	}
	if e.Local != "" {
		detail["local_addr"] = e.Local
	}
	if e.Public != "" {
		detail["public_ip"] = e.Public
	}
	if e.Kind == "disconnected" {
		detail["seconds"] = e.Seconds
		detail["reason"] = e.Reason
	}
	if e.Kind == "lost" {
		detail["offset"] = e.Offset
	}
	dj, _ := json.Marshal(detail)
	world := ""
	if e.Host != "" {
		world = net.JoinHostPort(e.Host, strconv.Itoa(e.Port))
	}
	return Record{"id": hex.EncodeToString(sum[:16]), "relay_id": b.cfg.ID, "at": e.Time, "source": "relay:" + b.cfg.ID,
		"kind": e.Kind, "account": e.User, "device_hash": e.Device, "world": world, "detail": json.RawMessage(dj)}
}
