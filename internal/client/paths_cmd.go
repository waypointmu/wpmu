// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/waypointmu/gmcpkg"
	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/paths"
	"github.com/waypointmu/waypointmu/pkg"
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

func (c *Client) cmdPaths(in *gtfparser.Interp, args string) gtfparser.Value {
	for _, ln := range strings.Split(strings.TrimRight(PathsText(c.cfg.HomeDir), "\n"), "\n") {
		c.echoLine(ln)
	}
	return gtfparser.Int(1)
}

// cmdOverride is /override <library>/<file>: start your own copy of a library file. The installed
// file is copied to ~/.wpmu/lib/<library>/<file>, where it is found before the installed one, and
// what it was copied from is remembered so that you are told when a library update changes it.
// /override alone lists your overrides.
func (c *Client) cmdOverride(in *gtfparser.Interp, args string) gtfparser.Value {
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
			c.echoLine("% No overrides. /override tf-lib/<file> starts one (a copy of the installed file you then edit).")
		}
		return gtfparser.Int(1)
	}
	id, rel, ok := strings.Cut(args, "/")
	if !ok || id == "" || rel == "" {
		in.Warn("override: usage: /override <library>/<file>   (for example /override tf-lib/bind.tf)")
		return gtfparser.Int(0)
	}
	home := c.cfg.HomeDir
	l := newLibs(home)
	f, found := l.Find(needFor(id))
	if !found {
		in.Warn("override: the library " + id + " is not installed (wpmu --libs)")
		return gtfparser.Int(0)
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
		return gtfparser.Int(0)
	default:
		in.Warn("override: " + err.Error())
		return gtfparser.Int(0)
	}
	return gtfparser.Int(1)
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

// InstallLibsMain is `wpmu --install-libs [--system] [dir...]`: the signed library files found in
// the given folders (default: where wpmu looks for the packages that came with it) are installed,
// checked against the repository's signatures, with no network. It is what an installer runs.
// By default they go into your own data folder (~/.wpmu/pkgs); with --system into the
// administrator's /usr/local/share/waypointmu/pkgs (%ProgramData%\WaypointMU\pkgs on
// Windows), which every user then reads in place; that needs the rights to write there.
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
	if len(dirs) == 0 {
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
		// every user reads this folder in place: it must be readable by all. The package manager
		// makes the folders it needs private, so the shared one is made (and kept) 0755 first.
		if err := os.MkdirAll(target, 0o755); err == nil {
			_ = os.Chmod(target, 0o755)
		}
		l = &pkg.Libs{Home: target}
	}
	var archives [][]byte
	var names []string
	// a file named on the command line is one library release; a folder is searched for them
	var folders []string
	var files []pkg.ShippedPackage
	for _, d := range dirs {
		if st, err := os.Stat(d); err == nil && !st.IsDir() {
			if b, err := os.ReadFile(d); err == nil {
				files = append(files, pkg.ShippedPackage{Name: filepath.Base(d), Data: b})
				continue
			}
		}
		folders = append(folders, d)
	}
	var found []pkg.ShippedPackage
	for _, f := range files {
		if p, err := gmcpkg.Open(f.Data); err == nil {
			f.ID, f.Version = p.Manifest.ID, p.Manifest.Version
			found = append(found, f)
		}
	}
	found = append(found, pkg.ReadShippedFrom(folders)...)
	for _, sp := range found {
		for _, n := range libNeeds {
			if sp.ID == pkg.LibNamespace+n.ID {
				archives = append(archives, sp.Data)
				names = append(names, sp.Name)
			}
		}
	}
	if len(archives) == 0 {
		fmt.Fprintln(out, "wpmu: no library files found in "+strings.Join(dirs, ", "))
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	done, err := l.InstallShipped(ctx, archives)
	if err != nil {
		fmt.Fprintln(out, "wpmu: the libraries could not be installed:", err)
		if os.IsPermission(err) {
			elevArgs := append([]string{"--install-libs", "--system"}, dirs...)
			if system {
				if code, did := offerElevation("Installing the libraries for everyone", exePath(), elevArgs, os.Stdin, out); did {
					return code
				}
			}
			fmt.Fprintln(out, "wpmu: no permission to write "+target+"; run it as root (sudo wpmu --install-libs --system)")
		}
		return 1
	}
	if system {
		// the package manager's own store under it stays private; what is read in place does not
		_ = os.Chmod(target, 0o755)
	}
	for _, d := range done {
		fmt.Fprintf(out, "installed %s in %s\n", d, pkg.PkgsDirOf(target))
	}
	if len(done) == 0 {
		fmt.Fprintln(out, "the libraries are already installed (the same or newer versions)")
	}
	return 0
}
