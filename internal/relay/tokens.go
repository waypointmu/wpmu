// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// Tokens are the short-lived access tokens a player gets from POST /auth and puts in the
// WebSocket URL (?access_token=). They are kept in memory: a relay restart asks players to sign
// in again.
type Tokens struct {
	mu  sync.Mutex
	ttl time.Duration
	by  map[string]tokenEntry
}

type tokenEntry struct {
	name    string
	expires time.Time
}

func NewTokens(ttl time.Duration) *Tokens {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &Tokens{ttl: ttl, by: map[string]tokenEntry{}}
}

// Issue makes a new token for a player.
func (t *Tokens) Issue(name string) string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand failing is fatal elsewhere; fall back to the clock, never empty.
		for i := range b {
			b[i] = byte(time.Now().UnixNano() >> (8 * i))
		}
	}
	tok := hex.EncodeToString(b)
	t.mu.Lock()
	t.by[tok] = tokenEntry{name: name, expires: time.Now().Add(t.ttl)}
	t.mu.Unlock()
	return tok
}

// Lookup returns the player a token belongs to, if it is still valid.
func (t *Tokens) Lookup(tok string) (string, bool) {
	if tok == "" {
		return "", false
	}
	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	e, ok := t.by[tok]
	if !ok {
		return "", false
	}
	if now.After(e.expires) {
		delete(t.by, tok)
		return "", false
	}
	return e.name, true
}

// Revoke drops every token of a player (a kick, a password change).
func (t *Tokens) Revoke(name string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, e := range t.by {
		if e.name == name {
			delete(t.by, k)
		}
	}
}

// issueGuest makes a guest pass and the id its holder is known by. The id is a hash of the pass,
// so it can appear in logs and session lists.
func (t *Tokens) issueGuest() (token, sub string) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("relay: no randomness for a guest pass: " + err.Error())
	}
	token = guestPrefix + hex.EncodeToString(b)
	sub = "guest:" + shortHash(token)
	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, e := range t.by { // passes nobody came back for
		if now.After(e.expires) {
			delete(t.by, k)
		}
	}
	// A pass has no lifetime of its own: it ends when its holder has been idle too long (idle.go).
	t.by[token] = tokenEntry{name: sub, expires: now.AddDate(10, 0, 0)}
	return token, sub
}
