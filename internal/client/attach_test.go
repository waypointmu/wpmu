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

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/waypointmu/front/gui"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/swp/auth"
	wui "github.com/waypointmu/waypointmu/ui"
)

// pairCode makes a pairing code on the engine c.
func pairCode(t *testing.T, c *Client, role string) string {
	t.Helper()
	var code string
	c.Do(func(*gtfparser.Interp) {
		info, err := c.sq.sq.Pair(role)
		if err != nil {
			t.Error(err)
			return
		}
		code = info.Code
	})
	return code
}

// A peer that offers ext.head is a remote head on wpmu's hub: it gets the widget trees and its
// clicks run the widgets' actions in the engine; its lines come from the squatter's ring.
func TestSquatterServesARemoteGUIHead(t *testing.T) {
	c, scr, d := squatClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w god pw localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Expect([]byte("connect god pw\r\n"))
	srv.Send([]byte("Welcome to the test game\r\n"))
	waitScreen(t, c, scr, "Welcome to the test game")

	var mu sync.Mutex
	var lines []string
	key, _ := auth.GenerateKey()
	caps := display.GUICaps(120, 40, false)
	var link *remote.Link
	gh := gui.NewHead(gui.Options{ID: "remote", Emit: gh2emit(&mu, &lines), Input: func(in head.Input) { link.Input(in) }})
	link = remote.NewLink(remote.LinkConfig{URL: "wss://" + v(c, "squatter_addr"), Key: key, PairCode: pairCode(t, c, "operator"),
		DeviceName: "gui", Fingerprint: v(c, "squatter_fingerprint"), Sink: gh, Display: &caps})
	t.Cleanup(link.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := link.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	if in := link.Info(); in.State != remote.StateAttached || len(in.Features) == 0 || len(in.Sessions) != 1 {
		t.Fatalf("link %+v", in)
	}
	eventually(t, "the game's line on the remote head", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return strings.Contains(strings.Join(lines, "\n"), "Welcome to the test game")
	})
	var remotes int
	eventually(t, "a remote head with its display", func() bool {
		remotes = 0
		for _, in := range c.Heads() {
			if in.Remote && in.Display.Frontend == display.GUI && in.Role == head.Operator {
				remotes++
			}
		}
		return remotes == 1
	})

	// a widget tree in the engine reaches the head, and a click on its button runs its command
	var tree string
	c.Do(func(*gtfparser.Interp) {
		st, err := c.jsStageGet()
		if err != nil {
			t.Error(err)
			return
		}
		tree, err = st.trees.Mount("test", "w", wui.Surface{Kind: "panel"}, &wui.Node{ID: "root", Widget: "box", Children: []*wui.Node{
			{ID: "go", Widget: "button", Props: map[string]wui.Value{"text": "Look"}, On: map[string]wui.Action{"click": {Command: "look around"}}}}})
		if err != nil {
			t.Error(err)
		}
	})
	eventually(t, "the tree on the remote head", func() bool {
		s, _ := gh.Model()
		_, ok := s.Tree(tree)
		return ok
	})
	gh.Activate("w", gui.Activation{Tree: tree, Node: "go", Event: "click"})
	srv.Expect([]byte("look around\r\n"))

	// typed lines go through SWP send
	gh.SendLine(link.Info().Sessions[0].ID, "say hello")
	srv.Expect([]byte("say hello\r\n"))
	link.Close()
	eventually(t, "the head gone from the hub", func() bool {
		for _, in := range c.Heads() {
			if in.Remote {
				return false
			}
		}
		return true
	})
}

func gh2emit(mu *sync.Mutex, lines *[]string) gui.Emitter {
	return gui.EmitFunc(func(name string, data any) {
		if ls, ok := data.(gui.Lines); ok {
			mu.Lock()
			for _, l := range ls {
				*lines = append(*lines, l.Text())
			}
			mu.Unlock()
		}
	})
}

// /attach makes this wpmu a head of another: the engine's sessions show as <world>@<host> worlds,
// typing in them reaches the game, /attach suspend and resume replay what was missed, and /detach
// leaves the session running in the engine.
func TestAttachCommand(t *testing.T) {
	eng, escr, d := squatClient(t)
	eng.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w god pw localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Expect([]byte("connect god pw\r\n"))
	srv.Send([]byte("Welcome to the test game\r\n"))
	waitScreen(t, eng, escr, "Welcome to the test game")

	hc, hscr, _ := newTestClient(t)
	addr := v(eng, "squatter_addr")
	// the fingerprint is pinned ahead (a first connect would trust and record it)
	dir := filepath.Join(wpmuHome(hc.cfg.HomeDir), "attach")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "known_engines"), []byte(addr+" "+v(eng, "squatter_fingerprint")+"\n"), 0o600)
	code := pairCode(t, eng, "operator")
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/attach " + addr + " " + code) })
	waitScreen(t, hc, hscr, "attached to "+addr)
	world := "w@127.0.0.1"
	eventually(t, "the attached world", func() bool {
		ok := false
		hc.Do(func(*gtfparser.Interp) { ok = hc.sessions[world] != nil })
		return ok
	})
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/fg " + world) })
	waitScreen(t, hc, hscr, "Welcome to the test game")

	// a trigger's (automatic) send is not this display's to make: the engine's own terminal is the
	// session's primary display, so it is dropped here and the display says so once
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/send -w" + world + " automatic") })
	waitScreen(t, hc, hscr, "automatic sends of this world's scripts")
	// what the user types always goes
	hc.Do(func(*gtfparser.Interp) { hc.onKeys("look\r") })
	srv.Expect([]byte("look\r\n"))

	// the attached world's triggers run here: a local gag hides a line the engine still shows, and
	// a Lua handler's replacement is what this display shows
	hc.Do(func(in *gtfparser.Interp) {
		in.Exec(`/def -i -ag -t'*Secret*' attgag`)
		in.Exec(`/lua wpmu.on('line', function(l) if l.text:find('rewrite me') then return {spans = {{s = 'REWRITTEN HERE'}}} end end)`)
	})
	srv.Send([]byte("A Secret line\r\nplease rewrite me\r\nlast attached line\r\n"))
	waitScreen(t, eng, escr, "last attached line")
	waitScreen(t, hc, hscr, "last attached line")
	if !strings.Contains(escr.Text(), "A Secret line") || strings.Contains(hscr.Text(), "A Secret line") {
		t.Fatalf("the local gag: engine\n%s\ndisplay\n%s", escr.Dump(), hscr.Dump())
	}
	if !strings.Contains(hscr.Text(), "REWRITTEN HERE") || strings.Contains(hscr.Text(), "please rewrite me") {
		t.Fatalf("the local Lua handler did not run:\n%s", hscr.Dump())
	}
	// the world's scripts and packages know it by its relay identity, as the WaypointMU Client does
	// (mpkg.RelayWorld); its lines are in the local global history (/recall -g)
	key := "localhost:4000 @127.0.0.1"
	hc.Do(func(in *gtfparser.Interp) {
		s := hc.sessions[world]
		if s == nil || s.key != key || hc.sessions[key] != s {
			t.Errorf("relay identity: session %+v", s)
		}
		if _, ok := hc.ls.worlds.Lookup(key); !ok {
			t.Errorf("no Lua state under %q", key)
		}
		if w := hc.packageCmdWorld(in); w != key {
			t.Errorf("/package acts on %q, want %q", w, key)
		}
		if got := hc.relayArgs("-w " + world + " list"); got != `-w "`+key+`" list` {
			t.Errorf("relayArgs: %q", got)
		}
		hist := strings.Join(in.HistoryLines(gtfparser.HistGlobal, ""), "\n") // not a TF-defined world: the global history (/recall -g)
		if !strings.Contains(hist, "last attached line") || !strings.Contains(hist, "REWRITTEN HERE") || strings.Contains(hist, "A Secret line") {
			t.Errorf("the attached world's history:\n%s", hist)
		}
	})

	// typed here, /package acts on this computer, never on the relay (25 5.3): install, the answer,
	// a grant and developer mode
	typed := func(l string) { hc.Do(func(*gtfparser.Interp) { hc.keyboardKeys(l + "\r"); hc.afterTask() }) }
	pkgFile := filepath.Join(t.TempDir(), "geyserpkg.mpackage")
	if err := os.WriteFile(pkgFile, geyserPackage(t), 0o644); err != nil {
		t.Fatal(err)
	}
	typed("/package developer on")
	typed("/package yes")
	typed("/package install " + pkgFile)
	answered := 0
	eventually(t, "installed on the display", func() bool {
		var mine int
		var asking bool
		hc.Do(func(*gtfparser.Interp) {
			mine = len(hc.pkgManager().List(key))
			_, asking = hc.Packages().Pending(key)
		})
		if asking && answered < 4 {
			answered++
			typed("/package yes")
		}
		return mine > 0 && !asking
	})
	typed("/package grant geyserpkg fs:read:/profile/x")
	hc.Do(func(*gtfparser.Interp) {
		if !hc.pkgManager().Developer() {
			t.Errorf("developer mode:\n%s", hscr.Dump())
		}
	})
	if strings.Contains(hscr.Text(), "Refused: only a line you type") {
		t.Fatalf("a typed command was refused:\n%s", hscr.Dump())
	}
	eng.Do(func(*gtfparser.Interp) {
		if eng.pkgManager().Developer() || len(eng.pkgManager().List("w")) != 0 {
			t.Error("the relay's packages changed")
		}
	})

	hc.Do(func(in *gtfparser.Interp) { in.Exec("/attach suspend") })
	waitScreen(t, hc, hscr, "suspended")
	srv.Send([]byte("Something happened while you were away\r\n"))
	waitScreen(t, eng, escr, "while you were away")
	time.Sleep(100 * time.Millisecond)
	hc.Flush()
	if strings.Contains(hscr.Text(), "while you were away") {
		t.Fatal("a suspended head showed live text")
	}
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/attach resume") })
	waitScreen(t, hc, hscr, "while you were away")

	hc.Do(func(in *gtfparser.Interp) { in.Exec("/detach") })
	waitScreen(t, hc, hscr, "keep running")
	// the engine's session is untouched: the game still talks to it
	srv.Send([]byte("Still here after the detach\r\n"))
	waitScreen(t, eng, escr, "Still here after the detach")
	eng.Do(func(*gtfparser.Interp) {
		if s := eng.sessions["w"]; s == nil || !s.open() {
			t.Error("the engine's session ended with the detach")
		}
	})
}

func TestKeyBytes(t *testing.T) {
	for in, want := range map[string]string{"^X": "\x18", "^[[A": "\x1b[A", "^?": "\x7f", `\033OP`: "\x1bOP", "a": "a"} {
		if got := keyBytes(in); got != want {
			t.Errorf("keyBytes(%q) = %q, want %q", in, got, want)
		}
	}
}
