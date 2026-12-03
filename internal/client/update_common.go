// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/itsnotyoutoday/wpmu/internal/update"
)

// restartHook is set by the in-place restart support; nil means this build cannot restart in place.
var restartHook func(c *Client, force bool) error

// dataDir is the data folder, where settings and update state live: ~/.wpmu (~/.gtf before the
// rename; see migrateDataDir), %APPDATA%\WaypointMU on Windows, or $WPMU_HOME (paths.go).
func dataDir(home string) string { return dataDirFor(home) }

// legacyDataDir is where gtf kept its data before the rename.
func legacyDataDir(home string) string { return filepath.Join(home, ".gtf") }

// migrateDataDir moves ~/.gtf to ~/.wpmu the first time wpmu runs, when only the old one exists.
// It returns a line for the user, or "" when nothing was moved.
func migrateDataDir(home string) string {
	if home == "" {
		return ""
	}
	old, cur := legacyDataDir(home), dataDir(home)
	if cur != filepath.Join(home, ".wpmu") {
		return "" // $WPMU_HOME, or Windows: gtf never kept its data there
	}
	if _, err := os.Stat(cur); err == nil {
		return ""
	}
	if st, err := os.Stat(old); err != nil || !st.IsDir() {
		return ""
	}
	if err := os.Rename(old, cur); err != nil {
		return "% Could not move " + old + " to " + cur + ": " + err.Error()
	}
	return "% Moved your settings from " + old + " to " + cur + " (wpmu is now wpmu)."
}

// getenv reads the WPMU_ variable name, falling back to the GTF_ name used before the rename.
func getenv(name string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return os.Getenv(legacyEnv(name))
}

// legacyEnv is the GTF_ name of a WPMU_ variable.
func legacyEnv(name string) string {
	if rest, ok := strings.CutPrefix(name, "WPMU_"); ok {
		return "GTF_" + rest
	}
	return name
}

// hasEnvKey reports whether the environment entry e sets name or its legacy GTF_ name.
func hasEnvKey(e, name string) bool {
	return strings.HasPrefix(e, name+"=") || strings.HasPrefix(e, legacyEnv(name)+"=")
}

func exePath() string {
	p, err := os.Executable()
	if err != nil {
		p = os.Args[0]
	}
	return strings.TrimSuffix(p, " (deleted)")
}

// installedLib is the library directory an installer put next to this binary, but only when it
// belongs to this exact version (otherwise the library embedded in the binary is used).
func installedLib(home string) (dir string, rec update.Record, ok bool) {
	d := update.FindLibDir(exePath(), home, os.Getenv)
	if d == "" {
		return "", rec, false
	}
	rec, err := update.LoadRecord(d)
	if err != nil {
		return "", rec, false
	}
	return d, rec, true
}

// updateArgs are the parsed options of /update and gtf --update.
type updateArgs struct {
	install, restart bool
	channel          string // "" = use the setting
	check            string // "", "on", "off"
	bad              string
}

func parseUpdateArgs(words []string) updateArgs {
	var a updateArgs
	for _, w := range words {
		w = strings.TrimLeft(w, "-")
		switch {
		case w == "y" || w == "yes" || w == "install":
			a.install = true
		case w == "r" || w == "restart":
			a.restart, a.install = true, true
		case strings.HasPrefix(w, "channel="), strings.HasPrefix(w, "c="):
			a.channel = w[strings.IndexByte(w, '=')+1:]
		case strings.HasPrefix(w, "check="):
			a.check = strings.ToLower(w[strings.IndexByte(w, '=')+1:])
		case w == "":
		default:
			a.bad = w
		}
	}
	return a
}

// applySettings stores -channel= and -check= and returns the settings to use.
func applySettings(home string, a updateArgs, say func(string)) update.Settings {
	path := update.ConfigPath(dataDir(home))
	s, err := update.Load(path)
	if err != nil {
		say("% " + err.Error())
	}
	changed := false
	if a.channel != "" {
		if !update.ValidChannel(a.channel) {
			say(fmt.Sprintf("%% update: unknown channel %q (use %q or %q)", a.channel, update.ChannelStable, update.ChannelPrerelease))
		} else {
			s.UpdateChannel, changed = a.channel, true
		}
	}
	switch a.check {
	case "on":
		s.UpdateCheck, changed = true, true
	case "off":
		s.UpdateCheck, changed = false, true
	}
	if changed {
		if err := s.Save(path); err != nil {
			say("% update: cannot save settings: " + err.Error())
		} else {
			say(fmt.Sprintf("%% update: following the %s channel; daily check %s.", s.UpdateChannel, map[bool]string{true: "on", false: "off"}[s.UpdateCheck]))
		}
	}
	return s
}
