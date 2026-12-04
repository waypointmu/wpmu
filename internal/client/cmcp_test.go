// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/frame"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
	"github.com/itsnotyoutoday/gtfparser"
	gnet "github.com/itsnotyoutoday/waypointmu/net"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

// cmcpGame is a fake game: a telnet peer that speaks GMCP and runs the core's session.Server.
type cmcpGame struct {
	t     *testing.T
	mu    sync.Mutex
	conn  net.Conn
	srv   *session.Server
	dec   *frame.Decoder
	got   []frame.Frame // every GMCP frame received from the client
	packs map[string][]byte
	onGet func()
	done  chan struct{}
	mute  bool
}

type cmcpDialer struct {
	packs map[string][]byte // sha256 -> bytes the fake game serves inline
	gets  atomic.Int32      // Cobra.Pack.Get received
	t     *testing.T
	c     **Client
	gmu   sync.Mutex
	gm0   *cmcpGame
	cfg   session.ServerConfig
	mute  bool // the game never answers CMCP (a server that does not know it)
}

func (d *cmcpDialer) Dial(ctx context.Context, w World, tr *DialTrace) (*gnet.Conn, error) {
	tr.try("127.0.0.1 " + w.Port)
	a, b := net.Pipe()
	g := &cmcpGame{t: d.t, conn: b, srv: session.NewServer(d.cfg), dec: frame.NewDecoder(0), done: make(chan struct{})}
	d.gmu.Lock()
	d.gm0 = g
	d.gmu.Unlock()
	g.packs, g.onGet, g.mute = d.packs, func() { d.gets.Add(1) }, d.mute
	go g.run()
	return gnet.NewConn(a, gnet.Options{Env: (*d.c).cmcpEnv()}), nil
}

func (g *cmcpGame) write(p []byte) {
	g.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	g.conn.Write(p)
}

// flush writes whatever the server endpoint produced.
func (g *cmcpGame) flush() {
	g.mu.Lock()
	o := g.srv.Drain()
	g.mu.Unlock()
	if g.mute {
		return
	}
	for _, f := range o.Frames {
		b, err := frame.Encode(f.Package, f.Payload)
		if err != nil {
			g.t.Errorf("encode %s: %v", f.Package, err)
			continue
		}
		g.write(b)
	}
}

func (g *cmcpGame) run() {
	defer close(g.done)
	g.write([]byte{255, 251, 201}) // IAC WILL GMCP
	buf := make([]byte, 8192)
	for {
		n, err := g.conn.Read(buf)
		if err != nil {
			return
		}
		p := buf[:n]
		for i := 0; i+2 < len(p); i++ {
			if p[i] == 255 && p[i+1] == 253 && p[i+2] == 201 {
				g.mu.Lock()
				g.srv.TelnetEvent(session.DoGMCP)
				g.mu.Unlock()
			}
		}
		for _, r := range g.dec.Feed(p) {
			if r.Err != nil {
				continue
			}
			g.mu.Lock()
			g.got = append(g.got, r.Frame)
			g.srv.Receive(time.Now(), r.Frame)
			g.mu.Unlock()
			if r.Frame.Package == "Cobra.Pack.Get" {
				g.servePack(r.Frame)
			}
		}
		g.flush()
	}
}

// servePack answers Cobra.Pack.Get with inline chunks of the pack registered for the hash.
func (g *cmcpGame) servePack(f frame.Frame) {
	var m msg.PackGet
	if json.Unmarshal(f.Payload, &m) != nil {
		return
	}
	if g.onGet != nil {
		g.onGet()
	}
	raw, ok := g.packs[m.SHA256]
	if !ok {
		b, _ := frame.Encode("Cobra.Pack.Fail", msg.PackFail{ID: m.ID, SHA256: m.SHA256, Err: "not_found"})
		g.write(b)
		return
	}
	const chunk = 8192
	parts := (len(raw) + chunk - 1) / chunk
	for i := range parts {
		end := min(len(raw), (i+1)*chunk)
		b, err := frame.Encode("Cobra.Pack.Data", msg.PackData{ID: m.ID, Version: m.Version, SHA256: m.SHA256, Part: i + 1, Parts: parts, Data: base64.StdEncoding.EncodeToString(raw[i*chunk : end])})
		if err != nil {
			g.t.Errorf("encode chunk: %v", err)
			return
		}
		g.write(b)
	}
}

func (g *cmcpGame) with(f func(s *session.Server)) {
	g.mu.Lock()
	f(g.srv)
	g.mu.Unlock()
	g.flush()
}

func (g *cmcpGame) received(pkg string) (n int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, f := range g.got {
		if f.Package == pkg {
			n++
		}
	}
	return
}

func newCmcpTest(t *testing.T, cfg session.ServerConfig) (*Client, *vt.Screen, *cmcpDialer) {
	t.Helper()
	scr := vt.New(100, 32)
	d := &cmcpDialer{t: t, cfg: cfg}
	var c *Client
	d.c = &c
	var err error
	builtin := cmcpTestPackage(t)
	c, err = New(Config{Term: scr, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Dialer: d, Interactive: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if builtin {
		c.Do(func(in *gtfparser.Interp) { in.Exec("/set enable_builtin_cmcp2=on") })
	}
	return c, scr, d
}

// cmcpTestPackage makes cmcp-0.2 installed for a CMCP test (CMCP runs only where the package is
// installed and active, waypointmu docs/design/25 4.5; a fresh home with it installed gets the
// "all worlds" activation of the migration). A test that set $WPMU_SCRIPTLIBS to a folder holding
// it keeps it; otherwise a stub copy is put in place and true is returned: the test draws with
// wpmu's built-in screens (enable_builtin_cmcp2), as tests without the library always did.
func cmcpTestPackage(t *testing.T) (builtin bool) {
	t.Helper()
	if d := os.Getenv("WPMU_SCRIPTLIBS"); d != "" {
		if _, err := os.Stat(filepath.Join(d, cmcpExtID, cmcpExtID+".js")); err == nil {
			return false
		}
	}
	d := t.TempDir()
	if err := os.MkdirAll(filepath.Join(d, cmcpExtID), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, cmcpExtID, cmcpExtID+".js"), []byte("// stub: the built-in screens draw\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WPMU_SCRIPTLIBS", d)
	return true
}

func cmEventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	for range 300 {
		if f() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", what)
}

func testServerConfig() session.ServerConfig {
	return session.ServerConfig{Server: "Test", GameName: "T", MaxBody: 65536, Protos: []int{2},
		Packages: []string{"Space.Power", "Space.Ship.Status"},
		Commands: []msg.CommandSpec{{Name: "hatch.toggle", Consoles: []string{"operations"}, Mutating: true, Text: "hatch", Args: map[string]msg.ArgSpec{}}}}
}

// Milestone (a): the handshake runs through gtf's gmcp handler and the core session, and
// /cmcp status shows it.
func TestCmcpHandshake(t *testing.T) {
	c, scr, d := newCmcpTest(t, testServerConfig())
	exec(c, "/connect localhost 4101")
	cmEventually(t, "server ready", func() bool { return d.gm() != nil && d.gm().srv.State() == session.SrvReady })
	if d.gm().received("Core.Supports.Set") != 1 || d.gm().received("Cobra.Hello") != 1 {
		t.Fatalf("frames: %+v", d.gm().got)
	}
	h := d.gm().srv.Hello()
	if h == nil || h.Render == nil || h.Render.Kind != "cell" || h.Client.Kind != "tty" {
		t.Fatalf("hello %+v", h)
	}
	cmEventually(t, "client ready", func() bool {
		var st session.State
		c.Do(func(*gtfparser.Interp) { st = c.fg.cm.UI().State })
		return st == session.StateReady
	})
	exec(c, "/cmcp status")
	waitScreen(t, c, scr, "CMCP: ready")
}

func (d *cmcpDialer) gm() *cmcpGame {
	d.gmu.Lock()
	defer d.gmu.Unlock()
	return d.gm0
}

// The gate names the version (spec 20.2.1): gtf offers "Cobra 2" and never "Cobra 1".
func TestCmcpGateIsCobra2(t *testing.T) {
	c, _, d := newCmcpTest(t, testServerConfig())
	exec(c, "/connect localhost 4101")
	cmEventually(t, "supports", func() bool { return d.gm() != nil && d.gm().received("Core.Supports.Set") == 1 })
	d.gm().mu.Lock()
	defer d.gm().mu.Unlock()
	for _, f := range d.gm().got {
		if f.Package != "Core.Supports.Set" {
			continue
		}
		var l []string
		json.Unmarshal(f.Payload, &l)
		var have2, have1 bool
		for _, x := range l {
			have2 = have2 || x == "Cobra 2"
			have1 = have1 || x == "Cobra 1"
		}
		if !have2 || have1 {
			t.Fatalf("Core.Supports.Set %v", l)
		}
	}
}

// A v1-only server that answers Cobra.Server{proto:[1]}: gtf sends Bye and shows ONE visible notice
// (not only under cmcp_debug), and the connection stays (spec 20.2.2).
func TestCmcpV1OnlyServerVisibleNotice(t *testing.T) {
	cfg := testServerConfig()
	cfg.Protos = []int{1}
	c, scr, d := newCmcpTest(t, cfg)
	exec(c, "/connect localhost 4101")
	waitScreen(t, c, scr, "this game speaks CMCP 1 only: text mode")
	cmEventually(t, "bye", func() bool { return d.gm().received("Cobra.Bye") == 1 })
	if n := strings.Count(scr.Text(), "text mode"); n != 1 {
		t.Fatalf("notice shown %d times", n)
	}
	exec(c, "/cmcp status")
	if c.fg == nil || !c.fg.open() {
		t.Fatal("the connection must stay open")
	}
}

// A server that stays silent: after cmcp_wait gtf says it stays a plain MUD client.
func TestCmcpSilentServerNotice(t *testing.T) {
	c, scr, d := newCmcpTest(t, testServerConfig())
	d.mute = true
	exec(c, "/set cmcp_wait=0.3")
	exec(c, "/connect localhost 4101")
	cmEventually(t, "silence notice", func() bool {
		c.Do(func(*gtfparser.Interp) { c.cmcpTick() }) // the poll loop is not running in tests
		c.Flush()
		return strings.Contains(scr.Text(), "does not answer CMCP 2")
	})
	if c.fg == nil || !c.fg.open() {
		t.Fatal("the connection must stay open")
	}
}
