// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"os"

	"github.com/waypointmu/waypointmu/clirun"
	"github.com/waypointmu/waypointmu/lang/tf/boot"
)

// cliEnv is the process as a shell entry point sees it.
func cliEnv(cfg Config) clirun.Env {
	st, err := os.Stdin.Stat()
	return clirun.Env{Home: wpmuHome(cfg.HomeDir), Stdin: os.Stdin, StdinTTY: err != nil || st.Mode()&os.ModeCharDevice != 0,
		Stdout: os.Stdout, Stderr: os.Stderr}
}

// RunMain is `wpmu --run [--allow <perm>]... <file> [args...]`: a script's main, with no client.
func RunMain(cfg Config, args []string) int { return clirun.RunFile(cliEnv(cfg), args) }

// PkgMain is `wpmu --pkg [--allow <perm>]... <package> [command] [args...]`: a package's shell
// entry point, with no client.
func PkgMain(cfg Config, args []string) int { return clirun.RunPackage(cliEnv(cfg), args) }

// shellEntry finds --run or --pkg when it is the first argument or follows only boot flags (--safe
// and the like), and says where it is: what comes after belongs to the script or the package.
func shellEntry(args []string) (kind string, at int) {
	var flags boot.Mode
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--run" || a == "--pkg" {
			return a, i
		}
		next := ""
		if i+1 < len(args) {
			next = args[i+1]
		}
		ok, used := flags.Flag(a, next)
		if !ok {
			return "", 0
		}
		if used {
			i++
		}
	}
	return "", 0
}
