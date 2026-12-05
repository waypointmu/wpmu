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

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/net/nettest"
	"github.com/itsnotyoutoday/waypointmu/perm"
	"github.com/itsnotyoutoday/waypointmu/swp/wire"
	"github.com/itsnotyoutoday/waypointmu/ui/wm"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

// renameRig is a client with the persistent scrollback on and world w connected.
func renameRig(t *testing.T) (*Client, *vt.Screen, *nettest.Server) {
	t.Helper()
	scr := vt.New(100, 30)
	d := &fakeDialer{t: t, srv: make(chan *nettest.Server, 4)}
	c, err := New(Config{Term: scr, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Interactive: true, NoUpdateCheck: true,
		Dialer: d, Buffer: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld -Ttiny w w.example 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Send([]byte("hello before\r\n"))
	waitScreen(t, c, scr, "hello before")
	return c, scr, srv
}

// A world renamed while connected keeps its connection, screen, scrollback, per-world settings,
// package data and grants, and its layouts, all under the new name; the old name is free.
func TestRenameConnectedWorld(t *testing.T) {
	c, scr, srv := renameRig(t)
	home := dataDirFor(c.cfg.HomeDir)
	var before *Session
	var pmgr *perm.Manager
	pkgPrincipal := perm.Principal{Kind: perm.WorldPkg, ID: "mapper", World: "w", Hash: "ed25519:K"}
	c.Do(func(in *gtfparser.Interp) {
		before = c.sessions["w"]
		in.Exec("/worldset w ui_place=deny")
		_ = os.MkdirAll(c.pkgManager().DataDir("w", "mapper"), 0o700)
		_ = os.WriteFile(filepath.Join(c.pkgManager().DataDir("w", "mapper"), "rooms.json"), []byte("{}"), 0o600)
		if st, err := c.jsStageGet(); err == nil {
			pmgr = st.pm
			_ = pmgr.Grant(pkgPrincipal, perm.ClipboardRead, true)
		}
		p := &wm.Profile{}
		p.DockTo("client/devtools", "right", wm.Depth{Frac: 0.4})
		_ = wm.SaveProfile(c.layoutsPath("w"), "w", wm.DefaultProfile, "tui", p, nil, time.Now())
	})
	c.Do(func(in *gtfparser.Interp) { in.Exec("/renameworld w haven") })

	var s *Session
	var oldThere bool
	var world, fg string
	c.Do(func(in *gtfparser.Interp) {
		s, oldThere = c.sessions["haven"], c.sessions["w"] != nil
		world = in.Exec("/test fg_world()").String()
		fg = c.fg.World.Name
	})
	if s == nil || s != before || oldThere || fg != "haven" {
		t.Fatalf("session after the rename: %p (was %p), old there %v, fg %q, fg_world %q", s, before, oldThere, fg, world)
	}
	// the connection is the same one: it still sends and receives
	c.Do(func(in *gtfparser.Interp) { in.Exec("/send look") })
	srv.Expect([]byte("look\r\n"))
	srv.Send([]byte("hello after\r\n"))
	waitScreen(t, c, scr, "hello after")

	// scrollback: one buffer under the new name, with the lines from before
	var texts []string
	c.Do(func(*gtfparser.Interp) {
		_ = c.bf.st.Flush()
		recs, _ := c.bf.st.Tail("haven", 50)
		for _, r := range recs {
			texts = append(texts, r.Text())
		}
	})
	joined := strings.Join(texts, "|")
	if !strings.Contains(joined, "hello before") || !strings.Contains(joined, "hello after") {
		t.Fatalf("scrollback under the new name: %q", texts)
	}
	// settings, package data, grants, layouts
	c.Do(func(*gtfparser.Interp) {
		if v, _ := c.ws.book.Setting("haven", "ui_place"); v != "deny" {
			t.Errorf("worldset did not move: %q", v)
		}
		if b, err := os.ReadFile(filepath.Join(c.pkgManager().DataDir("haven", "mapper"), "rooms.json")); err != nil || string(b) != "{}" {
			t.Errorf("package data did not move: %v", err)
		}
		if pmgr != nil {
			moved := pkgPrincipal
			moved.World = "haven"
			if pmgr.Check(moved, perm.ClipboardRead) != perm.Allow {
				t.Error("the package's grant did not move")
			}
		}
	})
	if _, err := os.Stat(filepath.Join(home, "packages", "w")); !os.IsNotExist(err) {
		t.Errorf("old package folder left: %v", err)
	}
	if e, _, _, _, ok := wm.LoadProfile(c.layoutsPath("haven"), wm.DefaultProfile, "tui").Where("client/devtools"); !ok || e != "right" {
		t.Error("the layout did not move")
	}
	if b, _ := os.ReadFile(c.worldsetsPath()); !strings.Contains(string(b), "haven") {
		t.Errorf("worldsets.tf:\n%s", b)
	}
	var n int64
	c.Do(func(in *gtfparser.Interp) { n = in.Exec("/renameworld haven haven2").Int() })
	if n != 1 {
		t.Fatal("a second rename failed")
	}
}

// The world form renames a connected world (it used to refuse) and refuses a name another world has.
func TestWorldFormRenamesConnectedWorld(t *testing.T) {
	c, scr, srv := renameRig(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/visual on")
		in.Exec("/addworld other o.example 1")
	})
	keys := func(ks ...string) {
		for _, k := range ks {
			c.Do(func(*gtfparser.Interp) { c.onKeys(k) })
		}
	}
	c.Do(func(*gtfparser.Interp) {
		w, _ := c.in.World("w")
		c.openWorldForm(&w)
	})
	keys("\x15", "other", "\r")
	c.Flush()
	if dlgOpen(c) == "" || !strings.Contains(scr.Text(), "exists already") {
		t.Fatalf("a taken name was not refused:\n%s", scr.Text())
	}
	keys("\x15", "renamed", "\r")
	c.Flush()
	if got := dlgOpen(c); got != "" {
		t.Fatalf("form still open (%q):\n%s", got, scr.Text())
	}
	var ok bool
	var w gtfparser.WorldInfo
	c.Do(func(in *gtfparser.Interp) {
		_, ok = c.sessions["renamed"]
		w, _ = in.World("renamed")
	})
	if !ok || w.Host != "w.example" || w.Type != "tiny" {
		t.Fatalf("after the form: session %v, world %+v", ok, w)
	}
	srv.Send([]byte("still here\r\n"))
	waitScreen(t, c, scr, "still here")
}

// The Type field is a choice of the types tf-lib knows, with a description; Other... takes a type
// of one's own; a new world's type follows its game type until one is chosen.
func TestWorldFormType(t *testing.T) {
	c, keys, screen := dlgClient(t)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/addworld") })
	keys("Mush", "\t", "m.example", "\t", "1", "\t", "\t", "\t") // to Type
	if s := screen(); !strings.Contains(s, "(none)") || !strings.Contains(s, "connect <name>") {
		t.Fatalf("type choice and description:\n%s", s)
	}
	keys("\t", "\t") // Other type, then Game type
	for i := 0; i < 30; i++ {
		var gt string
		c.Do(func(*gtfparser.Interp) { gt = c.dlg.field("Game type").choice() })
		if gt == "pennmush" {
			break
		}
		keys("\x1b[C")
	}
	var typ string
	c.Do(func(*gtfparser.Interp) { typ = formTFType(c.dlg) })
	if typ != "tiny.mush" {
		t.Fatalf("type from game type pennmush: %q", typ)
	}
	// Other...: a type of one's own
	c.Do(func(*gtfparser.Interp) {
		f := c.dlg.field("Type")
		f.ci = len(f.choices) - 1
		c.dlg.field("Other type").set("tiny.mush.custom")
	})
	keys("\r")
	var w gtfparser.WorldInfo
	c.Do(func(in *gtfparser.Interp) { w, _ = in.World("Mush") })
	if w.Type != "tiny.mush.custom" {
		t.Fatalf("custom type %q", w.Type)
	}
	// editing keeps a custom type in Other type
	c.Do(func(*gtfparser.Interp) {
		c.openWorldForm(&w)
		if c.dlg.field("Type").choice() != tfTypeOther || c.dlg.field("Other type").value() != "tiny.mush.custom" {
			t.Errorf("edit form: %q %q", c.dlg.field("Type").choice(), c.dlg.field("Other type").value())
		}
	})
}

// A long dialog note wraps inside the box instead of being cut at its border.
func TestDialogNoteWraps(t *testing.T) {
	c, _, screen := dlgClient(t)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/addworld") })
	msg := "This is a long message that does not fit on one line of the dialog, so it has to wrap onto the next line."
	c.Do(func(*gtfparser.Interp) { c.dlg.setNote(msg, true); c.dlgRefresh() })
	if s := screen(); !strings.Contains(s, "wrap onto the next line.") {
		t.Fatalf("note cut:\n%s", s)
	}
}

// A display attached through the relay sees a world renamed on the relay without reconnecting:
// session.state brings the new name, the attachment and the stream go on.
func TestRenameSeenByAttachedDisplay(t *testing.T) {
	c, scr, d := squatClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w god pw localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Expect([]byte("connect god pw\r\n"))
	srv.Send([]byte("Welcome\r\n"))
	waitScreen(t, c, scr, "Welcome")
	pc, _ := pairPeer(t, c, "operator", "phone")
	id := pc.Sessions()[0].ID
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := pc.Attach(ctx, id, nil, 0); err != nil {
		t.Fatal(err)
	}
	readUntil(t, pc, func(l string) bool { return l == "game:Welcome" })
	c.Do(func(in *gtfparser.Interp) { in.Exec("/renameworld w haven") })
	deadline := time.After(5 * time.Second)
	for renamed := false; !renamed; {
		select {
		case ev := <-pc.Events():
			if st, ok := ev.(wire.SessionState); ok && st.Info.ID == id && st.Info.Name == "haven" {
				renamed = true
			}
		case <-deadline:
			t.Fatal("the display was not told the new name")
		}
	}
	srv.Send([]byte("after the rename\r\n"))
	readUntil(t, pc, func(l string) bool { return l == "game:after the rename" })
	if err := pc.Send(ctx, id, "look"); err != nil {
		t.Fatal(err)
	}
	srv.Expect([]byte("look\r\n"))
}

// WORLD_RENAMED fires after the move, with the old and new names.
func TestWorldRenamedHook(t *testing.T) {
	c, _, _ := renameRig(t)
	var got string
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/def -hWORLD_RENAMED wr = /set renamed=%{*} $[fg_world()]")
		in.Exec("/renameworld w haven")
		got = in.Var("renamed")
	})
	if got != "w haven haven" {
		t.Fatalf("hook saw %q", got)
	}
}
