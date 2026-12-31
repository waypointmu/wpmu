// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/session"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/swp/wire"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/waypointmu/world"
)

// worldsDisplay is an attached display that records the world changes its link delivers.
type worldsDisplay struct {
	link *remote.Link
	mu   sync.Mutex
	got  []wire.WorldsChange
}

func (d *worldsDisplay) ID() head.ID     { return "worlds-display" }
func (d *worldsDisplay) Kind() head.Kind { return head.GUI }
func (d *worldsDisplay) Close(string)    {}
func (d *worldsDisplay) Deliver(b []head.Message) error {
	for _, m := range b {
		if c, ok := m.Payload.(remote.WorldsChanged); ok && c.Op != wire.WorldsOpReset {
			d.mu.Lock()
			d.got = append(d.got, c.WorldsChange)
			d.mu.Unlock()
		}
	}
	return nil
}

func (d *worldsDisplay) changes() []wire.WorldsChange {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]wire.WorldsChange(nil), d.got...)
}

func newWorldsDisplay(t *testing.T, c *Client, role, name string) *worldsDisplay {
	t.Helper()
	d := &worldsDisplay{}
	key, _ := auth.GenerateKey()
	if err := pairKey("wss://"+v(c, "squatter_addr"), key, pairCode(t, c, role), name); err != nil {
		t.Fatal(err)
	}
	d.link = remote.NewLink(remote.LinkConfig{URL: "wss://" + v(c, "squatter_addr"), Key: key, DeviceName: name, Fingerprint: v(c, "squatter_fingerprint"), Sink: d})
	t.Cleanup(d.link.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := d.link.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	if !d.link.Has(remote.FeatWorlds) {
		t.Fatalf("worlds not agreed: %v", d.link.Info().Features)
	}
	return d
}

func ctx20(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func findWorld(l wire.WorldsList, name string) (wire.RelayWorld, bool) {
	for _, w := range l.Worlds {
		if strings.EqualFold(w.Name, name) {
			return w, true
		}
	}
	return wire.RelayWorld{}, false
}

func TestRelayWorldBookForDisplays(t *testing.T) {
	c, _, d := relayClient(t)
	gt := session.GameKinds[0].Type
	c.Do(func(in *tfe.Interp) {
		in.Exec("/addworld trek localhost 4000")
		in.Exec("/worldset trek group=Trek")
		in.Exec("/worldset trek game_type=" + gt)
		in.Exec("/addworld -Ttiny.mush other localhost 4001")
	})
	adm := newWorldsDisplay(t, c, "admin", "laptop")
	view := newWorldsDisplay(t, c, "viewer", "phone")

	// the list: every role reads it, with group, game type and the asker's role
	l, err := view.link.Worlds(ctx20(t))
	if err != nil {
		t.Fatal(err)
	}
	w, ok := findWorld(l, "trek")
	if !ok || w.Group != "Trek" || w.GameType != gt || w.Host != "localhost" || w.Port != "4000" || w.Rev == 0 {
		t.Fatalf("trek as listed: %+v (%+v)", w, l)
	}
	if l.Role != "viewer" || len(l.Groups) != 1 || l.Groups[0] != "Trek" {
		t.Fatalf("list %+v", l)
	}
	if _, ok := findWorld(l, "default"); ok {
		t.Fatal("DEFAULT is listed")
	}

	// a connected world says which session it is
	c.Do(func(in *tfe.Interp) { in.Exec("/connect trek") })
	<-d.srv
	eventually(t, "trek lists its session", func() bool {
		l, err := view.link.Worlds(ctx20(t))
		w, _ := findWorld(l, "trek")
		return err == nil && w.Session != ""
	})

	// edits need admin
	_, err = view.link.PutWorld(ctx20(t), wire.WorldsPutReq{World: wire.RelayWorld{TFWorld: proto.TFWorld{Name: "x", Host: "h", Port: "1"}}})
	if pe, ok := errors.AsType[*wire.ProtoError](err); !ok || pe.Code != proto.ErrForbidden {
		t.Fatalf("a viewer's put: %v", err)
	}

	// the terminal renames a connected world: every display hears it, from the relay itself
	c.Do(func(in *tfe.Interp) { in.Exec("/renameworld trek voyager") })
	eventually(t, "the rename reached both displays", func() bool {
		return len(adm.changes()) >= 1 && len(view.changes()) >= 1
	})
	r := view.changes()[0]
	if r.Op != wire.WorldsOpRename || r.Name != "voyager" || r.OldName != "trek" || r.Author != "local" || r.World == nil ||
		r.World.Group != "Trek" || r.World.Session == "" {
		t.Fatalf("rename as heard: %+v %+v", r, r.World)
	}

	// an admin adds a world with a group and game type, and saves it to the world file
	res, err := adm.link.PutWorld(ctx20(t), wire.WorldsPutReq{World: wire.RelayWorld{TFWorld: proto.TFWorld{Name: "dune", Host: "dune.example",
		Port: "2000", Type: "tiny.mush"}, Group: "Sand", GameType: gt}, Password: "secret", Save: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change == nil || !res.Change.Created || res.Change.World == nil || res.Change.World.Group != "Sand" || res.Change.Author != "laptop" ||
		!res.Change.World.PassSet || !res.Saved {
		t.Fatalf("put answer %+v (%+v)", res, res.Change)
	}
	var group, file string
	c.Do(func(in *tfe.Interp) {
		group, _ = c.ws.book.Setting("dune", world.GroupSetting)
		file = worldFilePath(c)
	})
	if group != "Sand" {
		t.Fatalf("dune's group setting %q", group)
	}
	b, _ := os.ReadFile(file)
	if !strings.Contains(string(b), `addworld("dune"`) {
		t.Fatalf("world file:\n%s", b)
	}
	eventually(t, "the viewer heard the put once", func() bool {
		n := 0
		for _, ch := range view.changes() {
			if ch.Name == "dune" {
				n++
			}
		}
		return n == 1
	})

	// a stale edit is a conflict with the current record
	_, err = adm.link.PutWorld(ctx20(t), wire.WorldsPutReq{World: wire.RelayWorld{TFWorld: proto.TFWorld{Name: "dune", Host: "elsewhere", Port: "1"}},
		BaseRev: res.Change.World.Rev - 1})
	if wc, ok := errors.AsType[*remote.WorldConflict](err); !ok || wc.Current == nil || wc.Current.Host != "dune.example" || wc.Current.Group != "Sand" {
		t.Fatalf("stale put: %v", err)
	}

	// an admin renames dune live, then the connected voyager cannot be deleted
	res, err = adm.link.RenameWorld(ctx20(t), wire.WorldsRenameReq{Name: "dune", NewName: "arrakis", BaseRev: res.Change.World.Rev, Save: true})
	if err != nil || res.Change.OldName != "dune" || res.Change.World.Group != "Sand" {
		t.Fatalf("rename %+v %v", res, err)
	}
	b, _ = os.ReadFile(file)
	if strings.Contains(string(b), `addworld("dune"`) || !strings.Contains(string(b), `addworld("arrakis"`) {
		t.Fatalf("world file after the rename:\n%s", b)
	}
	l, _ = adm.link.Worlds(ctx20(t))
	voy, _ := findWorld(l, "voyager")
	_, err = adm.link.DeleteWorld(ctx20(t), wire.WorldsDeleteReq{Name: "voyager", BaseRev: voy.Rev})
	if pe, ok := errors.AsType[*wire.ProtoError](err); !ok || pe.Code != proto.ErrBusy {
		t.Fatalf("delete of a connected world: %v", err)
	}
	ar, _ := findWorld(l, "arrakis")
	if _, err := adm.link.DeleteWorld(ctx20(t), wire.WorldsDeleteReq{Name: "arrakis", BaseRev: ar.Rev, Save: true}); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(file)
	if strings.Contains(string(b), `addworld("arrakis"`) {
		t.Fatalf("world file after the delete:\n%s", b)
	}

	// a terminal /worldset of the group is a change too
	c.Do(func(in *tfe.Interp) { in.Exec("/worldset other group=Misc") })
	eventually(t, "the group change arrived", func() bool {
		for _, ch := range view.changes() {
			if ch.Name == "other" && ch.World != nil && ch.World.Group == "Misc" {
				return true
			}
		}
		return false
	})
	// and /unworld
	c.Do(func(in *tfe.Interp) { in.Exec("/unworld other") })
	eventually(t, "the delete arrived", func() bool {
		cs := view.changes()
		last := cs[len(cs)-1]
		return last.Op == wire.WorldsOpDelete && last.Name == "other"
	})
	// revisions count up by one per change, as every display heard them
	cs := view.changes()
	for i := 1; i < len(cs); i++ {
		if cs[i].Rev != cs[i-1].Rev+1 {
			t.Fatalf("revisions %d then %d: %+v", cs[i-1].Rev, cs[i].Rev, cs)
		}
	}
}
