// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestCheckHost(t *testing.T) {
	ctx := context.Background()
	strict := Policy{}
	if _, err := CheckHost(ctx, "127.0.0.1", strict); err == nil {
		t.Fatal("loopback accepted")
	}
	if _, err := CheckHost(ctx, "10.0.0.1", strict); err == nil {
		t.Fatal("private accepted")
	}
	if _, err := CheckHost(ctx, "169.254.169.254", strict); err == nil {
		t.Fatal("link-local accepted")
	}
	if ip, err := CheckHost(ctx, "8.8.8.8", strict); err != nil || ip != "8.8.8.8" {
		t.Fatalf("public literal: %v %v", ip, err)
	}
	// CGNAT/Tailscale and other VPN ranges are blocked by default too.
	if _, err := CheckHost(ctx, "100.64.0.1", strict); err == nil {
		t.Fatal("CGNAT/VPN accepted")
	}
	// relay_allow_local opens loopback only — not private/VPN networks.
	dev := Policy{AllowLoopback: true}
	if ip, err := CheckHost(ctx, "127.0.0.1", dev); err != nil || ip != "127.0.0.1" {
		t.Fatalf("dev loopback: %v %v", ip, err)
	}
	if _, err := CheckHost(ctx, "10.0.0.1", dev); err == nil {
		t.Fatal("dev private accepted with only relay_allow_local")
	}
	if _, err := CheckHost(ctx, "100.64.0.1", dev); err == nil {
		t.Fatal("dev CGNAT/VPN accepted")
	}
	if _, err := CheckHost(ctx, "169.254.169.254", dev); err == nil {
		t.Fatal("dev link-local accepted")
	}
	_, priv, err := net.ParseCIDR("10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CheckHost(ctx, "10.0.0.1", Policy{Allow: []*net.IPNet{priv}}); err != nil {
		t.Fatalf("explicit allow: %v", err)
	}
	// relay_host_restrict is a hard block that even an allow cannot lift.
	_, restricted, err := net.ParseCIDR("8.8.8.8/32")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CheckHost(ctx, "8.8.8.8", Policy{Allow: []*net.IPNet{restricted}, Block: []*net.IPNet{restricted}}); err == nil {
		t.Fatal("restricted host accepted")
	}
}

func TestBridgeRoundTrip(t *testing.T) {
	// a game: echo the line it is sent.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 1024)
				for {
					n, err := c.Read(buf)
					if err != nil {
						return
					}
					c.Write(buf[:n])
				}
			}(c)
		}
	}()

	port := ln.Addr().(*net.TCPAddr).Port
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.AllowAny = true
	cfg.HoldTime = 0
	cfg.Origins = nil
	cfg.MaxClients = 4
	cfg.MaxPerIP = 4

	b := NewBridge(cfg, nil)
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + cfg.Path +
		"?host=mud.example.org&port=" + strconv.Itoa(port) + "&tls=0"
	// override the dialer: the bridge must not dial example.org, so inject the echo target.
	b.dial = func(ctx context.Context, host string, p int, useTLS bool) (net.Conn, error) {
		return net.Dial("tcp", ln.Addr().String())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{Subprotocols: []string{"telnet.mudstandards.org", "telnet"}})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close(websocket.StatusNormalClosure, "")

	nc := websocket.NetConn(ctx, c, websocket.MessageBinary)
	if _, err := nc.Write([]byte("hello\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, 6)
	if _, err := nc.Read(buf); err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(buf) != "hello\n" {
		t.Fatalf("echo: %q", buf)
	}
}

func TestBridgeRejectsForbidden(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.AllowAny = false
	cfg.Allow = []string{"mud.example.org:4201"}
	cfg.Origins = nil

	b := NewBridge(cfg, nil)
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+cfg.Path+"?host=evil.example.org&port=23", nil)
	if err == nil {
		t.Fatal("dial succeeded against a non-allowed target")
	}
	_ = resp
}

func TestBridgeOriginCheck(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.AllowAny = true
	cfg.Origins = []string{"https://play.waypointmu.net"}

	b := NewBridge(cfg, nil)
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+cfg.Path+"?host=8.8.8.8&port=23", &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": {"https://evil.example.org"}},
	})
	if err == nil {
		t.Fatal("dial succeeded from a bad origin")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %v, want 403", resp.StatusCode)
	}
}
