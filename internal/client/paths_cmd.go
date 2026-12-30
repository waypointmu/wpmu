// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/waypointmu/gmcpkg"
	"github.com/waypointmu/waypointmu/paths"
	"github.com/waypointmu/waypointmu/pkg"
	"github.com/waypointmu/waypointmu/tfe"
)

// PathsText is the listing of where wpmu looks for everything and what it found, layer by layer
// (waypointmu/pkg Report): wpmu --paths and /paths.
func PathsText(home string) string {
	return pkg.Report(programEnv(home), newLibs(home), paths.TUI, Version, libNeeds)
}

// PathsMain is `wpmu --paths`.
func PathsMain(cfg Config, out io.Writer) int {
	fmt.Fprint(out, PathsText(cfg.HomeDir))
	return 0
}

func (c *Client) cmdPaths(in *tfe.Interp, args string) tfe.Value {
	for _, ln := range strings.Split(strings.TrimRight(PathsText(c.cfg.HomeDir), "\n"), "\n") {
		c.echoLine(ln)
	}
	return tfe.Int(1)
}

// cmdOverride is /override <library>/<file>: start your own copy of a library file. The installed
// file is copied to ~/.wpmu/lib/<library>/<file>, where it is found before the installed one, and
// what it was copied from is remembered so that you are told when a library update changes it.
// /override alone lists your overrides.
func (c *Client) cmdOverride(in *tfe.Interp, args string) tfe.Value {
	args = strings.TrimSpace(args)
	if args == "" || args == "-l" {
		n := 0
		for _, s := range c.libShadows {
			what := "replaces"
			if s.Shadows == "" {
				what = "adds"
			}
			flag := ""
			if s.Changed {
				flag = " (the library's file has changed since it was made for " + s.Base + ")"
			}
			c.echoLine(fmt.Sprintf("%% %s %s %s%s", s.Override, what, s.File, flag))
			n++
		}
		if n == 0 {
			c.echoLine("% No overrides. /override cairn-gtf/<file> starts one (a copy of the installed file you then edit).")
		}
		return tfe.Int(1)
	}
	id, rel, ok := strings.Cut(args, "/")
	if !ok || id == "" || rel == "" {
		in.Warn("override: usage: /override <library>/<file>   (for example /override cairn-gtf/cairn-kbbind.tf)")
		return tfe.Int(0)
	}
	home := c.cfg.HomeDir
	l := newLibs(home)
	f, found := l.Find(needFor(id))
	if !found {
		in.Warn("override: the library " + id + " is not installed (wpmu --libs)")
		return tfe.Int(0)
	}
	dst, err := l.Override(id, rel, f)
	switch err {
	case nil:
		c.echoLine("% Copied " + filepath.Join(f.Dir, rel) + " to " + dst + ".")
		c.echoLine("% Edit it there; it is loaded instead of the installed file from the next start (or /load " + rel + ").")
	case pkg.ErrOverrideExist:
		c.echoLine("% " + dst + " is already your override.")
	case pkg.ErrNotInLibrary:
		in.Warn("override: " + id + " has no file " + rel)
		return tfe.Int(0)
	default:
		in.Warn("override: " + err.Error())
		return tfe.Int(0)
	}
	return tfe.Int(1)
}

// shadowNotes says, at start, which of your override files shadow a library file that has changed.
func (c *Client) shadowNotes() {
	if c.libFound.Dir == "" {
		return
	}
	for _, n := range pkg.ShadowNotes(c.libShadows, c.libFound.Version) {
		c.echoLine("% " + n)
	}
}

// retiredLibs are the libraries earlier releases loaded and this one does not.
var retiredLibs = []string{"tf-lib", "cairn-tf"}

// retiredOverrideNote says, once, that the person's own files of a retired library (/override) no
// longer load. The files stay where they are; what was said is kept in the data folder, so it is
// said again only if the list changes.
func (c *Client) retiredOverrideNote() {
	data := wpmuHome(c.cfg.HomeDir)
	var files []string
	for _, id := range retiredLibs {
		_ = filepath.WalkDir(filepath.Join(data, "lib", id), func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && !strings.HasPrefix(d.Name(), ".") {
				files = append(files, p)
			}
			return nil
		})
	}
	if len(files) == 0 {
		return
	}
	said := filepath.Join(data, "overrides.retired")
	list := strings.Join(files, "\n") + "\n"
	if b, err := os.ReadFile(said); err == nil && string(b) == list {
		return
	}
	own := "~/.wpmurc"
	for _, rc := range c.rcFiles() {
		if rc.Starter == "shared" && len(rc.Paths) > 0 {
			own = rc.Paths[0]
		}
	}
	c.echoLine("% wpmu no longer loads tf-lib or cairn-tf, so your own copies of their files (/override) have no effect:")
	for _, f := range files {
		c.echoLine("%   " + f)
	}
	c.echoLine("% They are kept. To keep a change you made, copy those definitions into " + own + ".")
	_ = os.WriteFile(said, []byte(list), 0o644)
}

// InstallLibsMain is `wpmu --install-libs [--system] [dir|file...]`: the signed package files named
// (or found in the folders named) are installed for everyone who reads the folder, checked against the
// built-in root's signatures, with no network. It is what an installer runs. A package is installed
// whatever platform it is for: the index (packages.json) records that, and each program uses only the
// packages that name it (the desktop client's object editor is installed with the libraries wpmu uses,
// and is not wpmu's). With no argument, the libraries wpmu needs among those that came with it.
//
// By default they go into your own data folder (~/.wpmu: packages.json and pkgs/); with --system into the
// administrator's /usr/local/share/waypointmu (%ProgramData%\WaypointMU on Windows), which every
// user then reads in place; that needs the rights to write there.
func InstallLibsMain(cfg Config, args []string, out io.Writer) int {
	system := false
	var dirs []string
	for _, a := range args {
		switch a {
		case "--system":
			system = true
		case "-h", "--help":
			fmt.Fprintln(out, "usage: wpmu --install-libs [--system] [folder|file.mudcpk...]")
			return 0
		default:
			dirs = append(dirs, a)
		}
	}
	env := programEnv(cfg.HomeDir)
	named := len(dirs) > 0
	if !named {
		dirs = env.ShippedDirs()
	}
	l := newLibs(cfg.HomeDir)
	target := l.Home
	if system {
		shares := env.SystemShares()
		if len(shares) == 0 {
			fmt.Fprintln(out, "wpmu: no system folder on this platform")
			return 1
		}
		target = shares[0].Dir
		// every user reads this folder in place: it must be readable by all
		if err := os.MkdirAll(target, 0o755); err == nil {
			_ = os.Chmod(target, 0o755)
		}
		l = &pkg.Libs{Home: target}
	}
	// a file named on the command line is one release; a folder is searched for them
	var folders []string
	var found []pkg.ShippedPackage
	for _, d := range dirs {
		if st, err := os.Stat(d); err == nil && !st.IsDir() {
			if b, err := os.ReadFile(d); err == nil {
				if p, err := gmcpkg.Open(b); err == nil {
					found = append(found, pkg.ShippedPackage{ID: p.Manifest.ID, Version: p.Manifest.Version, Name: filepath.Base(d), Data: b})
				}
				continue
			}
		}
		folders = append(folders, d)
	}
	found = append(found, pkg.ReadShippedFrom(folders)...)
	var archives [][]byte
	for _, sp := range found {
		if named || slices.ContainsFunc(libNeeds, func(n pkg.Need) bool { return sp.ID == pkg.LibNamespace+n.ID }) {
			archives = append(archives, sp.Data)
		}
	}
	if len(archives) == 0 {
		fmt.Fprintln(out, "wpmu: no package files found in "+strings.Join(dirs, ", "))
		return 1
	}
	done, err := l.InstallSigned(archives)
	if err != nil {
		fmt.Fprintln(out, "wpmu: the packages could not be installed:", err)
		if os.IsPermission(err) {
			elevArgs := append([]string{"--install-libs", "--system"}, dirs...)
			if system {
				if code, did := offerElevation("Installing the packages for everyone", exePath(), elevArgs, os.Stdin, out); did {
					return code
				}
			}
			fmt.Fprintln(out, "wpmu: no permission to write "+target+"; run it as root (sudo wpmu --install-libs --system)")
		}
		return 1
	}
	for _, d := range done {
		fmt.Fprintf(out, "installed %s in %s\n", d, target)
		// installing takes a release for any program; say so when this one will not load it
		if name, ver, _ := strings.Cut(d, " "); !system && needKnown(name) && !libPresent(cfg, name) {
			fmt.Fprintf(out, "wpmu: but this wpmu cannot use %s %s: it is for another program or version, or outside %s\n", name, ver, needFor(name).Range)
		}
	}
	if len(done) == 0 {
		fmt.Fprintln(out, "the packages are already installed")
	}
	return 0
}

// UninstallLibsMain is `wpmu --uninstall-libs [--system] name...`: the packages are removed from your
// data folder, or with --system from the administrator's, files and index entries, whatever program each
// is for. It is what an uninstaller runs. Accounts that had taken a package drop it the next time they start.
func UninstallLibsMain(cfg Config, args []string, out io.Writer) int {
	system := false
	var names []string
	for _, a := range args {
		switch a {
		case "--system":
			system = true
		case "-h", "--help":
			fmt.Fprintln(out, "usage: wpmu --uninstall-libs [--system] name...")
			return 0
		default:
			names = append(names, a)
		}
	}
	if len(names) == 0 {
		fmt.Fprintln(out, "usage: wpmu --uninstall-libs [--system] name...")
		return 2
	}
	l := newLibs(cfg.HomeDir)
	if system {
		shares := programEnv(cfg.HomeDir).SystemShares()
		if len(shares) == 0 {
			fmt.Fprintln(out, "wpmu: no system folder on this platform")
			return 1
		}
		l = &pkg.Libs{Home: shares[0].Dir}
	}
	gone, err := l.Retire(names...)
	if err != nil {
		fmt.Fprintln(out, "wpmu: the packages could not be removed:", err)
		return 1
	}
	for _, g := range gone {
		fmt.Fprintf(out, "removed %s from %s\n", g, l.Home)
	}
	return 0
}
