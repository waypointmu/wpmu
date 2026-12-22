// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package registry

import (
	"errors"
	"strings"
	"testing"
)

type sess struct {
	name  string
	ended bool
}

func newReg() *Registry[*sess, string] {
	r := New[*sess, string]()
	r.Funcs = Funcs[*sess]{State: func(s *sess) string {
		if s.ended {
			return "dead"
		}
		return "connected"
	}, Ended: func(s *sess) bool { return s.ended }}
	return r
}

func add(r *Registry[*sess, string], name, key string) *sess {
	s := &sess{name: name}
	r.Add(&Rec[*sess]{Name: name, Key: key, Obj: s})
	return s
}

func TestLookupsAndOrder(t *testing.T) {
	r := newReg()
	a, b := add(r, "Trek", ""), add(r, "mud@host", "h:1 @relay")
	if r.Get("Trek") != a || r.Get("trek") != a {
		t.Fatal("name lookup must be exact first, then folded, in one place")
	}
	if r.Get("h:1 @relay") != b || r.Get("mud@host") != b {
		t.Fatal("an attached session resolves by its name and by its script key")
	}
	if got := r.Order(); len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatal("creation order")
	}
	if n := r.ScriptNames(Viewer{Audience: Widgets}); len(n) != 2 || n[1] != "h:1 @relay" {
		t.Fatalf("each session once, by script key: %v", n)
	}
	r.SetSquat(a, "g1")
	if r.BySquat("g1").Obj != a || r.Resolve("g1").Obj != a {
		t.Fatal("squat id lookup")
	}
	id := r.Of(a).ID
	if r.Resolve(id).Obj != a {
		t.Fatal("registry id lookup")
	}
	if len(r.Problems()) == 0 {
		// no world index: engine rows without a world are reported
		t.Fatal("expected problems with no world index")
	}
}

func TestRenameMovesAliasAndScreen(t *testing.T) {
	r := newReg()
	a := add(r, "old", "k:1 @r")
	r.SetScreen("old", "scr")
	r.SetFg(a)
	rec := r.Rename("OLD", "new")
	if rec == nil || r.Get("new") != a || r.Get("old") != nil {
		t.Fatal("rename")
	}
	if r.Get("k:1 @r") != a {
		t.Fatal("the script key alias must survive a rename")
	}
	if s, ok := r.MoveScreen("old", "new"); !ok || s != "scr" || r.Screen("new") != "scr" {
		t.Fatal("screen")
	}
	if r.Fg() != a {
		t.Fatal("fg")
	}
}

func TestReplaceKeepsSlotAndFg(t *testing.T) {
	r := newReg()
	a, b := add(r, "a", ""), add(r, "b", "")
	r.SetFg(a)
	n := &sess{name: "a"}
	first := r.Of(a).ID
	r.Replace(a, &Rec[*sess]{Name: "a", Obj: n})
	if o := r.Order(); o[0] != n || o[1] != b || r.Fg() != n || r.Of(n).ID == first {
		t.Fatal("replace keeps the slot and the foreground and mints a new id")
	}
	r.Remove(n)
	if r.Len() != 1 || r.Get("a") != nil || r.Fg() != nil {
		t.Fatal("remove")
	}
}

func TestViewersAndPipes(t *testing.T) {
	r := newReg()
	a := add(r, "a", "")
	add(r, "b", "")
	a.ended = true
	r.SyncPipes([]Rec[*sess]{{Owner: "u1", Address: "x:1", State: "held", Name: "p1"}, {Owner: "u2", Address: "y:2", Name: "p2"}})
	if n := len(r.Sessions(Viewer{Audience: Sockets})); n != 2 {
		t.Fatalf("sockets never include pipes: %d", n)
	}
	if n := len(r.Sessions(Viewer{Audience: Sockets, Live: true})); n != 1 {
		t.Fatal("live filter")
	}
	d := r.Sessions(Viewer{Audience: Doctor})
	if len(d) != 4 || d[2].Kind != KindPipe || r.StateOf(d[2]) != "held" || r.StateOf(d[0]) != "dead" {
		t.Fatalf("doctor sees pipes: %v", len(d))
	}
	if n := len(r.Sessions(Viewer{Audience: Doctor, Owner: "u1"})); n != 3 {
		t.Fatalf("owner filter: %d", n)
	}
	if r.Resolve(d[2].ID) != nil {
		t.Fatal("a pipe row is never resolvable as a socket")
	}
	r.SyncPipes(nil)
	if len(r.Sessions(Viewer{Audience: Doctor})) != 2 {
		t.Fatal("pipes replaced wholesale")
	}
}

func TestWorldsAudiences(t *testing.T) {
	r := newReg()
	r.SetWorlds([]World{{Name: "Zed", ID: "w_1"}, {Name: "alpha", ID: "w_2"}, {Name: "(unnamed1)", Temp: true}, {Name: "trek-2", Temp: true}, {Name: "default", Default: true}})
	names := func(ws []World) string {
		var s []string
		for _, w := range ws {
			s = append(s, w.Name)
		}
		return strings.Join(s, ",")
	}
	if got := names(r.Worlds(WorldsForDisplays)); got != "alpha,Zed" {
		t.Fatal(got)
	}
	if got := names(r.Worlds(WorldsForManager)); got != "alpha,default,Zed" {
		t.Fatal(got)
	}
	if got := len(r.Worlds(WorldsForPeers)); got != 5 {
		t.Fatal(got)
	}
}

func TestStoresAndProblems(t *testing.T) {
	r := newReg()
	r.SetWorlds([]World{{Name: "w", ID: "w_1"}})
	a := add(r, "w", "")
	r.SetWorld(a, "w_1", false)
	keys := map[string]int{"w": 1}
	r.RegisterStore(Store{Name: "x", Keys: func() []string {
		var o []string
		for k := range keys {
			o = append(o, k)
		}
		return o
	}, Rename: func(o, n string) error {
		keys[n] = keys[o]
		delete(keys, o)
		return nil
	}, Drop: func(n string) { delete(keys, n) }})
	r.RegisterStore(Store{Name: "bad", Rename: func(string, string) error { return errors.New("no") }})
	if p := r.Problems(); len(p) != 0 {
		t.Fatal(p)
	}
	keys["ghost"] = 1
	if p := r.Problems(); len(p) != 1 || !strings.Contains(p[0], "ghost") {
		t.Fatal(p)
	}
	r.DropWorld("ghost")
	errs := r.RenameWorld("w", "w2")
	if len(errs) != 1 || errs[0].Store != "bad" || keys["w2"] != 1 {
		t.Fatal("rename runs every store and reports failures")
	}
	r.RegisterStore(Store{Name: "x", Quarantine: true, Keys: func() []string { return []string{"zz"} }})
	if p := r.Problems(); len(p) != 0 {
		t.Fatal("quarantined stores are left alone", p)
	}
	b := add(r, "dup", "")
	r.SetWorld(b, "", true)
	add(r, "DUP", "")
	found := false
	for _, p := range r.Problems() {
		found = found || strings.Contains(p, "fold to one name")
	}
	if !found {
		t.Fatal("duplicate folded names must be reported")
	}
}

func addOrd(r *Registry[*sess, string], world string, ord int) *sess {
	s := &sess{name: SockName(world, ord)}
	rec := &Rec[*sess]{Name: SockName(world, ord), World: world, Ordinal: ord, Obj: s, WorldID: "w_1"}
	if ord > 1 {
		rec.Label = DefaultLabel(world, ord)
	}
	r.Add(rec)
	return s
}

// Several sessions may share one world record: each has its own id and its name, the first is the
// world's name and the others "name#N"; ordinals are handed out from the smallest free one.
func TestSeveralSessionsPerWorld(t *testing.T) {
	r := newReg()
	r.SetWorlds([]World{{Name: "w", ID: "w_1"}})
	a, b := addOrd(r, "w", 1), addOrd(r, "w", 2)
	if r.Get("w") != a || r.Get("w#2") != b || r.Get("W#2") != b {
		t.Fatal("name and name#N resolve to their own sessions")
	}
	if r.Of(a).ID == r.Of(b).ID || r.Resolve(r.Of(b).ID).Obj != b {
		t.Fatal("ids are distinct and resolve")
	}
	if got := r.WorldSessions("W"); len(got) != 2 || got[0].Obj != a || got[1].Obj != b {
		t.Fatal("WorldSessions is the world's sessions in creation order")
	}
	if r.NextOrdinal("w") != 3 {
		t.Fatalf("next ordinal %d", r.NextOrdinal("w"))
	}
	r.Remove(a)
	if r.NextOrdinal("w") != 1 {
		t.Fatal("a freed ordinal is reused")
	}
	r.Remove(b)
	if r.NextOrdinal("w") != 1 {
		t.Fatal("none left")
	}
	if p := r.Problems(); len(p) != 0 {
		t.Fatal(p)
	}
}

func TestRenameWorldSessionsAndOrdinalInvariants(t *testing.T) {
	r := newReg()
	r.SetWorlds([]World{{Name: "w", ID: "w_1"}})
	a, b := addOrd(r, "w", 1), addOrd(r, "w", 2)
	r.SetWorlds([]World{{Name: "v", ID: "w_1"}})
	recs := r.RenameWorldSessions("w", "v")
	if len(recs) != 2 || r.Get("v") != a || r.Get("v#2") != b || r.Get("w") != nil || r.Get("w#2") != nil {
		t.Fatal("every session follows the rename")
	}
	if r.Of(b).Label != "v (2)" || r.Of(b).Name != "v#2" || r.Of(a).Label != "" {
		t.Fatalf("label/name: %+v", r.Of(b))
	}
	if p := r.Problems(); len(p) != 0 {
		t.Fatal(p)
	}
	// two sessions of one world with one ordinal, or one id twice, are reported
	r.Of(b).Ordinal = 1
	all := strings.Join(r.Problems(), "\n")
	if !strings.Contains(all, "share the ordinal 1") || !strings.Contains(all, "should be v") {
		t.Fatalf("problems: %s", all)
	}
	r.Of(b).Ordinal = 2
	r.Of(b).ID = r.Of(a).ID
	if all := strings.Join(r.Problems(), "\n"); !strings.Contains(all, "same id") {
		t.Fatalf("problems: %s", all)
	}
	r.Of(b).Ordinal = -1
	if all := strings.Join(r.Problems(), "\n"); !strings.Contains(all, "ordinal -1") {
		t.Fatalf("problems: %s", all)
	}
}
