// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

// outOf runs a command on the loop and returns what it printed.
func outOf(c *Client, cmd string) string {
	var out []string
	c.Do(func(in *gtfparser.Interp) {
		c.capture, c.captureWarn = &out, false
		in.ExecFull(cmd)
		c.capture = nil
	})
	return strings.Join(out, "\n")
}

// twoSockRig is a client with world "w" connected twice: /connect w, then /connect -a w.
func twoSockRig(t *testing.T) (c *Client, scr *vt.Screen, s1, s2 *nettest.Server) {
	t.Helper()
	d := &fakeDialer{t: t, srv: make(chan *nettest.Server, 8)}
	c, scr, _ = newTestClientWith(t, d)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld -Ttiny w w.example 4000")
		in.Exec("/connect w")
	})
	s1 = <-d.srv
	s1.Send([]byte("first one\r\n"))
	waitScreen(t, c, scr, "first one")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/connect -a w") })
	s2 = <-d.srv
	s2.Send([]byte("second one\r\n"))
	waitScreen(t, c, scr, "second one")
	return
}

func sockRows(c *Client) []gtfparser.SocketInfo {
	var out []gtfparser.SocketInfo
	c.Do(func(*gtfparser.Interp) { out = c.Sockets() })
	return out
}

// /connect -a opens an extra session on the world's existing record: one record, ordinal 2, the
// label "w (2)", its own id, its own screen; the first session is untouched.
func TestConnectAnotherOpensASessionOnTheSameRecord(t *testing.T) {
	c, scr, _, _ := twoSockRig(t)
	socks := sockRows(c)
	if len(socks) != 2 {
		t.Fatalf("sockets: %+v", socks)
	}
	a, b := socks[0], socks[1]
	if a.World != "w" || b.World != "w" || a.Ordinal != 1 || b.Ordinal != 2 || a.ID == "" || b.ID == "" || a.ID == b.ID {
		t.Fatalf("ids/ordinals: %+v %+v", a, b)
	}
	if a.Label != "" || b.Label != "w (2)" {
		t.Fatalf("labels %q %q", a.Label, b.Label)
	}
	var worlds []string
	c.Do(func(*gtfparser.Interp) {
		for _, w := range c.in.Worlds() {
			worlds = append(worlds, w.Name)
		}
		if p := c.registryVerify(); len(p) != 0 {
			t.Errorf("registry verify: %v", p)
		}
		s1, s2 := c.sess("w"), c.sess("w#2")
		if s1 == nil || s2 == nil || s1 == s2 || s1.scr == s2.scr || s2.World.Name != "w" || s2.ordinal() != 2 {
			t.Errorf("sessions: %v %v", s1, s2)
		}
		if id, _ := c.worldRef(s1); c.reg().Of(s2).Label != "w (2)" || id == "" || c.reg().Of(s2).WorldID != id {
			t.Errorf("registry rows: %+v / %+v", c.reg().Of(s1), c.reg().Of(s2))
		}
	})
	if len(worlds) != 1 || worlds[0] != "w" {
		t.Fatalf("worlds %v: a second record was made", worlds)
	}
	// the second session is in the foreground and shows its own text, not the first's
	if txt := scr.Text(); !strings.Contains(txt, "second one") || strings.Contains(txt, "first one") {
		t.Fatalf("screen:\n%s", scr.Dump())
	}
	// a plain /connect of a world that has a session still refuses
	if out := outOf(c, "/connect w"); !strings.Contains(out, "already exists") {
		t.Fatalf("plain connect: %q", out)
	}
}

// /connect -a with no live session of the world is a plain connect; with a host and port it
// attaches to the record at that address, never a second one.
func TestConnectAnotherWithoutALiveSessionAndByAddress(t *testing.T) {
	d := &fakeDialer{t: t, srv: make(chan *nettest.Server, 8)}
	c, scr, _ := newTestClientWith(t, d)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld -Ttiny w w.example 4000")
		in.Exec("/connect -a w")
	})
	<-d.srv
	waitScreen(t, c, scr, "Connected to w")
	if socks := sockRows(c); len(socks) != 1 || socks[0].Ordinal != 1 || socks[0].Label != "" {
		t.Fatalf("sockets %+v", socks)
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec("/connect -a w.example 4000") })
	<-d.srv
	socks := sockRows(c)
	if len(socks) != 2 || socks[1].World != "w" || socks[1].Ordinal != 2 {
		t.Fatalf("sockets %+v", socks)
	}
	if n := len(outOfWorlds(c)); n != 1 {
		t.Fatalf("%d worlds, want 1", n)
	}
}

func outOfWorlds(c *Client) (out []string) {
	c.Do(func(*gtfparser.Interp) {
		for _, w := range c.in.Worlds() {
			out = append(out, w.Name)
		}
	})
	return
}

// /listsockets shows both sessions (the second as "w (2)"), /fg w and /fg w#2 pick one each,
// /dc w#2 leaves w connected, and the single-session listing is unchanged.
func TestTwoSessionsListFgAndDisconnect(t *testing.T) {
	c, scr, s1, _ := twoSockRig(t)
	out := outOf(c, "/listsockets")
	if !strings.Contains(out, "w (2)") || strings.Count(out, " w\n")+strings.Count(out, " w ") < 1 {
		t.Fatalf("/listsockets:\n%s", out)
	}
	var fg string
	fgName := func() string {
		c.Do(func(*gtfparser.Interp) { fg = c.fg().label() })
		return fg
	}
	if fgName() != "w (2)" {
		t.Fatalf("fg is %q after /connect -a", fg)
	}
	exec(c, "/fg w")
	if fgName() != "w" {
		t.Fatalf("/fg w: fg is %q", fg)
	}
	waitScreen(t, c, scr, "first one")
	exec(c, "/fg w#2")
	if fgName() != "w (2)" {
		t.Fatalf("/fg w#2: fg is %q", fg)
	}
	exec(c, "/fg w (2)")
	if fgName() != "w (2)" {
		t.Fatalf("/fg label: fg is %q", fg)
	}
	exec(c, "/dc w#2")
	var s1open bool
	c.Do(func(*gtfparser.Interp) { s1open = c.SessionOpen("w") })
	if !s1open {
		t.Fatalf("/dc w#2 closed w")
	}
	if got := outOf(c, "/listsockets"); !strings.Contains(got, "w (2)") {
		t.Fatalf("dead second session not listed:\n%s", got)
	}
	var two *Session
	c.Do(func(*gtfparser.Interp) { two = c.sess("w#2") })
	if two == nil || !two.dead() {
		t.Fatalf("second session %v", two)
	}
	// the first still receives
	s1.Send([]byte("still here\r\n"))
	exec(c, "/fg w")
	waitScreen(t, c, scr, "still here")
}

// The first session behaves exactly as before: with one session the default /listsockets output
// has the plain name and no ordinal.
func TestSingleSessionListUnchanged(t *testing.T) {
	c, _, _ := renameRig(t)
	out := outOf(c, "/listsockets")
	if strings.Contains(out, "(2)") || strings.Contains(out, "#") {
		t.Fatalf("unexpected: %s", out)
	}
	socks := sockRows(c)
	if len(socks) != 1 || socks[0].Ordinal != 1 || socks[0].Label != "" || socks[0].ID == "" {
		t.Fatalf("%+v", socks)
	}
}

// The echo-off (password) state, the prompt and the paging state are per session: the second
// session's are kept under "w#2", and the first's under "w" never change with them.
func TestPerSocketEchoOffPromptAndMoreState(t *testing.T) {
	c, scr, _, s2 := twoSockRig(t)
	s2.Send(nettest.IAC(telnet.WILL, telnet.OptEcho), []byte("Password: "))
	s2.Expect(nettest.IAC(telnet.DO, telnet.OptEcho))
	waitScreen(t, c, scr, "Password:")
	sleepMs(50)
	c.Do(func(in *gtfparser.Interp) {
		one, two := c.sess("w"), c.sess("w#2")
		if !in.LocalEcho("w") || in.LocalEcho("w#2") || !c.localEchoOf(one) || c.localEchoOf(two) {
			t.Errorf("echo: w=%v w#2=%v", in.LocalEcho("w"), in.LocalEcho("w#2"))
		}
		if !in.LocalEcho("w") {
			return
		}
		// the foreground is the second session: the input line is hidden, and a password typed
		// there is not recorded in the input history
		if c.fg() != two || !c.ui.Hidden {
			t.Errorf("fg %v", c.fg().label())
		}
		c.onKeys("hunter2secret\r")
	})
	s2.Expect([]byte("hunter2secret\r\n"))
	c.Do(func(in *gtfparser.Interp) {
		for _, h := range in.InputHistory() {
			if strings.Contains(h, "hunter2") {
				t.Errorf("the password is in the input history: %q", in.InputHistory())
			}
		}
		one, two := c.sess("w"), c.sess("w#2")
		in.SetPrompt("w#2", "HP> ")
		if two.prompt != "HP> " || one.prompt != "" {
			t.Errorf("prompts: %q %q", one.prompt, two.prompt)
		}
		two.setPrompt("") // the key it clears is its own
		if two.prompt != "" {
			t.Errorf("prompt %q", two.prompt)
		}
		c.feedMoreState()
		if one.moreFedName != "w" || two.moreFedName != "w#2" {
			t.Errorf("more state keys: %q %q", one.moreFedName, two.moreFedName)
		}
	})
	// the server turns echo back on: only the second session's state changes
	s2.Send(nettest.IAC(telnet.WONT, telnet.OptEcho), []byte("ok\r\n"))
	waitScreen(t, c, scr, "ok")
	c.Do(func(in *gtfparser.Interp) {
		if !in.LocalEcho("w#2") || !in.LocalEcho("w") {
			t.Errorf("echo after WONT: w=%v w#2=%v", in.LocalEcho("w"), in.LocalEcho("w#2"))
		}
	})
}

// A temporary world made by /connect host port and then /connect -a host port is one record; it
// is forgotten only when its last session is gone.
func TestTempWorldDroppedOnlyAtTheLastSession(t *testing.T) {
	d := &fakeDialer{t: t, srv: make(chan *nettest.Server, 8)}
	c, scr, _ := newTestClientWith(t, d)
	exec(c, "/connect t.example 4000")
	<-d.srv
	waitScreen(t, c, scr, "Connected to")
	exec(c, "/connect -a t.example 4000")
	<-d.srv
	var name string
	c.Do(func(*gtfparser.Interp) {
		for _, w := range c.in.Worlds() {
			if w.Temp {
				name = w.Name
			}
		}
	})
	if name == "" || len(outOfWorlds(c)) != 1 {
		t.Fatalf("worlds %v (temp %q): a second record was made", outOfWorlds(c), name)
	}
	socks := sockRows(c)
	if len(socks) != 2 || socks[0].World != name || socks[1].World != name || socks[1].Ordinal != 2 {
		t.Fatalf("sockets %+v", socks)
	}
	exists := func() bool { return c.WorldExists(name) }
	has := func(f func() bool) (ok bool) { c.Do(func(*gtfparser.Interp) { ok = f() }); return }
	exec(c, "/dc "+name+"#2", "/fg "+name) // leaving the dead second session reaps it
	if !has(exists) || len(sockRows(c)) != 1 {
		t.Fatalf("after closing #2: world exists=%v sockets=%+v", has(exists), sockRows(c))
	}
	if p := has(func() bool { return len(c.registryVerify()) == 0 }); !p {
		t.Fatalf("verify: %v", c.registryVerify())
	}
	exec(c, "/dc "+name, "/fg -n") // the last one closes and is left
	exec(c, "/fg -n")
	if has(exists) || len(sockRows(c)) != 0 {
		t.Fatalf("after closing the last: world exists=%v sockets=%+v", has(exists), sockRows(c))
	}
}

// The other order: the first session closes first; the extra one keeps the temp record and its
// own ordinal; a new plain /connect of the name then refuses until it is gone.
func TestTempWorldFirstSessionClosesFirst(t *testing.T) {
	d := &fakeDialer{t: t, srv: make(chan *nettest.Server, 8)}
	c, scr, _ := newTestClientWith(t, d)
	exec(c, "/connect t.example 4000")
	<-d.srv
	waitScreen(t, c, scr, "Connected to")
	exec(c, "/connect -a t.example 4000")
	<-d.srv
	var name string
	c.Do(func(*gtfparser.Interp) { name = c.fg().World.Name })
	exec(c, "/fg "+name, "/dc "+name, "/fg "+name+"#2") // leaves the dead first one: it is reaped
	c.Do(func(*gtfparser.Interp) {
		if !c.WorldExists(name) || c.sess(name) != nil && c.sess(name).ordinal() != 2 {
			t.Errorf("world %v, session %v", c.WorldExists(name), c.sess(name))
		}
		if p := c.registryVerify(); len(p) != 0 {
			t.Errorf("verify: %v", p)
		}
	})
	if socks := sockRows(c); len(socks) != 1 || socks[0].Ordinal != 2 {
		t.Fatalf("sockets %+v", socks)
	}
}

// A world renamed with two sessions open: both follow, the second as "v#2" / "v (2)", each keeps its
// own screen and text, and nothing is left under the old name.
func TestRenameWorldWithTwoSessions(t *testing.T) {
	c, scr, _, s2 := twoSockRig(t)
	exec(c, "/renameworld w v")
	c.Do(func(*gtfparser.Interp) {
		one, two := c.sess("v"), c.sess("v#2")
		if one == nil || two == nil || one == two || c.sess("w") != nil || c.sess("w#2") != nil {
			t.Fatalf("sessions after rename: v=%v v#2=%v w=%v w#2=%v", one != nil, two != nil, c.sess("w"), c.sess("w#2"))
		}
		if one.World.Name != "v" || two.World.Name != "v" || two.label() != "v (2)" || c.reg().Of(two).Label != "v (2)" {
			t.Errorf("names: %q %q label %q/%q", one.World.Name, two.World.Name, two.label(), c.reg().Of(two).Label)
		}
		if c.wscreen("v") != one.scr || c.wscreen("v#2") != two.scr || c.wscreen("w#2") != nil || two.scr.Name != "v#2" {
			t.Errorf("screens: %v %v", c.reg().ScreenNames(), two.scr.Name)
		}
		if p := c.registryVerify(); len(p) != 0 {
			t.Errorf("verify: %v", p)
		}
	})
	socks := sockRows(c)
	if len(socks) != 2 || socks[0].World != "v" || socks[1].World != "v" || socks[1].Label != "v (2)" || socks[1].Ordinal != 2 {
		t.Fatalf("sockets %+v", socks)
	}
	exec(c, "/fg v")
	exec(c, "/fg v#2")
	s2.Send([]byte("after rename\r\n"))
	waitScreen(t, c, scr, "after rename")
	if txt := scr.Text(); strings.Contains(txt, "first one") {
		t.Fatalf("screens mixed after the rename:\n%s", scr.Dump())
	}
}

// /registry verify accepts several sessions of one world and names the new problems.
func TestRegistryVerifyTwoSessionsAndInvariants(t *testing.T) {
	c, _, _, _ := twoSockRig(t)
	var ok bool
	c.Do(func(in *gtfparser.Interp) {
		c.kbLine = "/registry verify"
		ok = in.Exec("/registry verify").Int() == 1
		c.kbLine = ""
	})
	if !ok {
		t.Fatalf("/registry verify: %v", c.registryVerify())
	}
	var doc string
	c.Do(func(*gtfparser.Interp) { doc = strings.Join(c.relayDoctor(), "\n") })
	if !strings.Contains(doc, "w (2)") || !strings.Contains(doc, "ordinal=2") || strings.Count(doc, "ordinal=") != 1 {
		t.Fatalf("doctor:\n%s", doc)
	}
	c.Do(func(*gtfparser.Interp) {
		two := c.reg().Of(c.sess("w#2"))
		two.Ordinal = 1 // two sessions of one world with the ordinal 1, and a name that does not follow it
		probs := c.registryVerify()
		all := strings.Join(probs, "\n")
		if !strings.Contains(all, "share the ordinal 1") || !strings.Contains(all, "should be w") {
			t.Errorf("problems: %v", probs)
		}
		two.Ordinal = 2
		two.ID = c.reg().Of(c.sess("w")).ID
		if all := strings.Join(c.registryVerify(), "\n"); !strings.Contains(all, "hold the same id") {
			t.Errorf("problems: %s", all)
		}
	})
}

// A relay peer's fresh connect: a new session on the same record (same world id, a distinct session
// id, the label "trek (2)"); a repeat without fresh still attaches to the live session (the first);
// a peer that did not agree ids gets only name-based behaviour (fresh is ignored); and a session
// the peer disconnects leaves the other one connected.
func TestRelayFreshConnectMakesASessionOnTheSameRecord(t *testing.T) {
	c, _, d := squatClient(t)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/addworld trek god pw localhost 4000") })
	id := worldIDOf(c, "trek")
	pc, old := pairPeerIDs(t, c, false), pairPeerIDs(t, c, true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	first, err := pc.Connect(ctx, proto.World{RefID: id})
	if err != nil {
		t.Fatal(err)
	}
	<-d.srv
	fresh, err := pc.Connect(ctx, proto.World{RefID: id, Fresh: true})
	if err != nil {
		t.Fatal(err)
	}
	<-d.srv
	if fresh.ID == first.ID || fresh.WorldID != first.WorldID || fresh.WorldID != id || first.Name != "trek" || fresh.Name != "trek (2)" {
		t.Fatalf("first %+v, fresh %+v", first, fresh)
	}
	// a repeat without fresh attaches to the live session, a name-based fresh from an old peer too
	if rep, err := pc.Connect(ctx, proto.World{RefID: id}); err != nil || rep.ID != first.ID {
		t.Fatalf("repeat: %+v %v", rep, err)
	}
	if rep, err := old.Connect(ctx, proto.World{Name: "trek", Host: "localhost", Port: 4000, Fresh: true}); err != nil || rep.ID != first.ID {
		t.Fatalf("an old peer's fresh must attach: %+v %v", rep, err)
	}
	// a third, by name with ids
	third, err := pc.Connect(ctx, proto.World{Ref: "trek", Fresh: true})
	if err != nil || third.Name != "trek (3)" || third.WorldID != id {
		t.Fatalf("third: %+v %v", third, err)
	}
	<-d.srv
	list, err := pc.List(ctx)
	if err != nil || len(list) != 3 {
		t.Fatalf("list %+v %v", list, err)
	}
	if got := worldNames(c); len(got) != 1 {
		t.Fatalf("worlds %v", got)
	}
	// the relay's session ids address the sessions: disconnecting the second leaves the first
	if err := pc.Disconnect(ctx, fresh.ID); err != nil {
		t.Fatal(err)
	}
	var one, two bool
	eventually(t, "second session ended", func() bool {
		c.Do(func(*gtfparser.Interp) {
			one, two = c.sess("trek") != nil && c.sess("trek").open(), c.sess("trek#2") != nil && c.sess("trek#2").open()
		})
		return one && !two
	})
	c.Do(func(*gtfparser.Interp) {
		if p := c.registryVerify(); len(p) != 0 {
			t.Errorf("verify: %v", p)
		}
	})
}

// Remote control names the second socket of a world "w#2" as the typed commands do, and every call
// that takes a world accepts it; the plain name is still the first socket.
func TestRemoteControlAddressesSecondSocket(t *testing.T) {
	c, _, s1, s2 := twoSockRig(t)
	h := rcHost{c}
	ws, err := h.Worlds()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, w := range ws {
		names = append(names, w.Name)
	}
	if strings.Join(names, ",") != "w,w#2" {
		t.Fatalf("list_worlds names %v, want w and w#2", names)
	}
	text := func(world string) string {
		ls, err := h.Scrollback(world, 0, 50)
		if err != nil {
			t.Fatalf("read_scrollback %s: %v", world, err)
		}
		var b strings.Builder
		for _, l := range ls {
			b.WriteString(l.Text + "\n")
		}
		return b.String()
	}
	if got := text("w#2"); !strings.Contains(got, "second one") || strings.Contains(got, "first one") {
		t.Errorf("w#2 scrollback: %q", got)
	}
	if got := text("w"); !strings.Contains(got, "first one") || strings.Contains(got, "second one") {
		t.Errorf("w scrollback: %q", got)
	}
	if err := h.Send("w#2", "hello two"); err != nil {
		t.Fatalf("send w#2: %v", err)
	}
	s2.Expect([]byte("hello two\r\n"))
	if err := h.Send("w", "hello one"); err != nil {
		t.Fatalf("send w: %v", err)
	}
	s1.Expect([]byte("hello one\r\n"))
	if err := h.Focus("w#2"); err != nil {
		t.Fatalf("focus w#2: %v", err)
	}
	ws, _ = h.Worlds()
	for _, w := range ws {
		if w.Foreground != (w.Name == "w#2") {
			t.Errorf("foreground after focus w#2: %+v", ws)
		}
	}
	if err := h.Reconnect("w#9"); err == nil {
		t.Error("reconnect of a socket that does not exist succeeded")
	}
}
