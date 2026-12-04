// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/itsnotyoutoday/cmcp/sdks/go/session"
	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/head"
	"github.com/itsnotyoutoday/waypointmu/ui/wm"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

// TestHostDisplaysLive is the end-to-end check of a host and its displays against the local
// Evennia test game (GTF_LIVE=127.0.0.1:4101; GTF_LIVE_LOGIN, default "carol test"): a headless
// wpmu holds the game connection, telling the game its ceiling (truecolor) and, in CMCP, the
// display class it expects; a GUI head (the WaypointMU Client's path) and an interactive wpmu
// (/attach) attach and the host re-Hellos with each, the game answering every time and CMCP
// staying ready; each display arranges a panel its own way and the host keeps each layout apart.
func TestHostDisplaysLive(t *testing.T) {
	addr := os.Getenv("GTF_LIVE")
	if addr == "" {
		t.Skip("set GTF_LIVE=host:port (the local testgame) to run")
	}
	login := os.Getenv("GTF_LIVE_LOGIN")
	if login == "" {
		login = "carol test"
	}
	host, port, _ := strings.Cut(addr, ":")
	libs, _ := filepath.Abs(filepath.Join("..", "..", "testdata", "libs"))
	t.Setenv("WPMU_SCRIPTLIBS", libs)
	home := t.TempDir()
	eng, err := New(Config{Term: vt.New(160, 60), Headless: true, HomeDir: home, NoRC: true, Quiet: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	eng.Do(func(in *gtfparser.Interp) {
		in.Exec("/set squatter_port=0")
		in.Exec("/set squatter_bind=127.0.0.1")
		in.Exec("/set squatter_dir=" + home + "/sq")
		in.Exec("/set squatter_name=host-live")
		in.Exec("/set squatter=on")
		eng.squatCheck()
		if raceEnabled {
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

	type coreState struct {
		state         sdk.State
		kind, render  string
		peers         int
		kinds         []string
		trueColor, ok bool
	}
	snap := func() coreState {
		var cs coreState
		eng.Do(func(*gtfparser.Interp) {
			s := eng.sessions["live"]
			if s == nil || s.cm == nil {
				return
			}
			cs.ok = true
			cs.state = s.cm.UI().State
			cfg := s.cm.Config()
			cs.kind, cs.peers = cfg.Kind, len(cfg.Peers)
			if cfg.Render != nil {
				cs.render = cfg.Render.Kind
			}
			for _, p := range cfg.Peers {
				cs.kinds = append(cs.kinds, p.Kind)
			}
			if s.conn != nil {
				cs.trueColor = s.conn.Env().Snapshot().TrueColor
			}
		})
		return cs
	}
	waitFor(t, "CMCP ready with no display", 30*time.Second, func() bool { return snap().state == sdk.StateReady })
	if cs := snap(); cs.kind != "squatter" || cs.render != "gpu" || cs.peers != 0 || !cs.trueColor {
		t.Fatalf("no display: %+v", cs)
	}

	// the WaypointMU Client's path: a GUI head over the link
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	a := newGUIProbe(t, eng, "operator", "gui-a")
	if err := a.link.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the GUI in the Hello", 15*time.Second, func() bool { cs := snap(); return cs.peers == 1 && cs.render == "gpu" })
	time.Sleep(time.Second) // the game's Welcome to the re-Hello
	if cs := snap(); cs.state != sdk.StateReady {
		t.Fatalf("CMCP after the GUI's re-Hello: %+v", cs)
	}

	// an interactive wpmu attaches (/attach): a terminal display
	hc, hscr, _ := newTestClient(t)
	saddr := v(eng, "squatter_addr")
	dir := filepath.Join(wpmuHome(hc.cfg.HomeDir), "attach")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "known_engines"), []byte(saddr+" "+v(eng, "squatter_fingerprint")+"\n"), 0o600)
	code := pairCode(t, eng, "operator")
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/attach " + saddr + " " + code) })
	waitFor(t, "the attached world on the terminal", 15*time.Second, func() bool {
		ok := false
		hc.Do(func(*gtfparser.Interp) { ok = hc.sessions["live@127.0.0.1"] != nil })
		return ok
	})
	_ = hscr
	waitFor(t, "the terminal in the Hello", 15*time.Second, func() bool {
		cs := snap()
		return cs.peers == 2 && strings.Contains(strings.Join(cs.kinds, ","), "tty") && cs.render == "gpu"
	})
	time.Sleep(time.Second)
	if cs := snap(); cs.state != sdk.StateReady {
		t.Fatalf("CMCP after the terminal's re-Hello: %+v", cs)
	}

	// each display arranges a panel of the world its own way
	var gid, tid head.ID
	eng.Do(func(*gtfparser.Interp) {
		st, err := eng.jsStageGet()
		if err != nil {
			t.Error(err)
			return
		}
		m := eng.jsWM(st, "live")
		if _, err := m.OpenWindow("user", wm.WindowSpec{ID: "notes", Title: "Notes", Surface: wm.Dock, Dock: "right", Size: wm.Size{W: "24c"}}, nil); err != nil {
			t.Error(err)
		}
		for _, in := range eng.heads.List() {
			switch {
			case in.Remote && in.Display.Frontend == "gui":
				gid = in.ID
			case in.Remote && in.Display.Frontend == "tui":
				tid = in.ID
			}
		}
	})
	if gid == "" || tid == "" {
		t.Fatalf("heads: gui %q tui %q", gid, tid)
	}
	sid := a.link.Info().Sessions[0].ID
	a.link.Input(head.Input{Session: sid, Kind: head.Window, Data: head.WindowOp{Kind: wm.OpPlace, Window: "notes", Op: "dock", Arg: "left"}})
	waitFor(t, "the GUI's own layout", 10*time.Second, func() bool {
		var g, tt string
		eng.Do(func(*gtfparser.Interp) {
			m := eng.js.wms["live"]
			ag, _ := m.Arrange(string(gid))
			at, _ := m.Arrange(string(tid))
			g, tt = dockOf(ag, "notes"), dockOf(at, "notes")
		})
		return g == "left" && tt == "right"
	})

	// the GUI leaves: the host re-Hellos with the terminal only (a cell renderer)
	a.link.Close()
	waitFor(t, "the Hello after the GUI left", 15*time.Second, func() bool { cs := snap(); return cs.peers == 1 && cs.render == "cell" })
	time.Sleep(time.Second)
	if cs := snap(); cs.state != sdk.StateReady {
		t.Fatalf("CMCP after the GUI left: %+v", cs)
	}
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/detach") })
	eng.Do(func(*gtfparser.Interp) {
		if s := eng.sessions["live"]; s == nil || !s.open() {
			t.Error("the session ended when the displays left")
		}
	})
}
