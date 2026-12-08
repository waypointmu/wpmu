// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
)

type fakeDoor struct{ names []string }

func (f *fakeDoor) Detach(alias string) error { f.names = append(f.names, alias); return nil }

// Only the player's typed /detach puts the client in the background: no macro, script, or the
// remote-control server's input.
func TestDetachIsThePlayers(t *testing.T) {
	c, _, scr := luaClient(t)
	typed := func(s string) { c.Do(func(*gtfparser.Interp) { c.keyboardKeys(s); c.afterTask() }) }

	typed("/detach\r")
	c.Flush()
	if !strings.Contains(scr.Text(), "cannot go to the background") {
		t.Fatalf("a client of one process did not say why\n%s", scr.Text())
	}

	door := &fakeDoor{}
	c.Do(func(in *gtfparser.Interp) {
		c.cfg.Door = door
		in.Exec("/detach")
		in.Exec("/def m = /detach")
		in.Exec("/eval /detach x")
	})
	typed("/m\r")
	typed("/eval /detach\r")
	typed(`/lua wpmu.tf("/detach")` + "\r")
	c.Do(func(*gtfparser.Interp) {
		if _, err := c.rcRun("/detach"); err == nil {
			t.Error("remote control ran /detach")
		}
		if err := c.rcType("/detach", []string{"enter"}); err == nil {
			t.Error("remote control submitted /detach")
		}
		c.in.Input().Set("", 0)
	})
	if len(door.names) != 0 {
		t.Fatalf("detached without a typed line: %q\n%s", door.names, scr.Text())
	}
	typed("/detach mine\r")
	if len(door.names) != 1 || door.names[0] != "mine" {
		t.Fatalf("the typed line: %q\n%s", door.names, scr.Text())
	}
}

// Scripts in Lua and JavaScript have no way to start a program at all.
func TestScriptsStartNoPrograms(t *testing.T) {
	c, _, scr := luaClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/lua wpmu.echo("lua-execute " .. tostring((pcall(function() return os.execute("true") end))))`)
		in.Exec(`/lua wpmu.echo("lua-popen " .. tostring((pcall(function() return io.popen("true") end))))`)
		in.Exec(`/js wpmu.tf.eval('/echo js ' + typeof process + ' ' + typeof require)`)
	})
	for _, want := range []string{"lua-execute false", "lua-popen false", "js undefined undefined"} {
		waitScreen(t, c, scr, want)
	}
	for _, bad := range []string{"lua-execute true", "lua-popen true", "js object"} {
		if strings.Contains(scr.Text(), bad) {
			t.Errorf("a script can start programs: %q\n%s", bad, scr.Text())
		}
	}
}

func TestCommandLinesForARunningClient(t *testing.T) {
	for args, want := range map[string]bool{"-r": true, "-r main": true, "-d -r": true, "-r -d 12": true, "-rd": true,
		"-d": false, "world": false, "-n -r": false, "-f-r": false, "": false} {
		if got := reattaching(strings.Fields(args)); got != want {
			t.Errorf("reattaching(%q) = %v", args, got)
		}
	}
	if !instanceRemote([]string{"--remote-act", "instance=7"}) || !instanceRemote([]string{"--remote-off"}) || instanceRemote([]string{"--remote-act", "world"}) {
		t.Error("instanceRemote")
	}
	if w := splitWhy(Config{}, false, false); w != "it is a test" {
		t.Errorf("a test would be split: %q", w)
	}
}
