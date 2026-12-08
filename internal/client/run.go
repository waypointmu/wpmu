// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"github.com/waypointmu/waypointmu/lang/tf/boot"
	"github.com/waypointmu/waypointmu/remotecontrol"
	"os"
	"strings"

	"github.com/waypointmu/wpmu/internal/ui"
)

const usage = `usage: wpmu [--headless] [--safe|--no-stdlib|--no-rc|--no-ext|--stdlib=<path>] [-L<dir>] [-f[file]] [-c<cmd>] [-nlq] [-v] [<world> | <host> <port>]
  --headless  run with no terminal: the rc (or -f<file>) script, squatter as configured, output
              logged under the data folder's logs/; stops on SIGINT or SIGTERM (or /quit)
  --no-buffer  keep no scrollback on disk (the buffer under the data folder's buffer/; /scrollback)
  -L<dir>   use <dir> as the tf library directory (default: $TFLIBDIR, the installed library,
            or tf-lib in the data folder's libs/; see wpmu --fetch-libs)
` + bootUsage + `
` + remotecontrol.Usage + ` (default 47701)
  -f        do not load the personal config file (.tfrc)
  -f<file>  load <file> instead of the personal config
  -c<cmd>   execute <cmd> at startup (repeatable)
  -n        no automatic connection
  -l        no automatic login
  -q        quiet login
  -v        show the version
       wpmu --update [-y] [-channel=stable|prerelease]   check for (or with -y install) a newer wpmu
       wpmu --fetch-libs [--yes] [--all|<library>...]   download the script libraries wpmu needs to start (tf-lib, cairn-tf) into the data folder; others by name or --all
       wpmu --libs                 list the libraries wpmu needs and where each is found, or why not
       wpmu --pair [role]          a one-time pairing code for the squatter of the wpmu running here
                                   (wpmu --headless has no screen for /pair; see wpmu --pair --help)
The data folder is ~/.wpmu (Windows: %APPDATA%\WaypointMU); $WPMU_HOME overrides it.`

// Main is the program entry point (cmd/wpmu is only a call to it). It returns
// the process exit status.
func Main(args []string) int {
	cfg := Config{Interactive: true, Buffer: true}
	headless := false
	var flags boot.Mode
	var rest []string
	remoteOpts, args, rerr := remotecontrol.ParseArgs(args)
	if rerr != nil {
		fmt.Fprintln(os.Stderr, "wpmu:", rerr)
		return 2
	}
	cfg.Remote = remoteOpts
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := ""
		if i+1 < len(args) {
			next = args[i+1]
		}
		if ok, used := flags.Flag(a, next); ok {
			if used {
				i++
			}
			continue
		}
		switch {
		case a == "-v" || a == "--version":
			fmt.Println(VersionLine())
			if ev := EngineVersion(); ev != "" {
				fmt.Println("engine: gtfparser " + ev + ", TinyFugue " + TFVersion + " compatible")
			}
			return 0
		case a == "--fetch-libs":
			return FetchLibsMain(args[i+1:], os.Stdin, os.Stdout)
		case a == "--libs":
			return LibsMain(cfg, os.Stdout)
		case a == "--pair":
			return PairMain(args[i+1:], os.Stdout, os.Stderr)
		case a == "--update":
			return RunUpdateCLI(args[i+1:])
		case a == "-h" || a == "--help" || a == "-?":
			fmt.Println(usage)
			return 0
		case strings.HasPrefix(a, "-L"):
			cfg.LibDir = strings.TrimPrefix(a, "-L")
			if cfg.LibDir == "" && i+1 < len(args) {
				i++
				cfg.LibDir = args[i]
			}
		case strings.HasPrefix(a, "-c"):
			v := strings.TrimPrefix(a, "-c")
			if v == "" && i+1 < len(args) {
				i++
				v = args[i]
			}
			cfg.Commands = append(cfg.Commands, v)
		case a == "--headless":
			headless = true
		case a == "--no-buffer":
			cfg.Buffer = false
		case strings.HasPrefix(a, "-f"):
			cfg.NoRC = true
			cfg.RCFile = strings.TrimPrefix(a, "-f")
		case strings.HasPrefix(a, "-") && len(a) > 1 && strings.Trim(a[1:], "nlq") == "":
			for _, ch := range a[1:] {
				switch ch {
				case 'n':
					cfg.NoAuto = true
				case 'l':
					cfg.NoLogin = true
				case 'q':
					cfg.Quiet = true
				}
			}
		case strings.HasPrefix(a, "-"):
			fmt.Fprintln(os.Stderr, "wpmu: unknown option "+a)
			fmt.Fprintln(os.Stderr, usage)
			return 2
		default:
			rest = append(rest, a)
		}
	}
	cfg.World = strings.Join(rest, " ")
	cfg.Mode = flags.Over(boot.FromEnv(os.Getenv))
	cfg.Args = os.Args
	spec, err := TakeRestoreSpec()
	if err != nil {
		fmt.Fprintln(os.Stderr, "wpmu:", err)
		return 1
	}
	if spec != nil && spec.Probe {
		return ProbeMain(spec, cfg) // a rehearsal child of /restart: no terminal
	}
	// ~/.gtf -> ~/.wpmu before anything (the diagnostics log first of all) creates ~/.wpmu
	home := cfg.HomeDir
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	cfg.MigrateNote = migrateDataDir(home)
	// the diagnostics log (diaglog.go): an earlier crash goes in, this run's is caught
	cfg.DiagLog = OpenDiagLog(cfg.HomeDir)
	defer func() {
		cfg.DiagLog.ReleaseCrashes() // a clean exit: no crash to keep
		cfg.DiagLog.Close()
	}()
	if spec != nil {
		cfg.DiagLog.Infof("run", "", "started by /restart")
	}
	var restoration *Restoration
	if spec != nil {
		// started by /restart: the connections are in inherited descriptors
		restoration, err = LoadRestoration(*spec)
		if err != nil {
			cfg.RestartLost = restartLost(err)
			fmt.Fprintln(os.Stderr, "wpmu:", cfg.RestartLost)
			closeInherited(spec.FDs)
			restoration = nil
		}
	}
	if headless {
		if cfg.Remote.On() {
			fmt.Fprintln(os.Stderr, "wpmu: remote control needs a terminal; it stays off with --headless")
		}
		if restoration == nil && findTFLib(cfg) == "" && !cfg.Mode.Safe { // headless never prompts (libs.go)
			fmt.Fprintln(os.Stderr, "wpmu: the TinyFugue library (tf-lib) is not installed; run `wpmu --fetch-libs --yes` first, or pass -L<dir>")
			return 1
		}
		return runHeadless(cfg, restoration)
	}
	if !ui.IsTerminal() {
		fmt.Fprintln(os.Stderr, "wpmu: standard input and output must be a terminal")
		return 1
	}
	if restoration == nil {
		firstRunLibs(cfg, os.Stdin, os.Stdout) // before the terminal is put in raw mode
	}
	var tty *ui.TTY
	// after /restart the terminal is already raw: the settings to put back at exit are the old
	// process's, never what the terminal has now
	var termios []byte
	if restoration != nil {
		termios = restoration.Termios()
	}
	if len(termios) == 0 && spec != nil {
		termios = spec.Termios
	}
	if len(termios) > 0 {
		tty, err = ui.OpenTTYFrom(termios)
	} else {
		tty, err = ui.OpenTTY()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "wpmu:", err)
		return 1
	}
	defer tty.Close()
	cfg.Term = tty
	cfg.ProbeTerminal = true
	cfg.Keys = tty.Input()
	cfg.Resized = tty.Resized
	if ui.CanSuspend { // a Windows console has no job control: /suspend then says it cannot
		cfg.Suspend = tty.Suspend
	}
	cfg.Restore = restoration
	c, err := New(cfg)
	if err != nil && restoration != nil {
		// the state could not be applied: say so and start fresh rather than leave the user without a client
		cfg.RestartLost = restartLost(err)
		fmt.Fprintln(os.Stderr, "wpmu:", cfg.RestartLost)
		restoration.CloseFiles()
		cfg.Restore = nil
		c, err = New(cfg)
	}
	if err != nil {
		tty.Close()
		fmt.Fprintln(os.Stderr, "wpmu:", err)
		return 1
	}
	c.Start()
	<-c.Done()
	// leave the cursor below the screen contents
	fmt.Fprint(os.Stdout, "\x1b[0m\x1b[?25h\r\n")
	c.Close()
	return 0
}

// restartLost is what a start that could not use a /restart's state says: on stderr, and on the
// new screen (which covers stderr).
func restartLost(err error) string {
	return "/restart state unusable, started fresh: the connections were lost, /connect again (" + err.Error() + ")"
}

// closeInherited closes descriptors a failed /restart left to this process.
func closeInherited(fds []int) {
	for _, n := range fds {
		os.NewFile(uintptr(n), "inherited").Close()
	}
}
