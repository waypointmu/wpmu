// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// platformFake stands in for the data layer's admin_control_step and notify_control_change.
type platformFake struct {
	mu      sync.Mutex
	steps   []map[string]string // p_session, p_step, p_reason, auth
	notices []map[string]string
	down    atomic.Bool
	failing atomic.Bool // answers 400 with a message
	next    atomic.Int64
}

func (p *platformFake) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]string
		_ = json.Unmarshal(raw, &body)
		switch r.URL.Path {
		case "/rpc/admin_control_step":
			if p.down.Load() {
				http.Error(w, "down", 503)
				return
			}
			if p.failing.Load() {
				w.WriteHeader(400)
				w.Write([]byte(`{"code":"PT400","message":"Say why (a reason of a few words) before you view a player's game."}`))
				return
			}
			body["auth"] = r.Header.Get("Authorization")
			p.mu.Lock()
			p.steps = append(p.steps, body)
			p.mu.Unlock()
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "audit_id": p.next.Add(1) + 40, "step": body["p_step"]})
		case "/rpc/notify_control_change":
			p.mu.Lock()
			p.notices = append(p.notices, body)
			p.mu.Unlock()
			w.Write([]byte(`7`))
		}
	})
}

func (p *platformFake) stepList() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []string
	for _, s := range p.steps {
		out = append(out, s["p_step"])
	}
	return out
}

func (p *platformFake) waitStep(t *testing.T, step string) map[string]string {
	t.Helper()
	for range 300 {
		p.mu.Lock()
		for _, s := range p.steps {
			if s["p_step"] == step {
				p.mu.Unlock()
				return s
			}
		}
		p.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %q step; had %v", step, p.stepList())
	return nil
}

func (p *platformFake) waitNotice(t *testing.T, change string) {
	t.Helper()
	for range 300 {
		p.mu.Lock()
		for _, n := range p.notices {
			if n["p_change"] == change {
				p.mu.Unlock()
				return
			}
		}
		p.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %q notice", change)
}

// newAdminRig is a lock rig with the audit and notices maps declared, and an admin account.
func newAdminRig(t *testing.T) (*platformRig, *fanGame, string, *platformFake) {
	t.Helper()
	rig, g, tok, _ := newLockRig(t)
	fake := &platformFake{}
	srv := httptest.NewServer(fake.handler())
	t.Cleanup(srv.Close)
	allow := []string{strings.TrimPrefix(srv.URL, "http://")}
	for _, d := range []MapDecl{
		{Name: "audit", Kind: "rest", Method: "POST", Target: srv.URL + "/rpc/admin_control_step", Write: true, Allow: allow,
			Headers: []string{"Authorization: Bearer %{token}"},
			Body:    `{"p_session":"%{session}","p_step":"%{step}","p_reason":"%{reason}"}`},
		{Name: "notices", Kind: "rest", Method: "POST", Target: srv.URL + "/rpc/notify_control_change", Write: true, Allow: allow,
			Body: `{"p_session":"%{session}","p_change":"%{change}","p_label":"%{label}","p_note":"%{note}"}`},
	} {
		m, err := NewRoleMap(d, nil)
		if err != nil {
			t.Fatal(err)
		}
		rig.b.maps.Set(m)
	}
	rig.account("admin", `,"admin_view":true,"admin_control":true`)
	return rig, g, tok, fake
}

// dialAdmin opens an admin view; it returns the connection and the first frame, or the close code.
func (rig *platformRig) dialAdmin(t *testing.T, token, reason, query string) (*fan, websocket.StatusCode, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	opts := &websocket.DialOptions{Subprotocols: []string{"telnet"}, HTTPHeader: http.Header{"Origin": {site}}}
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(rig.relay.URL, "http")+"/telnet?host=127.0.0.1&port="+strconv.Itoa(rig.port)+"&admin=1&compress=0&"+query, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.CloseNow() })
	msg, _ := json.Marshal(map[string]string{"type": "auth", "token": token, "reason": reason})
	if err := c.Write(ctx, websocket.MessageText, msg); err != nil {
		t.Fatal(err)
	}
	_, p, err := c.Read(ctx)
	if err != nil {
		return nil, websocket.CloseStatus(err), ""
	}
	return startFan(c), 0, string(p)
}

func (f *fan) waitText(t *testing.T, typ string) map[string]any { return f.frame(t, typ) }

// sessionWithPlayer opens the player's game with heads a (controller) and returns the session id.
func adminSetup(t *testing.T) (rig *platformRig, g *fanGame, tok string, fake *platformFake, a *fan, sid string, adminTok string) {
	rig, g, tok, fake = newAdminRig(t)
	a, sid = lockHead(t, rig, g, tok, "a", "laptop", "")
	a.frame(t, "lock.state")
	adminTok = rig.token("admin", nil)
	return
}

func TestAdminViewIsAuditedFirstAndShowsTheStream(t *testing.T) {
	rig, g, _, fake, a, sid, adminTok := adminSetup(t)
	g.say(t, "The room is dark.\r\n")
	a.output(t, "The room is dark.")
	adm, code, first := rig.dialAdmin(t, adminTok, "ticket 123: abuse report", "session="+sid)
	if code != 0 || !strings.Contains(first, `"ok":true`) {
		t.Fatalf("admin refused: %v %s", code, first)
	}
	// the audit row came first, with the admin's own token, the reason and the session
	st := fake.waitStep(t, "view")
	if st["p_session"] != sid || st["p_reason"] != "ticket 123: abuse report" || !strings.HasPrefix(st["auth"], "Bearer ") || strings.Contains(st["auth"], "Bearer %") {
		t.Fatalf("step: %v", st)
	}
	info := adm.frame(t, "admin")
	if info["audit"] != "41" || info["session"] != sid {
		t.Fatalf("%v", info)
	}
	adm.output(t, "The room is dark.") // the recent text first
	g.say(t, "A bell rings.\r\n")
	adm.output(t, "A bell rings.") // then the live stream
	// the player is told: activity has moved to the relay's foreground, in the owner's wording
	if m := a.frame(t, "lock.changed"); m["reason"] != "admin_view" || m["actor"] != "admin" || m["notice"] != "foreground" {
		t.Fatalf("%v", m)
	}
	fake.waitNotice(t, "viewing")
	// the mirror writes nothing to the game
	adm.send(t, "say hi\r\n")
	if r := adm.frame(t, "refused"); r["reason"] != "view_only" {
		t.Fatalf("%v", r)
	}
	a.send(t, "look\r\n")
	g.expect(t, "look\r\n")
	// and it is not one of the player's windows: not listed, not counted
	a.sendText(t, `{"type":"heads"}`)
	if m := a.frame(t, "heads"); len(m["heads"].([]any)) != 1 {
		t.Fatalf("the player's list shows the mirror: %v", m)
	}
	if n := rig.b.Sessions()[0].Heads; n != 1 {
		t.Fatalf("heads counted %d", n)
	}
	adm.c.Close(websocket.StatusNormalClosure, "")
	fake.waitStep(t, "leave")
	fake.waitNotice(t, "left")
	if m := a.frame(t, "lock.changed"); m["reason"] != "admin_view" || m["notice"] != "background" {
		t.Fatalf("%v", m)
	}
}

func TestAdminViewFailsClosedWhenTheAuditCannotBeWritten(t *testing.T) {
	rig, g, _, fake, a, sid, adminTok := adminSetup(t)
	g.say(t, "secret room\r\n")
	a.output(t, "secret room")
	fake.down.Store(true)
	adm, code, first := rig.dialAdmin(t, adminTok, "looking", "session="+sid)
	if adm != nil || code != websocket.StatusTryAgainLater {
		t.Fatalf("the data layer is down and the view was not refused: %v %q", code, first)
	}
	// the platform refuses (no reason, no capability): refused with its message, nothing shown
	fake.down.Store(false)
	fake.failing.Store(true)
	adm, code, _ = rig.dialAdmin(t, adminTok, "looking", "session="+sid)
	if adm != nil || code != StatusNotAllowed {
		t.Fatalf("the platform refused and the view was not: %v", code)
	}
	if len(fake.stepList()) != 0 {
		t.Fatalf("steps recorded: %v", fake.stepList())
	}
	// the player was told nothing, because nothing happened
	select {
	case m := <-a.ctl:
		if m["type"] == "lock.changed" {
			t.Fatalf("a refused view moved something: %v", m)
		}
	case <-time.After(150 * time.Millisecond):
	}
}

func TestAdminViewNeedsTheOperatorsCapabilityAndAReason(t *testing.T) {
	rig, _, _, fake, _, sid, _ := adminSetup(t)
	rig.account("nobody", ``)
	_, code, _ := rig.dialAdmin(t, rig.token("nobody", nil), "curious", "session="+sid)
	if code != StatusNotAllowed {
		t.Fatalf("an account without admin_view: %v", code)
	}
	_, code, _ = rig.dialAdmin(t, rig.token("admin", nil), "", "session="+sid)
	if code != StatusNotAllowed {
		t.Fatalf("no reason: %v", code)
	}
	_, code, _ = rig.dialAdmin(t, rig.token("admin", nil), "because", "session=0000")
	if code != StatusGone {
		t.Fatalf("no such session: %v", code)
	}
	if len(fake.stepList()) != 0 {
		t.Fatalf("steps recorded: %v", fake.stepList())
	}
}

func TestAdminListShowsOwnerAddressAndNoLabelUnlessTheMapSays(t *testing.T) {
	rig, g, tok, _, _, _, _ := adminSetup(t)
	_ = g
	_ = tok
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	get := func(token string) []adminSession {
		opts := &websocket.DialOptions{Subprotocols: []string{"telnet"}, HTTPHeader: http.Header{"Origin": {site}}}
		c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(rig.relay.URL, "http")+"/telnet?admin=1&list=1", opts)
		if err != nil {
			t.Fatal(err)
		}
		defer c.CloseNow()
		c.Write(ctx, websocket.MessageText, []byte(`{"type":"auth","token":"`+token+`"}`))
		c.Read(ctx)
		_, p, err := c.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var out struct{ Sessions []adminSession }
		if err := json.Unmarshal(p, &out); err != nil {
			t.Fatal(err)
		}
		return out.Sessions
	}
	got := get(rig.token("admin", nil))
	if len(got) != 1 || got[0].Owner != "alice" || got[0].Port != rig.port || got[0].Label != "" {
		t.Fatalf("%+v", got)
	}
	rig.b.mu.Lock()
	for _, s := range rig.b.sessions {
		s.tag = "My Secret World"
	}
	rig.b.mu.Unlock()
	if got = get(rig.token("admin", nil)); got[0].Label != "" {
		t.Fatalf("a label without the map saying so: %+v", got)
	}
	rig.account("admin", `,"admin_view":true,"admin_control":true,"admin_labels":true`)
	if got = get(rig.token("admin", nil)); got[0].Label != "My Secret World" {
		t.Fatalf("%+v", got)
	}
}

func TestAdminControlIsAuditedNoticedAndTheGameSeesTheAdminsInput(t *testing.T) {
	rig, g, _, fake, a, sid, adminTok := adminSetup(t)
	adm, code, _ := rig.dialAdmin(t, adminTok, "report 9", "session="+sid)
	if code != 0 {
		t.Fatal(code)
	}
	adm.frame(t, "lock.state")
	a.changed(t, "a") // the view notice goes by
	adm.lock(t, "take", `,"reason":"to stop the spam"`)
	st := fake.waitStep(t, "control")
	if st["p_reason"] != "to stop the spam" {
		t.Fatalf("%v", st)
	}
	m := a.frame(t, "lock.changed")
	for m["reason"] != "admin_control" {
		m = a.frame(t, "lock.changed")
	}
	if m["actor"] != "admin" || m["notice"] != "assumed" || m["controllerKind"] != "admin" || m["you"] != false {
		t.Fatalf("%v", m)
	}
	fake.waitNotice(t, "control_started")
	// the admin's bytes reach the game; the player's do not
	adm.send(t, "@boot spammer\r\n")
	g.expect(t, "@boot spammer\r\n")
	a.send(t, "hello\r\n")
	a.frame(t, "refused")
	g.expect(t, "@boot spammer\r\n")
	// the player may take it back; the admin's hold ends as a release
	a.lock(t, "take", `,"force":true`)
	if m := a.changed(t, "a"); m["reason"] != "assume" {
		t.Fatalf("%v", m)
	}
	fake.waitStep(t, "release")
	fake.waitNotice(t, "control_ended")
	adm.changed(t, "a")
	adm.send(t, "more\r\n")
	adm.frame(t, "refused")
	a.send(t, "back\r\n")
	g.expect(t, "@boot spammer\r\nback\r\n")
}

func TestAdminControlRefusals(t *testing.T) {
	rig, g, _, fake, a, sid, adminTok := adminSetup(t)
	adm, _, _ := rig.dialAdmin(t, adminTok, "report 9", "session="+sid)
	adm.frame(t, "lock.state")
	// the world's flag
	rig.worlds.Store(`[{"id":"w1","host":"127.0.0.1","port":` + strconv.Itoa(rig.port) + `,"admin_control_allowed":false}]`)
	adm.lock(t, "take", `,"reason":"to stop the spam"`)
	if e := adm.frame(t, "lock.error"); e["code"] != "not_allowed" {
		t.Fatalf("%v", e)
	}
	rig.worlds.Store(`[]`)
	// a reason is needed
	adm.lock(t, "take", `,"reason":""`)
	if e := adm.frame(t, "lock.error"); e["code"] != "not_allowed" {
		t.Fatalf("%v", e)
	}
	// the data layer is down: control is refused, and nothing moved
	fake.down.Store(true)
	adm.lock(t, "take", `,"reason":"to stop the spam"`)
	if e := adm.frame(t, "lock.error"); e["code"] != "not_allowed" {
		t.Fatalf("%v", e)
	}
	fake.down.Store(false)
	// an admin without admin_control
	rig.account("admin", `,"admin_view":true`)
	adm.lock(t, "take", `,"reason":"to stop the spam"`)
	if e := adm.frame(t, "lock.error"); e["code"] != "forbidden" {
		t.Fatalf("%v", e)
	}
	for _, s := range fake.stepList() {
		if s == "control" {
			t.Fatalf("a control step was audited though every attempt was refused: %v", fake.stepList())
		}
	}
	a.send(t, "still me\r\n")
	g.expect(t, "still me\r\n")
	if c := rig.session(t, sid).lock.Controller(sid); c != "a" {
		t.Fatalf("controller %q", c)
	}
}

func TestAdminDroppingWhileInControlReturnsItAtOnce(t *testing.T) {
	rig, g, _, fake, a, sid, adminTok := adminSetup(t)
	adm, _, _ := rig.dialAdmin(t, adminTok, "report 9", "session="+sid)
	adm.frame(t, "lock.state")
	adm.lock(t, "take", `,"reason":"to stop the spam"`)
	fake.waitStep(t, "control")
	a.changed(t, adm.frame(t, "lock.state")["controller"].(string))
	adm.c.CloseNow()
	m := a.changed(t, "")
	if m["reason"] != "detached" || m["notice"] != "relay_returned" {
		t.Fatalf("%v", m)
	}
	fake.waitStep(t, "release")
	fake.waitStep(t, "leave")
	fake.waitNotice(t, "control_ended")
	a.send(t, "me again\r\n")
	g.expect(t, "me again\r\n")
}

func TestAdminViewIsRefusedWhereTheRelayHasNoAuditMap(t *testing.T) {
	rig, g, tok := newFanRigMod(t, func(c *Config) { c.Control = true })
	rig.account("admin", `,"admin_view":true`)
	a, sid := lockHead(t, rig, g, tok, "a", "laptop", "")
	_ = a
	_, code, _ := rig.dialAdmin(t, rig.token("admin", nil), "because", "session="+sid)
	if code != StatusNotAllowed {
		t.Fatalf("%v", code)
	}
}

func TestAdminMirrorDoesNotHoldTheSessionOrCount(t *testing.T) {
	rig, _, _, _, a, sid, adminTok := adminSetup(t)
	adm, code, _ := rig.dialAdmin(t, adminTok, "report 9", "session="+sid)
	if code != 0 {
		t.Fatal(code)
	}
	adm.frame(t, "admin")
	a.c.Close(websocket.StatusGoingAway, "reload")
	for range 100 {
		if !rig.b.Sessions()[0].Attached {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if rig.b.Sessions()[0].Attached {
		t.Fatal("an admin's mirror kept the session attached")
	}
	if info := rig.b.Heads(sid); len(info) != 1 || !info[0].Admin {
		t.Fatalf("%+v", info)
	}
	// a's connection is released when its handler returns, which is after the session shows detached: wait for that, so a
	// count that never reaches 0 can only be the admin's view being counted (the thing this test is for)
	for range 200 {
		if rig.b.count() == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := rig.b.count(); n != 0 {
		t.Fatalf("the relay counts %d connections: the admin's view is nobody's connection", n)
	}
}
