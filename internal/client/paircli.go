// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/wpmu/internal/squatter"
)

// pairUsage is wpmu --pair's usage.
const pairUsage = `usage: wpmu --pair [viewer|operator|admin] [time] [--dir <squatter state folder>]
  makes a one-time pairing code for the squatter of a wpmu running on this machine (wpmu --headless
  has no screen for /pair) and prints it with the address to pair with. The time is like 90s, 5m or 1h (5 minutes).
  The role defaults to the running wpmu's squatter_pair_role (admin). --dir is the squatter_dir
  when it is not the data folder's squatter/.`

// PairMain is `wpmu --pair`: a pairing code for a headless engine, written into the squatter's
// state folder, which the running engine reads on every login (squatter.PairOffline). The code is a
// secret shown only on this terminal; it is never logged.
func PairMain(args []string, out, errw io.Writer) int {
	dir := ""
	var words []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Fprintln(out, pairUsage)
			return 0
		case a == "--dir" && i+1 < len(args):
			i++
			dir = args[i]
		case strings.HasPrefix(a, "--dir="):
			dir = strings.TrimPrefix(a, "--dir=")
		default:
			words = append(words, a)
		}
	}
	role, ttl, err := squatter.ParsePairArgs(words)
	if err != nil {
		fmt.Fprintln(errw, "wpmu --pair: "+err.Error())
		fmt.Fprintln(errw, pairUsage)
		return 2
	}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(errw, "wpmu --pair:", err)
			return 1
		}
		dir = squatter.DefaultConfig(home).Dir
	}
	info, running, err := squatter.PairOffline(dir, role, ttl)
	if err != nil {
		fmt.Fprintln(errw, "wpmu --pair:", err)
		return 1
	}
	for _, l := range info.Lines() {
		fmt.Fprintln(out, l)
	}
	if !running {
		fmt.Fprintln(out, "No wpmu is listening with this squatter folder ("+dir+") right now: the code works once one")
		fmt.Fprintln(out, "starts with squatter=on, until it expires.")
	}
	return 0
}

// logSquatter writes the headless engine's squatter state to its log once it settles: where it
// listens and how to pair, or why nothing can attach.
func (c *Client) logSquatter(log *slog.Logger, wait time.Duration) {
	deadline := time.Now().Add(wait)
	var st, addr, fp, why string
	for {
		if c.closed.Load() {
			return
		}
		c.Do(func(in *tfe.Interp) {
			st, addr, fp, why = in.Var(squatter.VarState), in.Var(squatter.VarAddr), in.Var(squatter.VarFingerprint), in.Var(squatter.VarError)
		})
		if st == squatter.StateListening || st == squatter.StateError || time.Now().After(deadline) {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	switch st {
	case squatter.StateListening:
		log.Info("squatter listening: the WaypointMU Client can attach (Squatters, then pair); make a pairing code with `wpmu --pair`",
			"addr", addr, "fingerprint", fp)
	case squatter.StateError:
		log.Warn("squatter failed: nothing can attach", "err", why)
	default:
		log.Info("squatter off: nothing can attach; put /set squatter=on in the rc file to let the WaypointMU Client attach")
	}
}
