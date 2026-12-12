//go:build !pkgbuild

// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/ledger"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu/internal/update"
)

// /update checks the GitHub releases for a newer wpmu and, with -y, installs it (binary and library
// directory together, checksum-verified; see docs/INSTALL.md).
//
//	/update              say whether a newer version exists
//	/update -y           install it (the running wpmu keeps going until it is restarted)
//	/update -y -r        install it and restart in place, keeping connections open (when supported)
//	/update -channel=stable|prerelease      which releases to follow
//	/update -check=on|off                   the once-a-day check at startup
//
// "wpmu --update [-y]" does the same from a shell, without starting the client (use it with sudo for
// a system-wide install).

// newUpdater builds the updater for the running binary.
func newUpdater(home string) *update.Updater {
	u := &update.Updater{
		Client:  &update.Client{HTTP: &http.Client{Timeout: 60 * time.Second}, API: getenv("WPMU_UPDATE_API"), Web: getenv("WPMU_UPDATE_WEB"), Repo: getenv("WPMU_UPDATE_REPO")},
		Version: Version,
		ExePath: exePath(),
		GOOS:    runtime.GOOS,
		GOARCH:  runtime.GOARCH,
	}
	if d, rec, ok := installedLib(home); ok {
		u.LibDir, u.Rec = d, rec
	}
	return u
}

func (c *Client) cmdUpdate(in *gtfparser.Interp, args string) gtfparser.Value {
	a := parseUpdateArgs(strings.Fields(args))
	if a.bad != "" {
		in.Warn("update: unknown option -" + a.bad + " (use -y, -r, -channel=stable|prerelease, -check=on|off)")
		return gtfparser.Int(0)
	}
	home := c.cfg.HomeDir
	s := applySettings(home, a, c.echoLine)
	u := newUpdater(home)
	if u.Version == "" {
		in.Warn("update: unknown running version")
		return gtfparser.Int(0)
	}
	c.echoLine("% Checking for updates ...")
	type ran struct {
		res update.Result
		out string
	}
	asyncNet(c.run, func(ctx context.Context) (ran, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		var out strings.Builder
		res, err := u.Run(ctx, s.UpdateChannel, a.install, &out)
		return ran{res, out.String()}, err
	}, func(r ran, err error) {
		res := r.res
		{
			for ln := range strings.SplitSeq(strings.TrimRight(r.out, "\n"), "\n") {
				if ln != "" {
					c.echoLine("% " + ln)
				}
			}
			if err != nil {
				c.echoLine("% update: " + err.Error())
				if update.IsPermission(err) || strings.Contains(err.Error(), "permission denied") {
					c.echoLine("% " + update.PermissionHint(u.ExePath))
				}
				c.afterTask()
				return
			}
			if res.Applied {
				switch {
				case a.restart && restartHook != nil:
					c.echoLine("% Restarting into wpmu " + res.Latest + " (connections stay open) ...")
					if rerr := restartHook(c, false); rerr != nil {
						c.echoLine("% restart: " + rerr.Error())
					}
				case a.restart:
					c.echoLine("% This build cannot restart in place; quit wpmu and start it again to use " + res.Latest + ".")
				case restartHook != nil:
					c.echoLine("% Type /restart to switch to " + res.Latest + " without dropping connections.")
				default:
					c.echoLine("% Quit wpmu and start it again to use " + res.Latest + ".")
				}
			}
			c.announceLibs() // a new client may come with newer libraries: say so, do not download
			c.afterTask()
		}
	})
	return gtfparser.Int(1)
}

// startUpdateCheck says at startup when a newer version is known, and once a day asks GitHub.
// It never blocks the client and stays silent when offline.
func (c *Client) startUpdateCheck() {
	if !c.cfg.Interactive || c.cfg.NoUpdateCheck || getenv("WPMU_NO_UPDATE_CHECK") != "" {
		return
	}
	home := c.cfg.HomeDir
	if _, err := update.ParseVersion(Version); err != nil {
		return
	}
	s, _ := update.Load(update.ConfigPath(dataDir(home)))
	if !s.UpdateCheck {
		return
	}
	st, saveState := updateState(home)
	managed := newUpdater(home).Managed()
	notice := func(v string) {
		if managed {
			c.echoLine(fmt.Sprintf("%% wpmu %s is available (you have %s). Ask your system administrator to upgrade the wpmu package.", v, Version))
			return
		}
		c.echoLine(fmt.Sprintf("%% wpmu %s is available (you have %s). Type /update for details, /update -y to install it.", v, Version))
	}
	if v := st.AvailableFor(Version); v != "" {
		notice(v)
	}
	if !st.Due(time.Now()) {
		return
	}
	u := newUpdater(home)
	asyncNet(c.run, func(ctx context.Context) (update.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		res, _, err := u.Check(ctx, s.UpdateChannel)
		if ctx.Err() != nil {
			return res, ctx.Err() // cancelled (the client closed): not a check, nothing recorded
		}
		next := update.State{LastCheck: time.Now().UnixMilli()}
		if err == nil && res.Newer {
			next.Available = res.Latest
		}
		saveState(next)
		return res, err
	}, func(res update.Result, err error) {
		if err == nil && res.Newer && st.Available != res.Latest {
			notice(res.Latest)
			c.afterTask()
		}
	})
}

// RunUpdateCLI implements "wpmu --update [-y] [-channel=...]": it needs no terminal.
func RunUpdateCLI(args []string) int {
	home, _ := os.UserHomeDir()
	if h := os.Getenv("HOME"); h != "" {
		home = h
	}
	a := parseUpdateArgs(args)
	if a.bad != "" {
		fmt.Fprintln(os.Stderr, "wpmu --update: unknown option -"+a.bad)
		return 2
	}
	s := applySettings(home, a, func(t string) { fmt.Println(strings.TrimPrefix(t, "% ")) })
	u := newUpdater(home)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	res, err := u.Run(ctx, s.UpdateChannel, a.install, os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "wpmu --update:", err)
		if update.IsPermission(err) || strings.Contains(err.Error(), "permission denied") {
			if code, did := offerElevation("Updating wpmu", u.ExePath, append([]string{"--update"}, args...), os.Stdin, os.Stdout); did {
				return code
			}
			fmt.Fprintln(os.Stderr, update.PermissionHint(u.ExePath))
		}
		return 1
	}
	if res.Applied {
		fmt.Println("Running wpmu sessions keep the old version until restarted (/restart keeps connections open).")
	}
	return 0
}

// updateState is the remembered result of the last update check: tui.update in the ledger both
// clients share (~/.wpmu/state.json; waypointmu docs/design/08), else, for one release, the
// update-state.json of earlier versions. save writes it to the ledger.
func updateState(home string) (update.State, func(update.State)) {
	led := ledger.Open(dataDir(home))
	st := update.State{LastCheck: led.Int(ledger.TUI, "update", "lastCheck") * 1000, Available: led.String(ledger.TUI, "update", "available")}
	if _, ok := led.Get(ledger.TUI, "update"); !ok {
		st = update.LoadState(update.StatePath(dataDir(home)))
	}
	return st, func(n update.State) {
		_ = led.Set(ledger.TUI, []string{"update"}, map[string]any{"lastCheck": n.LastCheck / 1000, "available": n.Available})
	}
}
