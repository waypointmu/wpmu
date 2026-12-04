// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

// localhostFamilies is what "localhost" resolves to on this machine.
func localhostFamilies(t *testing.T) (v4, v6 bool) {
	t.Helper()
	ips, err := net.DefaultResolver.LookupIPAddr(context.Background(), "localhost")
	if err != nil {
		t.Skipf("localhost does not resolve: %v", err)
	}
	for _, a := range ips {
		if a.IP.To4() != nil {
			v4 = true
		} else {
			v6 = true
		}
	}
	return
}

// greeter listens on addr and greets each connection.
func greeter(t *testing.T, addr string) string {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Skipf("listen %s: %v", addr, err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Write([]byte("Hello from the game.\r\n"))
			go func() { time.Sleep(5 * time.Second); c.Close() }()
		}
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return port
}

// freePort is a port nothing listens on, on either loopback address.
func freePort(t *testing.T) string {
	t.Helper()
	for range 20 {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		_, port, _ := net.SplitHostPort(ln.Addr().String())
		ln.Close()
		l6, err := net.Listen("tcp", "[::1]:"+port)
		if err == nil {
			l6.Close()
			return port
		}
		if !strings.Contains(err.Error(), "in use") {
			return port
		}
	}
	t.Fatal("no free port")
	return ""
}

func newNetClient(t *testing.T) (*Client, *vt.Screen) {
	t.Helper()
	scr := vt.New(100, 24)
	c, err := New(Config{Term: scr, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Dialer: NetDialer{}, Interactive: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, scr
}

// /connect localhost <port> reaches a game listening only on 127.0.0.1 although
// localhost may resolve to ::1 first; the connected address is the one that answered.
func TestConnectLocalhostToIPv4OnlyGame(t *testing.T) {
	if v4, _ := localhostFamilies(t); !v4 {
		t.Skip("localhost has no IPv4 address here")
	}
	port := greeter(t, "127.0.0.1:0")
	c, scr := newNetClient(t)
	exec(c, "/connect localhost "+port)
	waitScreen(t, c, scr, "Hello from the game.")
	mustContain(t, scr, "% Connected to (unnamed1).")
	var addr string
	c.Do(func(*gtfparser.Interp) { addr = c.sessions["(unnamed1)"].addr })
	if addr != "127.0.0.1 "+port {
		t.Fatalf("connected address %q", addr)
	}
}

// The same for a game listening only on ::1.
func TestConnectLocalhostToIPv6OnlyGame(t *testing.T) {
	if _, v6 := localhostFamilies(t); !v6 {
		t.Skip("localhost has no IPv6 address here")
	}
	port := greeter(t, "[::1]:0")
	c, scr := newNetClient(t)
	exec(c, "/connect localhost "+port)
	waitScreen(t, c, scr, "Hello from the game.")
	var addr string
	c.Do(func(*gtfparser.Interp) { addr = c.sessions["(unnamed1)"].addr })
	if addr != "::1 "+port {
		t.Fatalf("connected address %q", addr)
	}
}

// When every address refuses, each but the last is tf's ICONFAIL and the last
// is CONFAIL; the session's end detail names every address.
func TestConnectAllAddressesRefused(t *testing.T) {
	v4, v6 := localhostFamilies(t)
	if !v4 || !v6 {
		t.Skip("localhost needs both families here")
	}
	port := freePort(t)
	c, scr := newNetClient(t)
	exec(c, "/connect localhost "+port)
	waitScreen(t, c, scr, "% Connection to (unnamed1) failed:")
	mustContain(t, scr, "% Intermediate connection to (unnamed1) failed:")
	var detail string
	c.Do(func(*gtfparser.Interp) { detail = c.sessions["(unnamed1)"].endDetail })
	if !strings.HasPrefix(detail, "localhost "+port+": ") || !strings.Contains(detail, "::1 Connection refused") ||
		!strings.Contains(detail, "127.0.0.1 Connection refused") {
		t.Fatalf("end detail %q", detail)
	}
}

// The trace keeps tf's order: a failure is ICONFAIL only once another attempt
// follows it, and the address that connected is reported.
func TestAttemptsTrace(t *testing.T) {
	var mu sync.Mutex
	var log []string
	add := func(s string) { mu.Lock(); log = append(log, s); mu.Unlock() }
	tr := &DialTrace{
		Try:       func(a string) { add("try " + a) },
		Failed:    func(a, why string) { add("fail " + a + " " + why) },
		Connected: func(a string) { add("ok " + a) },
	}
	if v4, v6 := localhostFamilies(t); !v4 || !v6 {
		t.Skip("localhost needs both families here")
	}
	port := freePort(t)
	_, err := NetDialer{}.Dial(context.Background(), World{Name: "x", Host: "localhost", Port: port}, tr)
	de, ok := err.(*DialError)
	if !ok || len(de.Tried) != 2 || de.Host != "localhost "+port {
		t.Fatalf("error %#v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	// two tries, one intermediate failure; the last failure is the error, not a trace event
	var tries, fails int
	for _, l := range log {
		switch {
		case strings.HasPrefix(l, "try "):
			tries++
		case strings.HasPrefix(l, "fail "):
			fails++
		}
	}
	if tries != 2 || fails != 1 || de.Addr == "" || de.Why != "Connection refused" {
		t.Fatalf("trace %q, error %+v", log, de)
	}
}
