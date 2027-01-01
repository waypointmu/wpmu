// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// Several relays serving the same players. Each new game may open on any of them, so the platform
// keeps which relay holds which game and counts a player's games over all of them. Two maps, both
// optional; without them a relay counts only its own games.
//
//	claim   asked before a signed-in player's new game is dialed: may it be opened
//	games   sent the complete list of signed-in players' games, a second after one opens or ends and
//	        with every heartbeat
//
// What the player calls a character or world (&as=) leaves the relay only as a short hash.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// gamesSettle is how long after a change the list is sent, so that a burst is one call.
const gamesSettle = time.Second

// tagHash is the first 16 hex digits of the SHA-256 of a tag, "" for none.
func tagHash(tag string) string {
	if tag == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(tag))
	return hex.EncodeToString(sum[:8])
}

// claim asks the platform whether a signed-in player may open a new game here. When it cannot
// answer, the relay's own limits decide: an outage there does not stop play.
func (b *Bridge) claim(ctx context.Context, g *grant, t target, tag, device string) *refusal {
	m := b.roleMap("claim")
	if m == nil || g == nil || g.guest {
		return nil
	}
	rec, err := m.Call(ctx, Record{"relay_id": b.cfg.ID, "account": g.sub, "host": strings.ToLower(t.host), "port": int64(t.port),
		"tag": tagHash(tag), "device_hash": DeviceHash(device)}, nil)
	if err != nil {
		b.log.Warn("relay: the platform could not say whether a game may open; this relay's own limits apply", "err", err)
		return nil
	}
	if rec.Bool("ok") {
		return nil
	}
	why := rec.Text("reason")
	if why == "" {
		why = "you have the most games open that your account may have"
	}
	return refuse(websocket.StatusTryAgainLater, "relay limit: "+clip(why, 100))
}

// gamesChanged has the list of games sent soon. It never blocks.
func (b *Bridge) gamesChanged() {
	select {
	case b.gamesDue <- struct{}{}:
	default:
	}
}

// gameList is every signed-in player's game, oldest first.
func (b *Bridge) gameList() []map[string]any {
	b.mu.Lock()
	list := make([]*bridgeSession, 0, len(b.sessions))
	for _, s := range b.sessions {
		if s.grant != nil && !s.grant.guest {
			list = append(list, s)
		}
	}
	b.mu.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].created.Before(list[j].created) })
	out := make([]map[string]any, 0, len(list))
	for _, s := range list {
		s.mu.Lock()
		closed, device := s.closed, s.device
		s.mu.Unlock()
		if closed {
			continue
		}
		out = append(out, map[string]any{"session": s.sid, "account": s.grant.sub, "host": strings.ToLower(s.target.host),
			"port": s.target.port, "tls": s.target.tls, "tag": tagHash(s.tag), "device_hash": DeviceHash(device),
			"since": s.created.UTC().Format(time.RFC3339)})
	}
	return out
}

// sendGames sends the list. seq orders the calls, across restarts too: an older list that arrives
// late is ignored by the platform.
func (b *Bridge) sendGames(ctx context.Context) {
	m := b.roleMap("games")
	if m == nil {
		return
	}
	b.gamesMu.Lock()
	defer b.gamesMu.Unlock()
	seq := max(time.Now().UnixMicro(), b.gamesSeq+1)
	b.gamesSeq = seq
	err := m.Send(ctx, Record{"relay_id": b.cfg.ID, "seq": seq, "games": b.gameList()})
	if err != nil && ctx.Err() == nil {
		b.log.Warn("relay: the list of games was not sent", "err", err)
	}
}

// watchGames sends the list after each change, until ctx ends.
func (b *Bridge) watchGames(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-b.gamesDue:
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(gamesSettle):
		}
		select { // what came in meanwhile is in this list
		case <-b.gamesDue:
		default:
		}
		b.sendGames(ctx)
	}
}
