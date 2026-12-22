// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// worldstores.go: the one registration point for everything wpmu keeps by world name. A store
// registers what to do when its world is renamed and when the world goes away (a temp world
// reaped, a world deleted), so neither can miss one: worldRenamed (worldrename.go) and reap
// (session.go) walk this list, and /registry verify checks every store's keys against the
// world index. A new per-world map is one more line here and nowhere else.
//
// Order is the order the old worldRenamed ran in. A store that holds files or durable history
// (the scrollback, packages, layouts, databases, pins) renames but never drops: forgetting a
// world's data is the player's decision, not the reaper's. They are marked Quarantine, so their
// keys may name worlds that no longer exist.

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/ledger"
	"github.com/waypointmu/waypointmu/pkg/itemtree"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/waypointmu/ui/wm"
	"github.com/waypointmu/wpmu/internal/registry"
)

// mapStore is a store that is a map keyed by world name.
func mapStore[V any](name string, get func() map[string]V) registry.Store {
	return registry.Store{
		Name: name,
		Keys: func() []string {
			var out []string
			for k := range get() {
				out = append(out, k)
			}
			return out
		},
		Rename: func(old, now string) error { moveKey(get(), old, now); return nil },
		Drop:   func(n string) { delete(get(), n) },
	}
}

// prefixStore is a map whose keys are "world\x00owner".
func prefixStore[V any](name string, get func() map[string]V) registry.Store {
	return registry.Store{
		Name: name,
		Keys: func() []string {
			var out []string
			for k := range get() {
				w, _, _ := strings.Cut(k, "\x00")
				out = append(out, w)
			}
			return out
		},
		Rename: func(old, now string) error {
			m := get()
			for k, v := range m {
				if rest, ok := strings.CutPrefix(k, old+"\x00"); ok {
					delete(m, k)
					m[now+"\x00"+rest] = v
				}
			}
			return nil
		},
		Drop: func(n string) {
			m := get()
			for k := range m {
				if strings.HasPrefix(k, n+"\x00") {
					delete(m, k)
				}
			}
		},
	}
}

func durable(s registry.Store) registry.Store {
	s.Drop, s.Quarantine = nil, true
	return s
}

// registerStores registers every per-world store of the client (once, from New).
func (c *Client) registerStores() {
	r := c.reg()
	reg := func(s registry.Store) { r.RegisterStore(s) }

	reg(mapStore("completions", func() map[string]*head.Completions { return c.completions }))
	reg(mapStore("items", func() map[string]*itemtree.Tree { return c.items }))
	reg(mapStore("mudlet offers", func() map[string]bool { return c.mudletOffered }))
	reg(prefixStore("command asks", func() map[string]*cmdAsk { return c.cmdAsks }))
	reg(prefixStore("command answers", func() map[string]bool { return c.cmdAnswered }))
	reg(mapStore("panel layouts", func() map[string]string {
		if c.panels == nil {
			return nil
		}
		return c.panels.world
	}))
	reg(mapStore("profiles", func() map[string]*wm.Profile { return c.wprof }))

	// the persistent scrollback, the protocols, DevTools, TLS pins, per-world settings
	reg(registry.Store{Name: "scrollback", Quarantine: true, Rename: func(old, now string) error {
		if c.bf.st != nil {
			return c.bf.st.Rename(old, now)
		}
		return nil
	}})
	reg(registry.Store{Name: "protocols", Quarantine: true, Rename: func(old, now string) error {
		if c.gm != nil {
			c.gpRename(old, now) // the GNext session and the widget choices (gmcpplus.go)
			c.gm.Rename(old, now)
		}
		return nil
	}})
	reg(registry.Store{Name: "DevTools", Quarantine: true, Rename: func(old, now string) error {
		if c.dt != nil {
			c.dt.Rename(old, now)
		}
		return nil
	}})
	reg(durable(registry.Store{Name: "TLS pin", Rename: func(old, now string) error { return c.pins().Rename(old, now) }}))
	reg(registry.Store{Name: "world settings",
		Keys: func() []string { return c.ws.book.SettingWorlds() },
		Rename: func(old, now string) error {
			c.ws.book.Renamed(old, now)
			c.saveWorldsets()
			return nil
		},
		Drop: func(n string) { // a temp world's settings must not greet the next world of that name
			set := c.ws.book.WorldSettings(n)
			for k := range set {
				c.ws.book.Unset(n, k)
			}
			if len(set) > 0 {
				c.saveWorldsets()
			}
		}})

	// the /attach link's tables by local world name (attachlocal.go)
	reg(registry.Store{Name: "attach link",
		Keys: func() []string {
			if c.att == nil {
				return nil
			}
			var out []string
			for _, n := range c.att.names {
				out = append(out, n)
			}
			for n := range c.att.open {
				out = append(out, n)
			}
			return out
		},
		Rename: func(old, now string) error {
			if st := c.att; st != nil {
				for id, n := range st.names {
					if n == old {
						st.names[id] = now
					}
				}
				moveKey(st.open, old, now)
				moveKey(st.gmcp, old, now)
			}
			return nil
		},
		Drop: func(n string) {
			if st := c.att; st != nil {
				delete(st.open, n)
				delete(st.gmcp, n)
			}
		}})

	// scripts: the trigger dispatch, Lua, JS
	reg(registry.Store{Name: "triggers", Rename: func(old, now string) error {
		if c.sc != nil {
			c.sc.reg.RenameWorld(old, now)
			moveKey(c.sc.off, old, now)
		}
		return nil
	}, Drop: func(n string) {
		if c.sc != nil {
			delete(c.sc.off, n)
		}
	}})
	reg(registry.Store{Name: "Lua", Quarantine: true, Rename: func(old, now string) error {
		if c.ls == nil {
			return nil
		}
		if c.ls.mudlet[old] != nil {
			// a Mudlet layer has its world's folders and names in many places: it starts again
			// under the new name (as on a profile switch) once its folders moved
			c.rnMudlet = true
			c.ls.worlds.Close(old)
			delete(c.ls.mudlet, old)
			if h := c.ls.homes[old]; h != nil {
				_ = h.Close()
				delete(c.ls.homes, old)
			}
		} else if !c.ls.worlds.Rename(old, now) {
			return errors.New(now + " has a Lua state of its own")
		}
		return nil
	}})
	reg(registry.Store{Name: "JavaScript", Quarantine: true, Rename: func(old, now string) error {
		if c.js == nil {
			return nil
		}
		var errs []error
		c.jsWorldRenamed(c.js, old, now, func(what string, err error) {
			if err != nil && what == "JavaScript" {
				errs = append(errs, err)
			} else if err != nil {
				c.rnExtra = append(c.rnExtra, storeNote{what, err})
			}
		})
		return errors.Join(errs...)
	}})
	reg(registry.Store{Name: "HTTP cookies", Quarantine: true, Rename: func(old, now string) error {
		if c.http != nil {
			for p, jar := range c.http.jars {
				if p.World == old {
					delete(c.http.jars, p)
					p.World = now
					c.http.jars[p] = jar
				}
			}
		}
		return nil
	}})

	// packages (their folders, data, settings, grants, activations) and the scripts' databases
	reg(durable(registry.Store{Name: "packages", Rename: func(old, now string) error { return c.pkgManager().RenameWorld(old, now) }}))
	reg(durable(registry.Store{Name: "script databases", Rename: func(old, now string) error {
		data := wpmuHome(c.cfg.HomeDir)
		return renameDir(filepath.Join(data, "db", mpkg.SafeWorld(old)), filepath.Join(data, "db", mpkg.SafeWorld(now)))
	}}))
	reg(durable(registry.Store{Name: "saved element layouts", Rename: func(old, now string) error {
		return renameDir(c.layoutStore(old).dir, c.layoutStore(now).dir)
	}}))
	reg(durable(registry.Store{Name: "extensions", Rename: func(old, now string) error {
		data := wpmuHome(c.cfg.HomeDir)
		if renameWorldKeys(filepath.Join(data, "extensions.json"), mpkg.SafeWorld(old), mpkg.SafeWorld(now), rewriteExtSwitches) {
			c.exts = nil // read again
		}
		return nil
	}}))
	// layouts: the panel-layouts file and the active profile's name
	reg(durable(registry.Store{Name: "layouts", Rename: func(old, now string) error {
		return wm.RenameLayouts(dataDirFor(c.cfg.HomeDir), orStr(old, "_none"), now)
	}}))
	reg(durable(registry.Store{Name: "ledger profile", Rename: func(old, now string) error {
		led := ledger.Open(dataDirFor(c.cfg.HomeDir))
		if p := led.String(ledger.TUI, "worlds", old, "profile"); p != "" {
			_ = led.Set(ledger.TUI, []string{"worlds", now, "profile"}, p)
			_ = led.Set(ledger.TUI, []string{"worlds", old}, nil)
		}
		return nil
	}}))
}

// storeNote is an error a store reports under a label of its own.
type storeNote struct {
	what string
	err  error
}
