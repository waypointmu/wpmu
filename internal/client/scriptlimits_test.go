// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/core"
)

func TestScriptLimitsFromSet(t *testing.T) {
	c, scr, _ := newTestClient(t)
	var got core.ScriptLimits
	c.Do(func(in *gtfparser.Interp) { got = c.ScriptLimits() })
	if got != core.DefaultScriptLimits() {
		t.Fatalf("unset variables must give the defaults: %+v", got)
	}
	// typed, as a user would: the key path runs afterTask, which checks the variables
	c.Do(func(*gtfparser.Interp) {
		c.onKeys("/set script_memory=256M\r/set script_deadline=3s\r/set lua_max_instructions=1000000\r")
		c.afterTask()
	})
	got = waitLimits(t, c, func(l core.ScriptLimits) bool { return l.LuaMaxInstructions == 1_000_000 })
	if got.Memory != 256<<20 || time.Duration(got.Deadline) != 3*time.Second || got.LuaMaxInstructions != 1_000_000 {
		t.Fatalf("/set not applied: %+v", got)
	}
	if got.AliasDeadline != core.DefaultScriptLimits().AliasDeadline {
		t.Fatal("unset variables must keep their defaults")
	}
	// a value that does not parse is reported and keeps the default
	c.Do(func(*gtfparser.Interp) { c.onKeys("/set script_memory_ext=lots\r"); c.afterTask() })
	waitScreen(t, c, scr, "% script limits: script_memory_ext:")
	c.Do(func(*gtfparser.Interp) { got = c.ScriptLimits() })
	if got.MemoryExt != 128<<20 || got.Memory != 256<<20 {
		t.Fatalf("bad value must keep the default and the other settings: %+v", got)
	}
	// a combination that fails validation keeps the previous limits
	c.Do(func(*gtfparser.Interp) { c.onKeys("/set script_soft_deadline=10s\r"); c.afterTask() })
	waitScreen(t, c, scr, "% script limits: script_soft_deadline must not exceed script_deadline")
	c.Do(func(*gtfparser.Interp) { got = c.ScriptLimits() })
	if time.Duration(got.SoftDeadline) != 100*time.Millisecond || time.Duration(got.Deadline) != 3*time.Second {
		t.Fatalf("invalid combination must keep the previous limits: %+v", got)
	}
}

func waitLimits(t *testing.T, c *Client, ok func(core.ScriptLimits) bool) core.ScriptLimits {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		var l core.ScriptLimits
		c.Do(func(*gtfparser.Interp) { l = c.ScriptLimits() })
		if ok(l) || time.Now().After(deadline) {
			return l
		}
		time.Sleep(20 * time.Millisecond)
	}
}
