// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// libs.go: script libraries live outside the binary (waypointmu ruling R6).
//
// The TinyFugue library (tf-lib) is found, in order:
//  1. -L<dir>
//  2. $TFLIBDIR (as TinyFugue)
//  3. the library an installer put next to this binary (<prefix>/lib/wpmu/tf, from the release archive)
//  4. <exe>/../share/waypointmu/libs/tf-lib (bundled by a package manager)
//  5. ~/.wpmu/libs/tf-lib/<version>/, downloaded by `wpmu --fetch-libs` or the first-run prompt
//     and recorded in ~/.wpmu/libs.lock
//
// wpmu's own scripts (wpmu-lib: identity.tf, layout.tf, squatcap.tf, startup.tf) are versioned
// with wpmu itself, so they ship in wpmu's release archive (<prefix>/lib/wpmu/wpmu) rather than as
// a separate download; $WPMU_LIBDIR (a directory holding wpmu/) points at another copy, e.g. the
// repository's gtflib/ during development.

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/itsnotyoutoday/waypointmu/fetch"
	"github.com/itsnotyoutoday/waypointmu/pkg"
)

// libNeeds are the libraries this wpmu works with (tf-lib first: findTFLib reads libNeeds[0]):
// the TinyFugue library, the CMCP 0.2 client extension (the default CMCP client), the UI API it
// and other JavaScript draw with, and Mudlet's Lua library for lua_mode=mudlet. Each is a signed
// release of waypointmu-libs listed in the registry.
var libNeeds = []pkg.Need{
	{ID: "tf-lib", Range: "^5.0.8"},
	{ID: cmcpExtID, Range: "^0.3.0"},
	{ID: "wpmu-ui", Range: "^0.1.0"},
	{ID: mudletLuaID, Range: "^4.22.0"},
}

// libPresent reports whether a needed library is already reachable by the lookup wpmu uses for it
// (an -L or environment override, the installer's library folder, a bundled copy or ~/.wpmu/libs).
func libPresent(cfg Config, id string) bool {
	switch id {
	case "tf-lib":
		return findTFLib(cfg) != ""
	case mudletLuaID:
		_, ok := findMudletLua(cfg.HomeDir, "")
		return ok
	default:
		_, ok := findScriptLib(cfg.HomeDir, id)
		return ok
	}
}

// missingNeeds are the libNeeds not found anywhere wpmu looks.
func missingNeeds(cfg Config) []pkg.Need {
	var out []pkg.Need
	for _, n := range libNeeds {
		if !libPresent(cfg, n.ID) {
			out = append(out, n)
		}
	}
	return out
}

func wpmuHome(home string) string {
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, ".wpmu")
}

func newLibs(home string) *pkg.Libs {
	var bundled []string
	if exe := exePath(); exe != "" {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		bundled = append(bundled, filepath.Join(filepath.Dir(exe), "..", "share", "waypointmu", "libs"))
	}
	h := wpmuHome(home)
	return &pkg.Libs{
		Home:    h,
		Bundled: bundled,
		Fetch:   fetch.New(fetch.Config{CacheDir: filepath.Join(h, "cache", "fetch"), UserAgent: "wpmu/" + Version}),
	}
}

// findTFLib returns the tf library directory, or "" when none is installed.
func findTFLib(cfg Config) string {
	if cfg.LibDir != "" {
		return cfg.LibDir
	}
	if d := os.Getenv("TFLIBDIR"); d != "" {
		return d
	}
	if d, rec, ok := installedLib(cfg.HomeDir); ok && rec.Version == Version {
		if st, err := os.Stat(filepath.Join(d, "tf", "stdlib.tf")); err == nil && !st.IsDir() {
			return filepath.Join(d, "tf")
		}
	}
	if f, ok := newLibs(cfg.HomeDir).Find(libNeeds[0]); ok {
		return f.Dir
	}
	return ""
}

// libsMissingNote is shown when the tf library is not installed.
const libsMissingNote = "% The TinyFugue library (tf-lib) is not installed, so TF compatibility is limited. Run `wpmu --fetch-libs` to download it."

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KiB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}

// describe lists the libraries about to be downloaded: a notice, not a licence agreement.
func describe(w io.Writer, miss []pkg.Missing) {
	fmt.Fprintln(w, "wpmu needs these libraries, which are not part of the program:")
	for _, m := range miss {
		fmt.Fprintf(w, "  %s %s  %s  licence: %s\n      from %s\n", m.Need.ID, m.Release.Version, humanSize(m.Release.Size), m.Release.Licence, m.Release.URL)
	}
	fmt.Fprintln(w, "Each is checked against the WaypointMU registry signature and its sha256 before it is installed under ~/.wpmu/libs.")
}

func install(ctx context.Context, w io.Writer, l *pkg.Libs, miss []pkg.Missing) error {
	for _, m := range miss {
		f, err := l.Install(ctx, m)
		if err != nil {
			return fmt.Errorf("%s: %w", m.Need.ID, err)
		}
		fmt.Fprintf(w, "installed %s %s in %s\n", f.ID, f.Version, f.Dir)
	}
	return nil
}

func askYes(in io.Reader, w io.Writer, q string) bool {
	fmt.Fprint(w, q)
	line, _ := bufio.NewReader(in).ReadString('\n')
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "" || a == "y" || a == "yes"
}

// FetchLibsMain is `wpmu --fetch-libs [--yes]`.
func FetchLibsMain(args []string, in io.Reader, out io.Writer) int {
	yes := false
	for _, a := range args {
		switch strings.TrimLeft(a, "-") {
		case "y", "yes":
			yes = true
		default:
			fmt.Fprintln(out, "usage: wpmu --fetch-libs [--yes]")
			return 2
		}
	}
	l := newLibs("")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	miss, err := l.Resolve(ctx, libNeeds)
	if err != nil {
		fmt.Fprintln(out, "wpmu: cannot fetch libraries:", err)
		return 1
	}
	if len(miss) == 0 {
		fmt.Fprintln(out, "wpmu: every library is installed")
		return 0
	}
	describe(out, miss)
	if !yes && !askYes(in, out, "Download now? [Y/n] ") {
		fmt.Fprintln(out, "Nothing downloaded.")
		return 1
	}
	if err := install(ctx, out, l, miss); err != nil {
		fmt.Fprintln(out, "wpmu:", err)
		return 1
	}
	return 0
}

// declinedFile records that the user said no at the first-run prompt, so it is not asked on every start.
func declinedFile(home string) string { return filepath.Join(wpmuHome(home), "libs.declined") }

// firstRunLibs runs before the terminal UI starts: when a needed library is missing everywhere
// wpmu looks, it lists what would be downloaded and asks. Network errors leave wpmu running
// (limited TF compatibility without tf-lib; the built-in CMCP client without cmcp-0.2).
func firstRunLibs(cfg Config, in io.Reader, out io.Writer) {
	needs := missingNeeds(cfg)
	if len(needs) == 0 {
		return
	}
	if _, err := os.Stat(declinedFile(cfg.HomeDir)); err == nil {
		return
	}
	l := newLibs(cfg.HomeDir)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	miss, err := l.Resolve(ctx, needs)
	if err != nil {
		fmt.Fprintln(out, "wpmu: cannot reach the library registry:", err)
		return
	}
	if len(miss) == 0 {
		return
	}
	describe(out, miss)
	if !askYes(in, out, "Download now? [Y/n] ") {
		os.MkdirAll(wpmuHome(cfg.HomeDir), 0o755)
		os.WriteFile(declinedFile(cfg.HomeDir), []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644)
		fmt.Fprintln(out, "Not downloaded; run `wpmu --fetch-libs` later.")
		return
	}
	if err := install(ctx, out, l, miss); err != nil {
		fmt.Fprintln(out, "wpmu:", err)
	}
}

// checkLibs reports installed libraries whose files no longer match libs.lock.
func checkLibs(home string) []string {
	probs, err := newLibs(home).Check()
	if err != nil {
		return []string{"% libs.lock: " + err.Error()}
	}
	var out []string
	for _, p := range probs {
		out = append(out, fmt.Sprintf("%% Library %s: %s is %s; run `wpmu --fetch-libs` after removing ~/.wpmu/libs/%s to reinstall it.", p.ID, p.Path, p.Why, p.ID))
	}
	return out
}
