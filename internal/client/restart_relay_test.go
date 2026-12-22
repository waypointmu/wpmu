// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package client

import (
	"context"
	"errors"
	"net"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu/internal/relay"
)

// bridgeGame is a multi-user bridge with one browser game open through it, in the rig's old client.
type bridgeGame struct {
	b    *relay.Bridge
	url  string
	port int
}

func echoGame(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				buf := make([]byte, 512)
				for {
					n, err := c.Read(buf)
					if err != nil {
						return
					}
					c.Write(buf[:n])
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func (g *bridgeGame) open(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u := "ws" + strings.TrimPrefix(g.url, "http") + relay.DefaultPath + "?host=127.0.0.1&port=" + strconv.Itoa(g.port) + "&tls=0"
	c, _, err := websocket.Dial(ctx, u, &websocket.DialOptions{Subprotocols: []string{"telnet"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.CloseNow() })
	nc := websocket.NetConn(ctx, c, websocket.MessageBinary)
	if _, err := nc.Write([]byte("hi\n")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 3)
	if _, err := nc.Read(buf); err != nil || string(buf) != "hi\n" {
		t.Fatalf("echo: %q %v", buf, err)
	}
}

func newBridgeGame(t *testing.T) *bridgeGame {
	cfg := relay.DefaultConfig()
	cfg.Enabled, cfg.AllowAny, cfg.AllowLocal, cfg.Origins = true, true, true, nil
	cfg.HoldTime, cfg.MaxClients, cfg.MaxPerIP = 600, 8, 8
	g := &bridgeGame{b: relay.NewBridge(cfg, nil), port: echoGame(t)}
	srv := httptest.NewServer(g.b.Handler())
	t.Cleanup(srv.Close)
	g.url = srv.URL
	return g
}

func (g *bridgeGame) sessions() int { return len(g.b.Sessions()) }

func waitSessions(t *testing.T, what string, b *relay.Bridge, n int) {
	t.Helper()
	eventually(t, what, func() bool { return len(b.Sessions()) == n })
}

// /restart lists the bridge's games in its plan and carries them: the new client's bridge holds the
// game once, and the engine's own connection comes through as well.
func TestRestartCarriesBridgeGames(t *testing.T) {
	stateOnly(t)
	r := newSqRig(t)
	r.connect("w", "4000")
	g := newBridgeGame(t)
	r.a.Do(func(*gtfparser.Interp) { r.a.sq.bridges = append(r.a.sq.bridges, g.b) })
	g.open(t)
	waitSessions(t, "the game is held", g.b, 1)

	var plan RestartPlan
	r.a.Do(func(*gtfparser.Interp) { plan = r.a.RestartPlan() })
	found := false
	for _, it := range plan.Carried {
		if it.Section == secRelay && strings.Contains(it.Name, "127.0.0.1:"+strconv.Itoa(g.port)) && it.Kind == "tcp" {
			found = true
		}
	}
	if !found || len(plan.Ends) != 0 {
		t.Fatalf("the plan does not list the bridge's game as carried: %s", plan)
	}

	if err := r.restart(false); err != nil {
		t.Fatal(err)
	}
	nc := r.cur()
	if nc == r.a {
		t.Fatal("no new client")
	}
	fresh := newBridgeGame(t)
	nc.Do(func(*gtfparser.Interp) { nc.relayBridgeReady(fresh.b) })
	waitSessions(t, "the game came through, once", fresh.b, 1)
	got := fresh.b.Sessions()[0]
	if got.Host != "127.0.0.1" || got.Port != g.port {
		t.Fatalf("the carried game is %s:%d", got.Host, got.Port)
	}
	time.Sleep(200 * time.Millisecond)
	if n := fresh.sessions(); n != 1 {
		t.Fatalf("%d games after the restart, want 1 (no orphan or double count)", n)
	}
}

// An abandoned /restart puts the bridge back: its game stays, the bridge takes new games again.
func TestRestartRollbackPutsTheBridgeBack(t *testing.T) {
	stateOnly(t)
	r := newSqRig(t)
	r.connect("w", "4000")
	g := newBridgeGame(t)
	r.a.Do(func(*gtfparser.Interp) { r.a.sq.bridges = append(r.a.sq.bridges, g.b) })
	g.open(t)
	waitSessions(t, "the game is held", g.b, 1)
	r.probe = func(ProbeRequest) error { return errors.New("the new binary says no") }
	if err := r.restart(false); err == nil {
		t.Fatal("the restart went through")
	}
	if n := g.sessions(); n != 1 {
		t.Fatalf("%d games after the rollback, want 1", n)
	}
	g.open(t) // not stopping: a new game is accepted
	waitSessions(t, "a second game", g.b, 2)
}

// A relay restart command goes through the client's restart; when that cannot be done the relay
// falls back (relay.ErrRestartUnavailable is the way a restarter says so).
func TestRelayRestartCommandUsesClientRestart(t *testing.T) {
	stateOnly(t)
	r := newSqRig(t)
	r.connect("w", "4000")
	g := newBridgeGame(t)
	r.a.Do(func(*gtfparser.Interp) { r.a.relayBridgeReady(g.b) })
	g.open(t)
	waitSessions(t, "the game is held", g.b, 1)
	if err := r.a.relayRestart("99"); err != nil {
		t.Fatalf("restart: %v", err)
	}
	if r.cur() == r.a {
		t.Fatal("the engine did not restart with the relay: the command took the relay-only path")
	}
}
