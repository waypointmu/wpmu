// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// Admin view of a player's session, and admin control (docs/design/38-control-and-observing.md,
// section 7 and 7.1). Off unless relay_control=on and an audit map is declared; refused otherwise.
//
// An admin signs in at the relay with their own token and opens
//
//	<bridge>?admin=1&list=1                       the sessions they may look at
//	<bridge>?admin=1&session=<id>                 a mirror of one
//
// sending {"type":"auth","token":"<jwt>","reason":"<why>"} first. The mirror is a head of kind admin:
// it receives the session's recent text and then the live stream, never sends a byte to the game
// (its input is refused) unless it holds control, is not counted by any limit, the heartbeat, the
// idle clock or the hold timer, and is not listed to the player's windows. Echo-off input is not
// recorded by the bridge, so the view cannot show it; what the player types is never in the stream.
//
// Order of events, fail closed. The relay holds no database credentials: the platform's audit
// function runs as the admin, through the operator's "audit" map (rolemap.go, role audit), called
// with the admin's own token. The relay acts on a step ONLY after that call answered ok with an
// audit id. If the call fails, the map is missing, or the data layer is down, the view or control
// is refused and nothing was shown or done. Steps:
//
//	view     on attach (reason required, at least 3 characters)
//	control  the admin's lock op take or request, with a reason
//	release  the admin gives control back (still viewing), or the player takes it back
//	leave    the admin closes the mirror
//
// Release and leave are audited after the fact, best effort: ending one's own access is never
// held back by a failed audit write (logged). The player gets the owner-wording notices through
// the ordinary lock.changed frames (lock.go); the platform's "while you were away" summary through
// the operator's "notices" map (api.notify_control_change).
//
// Privacy defaults (plan section 12): the admin's session list shows owner (the account id),
// address and when it began. A label (what the player's client calls the game, &as=) is shown only
// when the operator's accounts map says admin_labels for that admin. Control needs admin_control on
// the admin's accounts record and the world's admin_control_allowed from the worlds map (absent
// means allowed, as the platform's default; the audit function also enforces it). Control of a
// guest's session is refused. Decision 15 default: the player may take control back at any time.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/waypointmu/waypointmu/head/control"
)

var errAudit = errors.New("relay: the audit step was not confirmed")

// adminOK reports whether this relay serves admin views at all.
func (b *Bridge) adminOK() bool {
	return b.cfg.Auth == AuthJWT && b.cfg.Control && b.roleMap("audit") != nil
}

type adminSession struct {
	ID       string    `json:"id"`
	Owner    string    `json:"owner"`
	Host     string    `json:"host"`
	Port     int       `json:"port"`
	TLS      bool      `json:"tls"`
	Since    time.Time `json:"since"`
	Attached bool      `json:"attached"`
	Guest    bool      `json:"guest,omitempty"`
	Label    string    `json:"label,omitempty"`
}

// serveAdmin answers <bridge>?admin=1.
func (b *Bridge) serveAdmin(w http.ResponseWriter, r *http.Request, ip string) {
	if !b.fromSite(r) && !b.cfg.Desktop {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}
	origins := b.originPatterns()
	if b.cfg.Desktop {
		origins = []string{"*"}
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: b.cfg.Subprotocols, OriginPatterns: origins,
		CompressionMode: compressionFor(r.URL.Query())})
	if err != nil {
		return
	}
	deny := func(no *refusal) { _ = conn.Close(no.code, no.msg) }
	if !b.adminOK() {
		deny(refuse(StatusNotAllowed, "admin view is not set up on this relay"))
		return
	}
	msg, err := readAuth(r.Context(), conn)
	if err != nil || msg.Token == "" {
		deny(refuse(StatusSignIn, "sign in to use this relay"))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), lookupWait)
	defer cancel()
	claims, err := b.identify(ctx, msg.Token)
	switch {
	case errors.Is(err, ErrKeysUnavailable):
		deny(tryLater)
		return
	case err != nil:
		deny(refuse(StatusSignIn, "sign in to use this relay"))
		return
	case claims.Anonymous:
		deny(refuse(StatusNotAllowed, "admin view needs a signed-in administrator"))
		return
	}
	rec, no := b.account(ctx, claims.Sub)
	if no == nil {
		no = b.banned(claims.Sub, ip)
	}
	if no == nil && !rec.Bool("admin_view") { // the operator's accounts map says who may look at all
		no = refuse(StatusNotAllowed, "this account may not view sessions")
	}
	if no != nil {
		deny(no)
		return
	}
	q := r.URL.Query()
	if q.Get("list") == "1" {
		out, _ := json.Marshal(struct {
			Type     string         `json:"type"`
			Sessions []adminSession `json:"sessions"`
		}{"admin_sessions", b.adminSessions(rec.Bool("admin_labels"))})
		if writeAuthMsg(conn, "", false, false, true, false) != nil || writeText(conn, out) != nil {
			_ = conn.CloseNow()
			return
		}
		_ = conn.Close(websocket.StatusNormalClosure, "")
		return
	}
	s := b.sessionByID(q.Get("session"))
	if s == nil {
		deny(gameEnded)
		return
	}
	reason := strings.TrimSpace(msg.Reason)
	if len(reason) < 3 {
		deny(refuse(StatusNotAllowed, "say why you are looking (a few words)"))
		return
	}
	// The audit row first. Nothing is shown before the platform has answered with its id.
	auditID, no := b.auditStep(ctx, claims.Sub, msg.Token, s, "view", reason)
	if no != nil {
		b.record(Event{Kind: "admin_refused", Session: s.sid, User: s.user, Detail: no.msg})
		deny(no)
		return
	}
	if writeAuthMsg(conn, "", false, false, true, false) != nil { // admitted: the audit row exists
		_ = conn.CloseNow()
		return
	}
	done := make(chan struct{})
	h := &head{s: s, id: newHeadID(), conn: conn, observe: true, admin: true, lock: true, notices: true, adminSub: claims.Sub,
		token: msg.Token, reason: reason, done: done, stop: make(chan struct{}), q: make(chan headItem, headQueueItems)}
	if !s.attachAdmin(h, auditID) {
		deny(gameEnded)
		return
	}
	b.record(Event{Kind: "admin_view", Session: s.sid, User: s.user, Host: s.target.host, Port: s.target.port, TLS: s.target.tls, Detail: "audit " + auditID})
	<-done
}

// adminSessions lists the sessions an admin may look at: owner, address, start, and a label only
// when the operator allowed it.
func (b *Bridge) adminSessions(labels bool) []adminSession {
	b.mu.Lock()
	list := make([]*bridgeSession, 0, len(b.sessions))
	for _, s := range b.sessions {
		list = append(list, s)
	}
	b.mu.Unlock()
	out := []adminSession{}
	for _, s := range list {
		s.mu.Lock()
		if !s.closed && s.grant != nil {
			e := adminSession{ID: s.sid, Owner: s.user, Host: s.target.host, Port: s.target.port, TLS: s.target.tls,
				Since: s.created.UTC().Truncate(time.Second), Attached: s.attachedLocked(), Guest: s.grant.guest}
			if labels {
				e.Label = s.tag
			}
			out = append(out, e)
		}
		s.mu.Unlock()
	}
	return out
}

// attachAdmin adds the mirror to the session: the recent text, then the live stream. It reports
// false when the session has ended.
func (s *bridgeSession) attachAdmin(h *head, auditID string) bool {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	if s.adminIDs == nil {
		s.adminIDs = map[string]bool{}
	}
	s.adminIDs[h.id] = true
	var first []byte
	end := int64(0)
	if s.hist != nil {
		end = s.hist.total()
		first = append(first, s.hist.text...) // what the player's own recent text holds; a guest has none: live only
	}
	h.delivered.Store(end)
	s.heads = append(s.heads, h)
	h.put(headItem{p: frame(map[string]any{"type": "admin", "session": s.sid, "audit": auditID, "owner": s.user,
		"controller": s.controller, "observe": true, "id": h.id, "offset": end}), text: true}, true)
	if len(first) > 0 {
		h.put(headItem{p: first, end: end}, true)
	}
	s.mu.Unlock()
	go h.run()
	if s.lock != nil {
		s.lockJoin(h, false)
		_ = s.lock.SetView(s.sid, h.id, true) // the player is told activity has moved to the relay's foreground
	}
	go s.readAdmin(h)
	return true
}

// readAdmin is the read loop of a mirror: lock frames, token refreshes, nothing for the game
// unless the admin controls.
func (s *bridgeSession) readAdmin(h *head) {
	h.conn.SetReadLimit(maxClientMessage)
	for {
		typ, p, err := h.conn.Read(context.Background())
		if err == nil && typ == websocket.MessageText {
			if isActivity(p) {
				if s.lock != nil {
					s.lock.Touch(s.sid, h.id)
				}
				continue
			}
			if msg, ok := isLockFrame(p); ok {
				if s.lock == nil || !s.b.adminOK() {
					h.put(headItem{p: frame(map[string]string{"type": "lock.error", "op": msg.Op, "code": "refused"}), text: true}, true)
					continue
				}
				s.lockOp(h, msg)
				continue
			}
			if s.refreshAdminToken(h, p) {
				continue
			}
			s.headGone(h, false, false)
			return
		}
		if err == nil {
			err = s.headInput(h, p)
		}
		if err == nil {
			continue
		}
		s.headGone(h, websocket.CloseStatus(err) == websocket.StatusGoingAway, false)
		return
	}
}

// refreshAdminToken takes a refreshed token of the same admin; any other text frame signs the
// mirror out.
func (s *bridgeSession) refreshAdminToken(h *head, p []byte) bool {
	msg, err := parseAuthMessage(p)
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), lookupWait)
		var c Claims
		c, err = s.b.identify(ctx, msg.Token)
		cancel()
		if errors.Is(err, ErrKeysUnavailable) {
			return true
		}
		if err == nil && c.Sub != h.adminSub {
			err = errors.New("that token is for another account")
		}
		if err == nil {
			h.tokMu.Lock()
			h.token = msg.Token
			h.tokMu.Unlock()
			return true
		}
	}
	_ = h.conn.Close(StatusSignIn, clip(err.Error(), 100))
	return false
}

// headLeft is what a window leaving does to the lock; an admin's leaving is audited too.
func (s *bridgeSession) headLeft(h *head) {
	if h.admin && s.lock != nil && s.lock.Controller(s.sid) == h.id {
		s.auditLater(h, "release", "the admin left while in control")
	}
	s.lockLeave(h.id)
	if h.admin {
		s.auditLater(h, "leave", "")
		s.b.record(Event{Kind: "admin_left", Session: s.sid, User: s.user, Host: s.target.host, Port: s.target.port, TLS: s.target.tls})
	}
}

// adminControl is an admin's request for control: the capability on their record, the world's
// flag, then the audit row, and only then the lock.
func (s *bridgeSession) adminControl(h *head, reason string) error {
	b := s.b
	if s.lock == nil || s.grant == nil || s.grant.guest {
		return control.ErrNotAllowed // a guest's session has no account to answer to
	}
	ctx, cancel := context.WithTimeout(context.Background(), lookupWait)
	defer cancel()
	rec, no := b.account(ctx, h.adminSub)
	if no != nil || !rec.Bool("admin_control") {
		return control.ErrForbidden
	}
	if !b.worldAllowsAdminControl(ctx, s.target) {
		return errors.Join(control.ErrNotAllowed, errors.New("the game does not allow it"))
	}
	reason = strings.TrimSpace(reason)
	if len(reason) < 3 {
		return errors.Join(control.ErrNotAllowed, errors.New("a reason is needed"))
	}
	h.tokMu.Lock()
	token := h.token
	h.tokMu.Unlock()
	if _, no := b.auditStep(ctx, h.adminSub, token, s, "control", reason); no != nil {
		b.record(Event{Kind: "admin_refused", Session: s.sid, User: s.user, Detail: no.msg})
		return errors.Join(control.ErrNotAllowed, errAudit)
	}
	if err := s.lock.Take(s.sid, h.id, true); err != nil {
		return err
	}
	b.record(Event{Kind: "admin_control", Session: s.sid, User: s.user, Host: s.target.host, Port: s.target.port, TLS: s.target.tls})
	return nil
}

// adminRelease gives control back; the audit follows.
func (s *bridgeSession) adminRelease(h *head, reason string) error {
	if err := s.lock.Release(s.sid, h.id); err != nil {
		return err
	}
	s.auditLater(h, "release", reason)
	return nil
}

// worldAllowsAdminControl reads the world's admin_control_allowed from the worlds map. Absent, or no
// map, is allowed (the platform's default); the audit function enforces it as well.
func (b *Bridge) worldAllowsAdminControl(ctx context.Context, t target) bool {
	m := b.roleMap("worlds")
	if m == nil {
		return true
	}
	rec, ans, _ := m.Lookup(ctx, strings.ToLower(hostPort(t)))
	if ans != AnswerFound || !rec.Has("admin_control_allowed") {
		return true
	}
	return rec.Bool("admin_control_allowed")
}

func hostPort(t target) string { return t.host + ":" + strconv.Itoa(t.port) }

// auditStep calls the operator's audit map for one step and returns the audit id. Any failure is
// a refusal: the caller must not act.
func (b *Bridge) auditStep(ctx context.Context, admin, token string, s *bridgeSession, step, reason string) (string, *refusal) {
	m := b.roleMap("audit")
	if m == nil {
		return "", refuse(StatusNotAllowed, "admin access needs an audit map")
	}
	rec, err := m.Call(ctx, Record{"admin": admin, "session": s.sid, "owner": s.user, "step": step, "reason": reason,
		"world": hostPort(s.target), "relay_id": b.cfg.ID}, map[string]string{"token": token})
	if err != nil {
		var he *HTTPStatusError
		if errors.As(err, &he) && he.Status >= 400 && he.Status < 500 && he.Status != 408 && he.Status != 429 {
			return "", refuse(StatusNotAllowed, clip(platformMessage(he.Body, "the platform refused this step"), 120))
		}
		b.log.Warn("relay: the audit step could not be written", "step", step, "err", err)
		return "", refuse(websocket.StatusTryAgainLater, "the audit could not be written; nothing was shown or done")
	}
	if !rec.Bool("ok") || rec.Text("audit_id") == "" {
		return "", refuse(StatusNotAllowed, clip(platformMessage("", "the platform did not confirm the audit"), 120))
	}
	return rec.Text("audit_id"), nil
}

// platformMessage is the message of a PostgREST error body, else def.
func platformMessage(body, def string) string {
	var e struct {
		Message string `json:"message"`
	}
	if json.Unmarshal([]byte(body), &e) == nil && e.Message != "" {
		return e.Message
	}
	return def
}

// auditLater audits a step that has been taken (release, leave), without making the admin wait; a
// failure is logged.
func (s *bridgeSession) auditLater(h *head, step, reason string) {
	h.tokMu.Lock()
	token := h.token
	h.tokMu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, no := s.b.auditStep(ctx, h.adminSub, token, s, step, reason); no != nil {
			s.b.log.Warn("relay: an admin step could not be audited", "step", step, "session", s.sid, "why", no.msg)
		}
	}()
}

// notifyPlatform tells the operator's notices map about a change in who sees or drives the session
// (api.notify_control_change), for the player's summary at next sign-in. prevAdmin says the
// controller before the change was an admin, forced that the player took control back from them.
func (s *bridgeSession) notifyPlatform(c control.Change, prevAdmin, forced bool) {
	change := ""
	switch {
	case c.Reason == control.ReasonAdminView && c.Actor == control.ActorAdmin:
		if c.Level == control.LevelView {
			change = "viewing"
		} else {
			change = "left"
		}
	case c.Reason == control.ReasonAdminControl:
		change = "control_started"
	case prevAdmin && c.Controller != c.Previous:
		if c.Reason == control.ReasonRelease && c.Actor == control.ActorAdmin && !forced {
			change = "released"
		} else {
			change = "control_ended"
		}
	}
	if change == "" {
		return
	}
	m := s.b.roleMap("notices")
	if m == nil {
		return
	}
	rec := Record{"session": s.sid, "change": change, "label": "staff", "note": "", "at": c.At}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := m.Send(ctx, rec); err != nil {
			s.b.log.Warn("relay: a control notice was not sent to the platform", "change", change, "err", err)
		}
	}()
}
