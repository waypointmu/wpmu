// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/waypointmu/waypointmu/lang/tf/boot"
	"github.com/waypointmu/waypointmu/pkg"

	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/wpmu/internal/registry"
	"github.com/waypointmu/wpmu/internal/ui"
)

// The new process's side of /restart (restart.go has the old process's).

// startRestored begins the restored client: the sockets are resumed (they
// were adopted paused, so nothing has been read yet), a partial line gets its
// prompt timer back, sessions the old process could not carry are connected
// again, and the carried alert gets its remaining time.
func (c *Client) startRestored() {
	c.Post(func(in *tfe.Interp) {
		// the portal's "coming out" (portal.go), before the sockets resume: what the games send
		// meanwhile waits in them and is shown right after
		c.termCheck() // first: the restored /set color_depth is what it draws with
		c.portalComeOut()
		c.restartScripts() // before the sockets resume, so that scripts see what arrived meanwhile
		for _, s := range c.order() {
			if s.conn == nil {
				continue
			}
			c.startPump(s, s.conn)
			c.gmcpResume(s)
			if s.resizeAfterRestore {
				s.resizeAfterRestore = false
				s.resize(c.ui.W, c.ui.H) // the window changed size while we were away
			}
			s.conn.Resume()
			s.rearmPartial()
		}
		for _, rc := range c.reconnect {
			w, ok := in.World(rc.world)
			if !ok {
				continue
			}
			o := rc.opts
			o.Foreground, o.Background = rc.wasFg, !rc.wasFg
			rs := c.sess(registry.SockName(rc.world, max(rc.ord, 1)))
			if rs == nil {
				continue
			}
			c.echoTo(rs.scr, "", "% Reconnecting "+registry.DefaultLabel(rc.world, max(rc.ord, 1))+" after /restart ("+rc.reason+").")
			c.withWorld(rs, func() { _ = c.connectOrd(w, o, rc.ord) })
		}
		c.reconnect = nil
		if c.alert != nil && c.pendingAlert > 0 {
			id := c.alertSeq
			time.AfterFunc(c.pendingAlert, func() {
				c.Post(func(*tfe.Interp) {
					if c.alertSeq == id && c.alert != nil {
						c.clearAlert()
						c.scheduleRender()
					}
				})
			})
		}
		c.ui.Redraw()
		c.afterTask()
	})
}

// discardRestored drops a client that was built only to rehearse a restart:
// adopted sockets are released without ending anything.
func (c *Client) discardRestored() {
	c.doneOnce.Do(func() { close(c.done) })
	c.closed.Store(true)
	for _, s := range c.order() {
		if s.conn != nil {
			s.conn.Discard()
		}
	}
	c.run.Close()
}

// Abandon stops this client WITHOUT closing its connections or touching the
// terminal: what exec does to the old process. A test hook for the exec uses it.
func (c *Client) Abandon() {
	c.doneOnce.Do(func() { close(c.done) })
	c.closed.Store(true)
	for _, s := range c.order() {
		if s.cancel != nil {
			s.cancel()
		}
	}
	if c.sq != nil {
		c.sq.sq.Abandon() // what exec does to the listener and the clients' sockets
	}
	go c.run.Close() // asynchronous: it may be called from the runner goroutine itself
}

// fetchStdLib downloads and installs the signed standard library, with every check --fetch-libs makes.
func fetchStdLib(limit time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	l := newLibSource("")
	miss, err := l.Resolve(ctx, []pkg.Need{needFor(boot.LibID)})
	if err != nil {
		return err
	}
	return install(ctx, io.Discard, l, miss)
}

// ProbeMain is the rehearsal child (see spawnProbe): it reads the state file,
// builds the whole client from it with the sockets adopted paused and a
// terminal that discards everything, lets all of it go, and reports "ok" (or
// "error: ...") on the report descriptor. It returns the exit status.
func ProbeMain(spec *RestoreSpec, cfg Config) int {
	report := func(msg string) {
		if spec.ReadyFD >= 0 {
			f := os.NewFile(uintptr(spec.ReadyFD), "ready")
			fmt.Fprintln(f, msg)
			f.Close()
		}
	}
	r, err := LoadRestoration(*spec)
	if err != nil {
		report("error: " + err.Error())
		return 1
	}
	// the program carries no standard library: it must be here before anything moves to it
	seedShippedLibs(cfg)
	var fetchErr error
	if !cfg.Mode.Safe && stdLibDir(cfg) == "" {
		// /update in the releases up to 0.5.0-beta.1 installs the program without the libraries packed beside it
		// less than the old process waits for the report: it kills a child that is late
		fetchErr = fetchStdLib(restartTimeout(cfg) * 3 / 4)
	}
	if !cfg.Mode.Safe && stdLibDir(cfg) == "" {
		exe := exePath()
		why := "could not be used after its download"
		if fetchErr != nil {
			why = "could not be downloaded: " + fetchErr.Error()
		}
		report("error: the standard library (" + boot.LibID + " 0.2 or newer) is not installed and " + why + "; run `" + exe + " --fetch-libs`, then /restart again")
		return 1
	}
	if r.Full() {
		report("ok") // nothing to restore; building a fresh client here would run the startup files
		return 0
	}
	cfg.Term, cfg.Keys, cfg.Resized, cfg.Suspend = ui.Sink{W: max(r.term.W, 20), H: max(r.term.H, 5)}, nil, nil, nil
	cfg.Restore = r
	c, err := New(cfg)
	if err != nil {
		report("error: " + err.Error())
		return 1
	}
	c.discardRestored()
	report("ok")
	return 0
}
