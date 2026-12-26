// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func newLockRig(t *testing.T) (*platformRig, *fanGame, string, func(time.Duration)) {
	t.Helper()
	rig, g, tok := newFanRigMod(t, func(c *Config) { c.Control = true })
	advance := rig.clock()
	return rig, g, tok, advance
}

// lockQuery is a head's query: its own id and device, the lock frames and the notice kinds.
func lockQuery(hid, device, extra string) string {
	return "device=" + device + "&announce=1&compress=0&head=1&lock=1&notices=1&hid=" + hid + "&" + extra
}

// lockHead opens a head of the lock; the first one opens the game.
func lockHead(t *testing.T, rig *platformRig, g *fanGame, tok, hid, device, session string) (*fan, string) {
	t.Helper()
	q := lockQuery(hid, device, "")
	if session != "" {
		q += "session=" + session
	}
	c, auth := rig.dialFan(t, tok, q)
	if !strings.Contains(auth, `"lock":1`) {
		t.Fatalf("auth does not announce the lock: %s", auth)
	}
	f := startFan(c)
	if session == "" {
		<-g.up
	}
	sid := f.frame(t, "session")["id"].(string)
	return f, sid
}

func (f *fan) lock(t *testing.T, op string, extra string) {
	t.Helper()
	f.sendText(t, `{"type":"lock","op":"`+op+`"`+extra+`}`)
}

// changed waits for a lock.changed frame with the given controller.
func (f *fan) changed(t *testing.T, controller string) map[string]any {
	t.Helper()
	for {
		m := f.frame(t, "lock.changed")
		if m["controller"] == controller {
			return m
		}
	}
}

func TestLockIsOffByDefault(t *testing.T) {
	rig, g, tok := newFanRig(t)
	c, auth := rig.dialFan(t, tok, lockQuery("a", "laptop", ""))
	if strings.Contains(auth, `"lock"`) {
		t.Fatalf("a relay without relay_control announced the lock: %s", auth)
	}
	a := startFan(c)
	<-g.up
	a.frame(t, "head")
	// the old behaviour is unchanged: no lock.state, and a lock frame is an unknown frame
	a.sendText(t, `{"type":"lock","op":"query"}`)
	if code := a.closed(t); code != StatusSignIn {
		t.Fatalf("a lock frame to a relay without relay_control: %v", code)
	}
}

func TestLockFirstHeadControlsAndIsTold(t *testing.T) {
	rig, g, tok, _ := newLockRig(t)
	a, sid := lockHead(t, rig, g, tok, "a", "laptop", "")
	st := a.frame(t, "lock.state")
	if st["controller"] != "a" || st["you"] != true || st["told"] != "you" || st["leaseMs"].(float64) != 45000 {
		t.Fatalf("state: %v", st)
	}
	b, _ := lockHead(t, rig, g, tok, "b", "phone", sid)
	sb := b.frame(t, "lock.state")
	if sb["controller"] != "a" || sb["you"] == true || sb["told"] != "other" || sb["canType"] != false {
		t.Fatalf("second head's state: %v", sb)
	}
}

func TestLockRequestGrantTakeRelease(t *testing.T) {
	rig, g, tok, _ := newLockRig(t)
	a, sid := lockHead(t, rig, g, tok, "a", "laptop", "")
	b, _ := lockHead(t, rig, g, tok, "b", "phone", sid)
	a.frame(t, "lock.state")
	b.frame(t, "lock.state")

	// only the controller types
	a.send(t, "look\r\n")
	b.send(t, "dig\r\n")
	if r := b.frame(t, "refused"); r["reason"] != "not_controller" {
		t.Fatalf("%v", r)
	}
	g.expect(t, "look\r\n")

	// a request while held is told to the controller and refused to the asker
	b.lock(t, "request", "")
	if e := b.frame(t, "lock.error"); e["code"] != "held" {
		t.Fatalf("%v", e)
	}
	if r := a.frame(t, "lock.requested"); r["from"] != "b" {
		t.Fatalf("%v", r)
	}
	// the controller grants it
	a.lock(t, "grant", `,"to":"b"`)
	if m := b.changed(t, "b"); m["reason"] != "handoff" || m["you"] != true {
		t.Fatalf("%v", m)
	}
	a.changed(t, "b")
	b.send(t, "now me\r\n")
	g.expect(t, "look\r\nnow me\r\n")
	a.send(t, "ignored\r\n")
	a.frame(t, "refused")

	// a takes it back by force: same player
	a.lock(t, "take", `,"force":true`)
	if m := a.changed(t, "a"); m["reason"] != "assume" {
		t.Fatalf("%v", m)
	}
	// the controller lets go: the holder controls, and a full head may type a line, line-atomic
	a.lock(t, "release", "")
	if m := a.changed(t, ""); m["reason"] != "release" || m["controllerKind"] != "relay" {
		t.Fatalf("%v", m)
	}
	b.changed(t, "")
	b.send(t, "free line\r\n")
	g.expect(t, "look\r\nnow me\r\nfree line\r\n")
}

func TestLockNoticesFollowTheOwnersWording(t *testing.T) {
	rig, g, tok, _ := newLockRig(t)
	a, sid := lockHead(t, rig, g, tok, "a", "laptop", "")
	b, _ := lockHead(t, rig, g, tok, "b", "phone", sid)
	// a head that did not agree notices gets the change but no notice kind
	cc, _ := rig.dialFan(t, tok, "device=tablet&announce=1&compress=0&head=1&lock=1&hid=c&session="+sid)
	c := startFan(cc)
	c.frame(t, "lock.state")
	b.lock(t, "take", `,"force":true`)
	// the head that lost control is told "moved" (another client application has taken control); the actor is told nothing
	if m := a.changed(t, "b"); m["notice"] != "moved" {
		t.Fatalf("a: %v", m)
	}
	if m := b.changed(t, "b"); m["notice"] != nil {
		t.Fatalf("the actor is told nothing about its own act: %v", m)
	}
	if m := c.changed(t, "b"); m["notice"] != nil {
		t.Fatalf("a head that did not ask for notices: %v", m)
	}
}

func TestLockLeaseEndsAndKeepaliveRenews(t *testing.T) {
	rig, g, tok, advance := newLockRig(t)
	a, sid := lockHead(t, rig, g, tok, "a", "laptop", "")
	b, _ := lockHead(t, rig, g, tok, "b", "phone", sid)
	a.frame(t, "lock.state")
	advance(40 * time.Second)
	a.lock(t, "keepalive", "")
	time.Sleep(50 * time.Millisecond)
	advance(40 * time.Second)
	rig.b.sweepLocks()
	if c := rig.session(t, sid).lock.Controller(sid); c != "a" {
		t.Fatalf("a keepalive did not renew the lease: controller %q", c)
	}
	advance(50 * time.Second)
	rig.b.sweepLocks()
	m := b.changed(t, "")
	if m["reason"] != "lease_ended" || m["actor"] != "relay" || m["notice"] != "relay_returned" {
		t.Fatalf("%v", m)
	}
	// the holder controls now: nobody's telnet replies pass, a typed line does
	b.send(t, "hello\r\n")
	g.expect(t, "hello\r\n")
}

func TestLockGraceThenRebind(t *testing.T) {
	rig, g, tok, advance := newLockRig(t)
	a, sid := lockHead(t, rig, g, tok, "a", "laptop", "")
	b, _ := lockHead(t, rig, g, tok, "b", "phone", sid)
	a.frame(t, "lock.state")
	b.frame(t, "lock.state")
	a.c.Close(websocket.StatusGoingAway, "reload")
	time.Sleep(100 * time.Millisecond)
	// during the grace period the controller still controls for its device; others may type lines
	if c := rig.session(t, sid).lock.Controller(sid); c != "a" {
		t.Fatalf("controller %q during the grace period", c)
	}
	// the same device comes back as another head within the grace period: control returns silently
	a2, _ := lockHead(t, rig, g, tok, "a2", "laptop", sid)
	if st := a2.frame(t, "lock.state"); st["controller"] != "a2" || st["you"] != true {
		t.Fatalf("rebind: %v", st)
	}
	if got := b.quiet(); got != "" {
		t.Fatalf("output %q", got)
	}
	select {
	case m := <-b.ctl:
		if m["type"] == "lock.changed" {
			t.Fatalf("a rebind makes no change: %v", m)
		}
	default:
	}
	// dropped again, and nobody comes back: the grace period ends and the holder controls
	a2.c.Close(websocket.StatusGoingAway, "gone")
	time.Sleep(100 * time.Millisecond)
	advance(31 * time.Second)
	rig.b.sweepLocks()
	if m := b.changed(t, ""); m["reason"] != "detached" || m["notice"] != "relay_returned" {
		t.Fatalf("%v", m)
	}
}

func TestLockOldWindowAndPlainHeadAreKeptAlive(t *testing.T) {
	rig, g, tok, advance := newLockRig(t)
	ca, auth := rig.dialFan(t, tok, "device=laptop&announce=1")
	if !strings.Contains(auth, `"lock":1`) {
		t.Fatal(auth)
	}
	a := startFan(ca)
	<-g.up
	sid := a.frame(t, "session")["id"].(string)
	advance(10 * time.Minute) // lease and idle both long past; the old kind of window cannot say it is alive
	rig.b.sweepLocks()
	if c := rig.session(t, sid).lock.Controller(sid); c != mainHead {
		t.Fatalf("the old kind of window lost control: %q", c)
	}
	a.send(t, "hello\r\n")
	g.expect(t, "hello\r\n")
}

func TestLockObserverNeverTypesOrControls(t *testing.T) {
	rig, g, tok, _ := newLockRig(t)
	a, sid := lockHead(t, rig, g, tok, "a", "laptop", "")
	a.frame(t, "lock.state")
	oc, _ := rig.dialFan(t, tok, "device=phone&announce=1&compress=0&observe=1&lock=1&notices=1&hid=o&session="+sid)
	o := startFan(oc)
	o.frame(t, "lock.state")
	o.lock(t, "take", `,"force":true`)
	if e := o.frame(t, "lock.error"); e["code"] != "forbidden" {
		t.Fatalf("%v", e)
	}
	o.send(t, "dig\r\n")
	if r := o.frame(t, "refused"); r["reason"] != "observer" {
		t.Fatalf("%v", r)
	}
	g.expect(t, "")
}
func TestLockHistoryRecordsReplayToAHeadThatAsks(t *testing.T) {
	rig, g, tok, _ := newLockRig(t)
	a, sid := lockHead(t, rig, g, tok, "a", "laptop", "")
	b, _ := lockHead(t, rig, g, tok, "b", "phone", sid)
	b.frame(t, "lock.state")
	b.lock(t, "take", `,"force":true`)
	a.changed(t, "b")
	c, _ := lockHead(t, rig, g, tok, "c", "tablet", sid+"&history=1&x")
	h := c.frame(t, "lock.history")
	recs := h["records"].([]any)
	if len(recs) < 2 {
		t.Fatalf("records: %v", recs)
	}
	last := recs[len(recs)-1].(map[string]any)
	if last["reason"] != "assume" || last["kind"] != "moved" || last["t"] != "control" {
		t.Fatalf("%v", last)
	}
}

// The head that takes control is named to the one it displaced by the class of client it said it is
// (&kind=) and the name its player gave it (&label=), cleaned; a head that said neither, or whose
// kind is not one the notices know, adds nothing (the generic wording).
func TestLockChangedNamesTheTakingClient(t *testing.T) {
	rig, g, tok, _ := newLockRig(t)
	a, sid := lockHead(t, rig, g, tok, "a", "laptop", "")
	bc, _ := rig.dialFan(t, tok, "device=phone&announce=1&compress=0&head=1&lock=1&notices=1&hid=b&kind=web&label=Work%0A%20%20PC&session="+sid)
	b := startFan(bc)
	b.frame(t, "lock.state")
	b.lock(t, "take", `,"force":true`)
	m := a.changed(t, "b")
	if m["notice"] != "moved" || m["client_kind"] != "web" || m["client_name"] != "Work PC" {
		t.Fatalf("%v", m)
	}
	cc, _ := rig.dialFan(t, tok, "device=tablet&announce=1&compress=0&head=1&lock=1&notices=1&hid=c&kind=toaster&session="+sid)
	c := startFan(cc)
	c.frame(t, "lock.state")
	c.lock(t, "take", `,"force":true`)
	m = b.changed(t, "c")
	if m["notice"] != "moved" || m["client_kind"] != nil || m["client_name"] != nil {
		t.Fatalf("a head that did not name itself: %v", m)
	}
}
