// SPDX-License-Identifier: GPL-3.0-or-later

package client

// Addon commands (waypointmu 16-standard-library.md 4.8, 06 "Addon commands"): the named commands
// a world's scripts and packages add (Mudlet 5.x's addCommand family). wpmu has no toolbar; it
// lists them, runs them and removes them with /command, and asks in the output when a package may
// add one. Who may is a setting per scope, allow / ask / deny:
//
//	commands_user       the player's own scripts (default allow)
//	commands_installed  packages the player installed (default ask)
//	commands_world      packages a world or game delivered, CMCP ones included (default ask)
//
// /set for every world, /worldset <world> for one (the world's value wins).

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/lang/lua/mudlet"
	"github.com/itsnotyoutoday/waypointmu/perm"
	"github.com/itsnotyoutoday/waypointmu/pkg/mpkg"
	"github.com/itsnotyoutoday/waypointmu/ui/wm"
)

// cmdAsk is one package waiting for the player's answer: every command it asked for meanwhile.
type cmdAsk struct {
	world, owner string
	answers      []func(bool)
}

// commandPolicy is a scope's decision for world: /worldset, else /set, else the default.
func (c *Client) commandPolicy(world string, scope perm.CommandScope) perm.Decision {
	name := scope.Setting()
	if v, ok := c.ws.book.Setting(world, name); ok && strings.TrimSpace(v) != "" {
		if d, err := perm.ParseDecision(v); err == nil {
			return d
		}
	}
	if c.in != nil {
		if d, err := perm.ParseDecision(c.in.Var(name)); err == nil {
			return d
		}
	}
	return scope.Default()
}

// focusSetting is a scope's ui:focus setting for world (focus_user, focus_installed: allow | ask
// | deny), /worldset then /set; "" when neither is set (the scope's default applies). wpmu has no
// permission prompt yet, so ask answers no with a line in the output.
func (c *Client) focusSetting(world string, scope perm.CommandScope) string {
	name := scope.FocusSetting()
	if v, ok := c.ws.book.Setting(world, name); ok && strings.TrimSpace(v) != "" {
		return v
	}
	if c.in != nil {
		return c.in.Var(name)
	}
	return ""
}

// commandScope is the scope of a runtime owner in world: a package ("pkg:<name>") is the world's
// when a game or world delivered it, else installed; anything else is the player's own.
func (c *Client) commandScope(world, owner string) perm.CommandScope {
	name, ok := strings.CutPrefix(owner, "pkg:")
	if !ok {
		return perm.ScopeUser
	}
	for _, r := range c.pkgManager().List(world) {
		if r.Name == name {
			if r.Origin == mpkg.OriginGame {
				return perm.ScopeWorld
			}
			return perm.ScopeInstalled
		}
	}
	return perm.ScopeInstalled
}

// commandPermission is the Mudlet layer's Options.CommandPermission for world.
func (c *Client) commandPermission(world string) func(owner string, answer func(bool)) perm.Decision {
	return func(owner string, answer func(bool)) perm.Decision {
		scope := c.commandScope(world, owner)
		d := c.commandPolicy(world, scope)
		if d != perm.Ask {
			return d
		}
		key := world + "\x00" + owner
		if v, ok := c.cmdAnswered[key]; ok {
			if v {
				return perm.Allow
			}
			return perm.Deny
		}
		if c.cmdAsks == nil {
			c.cmdAsks = map[string]*cmdAsk{}
		}
		a := c.cmdAsks[key]
		if a == nil {
			a = &cmdAsk{world: world, owner: owner}
			c.cmdAsks[key] = a
			who := strings.TrimPrefix(owner, "pkg:")
			c.pkgOutput(world, fmt.Sprintf("%% %s (%s) wants to add commands to the command palette. /command allow %s or /command deny %s (/set %s=allow|ask|deny).",
				who, scope, who, who, scope.Setting()))
		}
		a.answers = append(a.answers, answer)
		return perm.Ask
	}
}

// commandSetOf is a world's addon commands (its window manager's), nil when the world has none.
func (c *Client) commandSetOf(world string) *wm.CommandSet {
	if w := c.mudletWM(world); w != nil {
		return w.Commands()
	}
	return nil
}

// cmdCommand is /command and /commands:
//
//	/commands [text]            list (matching) commands with their owners
//	/command <id or name>       run one
//	/command remove <id>        remove one (any owner's)
//	/command allow|deny <pkg>   answer a package that asked to add commands
func (c *Client) cmdCommand(in *gtfparser.Interp, args string, list bool) gtfparser.Value {
	world := ""
	if c.fg != nil {
		world = c.fg.World.Name
	}
	args = strings.TrimSpace(args)
	verb, rest, _ := strings.Cut(args, " ")
	rest = strings.TrimSpace(rest)
	switch {
	case !list && (verb == "allow" || verb == "deny"):
		key := world + "\x00" + "pkg:" + rest
		a := c.cmdAsks[key]
		if a == nil {
			c.echoLine("% /command: " + rest + " has not asked to add commands in this world")
			return gtfparser.Int(0)
		}
		delete(c.cmdAsks, key)
		if c.cmdAnswered == nil {
			c.cmdAnswered = map[string]bool{}
		}
		c.cmdAnswered[key] = verb == "allow"
		for _, f := range a.answers {
			f(verb == "allow")
		}
		c.echoLine(fmt.Sprintf("%% %s may %sadd commands in %s (this session)", rest, map[bool]string{true: "", false: "not "}[verb == "allow"], world))
		return gtfparser.Int(1)
	}
	set := c.commandSetOf(world)
	if set == nil {
		c.echoLine("% /command: no world with scripts here")
		return gtfparser.Int(0)
	}
	if list || args == "" {
		cmds := set.Find(args)
		if list && args == "" {
			cmds = set.List()
		}
		if len(cmds) == 0 {
			c.echoLine("% No addon commands.")
			return gtfparser.Int(1)
		}
		sort.Slice(cmds, func(i, j int) bool { return cmds[i].ID < cmds[j].ID })
		for _, cm := range cmds {
			state := ""
			if !cm.Enabled {
				state += " (off)"
			}
			if cm.Checked {
				state += " (checked)"
			}
			where := cm.Name
			if cm.MenuPath != "" {
				where = cm.MenuPath + " > " + cm.Name
			}
			sc := ""
			if cm.Shortcut != "" {
				sc = "  [" + cm.Shortcut + "]"
			}
			c.echoLine(fmt.Sprintf("%% %3d  %s%s%s  from %s", cm.ID, where, sc, state, ownerName(string(cm.Owner))))
		}
		return gtfparser.Int(1)
	}
	if verb == "remove" {
		id, err := strconv.Atoi(rest)
		if err != nil || !set.Remove("", id) {
			c.echoLine("% /command remove: no command " + rest)
			return gtfparser.Int(0)
		}
		c.echoLine("% Removed command " + rest)
		return gtfparser.Int(1)
	}
	id, err := strconv.Atoi(args)
	if err != nil {
		matches := set.Find(args)
		if len(matches) != 1 {
			c.echoLine(fmt.Sprintf("%% /command: %d commands match %q; give its number (/commands lists them)", len(matches), args))
			return gtfparser.Int(0)
		}
		id = matches[0].ID
	}
	if err := set.Run(id, world); err != nil {
		c.echoLine("% /command: " + err.Error())
		return gtfparser.Int(0)
	}
	c.scheduleRender()
	return gtfparser.Int(1)
}

func ownerName(o string) string {
	if n, ok := strings.CutPrefix(o, "pkg:"); ok {
		return "package " + n
	}
	return "your scripts"
}

func (c *Client) cmdCommands(in *gtfparser.Interp, args string) gtfparser.Value {
	return c.cmdCommand(in, args, true)
}

func (c *Client) cmdCommandOne(in *gtfparser.Interp, args string) gtfparser.Value {
	return c.cmdCommand(in, args, false)
}

var _ = mudlet.Options{}
