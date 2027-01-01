// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// libs.go: script libraries.
//
// No TF script is part of the program. The standard library is cairn-gtf, which holds the engine's
// gtflib and WaypointMU's parts over it; it is installed and updated like any library (shipped
// beside the program, or fetched). -L<dir> or, in developer mode, $GTFLIB names another folder.
// TinyFugue's library (tf-lib) and cairn-tf are not used: an installed copy stays on disk and is
// never loaded.
//
// Every library is a signed release from the registry, cairn-gtf and the help first.
//
// wpmu's own scripts (wpmu-lib: identity.tf, layout.tf, squatcap.tf, startup.tf) are versioned
// with wpmu itself, so they ship in wpmu's release archive (<prefix>/lib/wpmu/wpmu) rather than as
// a separate download; $WPMU_LIBDIR (a directory holding wpmu/) points at another copy, e.g. the
// repository's gtflib/ during development.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"github.com/waypointmu/waypointmu/lang/tf/boot"
	"github.com/waypointmu/waypointmu/ledger"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/pkg"
)

// libNeeds are the libraries this wpmu works with: WaypointMU's library and the help, and
// Mudlet's Lua library for lua_mode=mudlet. Each is a signed release of waypointmu-libs listed in
// the registry. cairn-gtf and the help are offered at start; the others are on demand
// (onDemandLibs).
var libNeeds = []pkg.Need{
	{ID: boot.LibID, Range: "^0.2.0"}, // cairn-gtf: the whole standard library and the boot layer (boot.go); 0.2 is the first that holds gtflib
	// help: the help topics (help.go). A floor, never a ceiling: the first help that documents every wpmu command; any newer is
	// accepted. Raise it when a command is added (testdata/libs/help is that release; TestEveryCommandHasAHelpPage reads testdata/libs-next/help, the next one).
	{ID: helpLibID, Range: ">=" + helpMinVersion},
	{ID: mudletLuaID, Range: "^5.1.2", OnDemand: true}, // 5.1.2: Mudlet 5.1.2 with its translations
}

// onDemandLibs are fetched only when a feature first needs them, never offered at start
// (waypointmu docs/design/25 4.5): mudlet-lua, when a Mudlet package or lua_mode=mudlet needs it.
// Nothing in wpmu's core needs them at every start.
var onDemandLibs = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range libNeeds {
		m[n.ID] = n.OnDemand
	}
	return m
}()

// startNeeds are the libNeeds offered at start and fetched by a plain `wpmu --fetch-libs`.
func startNeeds() []pkg.Need { return pkg.StartNeeds(libNeeds) }

// wpmu is a WaypointMU client: it also takes the libraries that target waypointmu-client at its release.
func init() { pkg.SetClientVersion(Version) }

// libPresent reports whether a needed library is already reachable by the lookup wpmu uses for it
// (an -L or environment override, the installer's library folder, a bundled copy or ~/.wpmu/lib).
func libPresent(cfg Config, id string) bool {
	switch id {
	case mudletLuaID:
		_, ok := findMudletLua(cfg.HomeDir, "")
		return ok
	case boot.LibID:
		_, ok := findCairn(cfg.HomeDir)
		return ok
	case helpLibID:
		_, ok := findHelp(cfg.HomeDir)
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

// seedShippedLibs installs the libraries that came with the program (the .mudcpk files in its libs
// folder, waypointmu/pkg's shipped.go) into the data folder when it has none, or an older one, so a
// fresh install has nothing to download. What the user downloaded is never replaced. It returns a
// line about what could not be installed ("" when nothing failed), which the client shows: stderr
// is covered by the screen as soon as it starts.
func seedShippedLibs(cfg Config) string {
	var archives [][]byte
	for _, sp := range pkg.ReadShipped() {
		for _, n := range libNeeds {
			if sp.ID == pkg.LibNamespace+n.ID {
				archives = append(archives, sp.Data)
			}
		}
	}
	if len(archives) == 0 {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	l := newLibs(cfg.HomeDir)
	if _, err := l.InstallShipped(ctx, archives); err == nil {
		return ""
	}
	// one that cannot be installed stops the whole set: take them one at a time, so the others go in
	var failed []string
	for _, a := range archives {
		if _, err := l.InstallShipped(ctx, [][]byte{a}); err != nil {
			failed = append(failed, err.Error())
		}
	}
	if len(failed) == 0 {
		return ""
	}
	note := "some libraries that came with wpmu could not be installed: " + strings.Join(failed, "; ")
	fmt.Fprintln(os.Stderr, "wpmu:", note)
	return "% " + note
}

// wpmuHome is the data folder (~/.wpmu; %APPDATA%\WaypointMU on Windows; $WPMU_HOME).
func wpmuHome(home string) string { return dataDirFor(home) }

func newLibs(home string) *pkg.Libs {
	var bundled []string
	if exe := exePath(); exe != "" {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		bundled = append(bundled, filepath.Join(filepath.Dir(exe), "..", "share", "waypointmu", "libs"))
	}
	h := wpmuHome(home)
	return &pkg.Libs{Home: h, Bundled: bundled, Layers: pathsEnv(home).SystemShares()}
}

// libFound is the installed copy of a library that is in use, for finding its overrides.
func libFound(home, id string) (pkg.Found, bool) {
	return newLibs(home).Find(needFor(id))
}

// ownLibName is the folder under lib/ holding a person's own files of the standard library.
const ownLibName = "gtflib"

// testStdLib is the standard library's folder when none is installed; only tests set it.
var testStdLib string

// stdLibDir is the standard library's folder: -L, the developer's $GTFLIB, else the installed
// cairn-gtf, which holds all of it. "" when it is not installed.
func stdLibDir(cfg Config) string {
	if cfg.LibDir != "" {
		return cfg.LibDir
	}
	if d := override(cfg.HomeDir, "GTFLIB"); d != "" {
		return d
	}
	return installedStdLib(cfg.HomeDir)
}

// installedStdLib is the installed cairn-gtf's folder, when it holds the whole library.
func installedStdLib(home string) string {
	holds := func(d string) bool { return fileExists(filepath.Join(d, boot.StdEntry)) }
	if d, ok := findCairn(home); ok && holds(d) {
		return d
	}
	// a developer's cairn-gtf folder holds WaypointMU's parts only
	if f, ok := newLibs(home).Find(needFor(boot.LibID)); ok && holds(f.Dir) {
		return f.Dir
	}
	return testStdLib
}

// libsMissingNote is shown when there is no standard library.
const libsMissingNote = "% The standard library (" + boot.LibID + ") is not installed, so commands are missing: `wpmu --fetch-libs` (or /lib install " + boot.LibID + ") gets it; then start again."

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KiB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}

// describe lists the libraries about to be downloaded: a notice, not a licence agreement. One that
// is installed already is said to be an update.
func describe(w io.Writer, l libSource, miss []pkg.Missing) {
	have := installedVersions(l)
	updates := !slices.ContainsFunc(miss, func(m pkg.Missing) bool { return have[m.Need.ID] == "" })
	if updates {
		fmt.Fprintln(w, "Newer releases of libraries you have installed:")
	} else {
		fmt.Fprintln(w, "wpmu needs these libraries, which are not part of the program:")
	}
	for _, m := range miss {
		describeOne(w, m)
		if v := have[m.Need.ID]; v != "" {
			fmt.Fprintf(w, "      an update of the %s you have\n", v)
		}
	}
	fmt.Fprintln(w, "Each is checked against the repository's signatures before it is installed under "+filepath.Join(wpmuHome(""), "pkgs")+".")
}

// installedVersions is what is installed of the libraries, by id; empty if the source cannot say.
func installedVersions(l libSource) map[string]string {
	out := map[string]string{}
	if n, ok := l.(interface{ Lock() (pkg.LockFile, error) }); ok {
		if lock, err := n.Lock(); err == nil {
			for id, x := range lock.Libs {
				out[id] = x.Version
			}
		}
	}
	return out
}

func describeOne(w io.Writer, m pkg.Missing) {
	fmt.Fprintf(w, "  %s %s  %s  licence: %s\n      from %s\n", m.Need.ID, m.Release.Version, humanSize(m.Release.Size), m.Release.Licence, m.Release.URL)
}

// libSource resolves and installs libraries: the configured repository (*pkg.Libs), or a fake in tests.
type libSource interface {
	Resolve(ctx context.Context, needs []pkg.Need) ([]pkg.Missing, error)
	Install(ctx context.Context, m pkg.Missing) (pkg.Found, error)
}

// newLibSource is the library source for a home folder (tests replace it).
var newLibSource = func(home string) libSource { return newLibs(home) }

func install(ctx context.Context, w io.Writer, l libSource, miss []pkg.Missing) error {
	for _, m := range miss {
		f, err := l.Install(ctx, m)
		if err != nil {
			return fmt.Errorf("%s: %w", m.Need.ID, err)
		}
		fmt.Fprintf(w, "installed %s %s in %s\n", f.ID, f.Version, f.Dir)
	}
	return nil
}

// lineReader is one buffered reader over the answers, so a second question does not lose input
// the first one's reader had already taken.
func lineReader(in io.Reader) *bufio.Reader {
	if br, ok := in.(*bufio.Reader); ok {
		return br
	}
	return bufio.NewReader(in)
}

// askYes asks a question whose default (an empty answer) is yes.
func askYes(in io.Reader, w io.Writer, q string) bool {
	fmt.Fprint(w, q)
	line, _ := lineReader(in).ReadString('\n')
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "" || a == "y" || a == "yes"
}

// askNo asks a question whose default (an empty answer) is no.
func askNo(in io.Reader, w io.Writer, q string) bool {
	fmt.Fprint(w, q)
	line, _ := lineReader(in).ReadString('\n')
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "y" || a == "yes"
}

// needKnown reports whether id is a library wpmu uses.
func needKnown(id string) bool {
	for _, n := range libNeeds {
		if n.ID == id {
			return true
		}
	}
	return false
}

// needFor is wpmu's need for a library (libNeeds); any version for one it does not list.
func needFor(id string) pkg.Need {
	for _, n := range libNeeds {
		if n.ID == id {
			return n
		}
	}
	return pkg.Need{ID: id, Range: "*"}
}

// outdatedLib reports the version of a library installed under the data folder (packages.json) that
// the need's range does not allow: it is there, but too old (or too new) for this wpmu, so it
// counts as missing.
func outdatedLib(home string, n pkg.Need) (string, bool) {
	lf, err := newLibs(home).Lock()
	if err != nil {
		return "", false
	}
	e, ok := lf.Libs[n.ID]
	if !ok {
		return "", false
	}
	r, rerr := pkg.ParseRange(n.Range)
	v, verr := pkg.ParseVersion(e.Version)
	if rerr != nil || verr != nil {
		return e.Version, true
	}
	return e.Version, !r.Allows(v)
}

// libMissingWhy says why a needed library cannot be used: not installed, or installed in a
// version this wpmu cannot use.
func libMissingWhy(home, id string) string {
	n := needFor(id)
	if v, ok := outdatedLib(home, n); ok {
		return fmt.Sprintf("%s %s is installed; this wpmu needs %s", id, v, n.Range)
	}
	return id + " is not installed"
}

// fetchLibsUsage is `wpmu --fetch-libs`'s usage line.
const fetchLibsUsage = "usage: wpmu --fetch-libs [--yes] [--all | <library>...]   (no library: what wpmu needs to start, cairn-gtf and help)"

// FetchLibsMain is `wpmu --fetch-libs [--yes] [--all | <id>...]`: with no library named, the start
// needs (cairn-gtf, help); the on-demand one (mudlet-lua) by name or --all.
func FetchLibsMain(args []string, in io.Reader, out io.Writer) int {
	yes, all := false, false
	var ids []string
	for _, a := range args {
		switch {
		case a == "-y" || a == "--yes":
			yes = true
		case a == "--all":
			all = true
		case !strings.HasPrefix(a, "-") && needKnown(a):
			ids = append(ids, a)
		default:
			fmt.Fprintln(out, fetchLibsUsage)
			return 2
		}
	}
	needs := startNeeds()
	switch {
	case all:
		needs = libNeeds
	case len(ids) > 0:
		needs = nil
		for _, id := range ids {
			needs = append(needs, needFor(id))
		}
	}
	l := newLibSource("")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	miss, err := l.Resolve(ctx, needs)
	if err != nil {
		fmt.Fprintln(out, "wpmu: cannot fetch libraries:", err)
		return 1
	}
	// and newer releases of what is installed, so that a start after this has nothing to update
	miss = append(miss, newerLibs(ctx, l, needs, miss)...)
	if len(miss) == 0 {
		if all || len(ids) > 0 {
			fmt.Fprintln(out, "wpmu: every library named is installed")
		} else {
			fmt.Fprintln(out, "wpmu: every library wpmu needs to start is installed (the others are offered when first needed; --all fetches them now)")
		}
		return 0
	}
	describe(out, l, miss)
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

// newerLibs are the newer releases of installed libraries: those of needs, and (a plain
// --fetch-libs) the others installed. A source that cannot list them, or an error, gives none.
func newerLibs(ctx context.Context, l libSource, needs []pkg.Need, missing []pkg.Missing) []pkg.Missing {
	n, ok := l.(interface {
		Newest(context.Context, []pkg.Need) ([]pkg.Missing, error)
		Lock() (pkg.LockFile, error)
	})
	if !ok {
		return nil
	}
	lock, err := n.Lock()
	if err != nil {
		return nil
	}
	var have []pkg.Need
	for _, x := range libNeeds {
		wanted := needsID(needs, x.ID) || len(needs) == len(startNeeds())
		gone := slices.ContainsFunc(missing, func(m pkg.Missing) bool { return m.Need.ID == x.ID })
		if wanted && !gone && lock.Libs[x.ID].Version != "" {
			have = append(have, x)
		}
	}
	got, err := n.Newest(ctx, have)
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(got, func(m pkg.Missing) bool {
		a, aerr := pkg.ParseVersion(m.Release.Version)
		b, berr := pkg.ParseVersion(lock.Libs[m.Need.ID].Version)
		return aerr != nil || berr != nil || a.Compare(b) <= 0
	})
}

func needsID(needs []pkg.Need, id string) bool {
	return slices.ContainsFunc(needs, func(n pkg.Need) bool { return n.ID == id })
}

// LibsMain is `wpmu --libs`: each library wpmu needs, with the folder it is used from or why it
// cannot be used (not installed, or installed in a version outside the range). 1 when one needed
// to start is missing; a missing on-demand library is noted, not counted.
func LibsMain(cfg Config, out io.Writer) int {
	status := 0
	for _, n := range libNeeds {
		var dir string
		var ok bool
		switch n.ID {
		case mudletLuaID:
			dir, ok = findMudletLua(cfg.HomeDir, "")
		case boot.LibID:
			dir, ok = findCairn(cfg.HomeDir)
		case helpLibID:
			dir, ok = findHelp(cfg.HomeDir)
		default:
			dir, ok = findScriptLib(cfg.HomeDir, n.ID)
		}
		if ok {
			fmt.Fprintf(out, "%s %s: %s\n", n.ID, n.Range, dir)
		} else if onDemandLibs[n.ID] {
			fmt.Fprintf(out, "%s %s: missing (%s; offered when first needed, or `wpmu --fetch-libs %s`)\n", n.ID, n.Range, libMissingWhy(cfg.HomeDir, n.ID), n.ID)
		} else {
			status = 1
			fmt.Fprintf(out, "%s %s: missing (%s)\n", n.ID, n.Range, libMissingWhy(cfg.HomeDir, n.ID))
		}
	}
	return status
}

// declinedFile records that the user said no at the first-run prompt, so it is not asked on every start.
func declinedFile(home string) string { return filepath.Join(wpmuHome(home), "libs.declined") }

// upgradeDeclinedFile records, one "<id> <range>" a line, the upgrades of an installed library the
// user said no to; each is asked once for a range (a wpmu that needs a newer one asks again).
func upgradeDeclinedFile(home string) string {
	return filepath.Join(wpmuHome(home), "libs.upgrade-declined")
}

func upgradeDeclined(home string, n pkg.Need) bool {
	b, err := os.ReadFile(upgradeDeclinedFile(home))
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(l) == n.ID+" "+n.Range {
			return true
		}
	}
	return false
}

func declineUpgrade(home string, n pkg.Need) {
	os.MkdirAll(wpmuHome(home), 0o755)
	f, err := os.OpenFile(upgradeDeclinedFile(home), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	fmt.Fprintln(f, n.ID+" "+n.Range)
	f.Close()
}

// firstRunLibs runs before the terminal UI starts, while cairn-gtf, WaypointMU's library, is not
// installed: R6 forbids compiling it in. It asks once for it and for whatever else the start needs
// (the help), so that the boot inside the screen has nothing left to ask. Not offered when -L is given (the person manages their
// libraries), in a start mode that does not use it (--safe, --no-stdlib, --stdlib), or after a no
// (recorded in the ledger, ~/.wpmu/state.json; /lib install cairn-gtf fetches it later). Network
// errors and a no leave wpmu running in the fixed order.
func firstRunLibs(cfg Config, in io.Reader, out io.Writer) {
	if cfg.LibDir != "" || cfg.Mode.Safe || cfg.Mode.NoStdlib || cfg.Mode.Stdlib != "" {
		return
	}
	if _, ok := findCairn(cfg.HomeDir); ok {
		return
	}
	led := ledger.Open(wpmuHome(cfg.HomeDir))
	if led.Lib(boot.LibID).Decision == ledger.Declined {
		return
	}
	if !led.Exists() {
		if _, err := os.Stat(declinedFile(cfg.HomeDir)); err == nil {
			return // "not now" from before the ledger: migrated as declined at start
		}
	}
	in = lineReader(in)
	l := newLibSource(cfg.HomeDir)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	needs := []pkg.Need{needFor(boot.LibID)}
	for _, n := range startNeeds() {
		if n.ID != boot.LibID && led.Lib(n.ID).Decision != ledger.Declined {
			needs = append(needs, n)
		}
	}
	miss, err := l.Resolve(ctx, needs)
	switch {
	case errors.Is(err, pkg.ErrNotFound): // not in the registry: nothing to offer
		return
	case err != nil:
		fmt.Fprintln(out, "wpmu: cannot reach the library repository:", err)
		return
	case !slices.ContainsFunc(miss, func(m pkg.Missing) bool { return m.Need.ID == boot.LibID }):
		return
	}
	describe(out, l, miss)
	fmt.Fprintln(out, "wpmu starts from cairn-gtf; other libraries are offered only when something first needs them.")
	var ids []string
	for _, m := range miss {
		ids = append(ids, m.Need.ID)
	}
	decide := func(decision string) {
		for _, id := range ids {
			_ = led.SetLib(id, func(x *ledger.Lib) { x.Decision = decision; x.LastOffered = time.Now().Unix() })
		}
	}
	if !askYes(in, out, "Download now? [Y/n] ") {
		decide(ledger.Declined)
		fmt.Fprintln(out, "Not downloaded; wpmu starts without. `/lib install "+strings.Join(ids, " ")+"` fetches them later.")
		return
	}
	if err := install(ctx, out, l, miss); err != nil {
		fmt.Fprintln(out, "wpmu:", err)
		return
	}
	decide(ledger.Installed)
}

// checkLibs reports installed libraries whose files no longer match packages.json.
func checkLibs(home string) []string {
	probs, err := newLibs(home).Check()
	if err != nil {
		return []string{"% libs.lock: " + err.Error()}
	}
	var out []string
	for _, p := range probs {
		out = append(out, fmt.Sprintf("%% Library %s: %s is %s; run `wpmu --fetch-libs %s` after removing ~/.wpmu/lib/%s to reinstall it.", p.ID, p.Path, p.Why, p.ID, p.ID))
	}
	return out
}
