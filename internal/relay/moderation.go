// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// Kicks and bans from the "moderation" map, with relay_auth=jwt. The map is asked every few seconds
// under the relay's own relay_id and answers with two lists of lines:
//
//	kicks: "<id>|<session id>||<reason>"       end that one game session
//	       "<id>||<account>|<reason>"          end every game session of that account or guest
//	bans:  "account|<account>|<until>|<reason>" nobody signed in as that account is served
//	       "ip|<address or CIDR>|<until>|<reason>"
//
// <until> is Unix seconds, or 0 for no end. A kick is done once; a ban holds while it is listed and
// has not run out. While the map cannot answer, the last bans stay in force.

import (
	"context"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// StatusKicked closes a session an administrator ended, or refuses somebody who is banned.
const StatusKicked = websocket.StatusCode(4410)

type ban struct {
	account string
	net     netip.Prefix
	until   time.Time
	reason  string
}

type moderation struct {
	bans   []ban
	kicked map[string]bool // ids of kicks that have been done
}

func withReason(what, reason string) string {
	if reason = strings.Join(strings.Fields(reason), " "); reason != "" {
		what += ": " + reason
	}
	return clip(what, 120) // a close frame's reason is at most 123 bytes
}

func kickMessage(reason string) string {
	return withReason("You were disconnected by an administrator", reason)
}

func parseBan(line string) (ban, bool) {
	p := strings.SplitN(line, "|", 4)
	if len(p) != 4 || p[1] == "" {
		return ban{}, false
	}
	b := ban{reason: p[3]}
	until, err := strconv.ParseInt(p[2], 10, 64)
	if err != nil {
		return ban{}, false
	}
	if until > 0 {
		b.until = time.Unix(until, 0)
	}
	switch p[0] {
	case "account":
		b.account = p[1]
	case "ip":
		if b.net, err = netip.ParsePrefix(p[1]); err != nil {
			a, err := netip.ParseAddr(p[1])
			if err != nil {
				return ban{}, false
			}
			b.net = netip.PrefixFrom(a, a.BitLen())
		}
	default:
		return ban{}, false
	}
	return b, true
}

func (b ban) matches(sub, ip string, now time.Time) bool {
	if !b.until.IsZero() && !now.Before(b.until) {
		return false
	}
	if b.account != "" {
		return b.account == sub
	}
	a, err := netip.ParseAddr(ip)
	return err == nil && b.net.Contains(a.Unmap())
}

// banned is why the player sub at ip may not use this relay; nil if they may.
func (b *Bridge) banned(sub, ip string) *refusal {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, x := range b.mod.bans {
		if x.matches(sub, ip, b.now()) {
			return refuse(StatusKicked, withReason("You are banned from this service", x.reason))
		}
	}
	return nil
}

// refreshModeration asks the moderation map once, and ends the games its answer says to end.
func (b *Bridge) refreshModeration(ctx context.Context) {
	m := b.roleMap("moderation")
	if m == nil {
		return
	}
	tr := m.Test(ctx, b.cfg.ID)
	if tr.Answer != AnswerFound || tr.Record.Text("name") != b.cfg.ID {
		if ctx.Err() == nil {
			b.log.Warn("relay: the moderation map did not answer; keeping the last bans", "err", tr.Err)
		}
		return
	}
	var bans []ban
	for _, line := range tr.Record.List("bans") {
		if x, ok := parseBan(line); ok {
			bans = append(bans, x)
		} else {
			b.log.Warn("relay: a ban could not be read", "line", line)
		}
	}
	type kick struct{ session, account, reason string }
	var kicks []kick
	type ending struct {
		s   *bridgeSession
		msg string
	}
	var ends []ending
	b.mu.Lock()
	b.mod.bans = bans
	done := map[string]bool{}
	for _, line := range tr.Record.List("kicks") {
		p := strings.SplitN(line, "|", 4)
		if len(p) != 4 || p[0] == "" || (p[1] == "" && p[2] == "") {
			continue
		}
		if !b.mod.kicked[p[0]] {
			kicks = append(kicks, kick{p[1], p[2], p[3]})
		}
		done[p[0]] = true
	}
	b.mod.kicked = done // a kick that is no longer listed need not be remembered
	now := b.now()
	for _, s := range b.sessions {
		if s.grant == nil {
			continue
		}
		msg := ""
		for _, k := range kicks {
			if (k.session != "" && k.session == s.sid) || (k.session == "" && k.account == s.grant.sub) {
				msg = kickMessage(k.reason)
				break
			}
		}
		ends = append(ends, ending{s, msg})
	}
	b.mu.Unlock()
	for _, e := range ends {
		s, msg := e.s, e.msg
		s.mu.Lock()
		ip, device := s.ip, s.device
		s.mu.Unlock()
		if msg == "" {
			for _, x := range bans {
				if x.matches(s.grant.sub, ip, now) {
					msg = withReason("You are banned from this service", x.reason)
					break
				}
			}
		}
		if msg == "" {
			continue
		}
		b.record(Event{Kind: "kicked", Session: s.sid, IP: ip, Device: DeviceHash(device), User: s.grant.sub, Host: s.target.host, Port: s.target.port, TLS: s.target.tls, Detail: msg})
		s.closeWith(StatusKicked, msg)
	}
}
