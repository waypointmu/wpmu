// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/debug"
	"github.com/waypointmu/waypointmu/devtools"
	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/waypointmu/front/gui"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

// TestRemoteDevtoolsLive is remote DevTools end to end against the local Evennia test game
// (GTF_LIVE=127.0.0.1:4101; GTF_LIVE_LOGIN, default "bob test"): a headless wpmu host holds the
// world; an attached client engine's link (what the WaypointMU Client uses) opens the debugger over
// ext.head and gets the host world's Network frames and Events, evaluates on the host, lists the
// host's contexts, traces a TF macro running there and sets a logpoint in it.
func TestRemoteDevtoolsLive(t *testing.T) {
	addr := os.Getenv("GTF_LIVE")
	if addr == "" {
		t.Skip("set GTF_LIVE=host:port (the local testgame) to run")
	}
	login := os.Getenv("GTF_LIVE_LOGIN")
	if login == "" {
		login = "bob test"
	}
	host, port, _ := strings.Cut(addr, ":")
	home := t.TempDir()
	t.Setenv("WPMU_HOME", home)
	eng, err := New(Config{Term: vt.New(160, 60), Headless: true, HomeDir: home, NoRC: true, Quiet: true, NoUpdateCheck: true, DevtoolsRemote: debug.PolicyAdmin})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	eng.Do(func(in *tfe.Interp) {
		in.Exec("/set squatter_port=0")
		in.Exec("/set squatter_bind=127.0.0.1")
		in.Exec("/set squatter_dir=" + home + "/sq")
		in.Exec("/set squatter_name=debug-live")
		in.Exec("/set squatter=on")
		eng.squatCheck()
		in.Exec("/addworld -Ttiny live " + host + " " + port)
		in.Exec("/connect live")
	})
	waitFor(t, "squatter listening", 10*time.Second, func() bool { return v(eng, "squatter_state") == "listening" })

	rec := &dbgLinkRec{}
	key, _ := auth.GenerateKey()
	caps := display.GUICaps(140, 45, false)
	var link *remote.Link
	gh := gui.NewHead(gui.Options{ID: "client-engine", Emit: gui.EmitFunc(func(string, any) {}), Input: func(in head.Input) { link.Input(in) }})
	if err := pairKey("wss://"+v(eng, "squatter_addr"), key, pairCode(t, eng, "admin"), "dbg"); err != nil {
		t.Fatal(err)
	}
	link = remote.NewLink(remote.LinkConfig{URL: "wss://" + v(eng, "squatter_addr"), Key: key, DeviceName: "client-engine", Fingerprint: v(eng, "squatter_fingerprint"), Sink: gh, Display: &caps, OnDevtools: rec.on})
	t.Cleanup(link.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := link.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	ans := remoteCall(t, link, rec, 1, "Stream.subscribe", map[string]string{"session": "live"})
	if ans.Error != nil {
		t.Fatal(ans.Error)
	}
	eng.Do(func(in *tfe.Interp) { in.Exec("/send -wlive connect " + login) })
	eng.Do(func(in *tfe.Interp) { in.Exec("/send -wlive look") })

	// the host world's Network frames reach the attached engine, and outgoing passwords are not in them
	waitFor(t, "a network frame of the host's world", 20*time.Second, func() bool {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		for _, m := range rec.got {
			if m.Method != "Stream.msg" {
				continue
			}
			var dm devtools.Msg
			if json.Unmarshal(m.Params, &dm) == nil && dm.Net != nil && dm.Net.Session == "live" && dm.Net.Dir == "in" {
				return true
			}
		}
		return false
	})
	rec.mu.Lock()
	for _, m := range rec.got {
		if strings.Contains(string(m.Params), "connect bob test") || strings.Contains(string(m.Params), "Y29ubmVjdCBib2IgdGVzd") {
			t.Error("the login password reached the remote DevTools")
		}
	}
	rec.mu.Unlock()

	// evaluation runs on the host
	ans = remoteCall(t, link, rec, 2, "Runtime.evaluate", map[string]string{"lang": "tf", "session": "live", "code": "=is_connected(\"live\")"})
	var res devtools.Result
	_ = json.Unmarshal(ans.Result, &res)
	if ans.Error != nil || len(res.Values) != 1 || res.Values[0].Text != "1" {
		t.Fatalf("eval on the host: %+v %s", ans.Error, ans.Result)
	}
	ans = remoteCall(t, link, rec, 3, "Context.list", nil)
	if !strings.Contains(string(ans.Result), `"id":"tf"`) {
		t.Fatalf("contexts %s", ans.Result)
	}

	// trace and a logpoint in a TF macro running on the host
	remoteCall(t, link, rec, 4, "Runtime.evaluate", map[string]string{"lang": "tf", "session": "live", "code": "/def dbglive = /let x=%1%; /send -wlive say traced %x"})
	remoteCall(t, link, rec, 5, "Trace.start", map[string]any{"kinds": []string{"tf.macro"}})
	if a := remoteCall(t, link, rec, 6, "Debugger.setBreakpoint", map[string]any{"location": map[string]any{"script": "tf:macro/dbglive", "row": 1}, "logMessage": "x=%x"}); a.Error != nil {
		t.Fatal(a.Error)
	}
	remoteCall(t, link, rec, 7, "Runtime.evaluate", map[string]string{"lang": "tf", "session": "live", "code": "/dbglive 42"})
	waitFor(t, "the trace event and the logpoint", 10*time.Second, func() bool {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		tr, lp := false, false
		for _, m := range rec.got {
			tr = tr || (m.Method == "Trace.event" && strings.Contains(string(m.Params), `"name":"dbglive"`))
			lp = lp || (m.Method == "Debugger.logpoint" && strings.Contains(string(m.Params), `"text":"x=42"`))
		}
		return tr && lp
	})
	remoteCall(t, link, rec, 8, "Trace.stop", nil)
	if a := remoteCall(t, link, rec, 9, "Debugger.stopScript", map[string]string{"ctx": "world:live"}); a.Error != nil {
		t.Fatal(a.Error)
	}
	_ = debug.Version
}
