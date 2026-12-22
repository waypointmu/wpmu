// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"sort"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/pkg/itemtree"
	"github.com/waypointmu/wpmu/internal/registry"
	"github.com/waypointmu/wpmu/internal/ui"
)

// regRig is a client with local world w connected (so a real session) and an attached world
// registered the way /attach does (a script key, no world record).
func regRig(t *testing.T) *Client {
	t.Helper()
	c, _, _ := renameRig(t)
	c.Do(func(in *gtfparser.Interp) {
		s := c.newSession(World{Name: "far@h", Host: "far.example", Port: "9"}, gtfparser.ConnectOptions{NoLogin: true}, nil)
		s.remote = &attachRemote{id: "e1"}
		s.key = "far.example:9 @h"
		s.state = gtfparser.SockConnected
		c.registerSession(s, nil)
	})
	return c
}

func names(ss []string) string { sort.Strings(ss); return strings.Join(ss, ",") }

// An attached world is one session under two names: a list of worlds names it once, by the name
// its scripts use, and a rename of the session keeps the alias.
func TestRegistryAttachAliasOnceAndSurvivesRename(t *testing.T) {
	c := regRig(t)
	c.Do(func(in *gtfparser.Interp) {
		got := widgetHost{c}.Worlds()
		if names(got) != "far.example:9 @h,w" {
			t.Errorf("widget worlds: %v (each session once, an attached one by its script key)", got)
		}
		s := c.sess("far@h")
		if s == nil || c.sess("far.example:9 @h") != s {
			t.Fatalf("both names resolve to the one session")
		}
		c.att = &attachState{names: map[string]string{"e1": "far@h"}, open: map[string]bool{"far@h": true}, gmcp: map[string]bool{"far@h": true}}
		c.worldRenamed("far@h", "near@h")
		if c.att.names["e1"] != "near@h" || !c.att.open["near@h"] || !c.att.gmcp["near@h"] || c.att.open["far@h"] {
			t.Errorf("the attach link's tables did not follow the rename: %+v", c.att)
		}
		c.att = nil
		if c.sess("near@h") != s || c.sess("far@h") != nil {
			t.Errorf("rename: the new name must resolve and the old must not")
		}
		if c.sess("far.example:9 @h") != s {
			t.Errorf("the script-key alias must still resolve to the renamed session")
		}
		if p := c.registryVerify(); len(p) != 0 {
			t.Errorf("verify after the rename: %v", p)
		}
	})
}

// A world edited while it is connected reaches the live session (it held a copy), and a name is
// found in any case, in the one place that folds.
func TestRegistryWorldEditReachesSessionAndCaseFolds(t *testing.T) {
	c, _, _ := renameRig(t)
	c.Do(func(in *gtfparser.Interp) {
		s := c.sess("w")
		if c.sess("W") != s || !c.HasSession("W") {
			t.Errorf("a world is found in any case")
		}
		old := s.World.Host
		in.Exec("/addworld -Ttiny w edited.example 4001")
		if s.World.Host != "edited.example" || s.World.Host == old || s.World.Port != "4001" {
			t.Errorf("the live session still holds the old definition: %+v", s.World)
		}
		if s.World.Name != "w" {
			t.Errorf("name %q", s.World.Name)
		}
		if p := c.registryVerify(); len(p) != 0 {
			t.Errorf("verify: %v", p)
		}
	})
}

// A head names a session by its world name, its script key, the registry id or the squatter's id.
func TestRegistrySessionRef(t *testing.T) {
	c := regRig(t)
	c.Do(func(*gtfparser.Interp) {
		s := c.sess("w")
		rec := c.reg().Of(s)
		c.setSquat(s, "g-test-1")
		for _, ref := range []string{"w", "W", rec.ID, "g-test-1"} {
			if c.sessionRef(ref) != s {
				t.Errorf("ref %q does not find the session", ref)
			}
		}
		if c.sessionRef("far.example:9 @h") == nil || c.sessionRef("nothing") != nil {
			t.Errorf("script key and unknown refs")
		}
		if c.packageWorldOf("g-test-1") != "w" {
			t.Errorf("packageWorld by squat id")
		}
		c.setSquat(s, "")
	})
}

func (c *Client) packageWorldOf(ref string) string { w, _ := c.packageWorld(ref); return w }

// Reaping a temp world's session clears the per-world state that used to linger, through the one
// registration point; a defined world keeps its state.
func TestRegistryReapDropsPerWorldState(t *testing.T) {
	c, _, d := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld -Ttiny keep keep.example 4000")
		in.Exec("/connect keep.example 4001")
	})
	<-d.srv
	var tmp string
	c.Do(func(in *gtfparser.Interp) {
		for _, s := range c.order() {
			if strings.HasPrefix(s.World.Name, "(") {
				tmp = s.World.Name
			}
		}
		if tmp == "" {
			t.Fatalf("no temp world: %v", in.Exec("/listsockets -s").String())
		}
		c.completions, c.items = map[string]*head.Completions{}, map[string]*itemtree.Tree{}
		c.mudletOffered, c.cmdAsks = map[string]bool{}, map[string]*cmdAsk{}
		for _, n := range []string{tmp, "keep"} {
			c.completions[n] = &head.Completions{}
			c.items[n] = &itemtree.Tree{}
			c.mudletOffered[n] = true
			c.cmdAsks[n+"\x00pkg"] = &cmdAsk{}
		}
		c.Disconnect(tmp)
	})
	c.Do(func(in *gtfparser.Interp) {
		c.foreground(nil, true)
		c.reap()
		c.foreground(nil, true)
		c.reap()
		if c.sess(tmp) != nil {
			t.Fatalf("temp session not reaped")
		}
		if _, ok := c.completions[tmp]; ok {
			t.Errorf("completions of the reaped world linger")
		}
		if _, ok := c.items[tmp]; ok || c.mudletOffered[tmp] || c.cmdAsks[tmp+"\x00pkg"] != nil {
			t.Errorf("items, offers or asks of the reaped world linger")
		}
		if _, ok := c.completions["keep"]; !ok {
			t.Errorf("a defined world keeps its state")
		}
	})
}

// Every in-memory store moves on a rename: one registration point, so none is missed.
func TestRegistryStoresRenameAndDrop(t *testing.T) {
	c, _, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		c.completions, c.items = map[string]*head.Completions{}, map[string]*itemtree.Tree{}
		c.mudletOffered, c.cmdAnswered = map[string]bool{}, map[string]bool{}
		c.completions["a"] = &head.Completions{}
		c.items["a"] = &itemtree.Tree{}
		c.mudletOffered["a"] = true
		c.cmdAnswered["a\x00pkg"] = true
		c.reg().RenameWorld("a", "b")
		if _, ok := c.completions["b"]; !ok || c.completions["a"] != nil {
			t.Errorf("completions")
		}
		if _, ok := c.items["b"]; !ok || !c.mudletOffered["b"] || !c.cmdAnswered["b\x00pkg"] || c.cmdAnswered["a\x00pkg"] {
			t.Errorf("items, offers or answers")
		}
		c.reg().DropWorld("b")
		if len(c.completions) != 0 || len(c.items) != 0 || len(c.mudletOffered) != 0 || len(c.cmdAnswered) != 0 {
			t.Errorf("drop left state")
		}
		have := map[string]bool{}
		for _, s := range c.reg().Stores() {
			have[s.Name] = true
		}
		for _, want := range []string{"completions", "items", "scrollback", "packages", "layouts", "Lua", "JavaScript", "TLS pin", "world settings", "triggers"} {
			if !have[want] {
				t.Errorf("store %q is not registered", want)
			}
		}
	})
}

// /registry verify: clean it says "registry ok", with a store key naming no world it says so.
func TestRegistryVerify(t *testing.T) {
	c := regRig(t)
	c.Do(func(*gtfparser.Interp) {
		if p := c.registryVerify(); len(p) != 0 {
			t.Fatalf("clean registry reports %v", p)
		}
		c.completions = map[string]*head.Completions{"ghost": {}}
		p := c.registryVerify()
		if len(p) != 1 || !strings.Contains(p[0], "ghost") || !strings.HasPrefix(p[0], "% ") {
			t.Errorf("a store key without a world: %v", p)
		}
		delete(c.completions, "ghost")
		s := c.sess("w")
		s.squatID = "stale" // the field and the index disagree
		if p := c.registryVerify(); len(p) != 1 || !strings.Contains(p[0], "squat id") {
			t.Errorf("field and index: %v", p)
		}
		s.squatID = ""
	})
}

// The /registry command is the player's: typed it runs, and the text is "registry ok" when clean.
func TestRegistryCommandTyped(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) { c.kbLine = "/registry verify"; in.Exec("/registry verify") })
	waitScreen(t, c, scr, "registry ok")
	c.Do(func(in *gtfparser.Interp) { c.kbLine = ""; in.Exec("/registry verify") })
	waitScreen(t, c, scr, "only the player can use it")
}

// Every list surface returns the same set for the same viewer.
func TestRegistryConformance(t *testing.T) {
	c := regRig(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld -Ttiny other other.example 4000")
		if _, err := in.AllocTempWorld("hidden.example", "4000", "hidden", false); err != nil {
			t.Fatal(err)
		}
		var viaFacts, viaRC, viaReg []string
		for _, f := range c.SocketFacts() {
			viaFacts = append(viaFacts, f.World)
		}
		for _, s := range c.socketSessions(registry.Control) {
			viaRC = append(viaRC, s.World.Name)
		}
		for _, r := range c.reg().Sessions(registry.Viewer{Audience: registry.Sockets}) {
			viaReg = append(viaReg, r.Name)
		}
		if names(viaFacts) != names(viaRC) || names(viaRC) != names(viaReg) || len(viaReg) != 2 {
			t.Errorf("socket surfaces differ: facts %v rc %v registry %v", viaFacts, viaRC, viaReg)
		}
		// widgets: the same sessions, each by its script world
		var want []string
		for _, s := range c.order() {
			want = append(want, s.scriptWorld())
		}
		if names(widgetHost{c}.Worlds()) != names(want) {
			t.Errorf("widgets %v, sessions %v", widgetHost{c}.Worlds(), want)
		}
		// worlds: displays, the manager and peers each read one enumerator
		disp, mgr := relayBook{c}.Worlds(), c.managerWorlds()
		var dn, mn, pn []string
		for _, w := range disp.Worlds {
			dn = append(dn, w.Name)
		}
		for _, w := range mgr {
			mn = append(mn, w.Name)
		}
		for _, w := range (&squatHost{c}).Worlds() {
			pn = append(pn, w.Name)
		}
		var rd, rm, rp []string
		for _, w := range c.reg().Worlds(registry.WorldsForDisplays) {
			rd = append(rd, w.Name)
		}
		for _, w := range c.reg().Worlds(registry.WorldsForManager) {
			rm = append(rm, w.Name)
		}
		for _, w := range c.reg().Worlds(registry.WorldsForPeers) {
			rp = append(rp, w.Name)
		}
		if names(dn) != names(rd) || names(mn) != names(rm) || names(pn) != names(rp) {
			t.Errorf("world lists differ: displays %v/%v manager %v/%v peers %v/%v", dn, rd, mn, rm, pn, rp)
		}
		if strings.Contains(names(dn), "hidden") || !strings.Contains(names(pn), "hidden") {
			t.Errorf("audiences: displays %v peers %v", dn, pn)
		}
	})
}

// Pipe sessions are rows in the registry (the doctor shows them) and never sockets.
func TestRegistryPipeRows(t *testing.T) {
	c := regRig(t)
	c.Do(func(*gtfparser.Interp) {
		c.reg().SyncPipes([]registry.Rec[*Session]{{ID: "pipe:s1", Name: "game.example:4000", Address: "game.example:4000", Owner: "alice", Holder: "bridge 1", State: "held"}})
		if n := len(c.SocketFacts()); n != 2 {
			t.Errorf("pipe rows leak into the socket list: %d", n)
		}
		doc := strings.Join(c.relayDoctor(), "\n")
		if !strings.Contains(doc, "pipe pipe:s1") || !strings.Contains(doc, "owner=alice") || !strings.Contains(doc, "registry ok") {
			t.Errorf("doctor:\n%s", doc)
		}
		if c.sessionRef("pipe:s1") != nil {
			t.Errorf("a pipe row resolves as a session")
		}
	})
}

var _ = ui.NewScreen
