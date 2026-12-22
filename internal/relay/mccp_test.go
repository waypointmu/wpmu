// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"bytes"
	"compress/zlib"
	"context"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// deflater is a game's MCCP2 compressor: each call returns what one sync flush puts on the wire.
type deflater struct {
	out bytes.Buffer
	z   *zlib.Writer
}

func newDeflater() *deflater {
	d := &deflater{}
	d.z = zlib.NewWriter(&d.out)
	return d
}

func (d *deflater) flush(s string) []byte {
	d.z.Write([]byte(s))
	d.z.Flush()
	p := bytes.Clone(d.out.Bytes())
	d.out.Reset()
	return p
}

func (d *deflater) end(s string) []byte {
	d.z.Write([]byte(s))
	d.z.Close()
	p := bytes.Clone(d.out.Bytes())
	d.out.Reset()
	return p
}

func seqs(b ...byte) string { return string(b) }

var (
	willMCCP  = seqs(iac, will, 86)
	startMCCP = seqs(iac, sb, 86, iac, se)
)

func TestGameStreamWhateverTheSplit(t *testing.T) {
	d := newDeflater()
	wire := "hello\r\n" + willMCCP + seqs(iac, will, 201) + startMCCP
	wire += string(d.flush("one" + seqs(iac, iac) + "\r\n"))
	wire += string(d.end(seqs(iac, sb, 201) + "Room.Info {}" + seqs(iac, se) + "two\r\n"))
	wire += "plain again\r\n" + willMCCP + startMCCP
	d = newDeflater()
	wire += string(d.end("second stream\r\n")) + "tail" + seqs(iac, 249)
	want := "hello\r\n" + seqs(iac, will, 201) + "one" + seqs(iac, iac) + "\r\n" + seqs(iac, sb, 201) + "Room.Info {}" + seqs(iac, se) +
		"two\r\nplain again\r\nsecond stream\r\ntail" + seqs(iac, 249)
	for _, size := range []int{1, 2, 3, 7, 19, len(wire)} {
		var g gameStream
		var out, reply []byte
		for p := []byte(wire); len(p) > 0; {
			n := min(size, len(p))
			o, r, err := g.feed(p[:n])
			if err != nil {
				t.Fatalf("size %d: %v", size, err)
			}
			out, reply, p = append(out, o...), append(reply, r...), p[n:]
		}
		if string(out) != want {
			t.Fatalf("size %d:\n got %q\nwant %q", size, out, want)
		}
		if string(reply) != seqs(iac, do, 86, iac, do, 86) {
			t.Fatalf("size %d: replied %v", size, reply)
		}
	}
}

func TestGameStreamRefusesTheOtherVersions(t *testing.T) {
	var g gameStream
	out, reply, err := g.feed([]byte(seqs(iac, will, 85, iac, will, 87, iac, do, 86, iac, wont, 86)))
	if err != nil || len(out) != 0 || string(reply) != seqs(iac, dont, 85, iac, dont, 87, iac, wont, 86) {
		t.Fatalf("out %v reply %v err %v", out, reply, err)
	}
}

func TestClientStreamDropsMCCP(t *testing.T) {
	in := "look" + seqs(iac, do, 86, iac, dont, 86, iac, will, 86, iac, sb, 87, iac, se, iac, do, 201) + "\r\n"
	for _, size := range []int{1, 4, len(in)} {
		var c clientStream
		var out []byte
		for p := []byte(in); len(p) > 0; {
			n := min(size, len(p))
			o, _, err := c.feed(p[:n])
			if err != nil {
				t.Fatal(err)
			}
			out, p = append(out, o...), p[n:]
		}
		if string(out) != "look"+seqs(iac, do, 201)+"\r\n" {
			t.Fatalf("size %d: %q", size, out)
		}
	}
	var c clientStream
	if _, _, err := c.feed(append([]byte{iac, sb, 201}, make([]byte, maxWholeSubneg)...)); err != errClientSubneg {
		t.Fatalf("an endless subnegotiation: %v", err)
	}
}

func TestZipBomb(t *testing.T) {
	d := newDeflater()
	bomb := d.flush(strings.Repeat("\x00", 16<<20))
	var g gameStream
	if _, _, err := g.feed([]byte(startMCCP)); err != nil {
		t.Fatal(err)
	}
	out, _, err := g.feed(bomb)
	if err != errBomb {
		t.Fatalf("err = %v", err)
	}
	if len(out) > maxInflatePerRead {
		t.Fatalf("%d bytes came out", len(out))
	}
}

func TestCorruptStream(t *testing.T) {
	var g gameStream
	if _, _, err := g.feed([]byte(startMCCP + "this is not zlib")); err == nil {
		t.Fatal("no error")
	}
}

func TestTrimHeldCutsBetweenSequences(t *testing.T) {
	msg := seqs(iac, sb, 201) + "Char.Vitals " + strings.Repeat("9", 50) + seqs(iac, se) + "a line of text\r\n"
	buf := []byte(strings.Repeat(msg, 400))
	for max := 1000; max < 1200; max++ {
		got := trimHeld(bytes.Clone(buf), max)
		if len(got) > max {
			t.Fatalf("max %d: kept %d", max, len(got))
		}
		if i := bytes.IndexByte(got, iac); i < 0 || got[i+1] != sb {
			t.Fatalf("max %d: the cut is inside a sequence: %q", max, got[:80])
		}
		if i := bytes.IndexByte(got, iac); strings.Contains(string(got[:i]), "999") {
			t.Fatalf("max %d: the cut is inside a subnegotiation: %q", max, got[:i])
		}
	}
}

// wsReader collects what a client receives.
func readUntil(t *testing.T, c *websocket.Conn, want string) string {
	t.Helper()
	var got string
	for !strings.Contains(got, want) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, p, err := c.Read(ctx)
		cancel()
		if err != nil {
			t.Fatalf("waiting for %q, have %q: %v", want, got, err)
		}
		got += string(p)
	}
	return got
}

func send(t *testing.T, c *websocket.Conn, s string) {
	t.Helper()
	if err := c.Write(context.Background(), websocket.MessageBinary, []byte(s)); err != nil {
		t.Fatal(err)
	}
}

// End to end: a fake game on TCP that compresses, the real bridge and dialer path, and WebSocket
// clients standing in for a page and its reloads.
func TestMCCPAcrossReloads(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	conns := make(chan net.Conn, 4)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conns <- c
		}
	}()
	cfg := DefaultConfig()
	cfg.Enabled, cfg.AllowAny, cfg.HoldTime = true, true, time.Minute
	b := NewBridge(cfg, nil)
	b.dial = func(ctx context.Context, _ string, _ int, _ bool) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", ln.Addr().String())
	}
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	dial := func(extra string) *websocket.Conn {
		u := "ws" + strings.TrimPrefix(srv.URL, "http") + "/telnet?host=fake.example&port=4000&device=d1" + extra
		c, _, err := websocket.Dial(context.Background(), u, &websocket.DialOptions{Subprotocols: []string{"telnet"}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.CloseNow() })
		return c
	}
	held := func() {
		t.Helper()
		eventually(t, "the session to be held", func() bool {
			s := b.Sessions()
			return len(s) == 1 && !s[0].Attached
		})
	}

	page := dial("")
	game := <-conns
	defer game.Close()
	var mu sync.Mutex
	var fromRelay string
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := game.Read(buf)
			mu.Lock()
			fromRelay += string(buf[:n])
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	gameHas := func(want string) {
		t.Helper()
		eventually(t, fmt.Sprintf("the game to receive %q", want), func() bool {
			mu.Lock()
			defer mu.Unlock()
			return strings.Contains(fromRelay, want)
		})
	}
	write := func(p []byte) {
		t.Helper()
		if _, err := game.Write(p); err != nil {
			t.Fatal(err)
		}
	}

	offers := seqs(iac, will, 1, iac, will, 69, iac, will, 201, iac, do, 24, iac, do, 31)
	write([]byte(willMCCP + offers + "banner\r\n"))
	got := readUntil(t, page, "banner")
	if got != offers+"banner\r\n" {
		t.Fatalf("the page was told %q", got)
	}
	gameHas(seqs(iac, do, 86))
	send(t, page, seqs(iac, dont, 86, iac, do, 201)+"name\r\n")
	gameHas(seqs(iac, do, 201) + "name\r\n")

	d := newDeflater()
	vitals := seqs(iac, sb, 201) + `char.vitals {"hp":42}` + seqs(iac, se)
	first := startMCCP + string(d.flush(vitals+"compressed hello\r\n"))
	write([]byte(first[:9]))
	time.Sleep(30 * time.Millisecond)
	write([]byte(first[9:]))
	if got := readUntil(t, page, "compressed hello\r\n"); got != vitals+"compressed hello\r\n" {
		t.Fatalf("the page read %q", got)
	}

	// Reload halfway through a flush, with more output while nobody is attached.
	mid := d.flush("split across the reload\r\n")
	write(mid[:1]) // too little to decode anything: the rest arrives with no page attached
	time.Sleep(50 * time.Millisecond)
	_ = page.CloseNow()
	held()
	write(mid[1:])
	write(d.flush("while away\r\n"))
	time.Sleep(200 * time.Millisecond)

	page = dial("")
	got = readUntil(t, page, "while away\r\n")
	if want := seqs(iac, do, 24, iac, do, 31, iac, will, 1, iac, will, 69, iac, will, 201) + "split across the reload\r\nwhile away\r\n"; got != want {
		t.Fatalf("after the reload:\n got %q\nwant %q", got, want)
	}
	supports := seqs(iac, sb, 201) + `Core.Supports.Set ["Char 1"]` + seqs(iac, se)
	send(t, page, supports)
	gameHas(supports)
	if got := readUntil(t, page, "hp"); got != vitals {
		t.Fatalf("GMCP state: %q", got)
	}

	// The game ends the stream, talks plain, then compresses again, while detached.
	_ = page.CloseNow()
	held()
	write(d.end("last compressed\r\n"))
	write([]byte("plain between\r\n" + willMCCP))
	eventually(t, "a second DO", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return strings.Count(fromRelay, seqs(iac, do, 86)) == 2
	})
	d = newDeflater()
	write(append([]byte(startMCCP), d.flush("second stream\r\n")...))
	time.Sleep(200 * time.Millisecond)
	page = dial("")
	got = readUntil(t, page, "second stream\r\n")
	if !strings.HasSuffix(got, "last compressed\r\nplain between\r\nsecond stream\r\n") || strings.Contains(got, seqs(86)) {
		t.Fatalf("after the stream ended: %q", got)
	}

	// mccp=1 is ignored: the session is relay-owned, plain telnet to the page.
	rawURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/telnet?host=fake.example&port=4000&device=d2&mccp=1"
	raw, _, err := websocket.Dial(context.Background(), rawURL, &websocket.DialOptions{Subprotocols: []string{"telnet"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.CloseNow() })
	other := <-conns
	defer other.Close()
	if _, err := other.Write([]byte(willMCCP + startMCCP + string(newDeflater().flush("opaque\r\n")))); err != nil {
		t.Fatal(err)
	}
	if got := readUntil(t, raw, "opaque\r\n"); strings.Contains(got, seqs(86)) {
		t.Fatalf("mccp=1 leaked the compression options: %q", got)
	}
}

// The leg to the browser is compressed by WebSocket's own permessage-deflate, when the client offers it.
func TestPermessageDeflate(t *testing.T) {
	for name, tc := range map[string]struct {
		query string
		offer websocket.CompressionMode
		want  bool
	}{
		"absent, offers, context takeover":    {"", websocket.CompressionContextTakeover, true},
		"absent, offers, no context takeover": {"", websocket.CompressionNoContextTakeover, true},
		"absent, does not offer":              {"", websocket.CompressionDisabled, false},
		"compress=1, offers":                  {"&compress=1", websocket.CompressionContextTakeover, true},
		"compress=1, does not offer":          {"&compress=1", websocket.CompressionDisabled, false},
		"compress=0, offers":                  {"&compress=0", websocket.CompressionContextTakeover, false},
		"compress=0, does not offer":          {"&compress=0", websocket.CompressionDisabled, false},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.Enabled, cfg.AllowAny = true, true
			b := NewBridge(cfg, nil)
			games := make(chan net.Conn, 1)
			b.dial = func(context.Context, string, int, bool) (net.Conn, error) {
				relaySide, gameSide := net.Pipe()
				games <- gameSide
				return relaySide, nil
			}
			srv := httptest.NewServer(b.Handler())
			defer srv.Close()
			u := "ws" + strings.TrimPrefix(srv.URL, "http") + "/telnet?host=mud.example.org&port=4201" + tc.query
			c, resp, err := websocket.Dial(context.Background(), u, &websocket.DialOptions{Subprotocols: []string{"telnet"}, CompressionMode: tc.offer})
			if err != nil {
				t.Fatal(err)
			}
			defer c.CloseNow()
			ext := resp.Header.Get("Sec-WebSocket-Extensions")
			if got := strings.Contains(ext, "permessage-deflate"); got != tc.want {
				t.Fatalf("negotiated %q", ext)
			}
			if tc.want && !strings.Contains(ext, "server_no_context_takeover") {
				t.Fatalf("the relay would keep a compressor per connection: %q", ext)
			}
			game := <-games
			defer game.Close()
			text := strings.Repeat("You are standing in a long and repetitive room.\r\n", 60)
			go game.Write([]byte(text))
			if got := readUntil(t, c, text); got != text {
				t.Fatalf("read %d bytes, want %d", len(got), len(text))
			}
			go c.Write(context.Background(), websocket.MessageBinary, []byte(text))
			buf := make([]byte, len(text))
			_ = game.SetReadDeadline(time.Now().Add(5 * time.Second))
			if _, err := io.ReadFull(game, buf); err != nil || string(buf) != text {
				t.Fatalf("the game read %q, %v", buf, err)
			}
		})
	}
}
