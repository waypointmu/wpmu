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

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/swp/wire"
	"github.com/waypointmu/wpmu/internal/squatter"
	"github.com/waypointmu/wpmu/internal/ui"
)

// pairPeerIDs pairs a peer that offers feature "ids" or, with noIDs, one that does not (an old client).
func pairPeerIDs(t *testing.T, c *Client, noIDs bool) *wire.Client {
	t.Helper()
	var code string
	c.Do(func(*gtfparser.Interp) {
		info, err := c.sq.sq.Pair("operator")
		if err != nil {
			t.Fatal(err)
		}
		code = info.Code
	})
	key, _ := auth.GenerateKey()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pc, err := wire.Dial(ctx, "wss://"+v(c, "squatter_addr"), wire.ClientOptions{Key: key, PairCode: code, DeviceName: "ids",
		PinnedFingerprint: v(c, "squatter_fingerprint"), ExpectKind: proto.KindTFSquatterd, NoIDs: noIDs})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	return pc
}

func worldIDOf(c *Client, name string) (id string) {
	c.Do(func(in *gtfparser.Interp) {
		if w, ok := in.World(name); ok {
			id = w.ID
		}
	})
	return
}

func TestHolderIDIsKeptAndAnnounced(t *testing.T) {
	c, _, _ := squatClient(t)
	var holder, dir string
	c.Do(func(*gtfparser.Interp) { holder, dir = c.sq.sq.HolderID(), c.sq.sq.Config().Dir })
	if holder == "" {
		t.Fatal("no holder id")
	}
	fi, err := os.Stat(filepath.Join(dir, squatter.HolderIDFile))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("holder id file mode %v, want 0600", fi.Mode().Perm())
	}
	if again, err := squatter.LoadHolderID(dir); err != nil || again != holder {
		t.Errorf("reloaded holder id %q (%v), want %q", again, err, holder)
	}
	pc := pairPeerIDs(t, c, false)
	if pc.HolderID() != holder || !pc.HasIDs() {
		t.Errorf("peer saw holder id %q ids=%v, want %q", pc.HolderID(), pc.HasIDs(), holder)
	}
	if old := pairPeerIDs(t, c, true); old.HolderID() != "" || old.HasIDs() {
		t.Errorf("a peer that did not offer ids was told the holder id %q", old.HolderID())
	}
	var lines []string
	c.Do(func(*gtfparser.Interp) { lines = c.relayDoctor() })
	if all := strings.Join(lines, "\n"); !strings.Contains(all, "holder id: "+holder) {
		t.Errorf("doctor lacks the holder id:\n%s", all)
	}
}

func TestSquatterConnectByRecordIDAndFresh(t *testing.T) {
	c, _, d := squatClient(t)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/addworld trek god pw localhost 4000") })
	id := worldIDOf(c, "trek")
	if id == "" {
		t.Fatal("a saved world has no id with ids on")
	}
	pc := pairPeerIDs(t, c, false)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// the record id wins over a different name and address
	first, err := pc.Connect(ctx, proto.World{RefID: id, Name: "other", Host: "nowhere", Port: 1})
	if err != nil {
		t.Fatal(err)
	}
	<-d.srv
	if first.Name != "trek" || first.WorldID != id || first.Temp {
		t.Fatalf("session %+v, want world trek with id %s", first, id)
	}
	// a repeat attaches; a fresh one opens another session on the same record, never a second record
	again, err := pc.Connect(ctx, proto.World{RefID: id})
	if err != nil || again.ID != first.ID {
		t.Fatalf("repeat connect: %+v, %v (want session %s)", again, err, first.ID)
	}
	fresh, err := pc.Connect(ctx, proto.World{RefID: id, Fresh: true})
	if err != nil || fresh.ID == first.ID || fresh.WorldID != id || fresh.Name != "trek (2)" {
		t.Fatalf("fresh connect: %+v, %v (want a new session of world %s named \"trek (2)\")", fresh, err, id)
	}
	<-d.srv
	if got := worldNames(c); len(got) != 1 || got[0] != "trek" {
		t.Fatalf("worlds %v, want only trek", got)
	}
	if _, err := pc.Connect(ctx, proto.World{RefID: "w_nosuchworld"}); err == nil {
		t.Fatal("an unknown record id connected")
	}
	// an ad hoc connect carries its temp record's id, and says it is temp
	adhoc, err := pc.Connect(ctx, proto.World{Name: "quick", Host: "localhost", Port: 4001})
	if err != nil {
		t.Fatal(err)
	}
	<-d.srv
	if !adhoc.Temp || adhoc.WorldID == "" || adhoc.WorldID != worldIDOf(c, "quick") {
		t.Fatalf("ad hoc session %+v, want temp with the record's id", adhoc)
	}
}

func TestSquatterIDsOnlyForAPeerThatAgreed(t *testing.T) {
	c, _, d := squatClient(t)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/addworld trek god pw localhost 4000") })
	id := worldIDOf(c, "trek")
	newPeer, oldPeer := pairPeerIDs(t, c, false), pairPeerIDs(t, c, true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	info, err := newPeer.Connect(ctx, proto.World{RefID: id})
	if err != nil {
		t.Fatal(err)
	}
	<-d.srv
	if info.WorldID != id {
		t.Fatalf("agreed peer: %+v", info)
	}
	for name, pc := range map[string]*wire.Client{"new": newPeer, "old": oldPeer} {
		list, err := pc.List(ctx)
		if err != nil || len(list) != 1 {
			t.Fatalf("%s list: %v %v", name, list, err)
		}
		if got := list[0].WorldID; (got == id) != (name == "new") || (name == "old" && (got != "" || list[0].Temp)) {
			t.Errorf("%s peer's list carries worldId %q", name, got)
		}
	}
	// an old peer that asks by refId gets it dropped: with no host or port the request is refused
	if _, err := oldPeer.Connect(ctx, proto.World{RefID: id}); err == nil {
		t.Error("a peer that did not agree ids connected by record id")
	}
}

func TestWorldIDSurvivesRenameAndReload(t *testing.T) {
	c, _, _ := squatClient(t)
	path := filepath.Join(t.TempDir(), "worlds.tf")
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld trek god pw localhost 4000")
		in.Exec("/renameworld trek trek2")
		in.Exec("/saveworld " + path)
	})
	id := worldIDOf(c, "trek2")
	if id == "" || worldIDOf(c, "trek") != "" {
		t.Fatalf("after rename: id %q, old name still defined=%v", id, worldIDOf(c, "trek") != "")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), ";;; -i"+id) {
		t.Fatalf("the saved world file lacks the id marker %q:\n%s", id, b)
	}
	c2, _, _ := newTestClient(t)
	c2.Do(func(in *gtfparser.Interp) { in.Exec("/loadworld " + path); c2.squatCheck() })
	if got := worldIDOf(c2, "trek2"); got != id {
		t.Fatalf("reloaded id %q, want %q", got, id)
	}
	// ids can be switched off before start-up
	c3, _, _ := newTestClient(t)
	c3.Do(func(in *gtfparser.Interp) {
		in.Exec("/set world_ids=off")
		in.Exec("/addworld x god pw localhost 1")
		c3.squatCheck()
	})
	if worldIDOf(c3, "x") != "" {
		t.Error("world_ids=off still minted an id")
	}
}

func TestRelayBookCarriesIDsAndEditsByID(t *testing.T) {
	c, _, _ := squatClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld trek god pw localhost 4000")
		in.Exec("/addworld sf god pw localhost 4001")
		in.Exec("/connect -b (temp) localhost 4002")
	})
	id, sfID := worldIDOf(c, "trek"), worldIDOf(c, "sf")
	var list wire.WorldsList
	c.Do(func(*gtfparser.Interp) { list = relayBook{c}.Worlds() })
	got := map[string]string{}
	for _, w := range list.Worlds {
		got[w.Name] = w.ID
	}
	if len(got) != 2 || got["trek"] != id || got["sf"] != sfID {
		t.Fatalf("book %v, want trek=%s sf=%s and no temp world", got, id, sfID)
	}
	var tw []proto.TFWorld
	c.Do(func(*gtfparser.Interp) { tw = (&squatHost{c}).Worlds() })
	temps := 0
	for _, w := range tw {
		if w.Temp {
			temps++
		}
	}
	if temps == 0 {
		t.Errorf("squatHost.Worlds hides the temp world: %v", tw)
	}
	edit := func(e remote.WorldEdit) (res remote.WorldEditResult, err error) {
		c.Do(func(*gtfparser.Interp) { res, err = relayBook{c}.EditWorld(e) })
		return
	}
	rev := func(name string) (r uint64) {
		c.Do(func(in *gtfparser.Interp) { w, _ := in.World(name); r = w.Rev })
		return
	}
	// rename by id: the name field is empty, the id is kept, and the change names it
	res, err := edit(remote.WorldEdit{Op: wire.WorldsOpRename, ID: id, NewName: "trek2", BaseRev: rev("trek")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change.ID != id || res.Change.OldName != "trek" || res.Change.Name != "trek2" || worldIDOf(c, "trek2") != id {
		t.Fatalf("rename by id: %+v", res.Change)
	}
	// delete by id, then an id that is gone is not found (it is not resolved by a name that was reused)
	res, err = edit(remote.WorldEdit{Op: wire.WorldsOpDelete, ID: id, BaseRev: rev("trek2")})
	if err != nil || res.Change.ID != id {
		t.Fatalf("delete by id: %+v %v", res.Change, err)
	}
	if _, err := edit(remote.WorldEdit{Op: wire.WorldsOpDelete, ID: id, Name: "sf", BaseRev: rev("sf")}); err != remote.ErrWorldNotFound {
		t.Fatalf("delete by a gone id: %v, want not found", err)
	}
	// an old peer's edit by name still works
	res, err = edit(remote.WorldEdit{Op: wire.WorldsOpDelete, Name: "sf", BaseRev: rev("sf")})
	if err != nil || res.Change.ID != sfID {
		t.Fatalf("delete by name: %+v %v", res.Change, err)
	}
}

func TestRelayDoctorWorldChecksAndIDs(t *testing.T) {
	c, _, d := squatClient(t)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/addworld trek god pw localhost 4000") })
	pc := pairPeerIDs(t, c, false)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := pc.Connect(ctx, proto.World{Ref: "trek"}); err != nil {
		t.Fatal(err)
	}
	<-d.srv
	var lines []string
	c.Do(func(*gtfparser.Interp) {
		// two sessions whose world has no record: one another holder's (expected), one a mistake
		far := &Session{World: gtfparser.WorldInfo{Name: "far", Host: "h", Port: "1"}, key: "h:1 @relay", scr: ui.NewScreen("far", 10)}
		lost := &Session{World: gtfparser.WorldInfo{Name: "lost", Host: "h", Port: "2"}, scr: ui.NewScreen("lost", 10)}
		c.registerSession(far, nil)
		c.registerSession(lost, nil)
		lines = c.relayDoctor()
		c.reg().Remove(far)
		c.reg().Remove(lost)
	})
	all := strings.Join(lines, "\n")
	for _, want := range []string{"world id=" + worldIDOf(c, "trek"), "session far is attached to a world of another holder",
		"session lost has no world record in the database"} {
		if !strings.Contains(all, want) {
			t.Errorf("doctor lacks %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, "session trek ") {
		t.Errorf("a world with a record was reported:\n%s", all)
	}
}
