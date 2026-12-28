// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// Idle players. With relay_auth=jwt a player's games stay connected while their browser is closed,
// and end, all together with a guest's pass, once they have done nothing for their idle limit (the
// "idle" field of their account or group; 0 is never). "Done something" is a person opening the
// page or typing, which the web app reports as {"type":"active"}. Game output does not count, and
// neither do the bytes a client sends by itself: GMCP, keepalives, triggers.

import (
	"encoding/json"
	"time"

	"github.com/coder/websocket"
)

// StatusIdle closes a session that ended because its player was idle too long.
const StatusIdle = websocket.StatusCode(4408)

type person struct {
	last time.Time
	idle time.Duration
}

func (p *person) expired(now time.Time) bool { return p.idle > 0 && now.Sub(p.last) >= p.idle }

func isActivity(p []byte) bool {
	var m struct{ Type string }
	return json.Unmarshal(p, &m) == nil && m.Type == "active"
}

// arrived records that a player has just connected.
func (b *Bridge) arrived(sub string, idle time.Duration) {
	if !b.stillHere(sub) {
		b.expireIdle() // end what was left from before, rather than revive it
	}
	b.mu.Lock()
	b.people[sub] = &person{last: b.now(), idle: idle}
	b.mu.Unlock()
}

// active records that a player typed. It does not bring back one whose time is already up.
func (b *Bridge) active(sub string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if p := b.people[sub]; p != nil && !p.expired(b.now()) {
		p.last = b.now()
	}
}

func (b *Bridge) setIdleFor(sub string, idle time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if p := b.people[sub]; p != nil {
		p.idle = idle
		// A shorter limit (a supporter's time ending) counts from now: nothing is closed on the spot.
		if p.expired(b.now()) {
			p.last = b.now()
		}
	}
}

// stillHere reports whether a player is known and within their idle limit.
func (b *Bridge) stillHere(sub string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.people[sub]
	return p != nil && !p.expired(b.now())
}

// expireIdle ends everything belonging to players whose idle limit has passed: their game
// connections, and for a guest their pass.
func (b *Bridge) expireIdle() {
	b.mu.Lock()
	now := b.now()
	gone := map[string]bool{}
	for sub, p := range b.people {
		if p.expired(now) {
			gone[sub] = true
			delete(b.people, sub)
		}
	}
	// Also a game that finished connecting just after its player's time ran out.
	var list []*bridgeSession
	for _, s := range b.sessions {
		if s.grant != nil && b.people[s.grant.sub] == nil {
			list = append(list, s)
		}
	}
	guests := b.guests
	b.mu.Unlock()
	for sub := range gone {
		if guests != nil {
			guests.Revoke(sub)
		}
	}
	for _, s := range list {
		b.record(Event{Kind: "expired", Session: s.sid, Device: DeviceHash(s.device), User: s.grant.sub, Host: s.target.host, Port: s.target.port, TLS: s.target.tls, Detail: "idle"})
		s.closeWith(StatusIdle, "closed after a while with no activity")
	}
}
