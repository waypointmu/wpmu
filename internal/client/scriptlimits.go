// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"

	"github.com/itsnotyoutoday/waypointmu/core"
)

// scriptLimitsState holds the script limits set with /set (docs/design/06-preferences-security.md,
// "Limits that stop a runaway package"). They are ordinary tf variables, unset by default, read like
// the squatter_* variables: after every command, at startup and on the 250 ms tick. wpmu runs no Lua
// or JavaScript yet, so for now they are only checked and kept for when it does.
type scriptLimitsState struct {
	sig    string
	warned map[string]bool
	limits core.ScriptLimits // defaults merged with the variables that are set and valid
}

// ScriptLimits returns the script limits in effect: the defaults with the user's /set values.
func (c *Client) ScriptLimits() core.ScriptLimits {
	if c.sl.limits == (core.ScriptLimits{}) {
		return core.DefaultScriptLimits()
	}
	return c.sl.limits
}

// scriptLimitsCheck rereads the script_* and lua_max_instructions variables when any of them
// changed. A value that does not parse keeps its default; a combination that fails validation keeps
// the previous limits. Each distinct problem is reported once, as a % line.
func (c *Client) scriptLimitsCheck() {
	var b strings.Builder
	for _, n := range core.ScriptLimitNames {
		b.WriteString(c.in.Var(n))
		b.WriteByte(0)
	}
	sig := b.String()
	if sig == c.sl.sig {
		return
	}
	c.sl.sig = sig
	if c.sl.warned == nil {
		c.sl.warned = map[string]bool{}
	}
	warn := func(msg string) {
		if !c.sl.warned[msg] {
			c.sl.warned[msg] = true
			c.privateLine("% script limits: " + msg)
		}
	}
	var set core.ScriptLimits
	for _, n := range core.ScriptLimitNames {
		v := strings.TrimSpace(c.in.Var(n))
		if v == "" {
			continue
		}
		if err := set.Set(n, v); err != nil {
			warn(n + ": " + err.Error() + "; keeping the default")
		}
	}
	l := core.DefaultScriptLimits().Merge(set)
	if err := l.Validate(); err != nil {
		warn(err.Error() + "; keeping the previous limits")
		return
	}
	c.sl.limits = l
}
