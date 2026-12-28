// SPDX-License-Identifier: GPL-3.0-or-later

package relay

import (
	"context"
	"net"
	"net/url"
	"strings"

	"github.com/waypointmu/waypointmu/net/route"
)

// kind.go: a page may leave the kind of connection to the relay: tls=auto (TLS first), tls=upgrade (plain, asking
// for TLS or a WebSocket only if the port stays silent), tls=ws or tls=wss (with path=). It is found out before
// anything of the player's reaches the game. With say=1 the page is told what connected, as a line of the game's
// stream. The kind is not part of the target: a held game is resumed whatever was asked.

// connectMode is what a request asks to have found out; "" for a plain or TLS connection as tls= says.
func connectMode(q url.Values) string {
	switch m := strings.ToLower(strings.TrimSpace(q.Get("tls"))); m {
	case route.ModeAuto, route.ModeUpgrade, route.KindWS, route.KindWSS:
		return m
	}
	return ""
}

// found is a game connection made by dialKind.
type found struct {
	route.Found
	local, remote net.Addr // of the socket underneath (a WebSocket has none of its own)
}

// dialKind connects t as mode says, every socket opened by dial (with its address rules).
func dialKind(ctx context.Context, t target, mode, path string, dial func(context.Context, string, int, bool) (net.Conn, error)) (found, error) {
	var out found
	f, err := route.Connect(ctx, route.Probe{Host: t.host, Port: t.port, Mode: mode, Path: path,
		Dial: func(ctx context.Context, host string, port int, useTLS, _ bool) (net.Conn, error) {
			c, err := dial(ctx, host, port, useTLS)
			if err == nil {
				out.local, out.remote = c.LocalAddr(), c.RemoteAddr()
			}
			return c, err
		}})
	out.Found = f
	return out, err
}
