// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"bufio"
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestProxyV1Header(t *testing.T) {
	dst := &net.TCPAddr{IP: net.ParseIP("192.0.2.5"), Port: 4201}
	hdr, err := proxyHeader(ForwardProxy1, "198.51.100.9", 50123, dst)
	if err != nil {
		t.Fatal(err)
	}
	if want := "PROXY TCP4 198.51.100.9 192.0.2.5 50123 4201\r\n"; string(hdr) != want {
		t.Fatalf("v1 = %q, want %q", hdr, want)
	}
	v6 := &net.TCPAddr{IP: net.ParseIP("2001:db8::5"), Port: 23}
	hdr, err = proxyHeader(ForwardProxy1, "2001:db8::9", 1, v6)
	if err != nil || string(hdr) != "PROXY TCP6 2001:db8::9 2001:db8::5 1 23\r\n" {
		t.Fatalf("v6 = %q, %v", hdr, err)
	}
	// A mapped IPv4 player to an IPv4 game is still TCP4.
	hdr, err = proxyHeader(ForwardProxy1, "::ffff:198.51.100.9", 1, dst)
	if err != nil || !strings.HasPrefix(string(hdr), "PROXY TCP4 198.51.100.9 ") {
		t.Fatalf("mapped = %q, %v", hdr, err)
	}
	// Mixed families cannot be expressed: refuse rather than send a wrong header.
	if _, err := proxyHeader(ForwardProxy1, "2001:db8::9", 1, dst); err == nil {
		t.Fatal("mixed families accepted")
	}
}

func TestProxyV2Header(t *testing.T) {
	dst := &net.TCPAddr{IP: net.ParseIP("192.0.2.5"), Port: 4201}
	hdr, err := proxyHeader(ForwardProxy2, "198.51.100.9", 50123, dst)
	if err != nil {
		t.Fatal(err)
	}
	sig := []byte{0x0D, 0x0A, 0x0D, 0x0A, 0x00, 0x0D, 0x0A, 0x51, 0x55, 0x49, 0x54, 0x0A}
	if !bytes.HasPrefix(hdr, sig) {
		t.Fatalf("no v2 signature: % x", hdr[:12])
	}
	if hdr[12] != 0x21 || hdr[13] != 0x11 || len(hdr) != 16+12 {
		t.Fatalf("version/family/len: % x (len %d)", hdr[12:16], len(hdr))
	}
	if !bytes.Equal(hdr[16:20], []byte{198, 51, 100, 9}) || !bytes.Equal(hdr[20:24], []byte{192, 0, 2, 5}) {
		t.Fatalf("addresses: % x", hdr[16:24])
	}
	if got := int(hdr[24])<<8 | int(hdr[25]); got != 50123 {
		t.Fatalf("source port %d", got)
	}
	if got := int(hdr[26])<<8 | int(hdr[27]); got != 4201 {
		t.Fatalf("dest port %d", got)
	}
}

func TestForwardModeOnlyListedTargets(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Forward = ForwardProxy1
	cfg.ForwardTargets = []string{"Game.Example.org:4201"}
	b := NewBridge(cfg, nil)
	if m := b.forwardMode(target{host: "game.example.org", port: 4201}); m != ForwardProxy1 {
		t.Fatalf("listed target: %q", m)
	}
	if m := b.forwardMode(target{host: "game.example.org", port: 23}); m != ForwardOff {
		t.Fatalf("unlisted port got %q", m)
	}
	cfg.Forward = ForwardOff
	if m := NewBridge(cfg, nil).forwardMode(target{host: "game.example.org", port: 4201}); m != ForwardOff {
		t.Fatalf("forward off got %q", m)
	}
}

// The game receives the PROXY line as the first bytes on the socket.
func TestDialTargetWritesProxyFirst(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	got := make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		line, _ := bufio.NewReader(c).ReadString('\n')
		got <- line
	}()
	cfg := DefaultConfig()
	cfg.AllowLocal = true
	b := NewBridge(cfg, nil)
	port := ln.Addr().(*net.TCPAddr).Port
	ctx := context.WithValue(context.Background(), fwdKey{}, fwdSpec{mode: ForwardProxy1, ip: "198.51.100.9", port: 40000})
	conn, err := b.dialTarget(ctx, "127.0.0.1", port, false)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	select {
	case line := <-got:
		if want := "PROXY TCP4 198.51.100.9 127.0.0.1 40000 " + strconv.Itoa(port) + "\r\n"; line != want {
			t.Fatalf("header = %q, want %q", line, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no header received")
	}
}

// A game that cannot take the address refuses the connection; nothing is sent without it.
func TestDialTargetRefusesUnforwardableAddress(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cfg := DefaultConfig()
	cfg.AllowLocal = true
	b := NewBridge(cfg, nil)
	ctx := context.WithValue(context.Background(), fwdKey{}, fwdSpec{mode: ForwardProxy1, ip: "2001:db8::9", port: 1})
	if _, err := b.dialTarget(ctx, "127.0.0.1", ln.Addr().(*net.TCPAddr).Port, false); err == nil {
		t.Fatal("connected without the address")
	}
}

// fakeWebGame speaks WebSocket and reports the X-Forwarded-For it received as its first message.
func fakeWebGame(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"telnet"}})
		if err != nil {
			return
		}
		defer c.CloseNow()
		ctx := context.Background()
		c.Write(ctx, websocket.MessageBinary, []byte("XFF="+r.Header.Get("X-Forwarded-For")+"\n"))
		for {
			typ, data, err := c.Read(ctx)
			if err != nil {
				return
			}
			c.Write(ctx, typ, data)
		}
	}))
}

func TestBridgeXForwardedForEndToEnd(t *testing.T) {
	game := fakeWebGame(t)
	defer game.Close()
	gport := game.Listener.Addr().(*net.TCPAddr).Port

	logPath := filepath.Join(t.TempDir(), "events.jsonl")
	sink, err := OpenEventLog(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer sink.(*jsonlSink).Close()

	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.AllowAny = true
	cfg.AllowLocal = true
	cfg.Origins = nil
	cfg.HoldTime = 0
	cfg.Forward = ForwardXFF
	cfg.ForwardTargets = []string{"127.0.0.1:" + strconv.Itoa(gport)}
	cfg.ForwardWSPath = "/"
	b := NewBridge(cfg, nil)
	b.SetEventSink(sink)
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	u := "ws" + strings.TrimPrefix(srv.URL, "http") + cfg.Path + "?host=127.0.0.1&port=" + strconv.Itoa(gport) + "&tls=0&device=dev-1"
	c, _, err := websocket.Dial(ctx, u, &websocket.DialOptions{Subprotocols: []string{"telnet"}})
	if err != nil {
		t.Fatalf("dial relay: %v", err)
	}
	defer c.Close(websocket.StatusNormalClosure, "")
	nc := websocket.NetConn(ctx, c, websocket.MessageBinary)
	buf := make([]byte, len("XFF=127.0.0.1\n"))
	if _, err := nc.Read(buf); err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(buf) != "XFF=127.0.0.1\n" {
		t.Fatalf("game saw %q", buf)
	}

	// The event log has the connection and the mode, with the device hash, not the raw device id.
	deadline := time.Now().Add(3 * time.Second)
	for {
		raw, _ := os.ReadFile(logPath)
		if bytes.Contains(raw, []byte(`"kind":"connected"`)) {
			if bytes.Contains(raw, []byte("dev-1")) {
				t.Fatal("raw device id written to the event log")
			}
			if !bytes.Contains(raw, []byte(`"forward":"xff"`)) || !bytes.Contains(raw, []byte(DeviceHash("dev-1"))) {
				t.Fatalf("event: %s", raw)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no connected event: %s", raw)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if info, err := os.Stat(logPath); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("event log mode: %v %v", info, err)
	}
}

func TestConfigForwardingVars(t *testing.T) {
	c, warn := ConfigFromVarsMap(map[string]string{
		VarForward: "PROXY2", VarForwardTgts: "game.example.org:4201 other.example.org:23",
		VarForwardWS: "/wsclient", VarEventLog: "~/x.jsonl",
	})
	if len(warn) != 0 {
		t.Fatalf("warnings: %v", warn)
	}
	if c.Forward != ForwardProxy2 || len(c.ForwardTargets) != 2 || c.EventLog != "/home/x.jsonl" {
		t.Fatalf("parsed: %+v", c)
	}
	c, warn = ConfigFromVarsMap(map[string]string{VarForward: "forwarded"})
	if c.Forward != ForwardOff || len(warn) != 1 {
		t.Fatalf("bad mode kept %q, warn %v", c.Forward, warn)
	}
	c, _ = ConfigFromVarsMap(map[string]string{VarEnabled: "on", VarAllow: "any", VarForward: "xff"})
	if err := c.Validate(); err == nil {
		t.Fatal("forwarding with no targets validated")
	}
}
