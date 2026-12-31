// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/head/control"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/swp/wire"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

// ctlSink is the head a test Link feeds: it keeps the control events it was told.
type ctlSink struct {
	id    string
	mu    sync.Mutex
	locks []remote.LockEvent
	asks  []remote.LockRequest
}

func (s *ctlSink) ID() head.ID     { return head.ID(s.id) }
func (s *ctlSink) Kind() head.Kind { return head.Remote }
func (s *ctlSink) Close(string)    {}
func (s *ctlSink) Deliver(b []head.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range b {
		switch p := m.Payload.(type) {
		case remote.LockEvent:
			s.locks = append(s.locks, p)
		case remote.LockRequest:
			s.asks = append(s.asks, p)
		}
	}
	return nil
}

func (s *ctlSink) changes() (out []remote.LockEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.locks {
		if e.Changed {
			out = append(out, e)
		}
	}
	return out
}

func (s *ctlSink) requests() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.asks) }

// ctlRig is a wpmu with the squatter on, one world "w" connected to a fake game, and triggers that
// answer the game: "ping..." sends "pong".
type ctlRig struct {
	t   *testing.T
	c   *Client
	scr *vt.Screen
	srv *nettest.Server
	sid string // the squatter's id for world w
}

func newCtlRig(t *testing.T, extra ...string) *ctlRig {
	t.Helper()
	c, scr, d := relayClient(t, extra...)
	c.Do(func(in *tfe.Interp) {
		in.Exec("/addworld w god pw localhost 4000")
		in.Exec("/def -t'ping*' -w'w' trig = pong")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Expect([]byte("connect god pw\r\n"))
	srv.Send([]byte("hello\r\n"))
	waitScreen(t, c, scr, "hello")
	r := &ctlRig{t: t, c: c, scr: scr, srv: srv}
	c.Do(func(*tfe.Interp) { r.sid = c.sess("w").squatID })
	if r.sid == "" {
		t.Fatal("the session has no squatter id")
	}
	return r
}

// link attaches an ext.head peer of the given role, and waits until the relay has told it who controls.
func (r *ctlRig) link(role, name string) (*remote.Link, *ctlSink) {
	return r.linkAs(role, name, "", "")
}

// linkAs is link for an application that says what it is (hello.client) and the name its player gave it (hello.label).
func (r *ctlRig) linkAs(role, name, product, label string) (*remote.Link, *ctlSink) {
	r.t.Helper()
	key, _ := auth.GenerateKey()
	caps := display.GUICaps(120, 40, false)
	sink := &ctlSink{id: name}
	if err := pairKey("wss://"+v(r.c, "squatter_addr"), key, pairCode(r.t, r.c, role), name); err != nil {
		r.t.Fatal(err)
	}
	l := remote.NewLink(remote.LinkConfig{URL: "wss://" + v(r.c, "squatter_addr"), Key: key, DeviceName: name, ClientName: product, Label: label, Fingerprint: v(r.c, "squatter_fingerprint"), Sink: sink, Display: &caps})
	r.t.Cleanup(l.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := l.Connect(ctx); err != nil {
		r.t.Fatal(err)
	}
	eventually(r.t, name+" told who controls", func() bool { _, ok := l.Controller(r.sid); return ok })
	return l, sink
}

func (r *ctlRig) paused() (p bool) {
	r.c.Do(func(in *tfe.Interp) { p = in.WorldAutomationPaused("w") })
	return
}

func (r *ctlRig) eval(expr string) (s string) {
	r.c.Do(func(in *tfe.Interp) {
		val, err := in.Eval(expr)
		if err != nil {
			r.t.Error(err)
		}
		s = val.String()
	})
	return
}

func (r *ctlRig) typed(l string) {
	r.c.Do(func(*tfe.Interp) { r.c.keyboardKeys(l); r.c.afterTask() })
	r.c.Do(func(*tfe.Interp) { r.c.keyboardKeys("\r"); r.c.afterTask() })
}

func ctx5(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// typedPasses sends a line as the player would (no trigger) and waits for the game to get it: a pong
// the trigger sent first would arrive before it.
func (r *ctlRig) typedPasses(line string) {
	r.t.Helper()
	r.c.Do(func(in *tfe.Interp) { in.Exec("/send -ww " + line) })
	r.srv.Expect([]byte(line + "\r\n"))
}

// While another client controls a session the holder's triggers do not send; what the player types
// does, and the trigger works again when control is back.
func TestControlPausesTheHoldersAutomation(t *testing.T) {
	r := newCtlRig(t)
	a, _ := r.link("operator", "A")

	// nobody controls: the holder's trigger answers
	r.srv.Send([]byte("ping 0\r\n"))
	r.srv.Expect([]byte("pong\r\n"))
	if r.paused() || r.eval(`control_mine("w")`) != "1" || r.eval(`control("w")`) != "" {
		t.Fatal("paused with the holder in control")
	}

	if _, err := a.Assume(ctx5(t), r.sid); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the holder's automation paused", r.paused)
	if r.eval(`control_mine("w")`) != "0" || r.eval(`control("w")`) != "client" {
		t.Errorf("control() %q mine %q", r.eval(`control("w")`), r.eval(`control_mine("w")`))
	}
	r.srv.Send([]byte("ping 1\r\n"))
	waitScreen(t, r.c, r.scr, "ping 1")
	r.typedPasses("look") // the trigger's pong would have come first
	r.typedPasses("say hi")

	if _, err := a.ReleaseControl(ctx5(t), r.sid); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the holder's automation resumed", func() bool { return !r.paused() })
	r.srv.Send([]byte("ping 2\r\n"))
	r.srv.Expect([]byte("pong\r\n"))
	if r.eval(`control_mine("w")`) != "1" || r.eval(`control("w")`) != "" {
		t.Error("the holder is not in control after the release")
	}
}

// Contested request, forced take, a viewer, and the typed gate.
func TestControlRequestContestTakeAndViewer(t *testing.T) {
	r := newCtlRig(t)
	a, sa := r.link("operator", "A")
	b, _ := r.link("operator", "B")
	v, _ := r.link("viewer", "V")

	if _, err := a.Assume(ctx5(t), r.sid); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Assume(ctx5(t), r.sid); !remote.IsLocked(err) {
		t.Fatalf("a contested request: %v", err)
	}
	eventually(t, "A told that B asked", func() bool { return sa.requests() == 1 })
	if st, _ := b.Controller(r.sid); st.You {
		t.Error("B controls after a refused request")
	}
	// B may not type while A controls and observers may not type; with the setting on it may
	if _, err := a.SetObserversType(ctx5(t), r.sid, false); err != nil {
		t.Fatal(err)
	}
	b.SendLine(r.sid, "from b")
	r.srv.Send([]byte("ping 3\r\n"))
	waitScreen(t, r.c, r.scr, "ping 3")
	r.typedPasses("sync") // "from b" would have reached the game before this
	if _, err := a.SetObserversType(ctx5(t), r.sid, true); err != nil {
		t.Fatal(err)
	}
	b.SendLine(r.sid, "from b again")
	r.srv.Expect([]byte("from b again\r\n"))

	// a viewer takes nothing
	if _, err := v.Assume(ctx5(t), r.sid); err == nil || remote.IsLocked(err) {
		t.Errorf("a viewer's request: %v", err)
	}
	if _, err := v.TakeControl(ctx5(t), r.sid, true); err == nil {
		t.Error("a viewer took control with force")
	}
	if got := r.c.sq.sq.ControlOf(r.sid); !got.Remote {
		t.Error("control left A")
	}

	// forced take from the same account's other head
	if _, err := b.TakeControl(ctx5(t), r.sid, true); err != nil {
		t.Fatal(err)
	}
	eventually(t, "A knows it lost control", func() bool {
		ch := sa.changes()
		return len(ch) >= 2 && ch[len(ch)-1].Controller != "" && !ch[len(ch)-1].You
	})
	if st, _ := b.Controller(r.sid); !st.You {
		t.Error("B does not control after the forced take")
	}
	// release returns control to the holder, not to the other head
	if _, err := b.ReleaseControl(ctx5(t), r.sid); err != nil {
		t.Fatal(err)
	}
	eventually(t, "back with the holder", func() bool { return !r.c.sq.sq.ControlOf(r.sid).Remote })
}

// The CONTROL hook fires with controller, previous and reason, as the holder sees them.
func TestControlHook(t *testing.T) {
	r := newCtlRig(t)
	r.c.Do(func(in *tfe.Interp) { in.Exec("/def -hCONTROL ctlhook = /set ctlseen=%1|%2|%3") })
	a, _ := r.link("operator", "A")
	if _, err := a.Assume(ctx5(t), r.sid); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the hook", func() bool { return v(r.c, "ctlseen") == "client|me|assume" })
	if _, err := a.ReleaseControl(ctx5(t), r.sid); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the hook after the release", func() bool { return v(r.c, "ctlseen") == "me|client|release" })
	// a typed /assume at this terminal: the relay's own terminal takes control from A
	if _, err := a.Assume(ctx5(t), r.sid); err != nil {
		t.Fatal(err)
	}
	r.typed("/assume w")
	eventually(t, "the terminal's take", func() bool {
		return v(r.c, "ctlseen") == "me|client|takeover" || v(r.c, "ctlseen") == "me|client|assume"
	})
}

// /assume and /release work typed at the keyboard and are refused from anything else.
func TestAssumeAndReleaseAreTypedOnly(t *testing.T) {
	r := newCtlRig(t)
	a, sa := r.link("operator", "A")
	if _, err := a.Assume(ctx5(t), r.sid); err != nil {
		t.Fatal(err)
	}
	eventually(t, "paused", r.paused)

	// a script, a macro, a trigger and an attached client's command are not the player
	r.c.Do(func(in *tfe.Interp) {
		in.Exec("/assume w")
		in.Exec("/def sneaky = /assume w")
		in.Exec("/def -t'grab' evil = /assume w")
		in.Exec("/trigger grab")
		r.c.afterTask()
	})
	r.typed("/sneaky")
	if !r.c.sq.sq.ControlOf(r.sid).Remote {
		t.Fatal("a script or macro took control")
	}
	var out []string
	r.c.Do(func(*tfe.Interp) { _, out = (&squatHost{c: r.c}).Exec("/assume w", "phone") })
	if !r.c.sq.sq.ControlOf(r.sid).Remote {
		t.Fatalf("a peer's command took control: %q", out)
	}
	r.c.Do(func(in *tfe.Interp) { in.Input().Set("", 0) })

	// bad argument: one line of usage
	r.typed("/assume w x")
	waitScreen(t, r.c, r.scr, "usage: /assume [session|world]")
	r.typed("/assume nosuchworld")
	waitScreen(t, r.c, r.scr, "no session or world named nosuchworld")

	// typed: the terminal takes control (A is told, the pause ends: the relay's scripts are the controller)
	r.typed("/assume w")
	eventually(t, "the terminal controls", func() bool { return r.c.sq.sq.ControlOf(r.sid).Local })
	eventually(t, "A lost control", func() bool {
		ch := sa.changes()
		return len(ch) > 0 && !ch[len(ch)-1].You && ch[len(ch)-1].Notice == control.NoticeAssumed
	})
	if r.paused() {
		t.Error("the relay's scripts stay paused while the terminal controls")
	}
	r.srv.Send([]byte("ping 4\r\n"))
	r.srv.Expect([]byte("pong\r\n"))
	r.typed("/assume w")
	waitScreen(t, r.c, r.scr, "you already have control of w")
	r.typed("/release")
	eventually(t, "released", func() bool { v := r.c.sq.sq.ControlOf(r.sid); return !v.Local && !v.Remote })
	r.typed("/release w")
	waitScreen(t, r.c, r.scr, "no client holds control of w")
	// the status segment and /relay who
	if _, err := a.Assume(ctx5(t), r.sid); err != nil {
		t.Fatal(err)
	}
	eventually(t, "A controls again", func() bool { return r.c.sq.sq.ControlOf(r.sid).Remote })
	r.typed("/relay who")
	waitScreen(t, r.c, r.scr, "another client")
	r.c.Flush()
	if !strings.Contains(r.scr.Text(), "CONTROL: another client") {
		t.Errorf("the status line does not say who controls:\n%s", r.scr.Text())
	}
}

// Control records are history; a peer that agreed notices gets them, and a pushed notice when it is
// not attached; a peer that did not agree sees exactly what it always saw.
func TestControlRecordsAndNotices(t *testing.T) {
	r := newCtlRig(t)
	a, _ := r.link("operator", "A")

	key := func(name string, noNotices bool) *wire.Client {
		k, _ := auth.GenerateKey()
		if err := pairKey("wss://"+v(r.c, "squatter_addr"), k, pairCode(t, r.c, "operator"), name); err != nil {
			t.Fatal(err)
		}
		pc, err := wire.Dial(ctx5(t), "wss://"+v(r.c, "squatter_addr"), wire.ClientOptions{Key: k, DeviceName: name,
			PinnedFingerprint: v(r.c, "squatter_fingerprint"), ExpectKind: proto.KindTFSquatterd, NoNotices: noNotices})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pc.Close() })
		return pc
	}
	p, q, o := key("P", false), key("Q", false), key("O", true)
	if !p.HasNotices() || o.HasNotices() {
		t.Fatalf("notices agreed: P %v, O %v", p.HasNotices(), o.HasNotices())
	}
	tp, to := newCtlTape(p), newCtlTape(o)
	tq := newCtlTape(q) // never attached to the session
	for _, c := range []*wire.Client{p, o} {
		if err := c.Attach(ctx5(t), r.sid, nil, 0); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := a.Assume(ctx5(t), r.sid); err != nil {
		t.Fatal(err)
	}
	r.typed("/assume w") // the relay's own terminal takes control from A: "assumed" for the others
	eventually(t, "P's records", func() bool { return tp.controls() == 2 })
	eventually(t, "Q's notice", func() bool { return tq.notices("assumed") == 1 })
	r.srv.Send([]byte("after\r\n")) // a game line: the old peer's stream goes on
	eventually(t, "O's game line", func() bool { return to.has("game:after") })
	if to.controls() != 0 || to.notices("") != 0 {
		t.Errorf("a peer without notices saw control records: %d, notices %d", to.controls(), to.notices(""))
	}
	if tp.notices("") != 0 {
		t.Error("an attached peer got a pushed notice too (it has the record in its stream)")
	}

	// replay: the history holds both records for a peer that agreed, none for one that did not
	p2, o2 := key("P2", false), key("O2", true)
	t2, to2 := newCtlTape(p2), newCtlTape(o2)
	for _, c := range []*wire.Client{p2, o2} {
		if err := c.Attach(ctx5(t), r.sid, nil, 0); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, "the replay", func() bool { return t2.controls() == 2 && to2.has("game:after") })
	if to2.controls() != 0 {
		t.Error("a peer without notices got control records in its replay")
	}
	// the sign-in summary asks for them
	if recs, err := q.NoticesSince(ctx5(t), 0, 10); err != nil || len(recs) != 2 {
		t.Errorf("notices.since: %v %v", recs, err)
	}
	// the local user's terminal was told of the other client's act, in TF's % style
	waitScreen(t, r.c, r.scr, "% Another client application has taken control of this session. Type /control take to take it back.")
}

// ctlTape records what a wire peer is sent.
type ctlTape struct {
	mu    sync.Mutex
	ctl   int
	kinds map[string]int
	lines []string
	nn    int
}

func newCtlTape(pc *wire.Client) *ctlTape {
	t := &ctlTape{kinds: map[string]int{}}
	go func() {
		for {
			select {
			case ev := <-pc.Events():
				t.add(ev)
			case <-pc.Done():
				return
			}
		}
	}()
	return t
}

func (t *ctlTape) add(ev wire.Event) {
	t.mu.Lock()
	defer t.mu.Unlock()
	line := func(l proto.Line) {
		var sb strings.Builder
		for _, sp := range l.Spans {
			sb.WriteString(sp.S)
		}
		t.lines = append(t.lines, l.Kind+":"+sb.String())
	}
	switch e := ev.(type) {
	case wire.Backlog:
		for _, en := range e.Entries {
			switch {
			case en.Control != nil:
				t.ctl++
			case en.Line != nil:
				line(*en.Line)
			}
		}
	case wire.Line:
		line(e.Line)
	case wire.Control:
		t.ctl++
	case wire.Notice:
		t.nn++
		t.kinds[e.Kind]++
	}
}

func (t *ctlTape) controls() int { t.mu.Lock(); defer t.mu.Unlock(); return t.ctl }
func (t *ctlTape) has(l string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, x := range t.lines {
		if x == l {
			return true
		}
	}
	return false
}

// notices counts the pushed notices of a kind ("" counts them all).
func (t *ctlTape) notices(kind string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	if kind == "" {
		return t.nn
	}
	return t.kinds[kind]
}

// A controller that drops keeps control through the grace period and then control returns to the
// holder, which runs its scripts again.
func TestControlReturnsToTheHolderWhenTheControllerDrops(t *testing.T) {
	r := newCtlRig(t)
	r.c.Do(func(*tfe.Interp) {
		r.c.sq.sq.SetControlSettings(control.Settings{Lease: 2 * time.Second, Grace: 150 * time.Millisecond, Idle: -1}, 20*time.Millisecond)
	})
	r.c.Do(func(in *tfe.Interp) { in.Exec("/def -hCONTROL ctlhook = /set ctlseen=%1|%2|%3") })
	a, _ := r.link("operator", "A")
	if _, err := a.Assume(ctx5(t), r.sid); err != nil {
		t.Fatal(err)
	}
	eventually(t, "paused", r.paused)
	a.Close()
	eventually(t, "control back with the holder", func() bool { return !r.c.sq.sq.ControlOf(r.sid).Remote })
	eventually(t, "automation resumed", func() bool { return !r.paused() })
	eventually(t, "the hook says dropped", func() bool { return v(r.c, "ctlseen") == "me|client|dropped" })
	waitScreen(t, r.c, r.scr, "% Session control has returned to gtftest (your client stopped answering).")
	r.srv.Send([]byte("ping 5\r\n"))
	r.srv.Expect([]byte("pong\r\n"))
}

// A peer that does not offer the lock is never blocked, and the holder controls: nothing changes
// for it.
func TestControlLeavesAPlainPeerAlone(t *testing.T) {
	r := newCtlRig(t)
	a, _ := r.link("operator", "A")
	if _, err := a.Assume(ctx5(t), r.sid); err != nil {
		t.Fatal(err)
	}
	pc, _ := pairPeer(t, r.c, "operator", "plain")
	if err := pc.Send(ctx5(t), r.sid, "from plain"); err != nil {
		t.Fatal(err)
	}
	r.srv.Expect([]byte("from plain\r\n"))
}

// A client that takes control from the relay's own terminal is named to it, by the class of
// application it said it is and the name its player gave it (and only that: not the device name,
// which is a host name); the control record carries the same two fields for the others.
func TestControlNoticeNamesTheTakingClient(t *testing.T) {
	r := newCtlRig(t)
	d, _ := r.linkAs("operator", "wpmu-host-name", "WaypointMU Client", "Home Mac")
	if _, err := d.Assume(ctx5(t), r.sid); err != nil {
		t.Fatal(err)
	}
	r.typed("/assume w") // the terminal takes it, then holds control
	eventually(t, "the terminal controls", func() bool { return r.c.sq.sq.ControlOf(r.sid).Local })
	if _, err := d.TakeControl(ctx5(t), r.sid, true); err != nil {
		t.Fatal(err)
	}
	waitScreen(t, r.c, r.scr, "% WaypointMU Desktop (Home Mac) has taken control of this session.")
	if strings.Contains(r.scr.Text(), "wpmu-host-name") {
		t.Error("the device name was shown")
	}
	recs, err := d.NoticesSince(ctx5(t), 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, rec := range recs {
		if rec.Kind == "moved" && rec.ClientKind == "desktop" && rec.ClientName == "Home Mac" {
			found = true
		}
	}
	if !found {
		t.Errorf("no record names the client: %+v", recs)
	}
}
