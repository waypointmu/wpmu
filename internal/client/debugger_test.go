// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	gtf "github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/waypointmu/debug"
	"github.com/waypointmu/waypointmu/devtools"
	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/waypointmu/front/gui"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/tfe"
)

// The TF trace and TF logpoints, through /devtools, print in the game window.
func TestDevtoolsTFTraceAndLogpoint(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *tfe.Interp) {
		in.Exec("/def heal = /let n=%1%; /echo healing %n%; /return n")
		in.Exec("/devtools trace on tf.macro")
		in.Exec("/heal 7")
		in.Exec("/devtools trace off")
		in.Exec("/devtools log tf:macro/heal:2 n is %n")
		in.Exec("/devtools break -c return")
		in.Engine().Exec("/heal 9", gtf.Source{}) // a run that cannot be held
	})
	waitScreen(t, c, scr, "trace > heal 7")
	waitScreen(t, c, scr, "trace < heal")
	waitScreen(t, c, scr, "[logpoint] tf tf:macro/heal statement 2 (heal): n is 9")
	waitScreen(t, c, scr, "[would pause] tf tf:macro/heal statement 3")
	c.Do(func(in *tfe.Interp) { in.Exec("/devtools breaks") })
	waitScreen(t, c, scr, "bp2 TF command /return")
	// a run the queue started is held at the breakpoint until it is continued
	c.Do(func(in *tfe.Interp) { in.Exec("/heal 11") })
	waitScreen(t, c, scr, "paused (breakpoint)")
	held := func() (p bool) {
		c.Do(func(in *tfe.Interp) { p = in.Engine().Debugger().Paused() })
		return
	}
	if !held() {
		t.Fatal("the run is not held")
	}
	for i := 0; held() && i < 5; i++ { // "-c return" also stops in the library's /echo
		c.Do(func(*tfe.Interp) { c.onKeys("/devtools cont\r") }) // typed, as the player does
	}
	if held() {
		t.Fatal("/devtools cont, typed while held, did not let the run go on")
	}
}

// A Lua breakpoint pauses the run (suspended); /devtools next steps and cont goes on.
func TestDevtoolsLuaPauseAndStop(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *tfe.Interp) {
		in.Exec("/lua dbgf = function() local a = 1\n a = a + 1\n wpmu.tf('/echo step ' .. a)\n return a end")
		in.Exec("/devtools break -f dbgf")
		in.Exec("/lua dbgf()")
	})
	waitScreen(t, c, scr, "paused (breakpoint)")
	c.Do(func(in *tfe.Interp) { in.Exec("/devtools contexts") })
	waitScreen(t, c, scr, "user")
	// the Sources panel shows the paused frame with its source and the paused line
	var text string
	c.Do(func(*tfe.Interp) {
		v := &dtView{}
		var b strings.Builder
		for _, r := range c.sourcesRows(v) {
			b.WriteString(r.text + "\n")
		}
		text = b.String()
	})
	for _, want := range []string{"user", "paused", "Paused: user (breakpoint)", "lua function dbgf", "Source lua:console", "▶"} {
		if !strings.Contains(text, want) {
			t.Errorf("Sources lacks %q:\n%s", want, text)
		}
	}
	c.Do(func(in *tfe.Interp) { in.Exec("/devtools stop") })
	waitScreen(t, c, scr, "stopped 1 script run")
	if strings.Contains(scr.Text(), "step 2") {
		t.Fatal("a stopped run went on")
	}
}

// Ctrl-\ stops a script that holds the loop.
func TestCtrlBackslashStopsBusyScript(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *tfe.Interp) {
		in.Exec("/set script_deadline=60000")
		in.Exec("/set lua_max_instructions=0")
	})
	go c.Post(func(in *tfe.Interp) { in.Exec("/lua while true do end") })
	deadline := time.Now().Add(10 * time.Second)
	for !c.stopKey([]byte{0x1c}) {
		if time.Now().After(deadline) {
			t.Fatal("never saw the script running")
		}
		time.Sleep(10 * time.Millisecond)
	}
	waitScreen(t, c, scr, "Ctrl-\\: stopped")
	waitScreen(t, c, scr, "stopped by the user")
}

type dbgLinkRec struct {
	mu  sync.Mutex
	got []debug.Message
}

func (r *dbgLinkRec) on(m debug.Message) { r.mu.Lock(); r.got = append(r.got, m); r.mu.Unlock() }
func (r *dbgLinkRec) answer(id int64) (debug.Message, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range r.got {
		if m.ID == id {
			return m, true
		}
	}
	return debug.Message{}, false
}

func dbgLink(t *testing.T, c *Client, role string, rec *dbgLinkRec) *remote.Link {
	t.Helper()
	key, _ := auth.GenerateKey()
	caps := display.GUICaps(120, 40, false)
	var link *remote.Link
	gh := gui.NewHead(gui.Options{ID: head.ID("dbg-" + role), Emit: gui.EmitFunc(func(string, any) {}), Input: func(in head.Input) { link.Input(in) }})
	if err := pairKey("wss://"+v(c, "squatter_addr"), key, pairCode(t, c, role), "dbg"); err != nil {
		t.Fatal(err)
	}
	link = remote.NewLink(remote.LinkConfig{URL: "wss://" + v(c, "squatter_addr"), Key: key, DeviceName: "dbg-" + role, Fingerprint: v(c, "squatter_fingerprint"), Sink: gh, Display: &caps, OnDevtools: rec.on})
	t.Cleanup(link.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := link.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	return link
}

func remoteCall(t *testing.T, l *remote.Link, rec *dbgLinkRec, id int64, method string, params any) debug.Message {
	t.Helper()
	raw, _ := json.Marshal(params)
	if !l.Devtools(debug.Message{ID: id, Method: method, Params: raw}) {
		t.Fatal("devtools not agreed")
	}
	var ans debug.Message
	eventually(t, method+" answered", func() bool {
		var ok bool
		ans, ok = rec.answer(id)
		return ok
	})
	return ans
}

// Remote debugging is offered only while the host's policy allows it, and only to the heads it
// names; a script cannot set the policy; evaluation from a remote DevTools runs on this host.
func TestDevtoolsRemotePermissions(t *testing.T) {
	c, _, _ := relayClient(t)
	off := dbgLink(t, c, "admin", &dbgLinkRec{})
	if slices.Contains(off.Info().Features, remote.FeatDevtools) {
		t.Fatal("devtools offered with the policy off")
	}
	// a script cannot open it
	c.Do(func(in *tfe.Interp) { in.Exec("/set devtools_remote=admin") })
	if l := dbgLink(t, c, "admin", &dbgLinkRec{}); slices.Contains(l.Info().Features, remote.FeatDevtools) {
		t.Fatal("a script variable offered devtools")
	}
	c.cfg.DevtoolsRemote = debug.PolicyAdmin // as --devtools-remote=admin starts it

	rec := &dbgLinkRec{}
	adm := dbgLink(t, c, "admin", rec)
	ans := remoteCall(t, adm, rec, 1, "Runtime.evaluate", map[string]string{"lang": "tf", "code": "=6*7"})
	var res devtools.Result
	_ = json.Unmarshal(ans.Result, &res)
	if ans.Error != nil || len(res.Values) != 1 || res.Values[0].Text != "42" {
		t.Fatalf("remote eval: %+v %s", ans.Error, ans.Result)
	}
	ans = remoteCall(t, adm, rec, 2, "Context.list", nil)
	if !strings.Contains(string(ans.Result), `"id":"tf"`) {
		t.Fatalf("contexts %s", ans.Result)
	}

	orec := &dbgLinkRec{}
	op := dbgLink(t, c, "operator", orec)
	ans = remoteCall(t, op, orec, 1, "Context.list", nil)
	if ans.Error == nil || ans.Error.Code != debug.ErrForbidden {
		t.Fatalf("operator under admin: %+v", ans)
	}
}

// Scripts have no way to the debugger: no debug.sethook, no protocol API (game packages run in a
// sandbox that never opens the debug library at all, waypointmu lang/lua sandbox.go).
func TestScriptsCannotReachTheDebugger(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *tfe.Interp) {
		in.Exec("/lua dbgok = (debug == nil or debug.sethook == nil) and wpmu.debug == nil and wpmu.devtools == nil")
		in.Exec("/devtools eval lua \"dbg-sandbox=\" .. tostring(dbgok)")
	})
	waitScreen(t, c, scr, "dbg-sandbox=true")
}
