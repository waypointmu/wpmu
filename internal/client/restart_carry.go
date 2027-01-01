// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"slices"
	"sort"

	"github.com/waypointmu/waypointmu/lang/tf"
)

// What the player switched or loaded since the start, carried across /restart (the interpreter's
// own state is the engine section). Without this the new process would start from the command line
// alone: remote control switched off would be listening again, /scripts off would be forgotten,
// and the packages and scripts of a carried world would not run.

// remoteRec is a state of remote control.
type remoteRec struct {
	Inspect bool `json:"inspect"`
	Act     bool `json:"act"`
}

// choiceRec is the player's own choice of a setting that says what a game or package may do
// (kbline.go). Without it the new process would take whatever the settings hold, a script's looser
// value included, for the player's.
type choiceRec struct {
	World string `json:"world,omitempty"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// userScript is a file /loadlua or /loadjs loaded.
type userScript struct {
	World string `json:"world,omitempty"`
	Lang  string `json:"lang"` // "lua" or "js"
	Name  string `json:"name"`
}

func (c *Client) keepScript(u userScript) {
	if !slices.Contains(c.userScripts, u) {
		c.userScripts = append(c.userScripts, u)
	}
}

func (c *Client) saveChoices(cs *clientSection) {
	switch {
	case c.rc.chosen != nil:
		cs.Remote = c.rc.chosen
	case c.cfg.Remote.On():
		cs.Remote = &remoteRec{Inspect: true, Act: c.cfg.Remote.Act}
	}
	if c.sc != nil {
		cs.ScriptsOff = c.sc.allOff
		for w, off := range c.sc.off {
			if off {
				cs.OffWorlds = append(cs.OffWorlds, w)
			}
		}
		sort.Strings(cs.OffWorlds)
	}
	cs.Scripts = c.userScripts
	if c.choices.Armed() {
		for _, n := range tf.ChoiceNames() {
			all := c.choices.Allowed("", n)
			cs.Choices = append(cs.Choices, choiceRec{Name: n, Value: all})
			for _, w := range c.ws.book.SettingWorlds() {
				if v := c.choices.Allowed(w, n); v != all {
					cs.Choices = append(cs.Choices, choiceRec{World: w, Name: n, Value: v})
				}
			}
		}
	}
}

// restoreChoices applies what saveChoices wrote.
//
// Remote control after /restart is never more than both the launch options and what the player had:
// what /remote turned on ends here, as at any new start, and what /remote turned off stays off.
func (c *Client) restoreChoices(cs clientSection) {
	if was := cs.Remote; was != nil {
		launch := c.cfg.Remote
		c.cfg.Remote.Inspect = was.Inspect && launch.On()
		c.cfg.Remote.Act = was.Act && launch.Act
		now := remoteRec{Inspect: c.cfg.Remote.On(), Act: c.cfg.Remote.Act}
		c.rc.chosen = &now
		switch {
		case now == *was:
			if launch.On() && !now.Inspect {
				c.privateLine("% /restart: remote control stays off, as you left it.")
			}
		case !now.Inspect:
			c.privateLine("% /restart: remote control was turned on with /remote: that ended with the restart.")
		default:
			c.privateLine("% /restart: remote control is back to what wpmu was started with: inspect only.")
		}
	}
	if cs.ScriptsOff || len(cs.OffWorlds) > 0 {
		sc := c.scripts()
		sc.allOff = cs.ScriptsOff
		for _, w := range cs.OffWorlds {
			sc.off[w] = true
		}
	}
	c.userScripts = cs.Scripts
	if len(cs.Choices) > 0 {
		for _, ch := range cs.Choices {
			c.choices.Set(ch.World, ch.Name, ch.Value)
		}
		c.choices.Arm()
	}
}

// restartScripts starts again what ran for the carried worlds: their packages, and the files the
// player loaded. Their Lua and JavaScript states start fresh.
func (c *Client) restartScripts() {
	for _, s := range c.order() {
		if s.conn != nil && s.open() {
			c.packagesConnect(s.scriptWorld())
		}
	}
	if !c.scriptsDisabled("") {
		c.startClientWide()
	}
	for _, u := range slices.Clone(c.userScripts) {
		if c.scriptsDisabled(u.World) || slices.Contains(c.upgradeScripts, u) {
			continue
		}
		c.echoLine("% /restart: loading " + u.Name + " again.")
		switch u.Lang {
		case "lua":
			if rt := c.luaRuntime(u.World); rt != nil {
				_ = rt.LoadFile(u.Name) // the runtime says what went wrong
			}
		case "js":
			c.loadJSFile(u.World, u.Name)
		}
	}
}
