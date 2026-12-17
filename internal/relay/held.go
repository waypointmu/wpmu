// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// A signed-in player's games belong to the player, not to one of their browsers (relay_auth=jwt).
// A client asks which games it has open here with <bridge>?sessions=1: it sends its auth message,
// is answered
//
//	{"type":"auth","ok":true}
//	{"type":"sessions","sessions":[{"id":"...","host":"...","port":4000,"tls":false,"since":"..."}]}
//
// and the socket closes. To take one up it opens the bridge as for that game, with &session=<id>
// added; &if=free asks only for a game no other device is showing, and &history=1 asks for the
// recent text of the game, for a device that has seen none of it. No game is ever dialed for a
// session id. With &announce=1 a signed-in player is told the id of the session they are attached
// to, as {"type":"session","id":"..."} before any game output.
//
// A client that is asked to connect to a game, rather than to take up one it has seen listed, adds
// &join=1 to an ordinary dial: if the player already has a game running at that address it is
// attached to that one instead of dialing, and the admission is {"type":"auth","ok":true,
// "joined":true}. &as=<opaque tag> says which character or saved world the connection is for; games
// with two different tags are never joined, and a missing tag matches any. &if=free applies as above.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/coder/websocket"
)

const (
	// StatusGone closes an attach to a session that is not here any more, or was never the player's.
	StatusGone = websocket.StatusCode(4404)
	// StatusElsewhere closes an &if=free attach to a game another device is showing.
	StatusElsewhere = websocket.StatusCode(4409)
)

var (
	gameEnded     = refuse(StatusGone, "that game connection has ended")
	gameElsewhere = refuse(StatusElsewhere, "this game is open on another of your devices")
)

type openGame struct {
	ID    string    `json:"id"`
	Host  string    `json:"host"`
	Port  int       `json:"port"`
	TLS   bool      `json:"tls"`
	Since time.Time `json:"since"`
}

// serveSessions answers <bridge>?sessions=1. Asking is not activity: it does not put off the idle
// limit, since a page asks by itself.
func (b *Bridge) serveSessions(w http.ResponseWriter, r *http.Request, ip string) {
	origins := b.originPatterns()
	if b.cfg.Desktop {
		origins = []string{"*"}
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: b.cfg.Subprotocols, OriginPatterns: origins})
	if err != nil {
		return
	}
	deny := func(no *refusal) { _ = conn.Close(no.code, no.msg) }
	msg, err := readAuth(r.Context(), conn)
	if err != nil || msg.Token == "" {
		deny(refuse(StatusSignIn, "sign in to use this relay"))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), lookupWait)
	defer cancel()
	claims, err := b.identify(ctx, msg.Token)
	if err != nil {
		deny(refuse(StatusSignIn, "sign in to use this relay"))
		return
	}
	if claims.Anonymous {
		deny(refuse(StatusNotAllowed, "only a signed-in player has games to list"))
		return
	}
	rec, no := b.account(ctx, claims.Sub)
	if no != nil {
		deny(no)
		return
	}
	if no := b.banned(claims.Sub, ip); no != nil {
		deny(no)
		return
	}
	l, no := b.currentLimits(ctx)
	if no == nil && l != nil {
		no = l.mayPlay(false, rec.Text("group"))
	}
	if no != nil {
		deny(no)
		return
	}
	out, _ := json.Marshal(struct {
		Type     string     `json:"type"`
		Sessions []openGame `json:"sessions"`
	}{"sessions", b.openGames(claims.Sub)})
	if writeAuthOK(conn, "") != nil || writeText(conn, out) != nil {
		_ = conn.CloseNow()
		return
	}
	_ = conn.Close(websocket.StatusNormalClosure, "")
}

func writeText(conn *websocket.Conn, p []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, p)
}

// resumableBy reports whether s is a game the signed-in player sub may list and attach to. A game
// whose client negotiates MCCP itself cannot be joined by another page.
func (s *bridgeSession) resumableBy(sub string) bool {
	return s.grant != nil && !s.grant.guest && s.grant.sub == sub && s.stream != nil
}

// openGames is the games sub has open here, oldest first.
func (b *Bridge) openGames(sub string) []openGame {
	b.mu.Lock()
	out := []openGame{}
	if p := b.people[sub]; p != nil && !p.expired(b.now()) {
		for _, s := range b.sessions {
			if s.resumableBy(sub) {
				out = append(out, openGame{ID: s.sid, Host: s.target.host, Port: s.target.port, TLS: s.target.tls, Since: s.created.UTC().Truncate(time.Second)})
			}
		}
	}
	b.mu.Unlock()
	slices.SortFunc(out, func(a, b openGame) int { return a.Since.Compare(b.Since) })
	return out
}

// claimable finds the session an &session= attach is for, or says why it cannot be had.
func (b *Bridge) claimable(g *grant, id string, t target, device string, ifFree bool) (*bridgeSession, *refusal) {
	if g.guest {
		return nil, gameEnded
	}
	b.mu.Lock()
	var s *bridgeSession
	for _, x := range b.sessions {
		if x.sid == id && x.resumableBy(g.sub) && x.target == t {
			s = x
			break
		}
	}
	b.mu.Unlock()
	if s == nil {
		return nil, gameEnded
	}
	s.mu.Lock()
	closed, busy, owner := s.closed, s.ws != nil && s.device != device, s.device
	s.mu.Unlock()
	switch {
	case closed:
		return nil, gameEnded
	case ifFree && busy:
		return nil, gameElsewhere
	case owner != device && device != "":
		// the game is about to count against this device
		if g.perDevice > 0 {
			if reason := b.playerDeviceLimit(g.sub, device, g.perDevice); reason != "" {
				return nil, refuse(websocket.StatusTryAgainLater, "relay limit: "+reason)
			}
		}
		if reason := b.limitReasonDevice(device); reason != "" {
			return nil, refuse(websocket.StatusTryAgainLater, "relay limit: "+reason)
		}
	}
	return s, nil
}

func joinTag(q url.Values) string {
	if v := q.Get("as"); len(v) <= 128 {
		return v
	}
	return ""
}

// joinable is what an &join=1 dial gets: joined, with the game of the player's to attach to (nil
// when it is the one this device already has under its own key), or not joined, to dial as usual.
func (b *Bridge) joinable(g *grant, t target, device string, q url.Values) (*bridgeSession, bool, *refusal) {
	tag, fresh := joinTag(q), q.Get("fresh") == "1"
	own := sessionKey(g.sub, device, t)
	b.mu.Lock()
	if b.sessions[own] != nil && !fresh {
		b.mu.Unlock()
		return nil, true, nil
	}
	var best *bridgeSession
	for key, s := range b.sessions {
		if !s.resumableBy(g.sub) || s.target != t || (key == own && fresh) {
			continue
		}
		if tag != "" && s.tag != "" && tag != s.tag {
			continue
		}
		if best == nil || (s.tag == tag && best.tag != tag) || ((s.tag == tag) == (best.tag == tag) && s.created.After(best.created)) {
			best = s
		}
	}
	b.mu.Unlock()
	if best == nil {
		return nil, false, nil
	}
	s, no := b.claimable(g, best.sid, t, device, q.Get("if") == "free")
	if no == gameEnded {
		return nil, false, nil // it ended just now
	}
	if no != nil {
		return nil, false, no
	}
	return s, true, nil
}

// adopt makes device the one a session belongs to, so that device's own reconnects find it. A
// session the device already has for the same game keeps that place, and s stays where it was.
func (b *Bridge) adopt(s *bridgeSession, device string) {
	if device == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.device == device {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	key := sessionKey(s.grant.sub, device, s.target)
	if b.sessions[s.key] != s || b.sessions[key] != nil {
		return
	}
	delete(b.sessions, s.key)
	s.key, s.device = key, device
	b.sessions[key] = s
}

const maxHistory = 256 << 10

// history is the recent text a game has sent, without its telnet commands, for a device that
// takes the game up having seen none of it.
type history struct {
	text  []byte
	state int
}

const (
	histData = iota
	histIAC
	histOption
	histSub
	histSubIAC
)

func (h *history) feed(p []byte) {
	for _, c := range p {
		switch h.state {
		case histData:
			if c == 255 {
				h.state = histIAC
			} else {
				h.text = append(h.text, c)
			}
		case histIAC:
			switch {
			case c == 255:
				h.text = append(h.text, 255, 255)
				h.state = histData
			case c == 250:
				h.state = histSub
			case c >= 251 && c <= 254:
				h.state = histOption
			default:
				h.state = histData
			}
		case histOption:
			h.state = histData
		case histSub:
			if c == 255 {
				h.state = histSubIAC
			}
		case histSubIAC:
			if c == 240 {
				h.state = histData
			} else {
				h.state = histSub
			}
		}
	}
	// cut at a line, and not on every read
	if len(h.text) > maxHistory+maxHistory/4 {
		from := len(h.text) - maxHistory
		for i := from; i < len(h.text); i++ {
			if h.text[i] == '\n' {
				from = i + 1
				break
			}
		}
		for from < len(h.text) && h.text[from] == 255 {
			from++
		}
		h.text = append([]byte(nil), h.text[from:]...)
	}
}
