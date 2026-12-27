// SPDX-License-Identifier: GPL-3.0-or-later

package client

// userwidgets.go: the player's own widgets (waypointmu/widgetset) in wpmu: what /widget
// new|on|off|delete does, and how a script of theirs is loaded and unloaded.

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/gmcp"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/perm"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/widgetset"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/registry"
)

func (c *Client) userWidgets() *widgetset.Set {
	if c.uw == nil {
		c.uw = widgetset.New(wpmuHome(c.cfg.HomeDir), widgetset.FrontTUI, widgetHost{c})
	}
	return c.uw
}

type widgetHost struct{ c *Client }

func isLuaFile(path string) bool { return strings.EqualFold(filepath.Ext(path), ".lua") }

func (h widgetHost) LoadScript(world, path string) error {
	c := h.c
	if isLuaFile(path) {
		rt := c.luaRuntime(world)
		if rt == nil {
			return errors.New("Lua scripts are off for " + world + " (/scripts on)")
		}
		if rt.Running() { // wpmu.use from a script of the same state: after that call
			go c.Post(func(*gtfparser.Interp) {
				if rt := c.luaRuntime(world); rt != nil {
					_ = rt.LoadFile(path)
				}
				c.afterTask()
			})
			return nil
		}
		return rt.LoadFile(path)
	}
	if c.scriptsDisabled(world) {
		return errors.New("scripts are off for " + world + " (/scripts on)")
	}
	if !c.loadJSFile(world, path) {
		return errors.New(path + " did not load")
	}
	return nil
}

func (h widgetHost) UnloadScript(world, path string) {
	c := h.c
	if isLuaFile(path) {
		if !c.luaActive(world) {
			return
		}
		if rt, ok := c.ls.worlds.Lookup(world); ok {
			rt.UnloadFile(path)
		}
	} else if st := c.js; st != nil {
		lk := world + "\x00" + path
		if _, ok := st.loading[lk]; ok {
			st.loading[lk] = false
		}
		if r := st.scripts[world][path]; r != nil {
			delete(st.scripts[world], path)
			r.Close()
		}
	}
	c.scheduleRender()
}

func (h widgetHost) ScriptLoaded(world, path string) bool {
	c := h.c
	if isLuaFile(path) {
		if !c.luaActive(world) {
			return false
		}
		rt, ok := c.ls.worlds.Lookup(world)
		return ok && rt.HasFile(path)
	}
	if c.js == nil {
		return false
	}
	if c.js.loading[world+"\x00"+path] {
		return true
	}
	return c.js.scripts[world][path] != nil
}

func (h widgetHost) Packages() *mpkg.Manager { return h.c.pkgManager() }

// WidgetDescriptors makes the installed packages' own widgets (Chat, Vitals, Map, Room) known.
func (h widgetHost) WidgetDescriptors() map[string]json.RawMessage {
	if h.c.run == nil { // no loop yet, so no package manager
		return nil
	}
	return h.c.pkgManager().WidgetDescriptors()
}

func (h widgetHost) Worlds() []string {
	var out []string
	for _, name := range h.c.reg().ScriptNames(registry.Viewer{Audience: registry.Widgets}) { // each session once: an attached one by its script key, not under both names
		if name != "" && !strings.HasPrefix(name, "@") {
			out = append(out, name)
		}
	}
	return out
}

func (c *Client) syncUserWidgets(world string) {
	if world == "" || strings.HasPrefix(world, "@") {
		return
	}
	for _, err := range c.userWidgets().Sync(world) {
		c.echoLine("% " + err.Error())
	}
}

func (c *Client) userWidgetCommand(args string) (bool, int) {
	handled, n := c.userWidgets().Command(c.jsWorld(), args,
		func() bool { return tf.PlayerTyped(c, args, "widget") },
		func(l string) { c.out(gpcell.Clean(l)) })
	if handled {
		c.scheduleRender()
	}
	return handled, n
}

func (c *Client) userWidgetSaw(m gmcp.Message) {
	for _, d := range c.userWidgets().Saw(m.Session, m.Package) {
		if s := c.sess(m.Session); s != nil {
			c.gpSay(s.World.Name, gpcell.Clean(widgetset.Hint(d)))
		}
	}
}

func (c *Client) jsUse(world string, p perm.Principal, id string) error {
	return c.userWidgets().Use(world, id, p.Kind == perm.User)
}

func (c *Client) luaUse(world, _ string, player bool, id string) error {
	return c.userWidgets().Use(world, id, player)
}

// jsEcho is wpmu.echo: a line in the world's output, where a Lua script's goes.
func (c *Client) jsEcho(world, text string) {
	(&luaHost{c: c}).Echo(world, []proto.Span{{S: text}})
}
