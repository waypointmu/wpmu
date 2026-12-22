// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// relaymaps.go: the relay's lookup maps, declared in TF. /relaymap declares a map. Each source has a
// cache; refreshes run on worker goroutines and their results come back through Post, so the
// engine loop never waits on a backend. The TF functions read only the cache:
//
//   relay_count(users), relay_field(users, row, column), relay_state(users)
//
// The relay's own logins still read relay_users_file; the declared maps drive these views and
// /relaymap -q until the bridge reads through the cache too.

import (
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu/internal/relay"
)

// relayMaps is one client's lookup state: the maps, the cache of the users source, and the refresh
// timer. gen changes whenever maps are cleared or redeclared, so an old timer stops itself.
type relayMaps struct {
	roles    *relay.MapRegistry // accounts, policy, worlds, ...: what the relay looks up and sends (relayshapes.go)
	set      *relay.MapSet
	cache    *relay.Cache
	interval time.Duration // how often each source is refreshed in the background
	gen      atomic.Uint64
}

const defaultRelayRefresh = 30 * time.Second

// installRelayMaps registers /relaymap and the source functions.
func (c *Client) installRelayMaps() {
	if c.relayMaps == nil {
		c.relayMaps = &relayMaps{
			roles:    relay.NewMapRegistry(),
			set:      relay.NewMapSet("users"),
			cache:    relay.NewCache(5 * time.Minute),
			interval: defaultRelayRefresh,
		}
	}
	in := c.in
	in.RegisterCommand("relaymap", c.cmdRelayMap)
	in.RegisterFunction("relay_count", func(_ *gtfparser.Interp, a []gtfparser.Value) (gtfparser.Value, error) {
		if len(a) != 1 {
			return gtfparser.Int(0), fmt.Errorf("relay_count needs one source name")
		}
		rows, err := c.relaySource(a[0].String())
		if err != nil {
			return gtfparser.Int(0), err
		}
		return gtfparser.Int(int64(len(rows))), nil
	})
	in.RegisterFunction("relay_field", func(_ *gtfparser.Interp, a []gtfparser.Value) (gtfparser.Value, error) {
		if len(a) != 3 {
			return gtfparser.Str(""), fmt.Errorf("relay_field needs source, row and column")
		}
		rows, err := c.relaySource(a[0].String())
		if err != nil {
			return gtfparser.Str(""), err
		}
		row, err := strconv.Atoi(a[1].String())
		if err != nil || row < 1 || row > len(rows) {
			return gtfparser.Str(""), fmt.Errorf("relay_field: row %s is not in 1..%d", a[1].String(), len(rows))
		}
		v, ok := relay.Field(rows[row-1], a[2].String(), time.Now())
		if !ok {
			return gtfparser.Str(""), fmt.Errorf("relay_field: no column %q (columns: %s)", a[2].String(), strings.Join(relay.Columns, " "))
		}
		return gtfparser.Str(v), nil
	})
	in.RegisterFunction("relay_state", func(_ *gtfparser.Interp, a []gtfparser.Value) (gtfparser.Value, error) {
		if len(a) != 1 {
			return gtfparser.Str(""), fmt.Errorf("relay_state needs one source name")
		}
		if _, err := c.relaySource(a[0].String()); err != nil {
			return gtfparser.Str(""), err
		}
		_, _, state, _, _ := c.relayMaps.cache.Snapshot(time.Now())
		return gtfparser.Str(state.String()), nil
	})
}

// relaySource is the cached rows of a source, or an error saying why it cannot be read. It never
// touches a backend: a map that is slow or down shows as a state, not as a wait.
func (c *Client) relaySource(name string) ([]relay.Player, error) {
	if name != c.relayMaps.set.Source() {
		return nil, fmt.Errorf("no relay source %q (sources: %s)", name, c.relayMaps.set.Source())
	}
	if len(c.relayMaps.set.Maps()) == 0 {
		return nil, fmt.Errorf("relay source %q has no map: /relaymap %s json:FILE", name, name)
	}
	rows, _, _, _, _ := c.relayMaps.cache.Snapshot(time.Now())
	return rows, nil
}

// refreshRelayMaps fetches every map of the users source on a worker goroutine, then posts the
// result to the engine. A refresh that fails keeps the last good rows (the cache records it).
// It also schedules the next refresh, unless the maps were cleared meanwhile.
func (c *Client) refreshRelayMaps() {
	rm := c.relayMaps
	gen := rm.gen.Load()
	maps := rm.set.Maps()
	go func() {
		var rows []relay.Player
		var err error
		if len(maps) == 0 {
			err = fmt.Errorf("no map")
		} else {
			// The first map that fetches is the source's rows (the search order's first answer).
			rows, err = maps[0].Fetch()
		}
		c.Post(func(in *gtfparser.Interp) {
			if rm.gen.Load() != gen {
				return // cleared or redeclared since this refresh started
			}
			if err != nil {
				rm.cache.Fail(err)
			} else if rm.cache.Set(rows, time.Now()) {
				c.relayCountChanged(len(rows))
			}
			c.scheduleRelayRefresh(gen)
		})
	}()
}

// scheduleRelayRefresh queues the next refresh of generation gen.
func (c *Client) scheduleRelayRefresh(gen uint64) {
	rm := c.relayMaps
	time.AfterFunc(rm.interval, func() {
		if rm.gen.Load() == gen {
			c.Post(func(*gtfparser.Interp) {
				if rm.gen.Load() == gen {
					c.refreshRelayMaps()
				}
			})
		}
	})
}

// relayCountChanged mirrors the users count into a TF variable, on the engine goroutine.
func (c *Client) relayCountChanged(n int) {
	c.in.SetVar("relay_users_count", strconv.Itoa(n))
}

// cmdRelayMap: /relaymap NAME TYPE:TABLE declares a map; /relaymap -l lists them with the cache
// state; /relaymap -q NAME KEY looks KEY up in the cache; /relaymap -r NAME refreshes now;
// /relaymap -c removes the maps.
func (c *Client) cmdRelayMap(_ *gtfparser.Interp, args string) gtfparser.Value {
	rm := c.relayMaps
	if c.cmdRoleMap(args) {
		return gtfparser.Int(1)
	}
	f := strings.Fields(args)
	usage := "% usage: /relaymap [-k KEYVAR] [-s QUERYVAR] NAME TYPE:TABLE  |  /relaymap -l  |  /relaymap -q NAME KEY  |  /relaymap -r NAME  |  /relaymap -c"
	// -k names the TF variable holding a secret (an API key or a connection string) and -s the one
	// holding a SELECT. The values are read here, on the engine, and kept by the map; the spec never
	// shows them.
	var opt relay.DeclOpts
	for len(f) >= 2 && (f[0] == "-k" || f[0] == "-s") {
		val := c.in.Var(f[1])
		if f[0] == "-k" {
			opt.Key = val
		} else {
			opt.Query = val
		}
		f = f[2:]
	}
	if len(f) == 0 {
		c.out(usage)
		return gtfparser.Int(0)
	}
	switch f[0] {
	case "-l":
		maps := rm.set.Maps()
		_, _, state, age, lastErr := rm.cache.Snapshot(time.Now())
		if len(maps) == 0 {
			c.out("% relaymap: no maps declared for " + rm.set.Source())
		}
		for i, m := range maps {
			c.out(fmt.Sprintf("%% %d  %s  (%s)  cache %s, %s old", i+1, m.Spec, m.Kind, state, age.Round(time.Second)))
		}
		if lastErr != "" {
			c.out("% last refresh failed: " + lastErr + " (the cache keeps the last good rows)")
		}
		return gtfparser.Int(1)
	case "-c":
		rm.gen.Add(1)
		rm.set.Clear()
		c.relayDecls = nil
		c.out("% relaymap: maps cleared")
		return gtfparser.Int(1)
	case "-r":
		if len(f) != 2 || f[1] != rm.set.Source() {
			c.out(usage)
			return gtfparser.Int(0)
		}
		c.refreshRelayMaps()
		c.out("% relaymap: refreshing " + rm.set.Source())
		return gtfparser.Int(1)
	case "-q":
		if len(f) != 3 {
			c.out(usage)
			return gtfparser.Int(0)
		}
		if f[1] != rm.set.Source() {
			c.out(fmt.Sprintf("%% relaymap: no source %q (sources: %s)", f[1], rm.set.Source()))
			return gtfparser.Int(0)
		}
		c.relayLookup(f[2])
		return gtfparser.Int(1)
	}
	if len(f) != 2 {
		c.out(usage)
		return gtfparser.Int(0)
	}
	if f[0] != rm.set.Source() {
		c.out(fmt.Sprintf("%% relaymap: no source %q (sources: %s)", f[0], rm.set.Source()))
		return gtfparser.Int(0)
	}
	m, err := relay.DeclareMap(f[1], c.cfg.HomeDir, opt)
	if err != nil {
		c.out("% relaymap: " + err.Error())
		return gtfparser.Int(0)
	}
	rm.set.Add(m)
	c.keepRelayDecl(rm.set.Source(), args)
	c.out("% relaymap: " + rm.set.Source() + " + " + m.Spec)
	c.refreshRelayMaps()
	return gtfparser.Int(1)
}

// relayLookup answers a key from the cache, on the engine, without waiting on any backend.
func (c *Client) relayLookup(key string) {
	rows, _, state, _, _ := c.relayMaps.cache.Snapshot(time.Now())
	for _, p := range rows {
		if p.Name == key {
			var parts []string
			for _, col := range relay.Columns {
				v, _ := relay.Field(p, col, time.Now())
				parts = append(parts, col+"="+v)
			}
			c.out("% found (cache " + state.String() + "): " + strings.Join(parts, " "))
			return
		}
	}
	if state == relay.StateFailing {
		c.out("% not in the cache, and the last refresh failed: temporary failure, not a verdict")
		return
	}
	c.out("% not found (cache " + state.String() + ")")
}
