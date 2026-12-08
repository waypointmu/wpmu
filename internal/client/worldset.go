// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/core"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/waypointmu/swp/wire"
	"github.com/waypointmu/waypointmu/world"
)

// worldset.go is /worldset: per-world settings TF world records have no slot for
// (docs/design/06-preferences-security.md, "Per-world values"). They live in ~/.wpmu/worldsets.tf as
// /worldset lines, loaded through TF's own loader after the rc files, so TF world files stay stock.
//
//	/worldset                       list every world's settings
//	/worldset <world>               list one world's settings
//	/worldset <world> <var>=<value> ...   set (values with blanks in double quotes)
//	/worldset -r <world> <var> ...  remove

type worldsetState struct {
	book     *world.Book
	loading  bool // reading worldsets.tf: do not write it back for every line
	migrated bool // an old setting name was mapped while loading (cmcp_client): write the file back
}

func (c *Client) worldsetsPath() string { return filepath.Join(dataDir(c.cfg.HomeDir), "worldsets.tf") }

// loadWorldsets runs ~/.wpmu/worldsets.tf (if there is one) through TF's loader, quietly.
func (c *Client) loadWorldsets() {
	if c.cfg.HomeDir == "" {
		return
	}
	p := c.worldsetsPath()
	if _, err := os.Stat(p); err != nil {
		return
	}
	c.ws.loading = true
	c.ws.migrated = false
	err := c.in.LoadFile(p)
	c.ws.loading = false
	if err != nil {
		c.echoLine("% " + p + ": " + err.Error())
		return
	}
	if c.ws.migrated { // old setting names were mapped: keep the file in the new form
		c.saveWorldsets()
	}
}

func (c *Client) saveWorldsets() {
	if c.ws.loading || c.cfg.HomeDir == "" {
		return
	}
	if err := c.ws.book.SaveSettings(c.worldsetsPath()); err != nil {
		c.out("% /worldset: " + err.Error())
	}
}

func (c *Client) cmdWorldset(_ *gtfparser.Interp, args string) gtfparser.Value {
	a, err := world.ParseWorldset(strings.TrimSpace(args))
	if err != nil {
		c.out("% /worldset: " + err.Error())
		return gtfparser.Int(0)
	}
	b := c.ws.book
	// loosening what a game or package may do is the player's alone, once start-up is over
	if !c.ws.loading && !c.ownStartup && c.choices.Armed() && !tf.PlayerTyped(c, args, "worldset") {
		if n := c.worldsetLoosens(a.World, a.Names, a.Pairs); n != "" {
			c.echoLine(mpkg.NotTyped)
			return gtfparser.Int(0)
		}
	}
	switch {
	case a.World == "":
		ws := b.SettingWorlds()
		if len(ws) == 0 {
			c.out("% No per-world settings.")
		}
		for _, w := range ws {
			c.out(b.Line(w))
		}
		return gtfparser.Int(int64(len(ws)))
	case a.Remove:
		for _, n := range a.Names {
			if !b.Unset(a.World, n) {
				c.out("% /worldset: " + a.World + " has no " + n + ".")
				return gtfparser.Int(0)
			}
			if strings.EqualFold(n, tlsVar) {
				c.tlsSettingChanged(a.World, true, "") //nolint:errcheck // removal cannot fail
			}
		}
	case len(a.Pairs) == 0:
		l := b.Line(a.World)
		if l == "" {
			c.out("% No settings for " + a.World + ".")
			return gtfparser.Int(0)
		}
		c.out(l)
		return gtfparser.Int(1)
	default:
		for i, p := range a.Pairs {
			// cmcp_client (native|js) was replaced by enable_builtin_cmcp2: an old line is mapped once,
			// and worldsets.tf is written back with the new name (loadWorldsets)
			if strings.EqualFold(p[0], "cmcp_client") {
				on := strings.EqualFold(strings.TrimSpace(p[1]), "native")
				a.Pairs[i] = [2]string{builtinCmcpVar, strconv.FormatBool(on)}
				c.ws.migrated = true
				c.out(fmt.Sprintf("%% /worldset: cmcp_client is replaced by %s; %s cmcp_client=%s is now %s=%v.", builtinCmcpVar, a.World, p[1], builtinCmcpVar, on))
			}
		}
		for _, p := range a.Pairs {
			if strings.EqualFold(p[0], tlsVar) {
				if err := c.tlsSettingChanged(a.World, false, p[1]); err != nil {
					c.out("% /worldset: " + p[0] + ": " + err.Error())
					return gtfparser.Int(0)
				}
			}
			if err := b.Set(a.World, p[0], p[1]); err != nil {
				c.out("% /worldset: " + p[0] + ": " + err.Error())
				return gtfparser.Int(0)
			}
		}
		if _, err := b.ScriptLimits(a.World, c.ScriptLimits()); err != nil {
			c.out("% /worldset: " + err.Error() + "; the world keeps the global limits")
		}
	}
	for _, n := range append(append([]string(nil), a.Names...), pairNames(a.Pairs)...) {
		if strings.EqualFold(n, "lua_mode") && !c.ws.loading {
			c.luaModeChanged(a.World)
		}
		if strings.EqualFold(n, world.GameTypeSetting) && !c.ws.loading {
			c.gameTypeWorldSetting(a.World)
		}
	}
	for _, n := range append(append([]string(nil), a.Names...), pairNames(a.Pairs)...) {
		// a world's group and game type are part of it as attached displays list it
		if (strings.EqualFold(n, world.GroupSetting) || strings.EqualFold(n, world.GameTypeSetting)) && !c.ws.loading {
			c.relayWorldChanged(wire.WorldsOpPut, a.World, "")
			break
		}
	}
	c.saveWorldsets()
	return gtfparser.Int(1)
}

func pairNames(p [][2]string) []string {
	out := make([]string, 0, len(p))
	for _, kv := range p {
		out = append(out, kv[0])
	}
	return out
}

// WorldScriptLimits returns the script limits for one world: the /set limits with that world's
// /worldset overrides on top. wpmu runs no Lua or JavaScript yet, so nothing applies them yet.
func (c *Client) WorldScriptLimits(name string) core.ScriptLimits {
	l, err := c.ws.book.ScriptLimits(name, c.ScriptLimits())
	if err != nil {
		return c.ScriptLimits()
	}
	return l
}
