// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu/internal/relay"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

func relayAdminClient(t *testing.T) (*Client, *vt.Screen, string, func(string), func(string)) {
	t.Helper()
	c, scr, _ := newTestClient(t)
	users := filepath.Join(t.TempDir(), "users.json")
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/set relay=on")
		in.Exec("/set relay_allow=any")
		in.Exec("/set relay_users_file=" + users)
		in.Exec("/set squatter_port=0")
		in.Exec("/set squatter_bind=127.0.0.1")
		in.Exec("/set squatter=on")
		c.afterTask()
	})
	eventually(t, "listening", func() bool { return v(c, "squatter_state") == "listening" })
	keys := func(s string) { c.Do(func(*gtfparser.Interp) { c.keyboardKeys(s); c.afterTask() }) }
	typed := func(l string) { keys(l); keys("\r") }
	return c, scr, users, keys, typed
}

func TestRelayAdminIsTheOperatorsAlone(t *testing.T) {
	c, scr, users, _, typed := relayAdminClient(t)
	count := func() int {
		u := relay.NewUsers(users)
		if err := u.Load(); err != nil {
			t.Fatal(err)
		}
		return len(u.ListGroups())
	}
	const cmd = "/relayadmin group set vip max=4"

	// a script, a macro (as a package's code is) and a trigger
	c.Do(func(in *gtfparser.Interp) { in.Exec(cmd); c.afterTask() })
	waitScreen(t, c, scr, "only the operator can use it")
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/def sneaky = " + cmd)
		in.Exec("/def -t'do it' evil = " + cmd)
		in.Exec("/trigger do it")
		c.afterTask()
	})
	// a macro the player runs is not the command they typed
	typed("/sneaky")
	// an attached client
	var out []string
	c.Do(func(*gtfparser.Interp) { _, out = (&squatHost{c: c}).Exec(cmd, "phone") })
	if !strings.Contains(strings.Join(out, "\n"), "only the operator") {
		t.Fatalf("a peer was not refused: %q", out)
	}
	// remote control's keys
	c.Do(func(*gtfparser.Interp) {
		c.rcInjected(func() { c.onKeys(cmd); c.onKeys("\r") })
		c.afterTask()
	})
	if count() != 0 {
		t.Fatal("something other than the operator changed the relay")
	}
	c.Do(func(in *gtfparser.Interp) { in.Input().Set("", 0) })
	typed(cmd)
	waitScreen(t, c, scr, "group vip saved")
	if count() != 1 {
		t.Fatal("the typed command did nothing")
	}
}

func TestRelayAdminAccounts(t *testing.T) {
	c, scr, users, keys, typed := relayAdminClient(t)
	load := func() *relay.Users {
		u := relay.NewUsers(users)
		if err := u.Load(); err != nil {
			t.Fatal(err)
		}
		return u
	}
	typed("/relayadmin user add alice")
	waitScreen(t, c, scr, "Password for new account alice")
	keys("hunter2")
	keys("\r")
	waitScreen(t, c, scr, "The same password again")
	if strings.Contains(scr.Text(), "hunter2") {
		t.Fatal("the password was shown")
	}
	keys("hunter2")
	keys("\r")
	waitScreen(t, c, scr, "account alice created")
	if _, ok := load().Authenticate("alice", "hunter2"); !ok {
		t.Fatal("alice cannot sign in")
	}

	typed("/relayadmin user passwd alice")
	waitScreen(t, c, scr, "Password for alice")
	keys("swordfish9\r")
	keys("swordfish9\r")
	waitScreen(t, c, scr, "password changed for alice")
	if _, ok := load().Authenticate("alice", "swordfish9"); !ok {
		t.Fatal("the new password does not work")
	}
	var hist []string
	var input string
	c.Do(func(in *gtfparser.Interp) {
		hist = append(in.HistoryLines("input", ""), in.HistoryLines("local", "")...)
		input = in.Input().Text()
	})
	for _, l := range append(hist, input, scr.Text()) {
		if strings.Contains(l, "hunter2") || strings.Contains(l, "swordfish9") {
			t.Fatalf("a password was kept or shown: %q", l)
		}
	}

	typed("/relayadmin user disable alice")
	waitScreen(t, c, scr, "account alice disabled")
	if p, _ := load().Get("alice"); p.Enabled {
		t.Fatal("alice is still enabled")
	}
	typed("/relayadmin user enable alice")
	waitScreen(t, c, scr, "account alice enabled")
	typed("/relayadmin user set alice max=2 hold=-1")
	eventually(t, "set", func() bool { p, _ := load().Get("alice"); return p.MaxSessions == 2 && p.HoldTime == -1 })
	typed("/relayadmin user del alice")
	waitScreen(t, c, scr, "To do it: /relayadmin user del alice yes")
	if _, ok := load().Get("alice"); !ok {
		t.Fatal("deleted without yes")
	}
	typed("/relayadmin user del alice yes")
	waitScreen(t, c, scr, "account alice deleted")
	if _, ok := load().Get("alice"); ok {
		t.Fatal("alice is still there")
	}
}

func TestRelayAdminWithoutARelay(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(*gtfparser.Interp) { c.keyboardKeys("/relayadmin"); c.keyboardKeys("\r"); c.afterTask() })
	waitScreen(t, c, scr, "no relay is running in this wpmu")
}
