// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/display"
	"github.com/itsnotyoutoday/waypointmu/front/gui"
	"github.com/itsnotyoutoday/waypointmu/front/remote"
	"github.com/itsnotyoutoday/waypointmu/head"
	"github.com/itsnotyoutoday/waypointmu/swp/auth"
	wui "github.com/itsnotyoutoday/waypointmu/ui"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

// guiProbe is the WaypointMU Client's own head (front/gui) fed by a remote.Link: what a window
// attached to `wpmu --headless` draws.
type guiProbe struct {
	gh   *gui.Head
	link *remote.Link
	mu   sync.Mutex
	text []string
}

func newGUIProbe(t *testing.T, eng *Client, role, name string) *guiProbe {
	t.Helper()
	p := &guiProbe{}
	p.gh = gui.NewHead(gui.Options{ID: head.ID(name), Emit: gui.EmitFunc(func(ev string, data any) {
		if ls, ok := data.(gui.Lines); ok {
			p.mu.Lock()
			for _, l := range ls {
				p.text = append(p.text, l.Text())
			}
			p.mu.Unlock()
		}
	}), Input: func(in head.Input) { p.link.Input(in) }, OnResync: func(string) { p.link.ModelGet() }})
	key, _ := auth.GenerateKey()
	caps := display.GUICaps(140, 45, false)
	p.link = remote.NewLink(remote.LinkConfig{URL: "wss://" + v(eng, "squatter_addr"), Key: key, PairCode: pairCode(t, eng, role),
		DeviceName: name, Fingerprint: v(eng, "squatter_fingerprint"), Sink: p.gh, Display: &caps})
	t.Cleanup(p.link.Close)
	return p
}

func (p *guiProbe) has(s string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return strings.Contains(strings.Join(p.text, "\n"), s)
}

// cmcpTree reports whether the head holds the cmcp-0.2 screen's widget tree.
func (p *guiProbe) cmcpTree() bool {
	s, _ := p.gh.Model()
	for _, tr := range s.Trees {
		if hasCmcpWidget(tr.Root) {
			return true
		}
	}
	return false
}

// hasCmcpWidget reports whether a tree holds CMCP 0.2's widget vocabulary (cmcp.*).
func hasCmcpWidget(n *wui.Node) bool {
	if n == nil {
		return false
	}
	if strings.HasPrefix(n.Widget, "cmcp.") {
		return true
	}
	for _, c := range n.Children {
		if hasCmcpWidget(c) {
			return true
		}
	}
	return false
}

func widgetsOf(n *wui.Node, out *[]string) {
	if n == nil {
		return
	}
	*out = append(*out, n.Widget)
	for _, c := range n.Children {
		widgetsOf(c, out)
	}
}

func waitFor(t *testing.T, what string, d time.Duration, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !f() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestHeadlessAttachLive is the end-to-end check of remote attach against the local Evennia test
// game (GTF_LIVE=127.0.0.1:4101; GTF_LIVE_LOGIN, default "alice test"): a headless wpmu holds the
// session; a GUI head attaches, sees the session's text and its CMCP screen, sends input and
// detaches; the session keeps running; a second head attaches and is made whole from the ring and
// the model snapshot; the first resumes and gets what it missed.
func TestHeadlessAttachLive(t *testing.T) {
	addr := os.Getenv("GTF_LIVE")
	if addr == "" {
		t.Skip("set GTF_LIVE=host:port (the local testgame) to run")
	}
	login := os.Getenv("GTF_LIVE_LOGIN")
	if login == "" {
		login = "alice test"
	}
	host, port, _ := strings.Cut(addr, ":")
	libs, _ := filepath.Abs(filepath.Join("..", "..", "testdata", "libs")) // cmcp-0.2: libraries are never in the binary
	t.Setenv("WPMU_SCRIPTLIBS", libs)
	home := t.TempDir()
	escr := vt.New(160, 60)
	eng, err := New(Config{Term: escr, Headless: true, HomeDir: home, NoRC: true,
		Quiet: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	eng.Do(func(in *gtfparser.Interp) {
		in.Exec("/set squatter_port=0")
		in.Exec("/set squatter_bind=127.0.0.1")
		in.Exec("/set squatter_dir=" + home + "/sq")
		in.Exec("/set squatter_name=headless-live")
		in.Exec("/set squatter=on")
		eng.squatCheck()
		if raceEnabled {
			// -race slows QuickJS several times over (as in TestCmcpParity): this engine only gets
			// four times the script limits, the defaults stay
			in.Exec("/set script_deadline=4000")
			in.Exec("/set script_soft_deadline=400")
			in.Exec("/set script_load_deadline=20000")
		}
		in.Exec("/set cmcp_dev_loopback_http=on")
		in.Exec("/addworld -Ttiny live " + host + " " + port)
		in.Exec("/connect live")
	})
	waitFor(t, "squatter listening", 10*time.Second, func() bool { return v(eng, "squatter_state") == "listening" })
	time.Sleep(1500 * time.Millisecond)
	eng.Do(func(in *gtfparser.Interp) { in.Exec("/send -wlive connect " + login) })

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	a := newGUIProbe(t, eng, "operator", "gui-a")
	if err := a.link.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the session on head A", 10*time.Second, func() bool { return len(a.link.Info().Sessions) == 1 })
	sid := a.link.Info().Sessions[0].ID
	waitFor(t, "the game's text on head A", 20*time.Second, func() bool { return a.has("Concourse") || a.has("CONCOURSE") || a.has("alice") })
	a.gh.SendLine(sid, "man helm") // a console: the game shows its CMCP screen
	t.Cleanup(func() { eng.Do(func(in *gtfparser.Interp) { in.Exec("/send -wlive unman") }) })
	if !waitOK(30*time.Second, a.cmcpTree) {
		var info []string
		eng.Do(func(in *gtfparser.Interp) {
			if eng.js != nil {
				for _, tr := range eng.js.trees.Snapshot("").Trees {
					var ws []string
					widgetsOf(tr.Root, &ws)
					info = append(info, string(tr.Owner)+" "+tr.ID+" "+tr.Surface.Kind+" "+strings.Join(ws, ","))
				}
			}
			info = append(info, "cmcp_client="+in.Var("cmcp_client"), "headless="+boolStr(eng.cfg.Headless))
			if s := eng.sessions["live"]; s != nil {
				info = append(info, "cmcpJS="+boolStr(s.cmcpJS), "active="+boolStr(eng.cmcpActive("live")))
			}
			if eng.js != nil {
				for w := range eng.js.cmcp {
					info = append(info, "realm:"+w)
				}
			}
		})
		s, _ := a.gh.Model()
		eng.Do(func(in *gtfparser.Interp) { in.Exec("/cmcp status") })
		eng.Flush()
		t.Logf("engine screen:\n%s", escr.Text())
		t.Fatalf("no CMCP screen on head A: engine trees %v; head has %d trees", info, len(s.Trees))
	}
	_, layouts := a.gh.Model()
	t.Logf("head A: %d layout(s), link %+v", len(layouts), a.link.Info())

	// input from the head reaches the game
	a.gh.SendLine(sid, "say hello from head A")
	waitFor(t, "head A's say echoed by the game", 15*time.Second, func() bool { return a.has("hello from head A") })

	// detach: the session keeps running in the headless engine
	if n := a.link.Suspend(ctx); n != 1 {
		t.Fatalf("suspend detached %d", n)
	}
	eng.Do(func(in *gtfparser.Interp) { in.Exec("/send -wlive say while head A was away") })
	waitFor(t, "the engine's session still running", 15*time.Second, func() bool {
		ok := false
		eng.Do(func(*gtfparser.Interp) { s := eng.sessions["live"]; ok = s != nil && s.open() })
		return ok
	})
	time.Sleep(2 * time.Second)
	if a.has("while head A was away") {
		t.Fatal("a suspended head got live text")
	}

	// a second head attaches and resyncs: the ring's backlog and the model snapshot
	b := newGUIProbe(t, eng, "operator", "gui-b")
	if err := b.link.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "head B's backlog", 20*time.Second, func() bool { return b.has("hello from head A") && b.has("while head A was away") })
	if !waitOK(20*time.Second, b.cmcpTree) {
		var info []string
		eng.Do(func(*gtfparser.Interp) {
			for _, tr := range eng.js.trees.Snapshot("").Trees {
				var ws []string
				widgetsOf(tr.Root, &ws)
				info = append(info, string(tr.Owner)+" "+tr.ID+" "+strings.Join(ws, ","))
			}
		})
		s, _ := b.gh.Model()
		var hb []string
		for _, tr := range s.Trees {
			hb = append(hb, tr.ID)
		}
		sa, _ := a.gh.Model()
		eng.Flush()
		t.Logf("engine screen:\n%s", escr.Text())
		t.Fatalf("no CMCP screen on head B: engine trees %v; head B trees %v; head A has %d", info, hb, len(sa.Trees))
	}

	// head A resumes and gets exactly what it missed
	if err := a.link.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "head A's replay", 20*time.Second, func() bool { return a.has("while head A was away") })
	a.mu.Lock()
	n := strings.Count(strings.Join(a.text, "\n"), "hello from head A")
	a.mu.Unlock()
	if n == 0 || n > 2 { // the echo and the game's say line, never repeated by the replay
		t.Fatalf("head A shows its say %d times", n)
	}
	b.link.Close()
	a.link.Close()
	eng.Do(func(*gtfparser.Interp) {
		if s := eng.sessions["live"]; s == nil || !s.open() {
			t.Error("the session ended when the heads left")
		}
	})
}

func waitOK(d time.Duration, f func() bool) bool {
	deadline := time.Now().Add(d)
	for !f() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
	return true
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
