// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// Relay limits: who this relay serves and how much, asked of the "limits" map under the relay's
// own relay_id, with relay_auth=jwt. A relay with no limits map is not affected by any of this.
//
// With one, the answer is the relay's complete set of settings, or configured=false, and until it
// says configured=true the relay serves nobody. The map is asked again every few seconds, so a
// change applies without a restart; while it cannot answer, the last settings stay in force. A
// limit here and the player's own (account or group) both apply: the stricter one wins.
//
// For players, sessions and per_ip 0 is no limit; for idle 0 is never; for hold -1 is for as long
// as the idle limit lets the player stay.

import (
	"context"
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
)

const limitsPoll = 3 * time.Second

type kindLimits struct {
	players   int
	catalog   bool
	permitted bool // user_games=permitted: any game for an account that holds play.any, the catalog for the rest
	sessions  int
	perIP     int
	idle      time.Duration
	hold      time.Duration // negative: no limit
}

type relayLimits struct {
	configured  bool
	guests      bool
	everyone    bool
	groups      []string
	blocked     []string
	guest, user kindLimits
}

func parseLimits(rec Record) (*relayLimits, error) {
	l := &relayLimits{configured: rec.Bool("configured")}
	if !l.configured {
		return l, nil
	}
	if !rec.Has("guests") || !rec.Has("blocked") {
		return nil, errors.New("guests or blocked is missing")
	}
	l.guests, l.blocked = rec.Bool("guests"), rec.List("blocked")
	switch rec.Text("user_access") {
	case "everyone":
		l.everyone = true
	case "groups":
		l.groups = rec.List("user_groups")
	default:
		return nil, errors.New("user_access must be everyone or groups")
	}
	kind := func(prefix string, k *kindLimits) error {
		for _, f := range []string{"players", "games", "sessions", "per_ip", "idle", "hold"} {
			if !rec.Has(prefix + f) {
				return errors.New(prefix + f + " is missing")
			}
		}
		switch rec.Text(prefix + "games") {
		case "any":
		case "catalog":
			k.catalog = true
		case "permitted":
			// Only signed-in players have an account to hold the capability; a guest's setting is any or catalog.
			if prefix != "user_" {
				return errors.New(prefix + "games must be any or catalog")
			}
			k.permitted = true
		default:
			return errors.New(prefix + "games must be any, catalog or permitted")
		}
		k.players, k.sessions, k.perIP = rec.Int(prefix+"players"), rec.Int(prefix+"sessions"), rec.Int(prefix+"per_ip")
		idle, hold := rec.Int(prefix+"idle"), rec.Int(prefix+"hold")
		if k.players < 0 || k.sessions < 0 || k.perIP < 0 || idle < 0 || hold < -1 {
			return errors.New(prefix + "* has a negative limit")
		}
		k.idle, k.hold = time.Duration(idle)*time.Second, time.Duration(hold)*time.Second
		return nil
	}
	if l.guests {
		if err := kind("guest_", &l.guest); err != nil {
			return nil, err
		}
	}
	if err := kind("user_", &l.user); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *relayLimits) kind(guest bool) kindLimits {
	if guest {
		return l.guest
	}
	return l.user
}

// mayPlay is why a guest, or a signed-in player of group, may not use this relay at all.
func (l *relayLimits) mayPlay(guest bool, group string) *refusal {
	switch {
	case !l.configured:
		return refuse(StatusNotAllowed, "this relay has not been set up yet")
	case guest && !l.guests:
		return refuse(StatusNotAllowed, "this relay does not take guests")
	case !guest && !l.everyone && !slices.Contains(l.groups, group):
		return refuse(StatusNotAllowed, "this relay is not open to your account")
	}
	return nil
}

func normHost(h string) string {
	h = strings.TrimSuffix(strings.ToLower(strings.Trim(strings.TrimSpace(h), "[]")), ".")
	if ip := net.ParseIP(h); ip != nil {
		return ip.String()
	}
	return h
}

// blocks reports whether host:port is on the blocked list. An entry is a host (every port) or
// host:port.
func (l *relayLimits) blocks(host string, port int) bool {
	host = normHost(host)
	for _, e := range l.blocked {
		if h, p, err := net.SplitHostPort(e); err == nil {
			if normHost(h) == host && p == strconv.Itoa(port) {
				return true
			}
		} else if normHost(e) == host {
			return true
		}
	}
	return false
}

// blocksGame also checks the address that was dialed, so that another name for a blocked address
// is the same game.
func (l *relayLimits) blocksGame(t target, dialed string) *refusal {
	hit := l.blocks(t.host, t.port)
	if ip, p, err := net.SplitHostPort(dialed); !hit && err == nil {
		n, _ := strconv.Atoi(p)
		hit = l.blocks(ip, n)
	}
	if hit {
		return refuse(StatusNotAllowed, "that game is blocked on this relay")
	}
	return nil
}

// refreshLimits asks the limits map once, without its cache. Anything but a usable answer leaves
// the last settings in force.
func (b *Bridge) refreshLimits(ctx context.Context) {
	m := b.roleMap("limits")
	if m == nil {
		return
	}
	b.limitsMu.Lock()
	defer b.limitsMu.Unlock()
	b.fetchLimits(ctx, m)
}

func (b *Bridge) fetchLimits(ctx context.Context, m *RoleMap) *relayLimits {
	tr := m.Test(ctx, b.cfg.ID)
	var l *relayLimits
	err := tr.Err
	switch {
	case tr.Answer == AnswerFound && tr.Record.Text("name") != b.cfg.ID:
		err = errors.New("the answer is for another relay")
	case tr.Answer == AnswerFound:
		l, err = parseLimits(tr.Record)
	case tr.Answer == AnswerNotFound:
		err = errors.New("no answer for this relay; a relay that is not set up is answered configured=false")
	}
	if err != nil || l == nil {
		if ctx.Err() == nil {
			b.log.Warn("relay: the limits map did not answer; keeping the last settings", "err", err)
		}
		return b.limits.Load()
	}
	b.limits.Store(l)
	return l
}

// currentLimits is the settings in force: nil when no limits map is declared. Before the first
// answer it asks for one, and refuses if there is none to be had.
func (b *Bridge) currentLimits(ctx context.Context) (*relayLimits, *refusal) {
	m := b.roleMap("limits")
	if m == nil {
		return nil, nil
	}
	if l := b.limits.Load(); l != nil {
		return l, nil
	}
	b.limitsMu.Lock()
	defer b.limitsMu.Unlock()
	l := b.limits.Load()
	if l == nil {
		l = b.fetchLimits(ctx, m)
	}
	if l == nil {
		return nil, tryLater
	}
	return l, nil
}

// applyLimits checks an admitted player against the relay's settings and tightens their grant to
// them.
func (b *Bridge) applyLimits(ctx context.Context, g *grant, t target, device string, bySession bool) *refusal {
	l, no := b.currentLimits(ctx)
	if no != nil || l == nil {
		return no
	}
	if no := l.mayPlay(g.guest, g.group); no != nil {
		return no
	}
	if no := l.blocksGame(t, ""); no != nil {
		return no
	}
	k := l.kind(g.guest)
	// permitted is the catalog unless the account holds play.any (the accounts map's play_any).
	if (k.catalog || (k.permitted && !g.playAny)) && !b.hasSession(g.sub, device, t, bySession) { // a game already open may be returned to
		m := b.roleMap("worlds")
		if m == nil {
			b.log.Warn("relay: a worlds map is needed for this connection and none is declared")
			return tryLater
		}
		rec, ans, _ := m.Lookup(ctx, strings.ToLower(net.JoinHostPort(t.host, strconv.Itoa(t.port))))
		switch {
		case ans == AnswerTempFail:
			return tryLater
		case ans == AnswerNotFound:
			return refuse(StatusNotAllowed, "this relay only connects to games in the world catalog")
		case !strings.EqualFold(rec.Text("host"), t.host) || rec.Int("port") != t.port:
			return tryLater
		}
	}
	if k.sessions > 0 && (g.maxUser < 0 || g.maxUser > k.sessions) {
		g.maxUser = k.sessions
	}
	g.idle = stricterIdle(g.idle, k.idle)
	if k.hold >= 0 {
		switch {
		case g.hold < 0:
			// The relay's time is the time, also for a page that was closed: without keep, a
			// closed page's games would end after the much shorter reload grace.
			g.hold, g.keep = k.hold, true
		case k.hold < g.hold:
			g.hold = k.hold
		}
	}
	return nil
}

// stricterIdle is the shorter of two idle limits, where 0 is never.
func stricterIdle(a, b time.Duration) time.Duration {
	if a == 0 || (b > 0 && b < a) {
		return b
	}
	return a
}

// idleLimitFor is own, or the relay's idle limit if that is shorter.
func (b *Bridge) idleLimitFor(guest bool, own time.Duration) time.Duration {
	if l := b.limits.Load(); l != nil && l.configured && b.roleMap("limits") != nil {
		return stricterIdle(own, l.kind(guest).idle)
	}
	return own
}

// hasSession reports whether sub has a game open at t from device, or from any device.
func (b *Bridge) hasSession(sub, device string, t target, anyDevice bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, s := range b.sessions {
		if s.user == sub && (anyDevice || s.device == device) && s.target == t {
			return true
		}
	}
	return false
}

// acquireKindIP counts one connection of a player's kind from ip, within the relay's per-address
// limit for that kind. The returned function gives the place back.
func (b *Bridge) acquireKindIP(guest bool, ip string) (release func(), no *refusal) {
	limit := 0
	if l := b.limits.Load(); l != nil && l.configured && b.roleMap("limits") != nil {
		limit = l.kind(guest).perIP
	}
	key := strconv.FormatBool(guest) + "|" + ip
	b.mu.Lock()
	defer b.mu.Unlock()
	if limit > 0 && b.kindIP[key] >= limit {
		return nil, refuse(websocket.StatusTryAgainLater, "relay limit: too many connections from your address")
	}
	b.kindIP[key]++
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.kindIP[key]--; b.kindIP[key] <= 0 {
			delete(b.kindIP, key)
		}
	}, nil
}

// fullFor reports, with b.mu held, why a new game for g would put more players of its kind on this
// relay than it takes. A player who already has a game here is not a new player.
func (b *Bridge) fullFor(g *grant) string {
	l := b.limits.Load()
	if g == nil || l == nil || !l.configured || b.maps.Get("limits") == nil {
		return ""
	}
	limit := l.kind(g.guest).players
	if limit == 0 {
		return ""
	}
	seen := map[string]bool{}
	for _, s := range b.sessions {
		if s.grant != nil && s.grant.guest == g.guest {
			seen[s.grant.sub] = true
		}
	}
	if seen[g.sub] || len(seen) < limit {
		return ""
	}
	if g.guest {
		return "relay limit: this relay has all the guests it takes right now"
	}
	return "relay limit: this relay has all the players it takes right now"
}

// enforceLimits ends the open games that the settings in force no longer allow at all.
func (b *Bridge) enforceLimits() {
	l := b.limits.Load()
	if l == nil || b.roleMap("limits") == nil {
		return
	}
	type ending struct {
		s  *bridgeSession
		no *refusal
	}
	var list []ending
	b.mu.Lock()
	for _, s := range b.sessions {
		if s.grant == nil {
			continue
		}
		no := l.mayPlay(s.grant.guest, s.grant.group)
		if no == nil {
			no = l.blocksGame(s.target, s.gameAddr)
		}
		if no != nil {
			list = append(list, ending{s, no})
		}
	}
	b.mu.Unlock()
	for _, e := range list {
		s := e.s
		b.record(Event{Kind: "kicked", Session: s.sid, Device: DeviceHash(s.device), User: s.grant.sub, Host: s.target.host, Port: s.target.port, TLS: s.target.tls, Detail: e.no.msg})
		s.closeWith(e.no.code, e.no.msg)
	}
}

// playerCounts is how many guests and how many signed-in players have a game here.
func (b *Bridge) playerCounts() (guests, users int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	seen := map[string]bool{}
	for _, s := range b.sessions {
		if s.grant == nil || seen[s.grant.sub] {
			continue
		}
		seen[s.grant.sub] = true
		if s.grant.guest {
			guests++
		} else {
			users++
		}
	}
	return guests, users
}
