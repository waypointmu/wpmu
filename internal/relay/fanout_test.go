// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"math/rand"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// fanGame is a game that keeps what it is sent and says what it is told to.
type fanGame struct {
	mu   sync.Mutex
	got  []byte
	conn net.Conn
	up   chan struct{}
}

func newFanRig(t *testing.T) (*platformRig, *fanGame, string) { return newFanRigMod(t, nil) }

func newFanRigMod(t *testing.T, mod func(*Config)) (*platformRig, *fanGame, string) {
	t.Helper()
	rig := newRig(t, mod)
	rig.account("alice", "")
	g := &fanGame{up: make(chan struct{}, 4)}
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
			g.mu.Lock()
			g.conn = c
			g.mu.Unlock()
			g.up <- struct{}{}
			go func() {
				buf := make([]byte, 4096)
				for {
					n, err := c.Read(buf)
					if err != nil {
						return
					}
					g.mu.Lock()
					g.got = append(g.got, buf[:n]...)
					g.mu.Unlock()
				}
			}()
		}
	}()
	rig.port = ln.Addr().(*net.TCPAddr).Port
	return rig, g, rig.token("alice", nil)
}

func (g *fanGame) say(t *testing.T, text string) {
	t.Helper()
	g.mu.Lock()
	c := g.conn
	g.mu.Unlock()
	if _, err := c.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
}

func (g *fanGame) received() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return string(g.got)
}

// settle waits for the game to have received exactly want, and for nothing more for a while.
func (g *fanGame) expect(t *testing.T, want string) {
	t.Helper()
	for range 300 {
		if g.received() == want {
			time.Sleep(60 * time.Millisecond)
			if got := g.received(); got != want {
				t.Fatalf("game received %q, then %q; want %q", want, got, want)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("game received %q; want %q", g.received(), want)
}

// dialFan opens a head or window of the game; it returns the first (auth) frame too.
func (rig *platformRig) dialFan(t *testing.T, token, query string) (*websocket.Conn, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	opts := &websocket.DialOptions{Subprotocols: []string{"telnet"}, HTTPHeader: http.Header{"Origin": {site}}}
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(rig.relay.URL, "http")+"/telnet?host=127.0.0.1&port="+strconv.Itoa(rig.port)+"&"+query, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.CloseNow() })
	if err := c.Write(ctx, websocket.MessageText, []byte(`{"type":"auth","token":"`+token+`"}`)); err != nil {
		t.Fatal(err)
	}
	_, p, err := c.Read(ctx)
	if err != nil || !strings.Contains(string(p), `"ok":true`) {
		t.Fatalf("auth: %q %v", p, err)
	}
	return c, string(p)
}

type fan struct {
	c    *websocket.Conn
	ctl  chan map[string]any // text frames
	data chan []byte
	end  chan error
}

func startFan(c *websocket.Conn) *fan {
	f := &fan{c: c, ctl: make(chan map[string]any, 64), data: make(chan []byte, 1<<16), end: make(chan error, 1)}
	go func() {
		for {
			typ, p, err := c.Read(context.Background())
			if err != nil {
				f.end <- err
				return
			}
			if typ == websocket.MessageText {
				var m map[string]any
				_ = json.Unmarshal(p, &m)
				f.ctl <- m
			} else {
				f.data <- p
			}
		}
	}()
	return f
}

func (f *fan) frame(t *testing.T, kind string) map[string]any {
	t.Helper()
	for {
		select {
		case m := <-f.ctl:
			if m["type"] == kind {
				return m
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no %q frame", kind)
		}
	}
}

func (f *fan) output(t *testing.T, want string) {
	t.Helper()
	var got []byte
	for !bytes.Contains(got, []byte(want)) {
		select {
		case p := <-f.data:
			got = append(got, p...)
		case <-time.After(5 * time.Second):
			t.Fatalf("waiting for %q, had %q", want, got)
		}
	}
}

// quiet reads the data that comes in the next moment.
func (f *fan) quiet() string {
	var got []byte
	for {
		select {
		case p := <-f.data:
			got = append(got, p...)
		case <-time.After(150 * time.Millisecond):
			return string(got)
		}
	}
}

func (f *fan) send(t *testing.T, s string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := f.c.Write(ctx, websocket.MessageBinary, []byte(s)); err != nil {
		t.Fatal(err)
	}
}

func (f *fan) sendText(t *testing.T, s string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := f.c.Write(ctx, websocket.MessageText, []byte(s)); err != nil {
		t.Fatal(err)
	}
}

func (f *fan) closed(t *testing.T) websocket.StatusCode {
	t.Helper()
	for {
		select {
		case err := <-f.end:
			return websocket.CloseStatus(err)
		case <-f.data:
		case <-f.ctl:
		case <-time.After(10 * time.Second):
			t.Fatal("not closed")
		}
	}
}

func fanQuery(extra string) string { return "device=laptop&announce=1&compress=0&" + extra }

// twoHeads opens a game with a first full head "a" and returns it with a second head built from query.
func twoHeads(t *testing.T, rig *platformRig, g *fanGame, tok, second string) (a, b *fan, sid string) {
	t.Helper()
	ca, auth := rig.dialFan(t, tok, fanQuery("head=1&hid=a"))
	if !strings.Contains(auth, `"control":1`) {
		t.Fatalf("auth reply does not announce control: %s", auth)
	}
	a = startFan(ca)
	<-g.up
	sid = a.frame(t, "session")["id"].(string)
	if h := a.frame(t, "head"); h["you"] != true || h["controller"] != "a" {
		t.Fatalf("first head: %v", h)
	}
	cb, _ := rig.dialFan(t, tok, fanQuery("session="+sid+"&"+second))
	return a, startFan(cb), sid
}

func TestFanoutTwoFullHeadsBothGetOutput(t *testing.T) {
	rig, g, tok := newFanRig(t)
	a, b, _ := twoHeads(t, rig, g, tok, "head=1&hid=b")
	if h := b.frame(t, "head"); h["you"] != false || h["controller"] != "a" || h["id"] != "b" {
		t.Fatalf("second head: %v", h)
	}
	g.say(t, "The room is dark.\r\n")
	a.output(t, "The room is dark.")
	b.output(t, "The room is dark.")
	// the controller's input reaches the game; the other full head's does not
	a.send(t, "look\r\n")
	g.expect(t, "look\r\n")
	b.send(t, "dig\r\n")
	b.frame(t, "refused")
	g.expect(t, "look\r\n")
}

func TestFanoutObserverNeverSendsToTheGame(t *testing.T) {
	rig, g, tok := newFanRig(t)
	a, o, _ := twoHeads(t, rig, g, tok, "observe=1&hid=o")
	o.frame(t, "head")
	o.send(t, "say hi\r\n")
	o.send(t, "\xff\xfb\x18") // IAC WILL TTYPE
	if m := o.frame(t, "refused"); m["reason"] != "observer" {
		t.Fatalf("%v", m)
	}
	g.expect(t, "")
	a.send(t, "ok\r\n")
	g.expect(t, "ok\r\n")
	g.say(t, "seen\r\n")
	o.output(t, "seen")
}

func TestFanoutTypingObserverIsLineAtomic(t *testing.T) {
	rig, g, tok := newFanRig(t)
	a, o, _ := twoHeads(t, rig, g, tok, "observe=1&type=1&hid=o")
	o.frame(t, "head")
	// the controller is in the middle of a line; the observer's whole line waits
	a.send(t, "aaa")
	g.expect(t, "aaa")
	o.send(t, "OB")
	o.send(t, "S\r\n")
	g.expect(t, "aaa")
	a.send(t, "bbb\r\n")
	g.expect(t, "aaabbb\r\nOBS\r\n")
	// an observer's half line stays with it, and its telnet commands are dropped
	o.send(t, "half\xff\xfb\x18")
	g.expect(t, "aaabbb\r\nOBS\r\n")
	o.send(t, "line\r\n")
	g.expect(t, "aaabbb\r\nOBS\r\nhalfline\r\n")
}

func TestFanoutSlowHeadIsDroppedAlone(t *testing.T) {
	rig, g, tok := newFanRig(t)
	a, slow, sid := twoHeads(t, rig, g, tok, "observe=1&hid=slow")
	slow.frame(t, "head")
	slow.c.CloseNow() // the head that follows is a bare socket that never reads
	cs, _ := rig.dialFan(t, tok, fanQuery("session="+sid+"&observe=1&hid=slow2"))
	defer cs.CloseNow()
	var total int
	const want = 24 << 20
	go func() {
		rnd := rand.New(rand.NewSource(1))
		chunk := make([]byte, 32<<10)
		for sent := 0; sent < want; sent += len(chunk) {
			for i := range chunk {
				chunk[i] = byte('a' + rnd.Intn(26))
			}
			g.mu.Lock()
			c := g.conn
			g.mu.Unlock()
			if _, err := c.Write(chunk); err != nil {
				return
			}
		}
		g.mu.Lock()
		g.conn.Write([]byte("\r\nTHE END\r\n"))
		g.mu.Unlock()
	}()
	deadline := time.After(60 * time.Second)
	var tail []byte
	for done := false; !done; {
		select {
		case p := <-a.data:
			total += len(p)
			tail = append(tail, p...)
			if len(tail) > 64 {
				tail = tail[len(tail)-64:]
			}
			done = bytes.Contains(tail, []byte("THE END"))
		case <-deadline:
			t.Fatalf("the controller got %d of %d bytes: a slow head held it back", total, want)
		}
	}
	for range 100 {
		s := rig.session(t, sid)
		s.mu.Lock()
		n := len(s.heads)
		s.mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	list := rig.b.Heads(sid)
	if len(list) != 1 || list[0].ID != "a" || !list[0].Controller {
		t.Fatalf("heads after the slow one: %+v", list)
	}
	// the dropped head is told why
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for {
		_, _, err := cs.Read(ctx)
		if err != nil {
			if websocket.CloseStatus(err) != StatusHeadSlow {
				t.Fatalf("slow head closed with %v", err)
			}
			break
		}
	}
}

func TestFanoutControllerChangeDoesNotRenegotiate(t *testing.T) {
	rig, g, tok := newFanRig(t)
	a, b, sid := twoHeads(t, rig, g, tok, "head=1&hid=b")
	b.frame(t, "head")
	o := rig.b.Heads(sid)
	if len(o) != 2 || !o[0].Controller || o[1].Controller {
		t.Fatalf("%+v", o)
	}
	// the game offers an option; only the controller answers it
	g.say(t, "\xff\xfd\x18") // IAC DO TTYPE
	a.output(t, "\xff\xfd\x18")
	b.output(t, "\xff\xfd\x18")
	b.send(t, "\xff\xfb\x18") // IAC WILL TTYPE, from a head that is not in control: dropped
	g.expect(t, "")
	a.send(t, "\xff\xfb\x18")
	g.expect(t, "\xff\xfb\x18")

	if err := rig.b.SetController(sid, "b"); err != nil {
		t.Fatal(err)
	}
	if m := a.frame(t, "control"); m["controller"] != "b" || m["you"] != false {
		t.Fatalf("%v", m)
	}
	if m := b.frame(t, "control"); m["controller"] != "b" || m["you"] != true {
		t.Fatalf("%v", m)
	}
	g.expect(t, "\xff\xfb\x18") // nothing new went to the game
	a.send(t, "from a\r\n")
	a.frame(t, "refused")
	b.send(t, "from b\r\n")
	g.expect(t, "\xff\xfb\x18from b\r\n")
	if err := rig.b.SetController(sid, "nobody"); err != ErrNoHead {
		t.Fatalf("%v", err)
	}
	if err := rig.b.SetController("nosuch", "a"); err != ErrNoSession {
		t.Fatalf("%v", err)
	}
}

func TestFanoutObserverCannotBeController(t *testing.T) {
	rig, g, tok := newFanRig(t)
	_, o, sid := twoHeads(t, rig, g, tok, "observe=1&hid=o")
	o.frame(t, "head")
	if err := rig.b.SetController(sid, "o"); err != ErrObserver {
		t.Fatalf("%v", err)
	}
}

func TestFanoutControllerFallsToAnotherFullHead(t *testing.T) {
	rig, g, tok := newFanRig(t)
	a, b, sid := twoHeads(t, rig, g, tok, "head=1&hid=b")
	b.frame(t, "head")
	a.c.Close(websocket.StatusGoingAway, "reload")
	if m := b.frame(t, "control"); m["controller"] != "b" || m["you"] != true {
		t.Fatalf("%v", m)
	}
	b.send(t, "now me\r\n")
	g.expect(t, "now me\r\n")
	_ = sid
}

func TestFanoutOldSingleAttachStillTakesTheSession(t *testing.T) {
	rig, g, tok := newFanRig(t)
	ca, auth := rig.dialFan(t, tok, "device=laptop&announce=1")
	if !strings.Contains(auth, `"control":1`) {
		t.Fatal(auth)
	}
	a := startFan(ca)
	<-g.up
	a.frame(t, "session")
	cb, _ := rig.dialFan(t, tok, "device=laptop")
	b := startFan(cb)
	if code := a.closed(t); code != statusTakenOver {
		t.Fatalf("the first window closed with %v", code)
	}
	b.send(t, "hello\r\n")
	g.expect(t, "hello\r\n")
}

func TestFanoutNewFramesNeedTheNewMode(t *testing.T) {
	rig, g, tok := newFanRig(t)
	ca, _ := rig.dialFan(t, tok, "device=laptop")
	a := startFan(ca)
	<-g.up
	a.sendText(t, `{"type":"heads"}`)
	if code := a.closed(t); code != StatusSignIn {
		t.Fatalf("a window of the old kind sending a new frame: %v", code)
	}
	// a head of the new mode may ask, and gets an answer; an unknown frame still signs it out
	cb, _ := rig.dialFan(t, tok, "device=phone&head=1&hid=h1")
	b := startFan(cb)
	b.sendText(t, `{"type":"heads"}`)
	if m := b.frame(t, "heads"); len(m["heads"].([]any)) != 1 {
		t.Fatalf("%v", m)
	}
	b.sendText(t, `{"type":"nonsense"}`)
	if code := b.closed(t); code != StatusSignIn {
		t.Fatalf("unknown frame: %v", code)
	}
}

func TestFanoutHistoryOffsetsDoNotDuplicate(t *testing.T) {
	rig, g, tok := newFanRig(t)
	a, b, sid := twoHeads(t, rig, g, tok, "observe=1&history=1&hid=b")
	_ = a
	if h := b.frame(t, "head"); h["offset"].(float64) != 0 {
		t.Fatalf("%v", h)
	}
	g.say(t, "one\r\ntwo\r\n")
	b.output(t, "two")
	b.c.Close(websocket.StatusGoingAway, "reload")
	b.closed(t)
	for range 200 {
		if len(rig.b.Heads(sid)) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	g.say(t, "three\r\n")
	a.output(t, "three")

	// the same head again: it is given only what it had not seen
	c2, _ := rig.dialFan(t, tok, fanQuery("session="+sid+"&observe=1&history=1&hid=b"))
	b2 := startFan(c2)
	h := b2.frame(t, "head")
	if h["offset"].(float64) != 17 {
		t.Fatalf("offset %v", h)
	}
	b2.output(t, "three")
	if got := b2.quiet(); got != "" {
		t.Fatalf("more after three: %q", got)
	}
	// another head that says where it was: from 5 is after "one\r\n"
	c3, _ := rig.dialFan(t, tok, fanQuery("session="+sid+"&observe=1&from=5&hid=c"))
	b3 := startFan(c3)
	b3.frame(t, "head")
	b3.output(t, "two\r\nthree\r\n")
	// one that has seen everything is given nothing; a fresh one with history=1 gets it all once
	c4, _ := rig.dialFan(t, tok, fanQuery("session="+sid+"&observe=1&from=17&hid=d"))
	b4 := startFan(c4)
	b4.frame(t, "head")
	if got := b4.quiet(); got != "" {
		t.Fatalf("from the end: %q", got)
	}
	c5, _ := rig.dialFan(t, tok, fanQuery("session="+sid+"&observe=1&history=1&hid=e"))
	b5 := startFan(c5)
	b5.frame(t, "head")
	if got := b5.quiet(); got != "one\r\ntwo\r\nthree\r\n" {
		t.Fatalf("history: %q", got)
	}
}

func TestFanoutOnlyFullHeadsHoldTheSession(t *testing.T) {
	rig, g, tok := newFanRig(t)
	a, o, sid := twoHeads(t, rig, g, tok, "observe=1&hid=o")
	o.frame(t, "head")
	s := rig.session(t, sid)
	s.mu.Lock()
	s.hold = time.Hour
	s.mu.Unlock()
	a.c.Close(websocket.StatusGoingAway, "reload")
	for range 200 {
		s.mu.Lock()
		timer := s.timer != nil
		s.mu.Unlock()
		if timer {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.mu.Lock()
	timer, heads, ctl := s.timer != nil, len(s.heads), s.controller
	s.mu.Unlock()
	if !timer || heads != 1 || ctl != "" {
		t.Fatalf("hold timer %v, heads %d, controller %q", timer, heads, ctl)
	}
	// a full head coming back cancels it, and takes control
	c2, _ := rig.dialFan(t, tok, fanQuery("session="+sid+"&head=1&hid=a"))
	b := startFan(c2)
	if h := b.frame(t, "head"); h["you"] != true {
		t.Fatalf("%v", h)
	}
	s.mu.Lock()
	timer = s.timer != nil
	s.mu.Unlock()
	if timer {
		t.Fatal("held while a full head is attached")
	}
}

func TestFanoutHeadsCountOnceAgainstAddressLimit(t *testing.T) {
	rig := newRig(t, func(c *Config) { c.MaxPerIP = 1 })
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	g := &fanGame{up: make(chan struct{}, 4)}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			g.conn = c
			g.up <- struct{}{}
		}
	}()
	rig.port = ln.Addr().(*net.TCPAddr).Port
	ca, _ := rig.dialFan(t, tok, fanQuery("head=1&hid=a"))
	a := startFan(ca)
	<-g.up
	sid := a.frame(t, "session")["id"].(string)
	cb, _ := rig.dialFan(t, tok, fanQuery("session="+sid+"&observe=1&hid=o"))
	startFan(cb)
	cc, _ := rig.dialFan(t, tok, fanQuery("session="+sid+"&head=1&hid=c"))
	startFan(cc)
	rig.b.mu.Lock()
	n := rig.b.perIP["127.0.0.1"]
	rig.b.mu.Unlock()
	if n != 1 {
		t.Fatalf("%d connections counted for one game", n)
	}
	if got := len(rig.b.Heads(sid)); got != 3 {
		t.Fatalf("%d heads", got)
	}
}

// The game is sent the new controller's window size when control moves (38 section 10b), only
// when it asked for NAWS, and an observer's size is never sent.
func TestFanoutControlChangeResendsNewControllersNAWS(t *testing.T) {
	rig, g, tok := newFanRig(t)
	a, b, sid := twoHeads(t, rig, g, tok, "head=1&hid=b")
	b.frame(t, "head")
	const (
		naws80  = "\xff\xfa\x1f\x00\x50\x00\x18\xff\xf0"
		naws100 = "\xff\xfa\x1f\x00\x64\x00\x1e\xff\xf0"
		naws40  = "\xff\xfa\x1f\x00\x28\x00\x0a\xff\xf0"
	)
	// the game has not asked for NAWS: a size sent by a head that is not in control is only kept
	b.send(t, naws100)
	g.expect(t, "")
	g.say(t, "\xff\xfd\x1f") // IAC DO NAWS
	a.output(t, "\xff\xfd\x1f")
	b.output(t, "\xff\xfd\x1f")
	a.send(t, naws80) // the controller's own size goes through as it always did
	g.expect(t, naws80)

	if err := rig.b.SetController(sid, "b"); err != nil {
		t.Fatal(err)
	}
	g.expect(t, naws80+naws100) // b's size, which it sent while only looking

	// an observer's size never reaches the game, however it changes
	co, _ := rig.dialFan(t, tok, fanQuery("session="+sid+"&observe=1&hid=o"))
	o := startFan(co)
	o.frame(t, "head")
	o.send(t, naws40)
	time.Sleep(100 * time.Millisecond)
	g.expect(t, naws80+naws100)

	// back to a: its last size
	if err := rig.b.SetController(sid, "a"); err != nil {
		t.Fatal(err)
	}
	g.expect(t, naws80+naws100+naws80)
}

// A head that never sent a size has nothing to resend.
func TestFanoutControlChangeWithoutKnownSizeSendsNothing(t *testing.T) {
	rig, g, tok := newFanRig(t)
	_, b, sid := twoHeads(t, rig, g, tok, "head=1&hid=b")
	b.frame(t, "head")
	g.say(t, "\xff\xfd\x1f")
	if err := rig.b.SetController(sid, "b"); err != nil {
		t.Fatal(err)
	}
	g.expect(t, "")
}
