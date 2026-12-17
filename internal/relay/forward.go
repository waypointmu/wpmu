// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// Forwarding hands a game the player's address, so its bans, sitelock and logs see the player and
// not the relay. Two ways, chosen per game (relay_forward) and given only to the games listed in
// relay_forward_targets:
//
//   - proxy1 / proxy2: a PROXY protocol header written on the raw TCP socket before any TLS or telnet
//     byte. CobraMUSH reads it on every port from a trusted peer; Duris accepts v1 on its WebSocket
//     path only, so do not list it for proxy modes.
//   - xff: an X-Forwarded-For header on a WebSocket upgrade to the game's web port, with the game
//     then spoken to over WebSocket (the bytes are the same telnet stream). CobraMUSH reads it on
//     the web port from a trusted peer.
//
// A game that is listed but cannot take the address is not connected without it: the connection
// fails, and the event log records why. A silent fallback would show the game the relay's address.

// fwdSpec is one connection's forwarding: the mode and the player's address.
type fwdSpec struct {
	mode string
	ip   string
	port int // the port the player's connection came from at the relay (a placeholder behind a proxy)
}

type fwdKey struct{}

// forwardMode is the mode for a game target: ForwardOff unless the target is listed.
func (b *Bridge) forwardMode(t target) string {
	if b.cfg.Forward == ForwardOff || len(b.fwd) == 0 {
		return ForwardOff
	}
	if !b.fwd[strings.ToLower(net.JoinHostPort(t.host, strconv.Itoa(t.port)))] {
		return ForwardOff
	}
	return b.cfg.Forward
}

// proxyHeader is the PROXY protocol header for a connection from src (the player) to dst (the game).
func proxyHeader(mode string, src string, port int, dst net.Addr) ([]byte, error) {
	s, err := netip.ParseAddr(src)
	if err != nil {
		return nil, fmt.Errorf("player address %q: %w", src, err)
	}
	ta, ok := dst.(*net.TCPAddr)
	if !ok {
		return nil, fmt.Errorf("game address %v is not TCP", dst)
	}
	d, ok := netip.AddrFromSlice(ta.IP)
	if !ok {
		return nil, fmt.Errorf("game address %v is not an IP", dst)
	}
	s, d = s.Unmap(), d.Unmap()
	dport := uint16(ta.Port)
	sport := uint16(port)
	if mode == ForwardProxy2 {
		return proxyV2(s, d, sport, dport)
	}
	return proxyV1(s, d, sport, dport)
}

// proxyV1 is the text form: "PROXY TCP4 src dst sport dport\r\n". Both addresses must be one family.
func proxyV1(s, d netip.Addr, sport, dport uint16) ([]byte, error) {
	var fam string
	switch {
	case s.Is4() && d.Is4():
		fam = "TCP4"
	case s.Is6() && d.Is6():
		fam = "TCP6"
	default:
		return nil, errors.New("PROXY v1 needs the player and the game to be the same IP family")
	}
	line := fmt.Sprintf("PROXY %s %s %s %d %d\r\n", fam, s, d, sport, dport)
	if len(line) > 107 {
		return nil, errors.New("PROXY v1 line too long")
	}
	return []byte(line), nil
}

// proxyV2 is the binary form: a 12-byte signature, version 2 PROXY command, family, length, then
// the two addresses and the two ports in network order.
func proxyV2(s, d netip.Addr, sport, dport uint16) ([]byte, error) {
	sig := []byte{0x0D, 0x0A, 0x0D, 0x0A, 0x00, 0x0D, 0x0A, 0x51, 0x55, 0x49, 0x54, 0x0A}
	var hdr []byte
	switch {
	case s.Is4() && d.Is4():
		a, b := s.As4(), d.As4()
		hdr = append(hdr, 0x21, 0x11, 0x00, 12)
		hdr = append(hdr, a[:]...)
		hdr = append(hdr, b[:]...)
	case s.Is6() && d.Is6():
		a, b := s.As16(), d.As16()
		hdr = append(hdr, 0x21, 0x21, 0x00, 36)
		hdr = append(hdr, a[:]...)
		hdr = append(hdr, b[:]...)
	default:
		return nil, errors.New("PROXY v2 needs the player and the game to be the same IP family")
	}
	hdr = binary.BigEndian.AppendUint16(hdr, sport)
	hdr = binary.BigEndian.AppendUint16(hdr, dport)
	return append(sig, hdr...), nil
}

// dialXFF connects to the game's WebSocket port with X-Forwarded-For set to the player's address.
// The address is checked and dialed as one (DNS is not asked twice), and the TLS name is the host.
func (b *Bridge) dialXFF(ctx context.Context, t target, ip, path string) (net.Conn, error) {
	checked, err := CheckHost(ctx, t.host, b.cfg.Policy())
	if err != nil {
		return nil, err
	}
	scheme := "ws"
	if t.tls {
		scheme = "wss"
	}
	port := strconv.Itoa(t.port)
	u := scheme + "://" + net.JoinHostPort(t.host, port) + path
	nd := &net.Dialer{Timeout: 10 * time.Second}
	var local, remote net.Addr
	hc := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			c, err := nd.DialContext(ctx, "tcp", net.JoinHostPort(checked, port))
			if err == nil {
				local, remote = c.LocalAddr(), c.RemoteAddr()
			}
			return c, err
		},
		TLSClientConfig: &tls.Config{},
	}}
	c, _, err := websocket.Dial(ctx, u, &websocket.DialOptions{
		HTTPClient:      hc,
		HTTPHeader:      http.Header{"X-Forwarded-For": {ip}},
		Subprotocols:    []string{"telnet.mudstandards.org", "telnet"},
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		return nil, fmt.Errorf("websocket to %s: %w", u, err)
	}
	// NetConn lifts the read limit itself; it lives as long as the game session.
	return &addrConn{websocket.NetConn(context.Background(), c, websocket.MessageBinary), local, remote}, nil
}

// addrConn gives a WebSocket stream the addresses of the TCP connection under it, for the event log.
type addrConn struct {
	net.Conn
	local, remote net.Addr
}

func (c *addrConn) LocalAddr() net.Addr  { return c.local }
func (c *addrConn) RemoteAddr() net.Addr { return c.remote }
