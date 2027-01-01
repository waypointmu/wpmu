// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/waypointmu/waypointmu/debug"
	"github.com/waypointmu/waypointmu/defaultworlds"
	"github.com/waypointmu/waypointmu/lang/tf/boot"
	"github.com/waypointmu/waypointmu/pkg"
	"github.com/waypointmu/waypointmu/remotecontrol"

	"github.com/waypointmu/wpmu/internal/detach"
	"github.com/waypointmu/wpmu/internal/ui"
)

// underTest keeps tests from leaving clients in the background (detach_proc_test.go turns it off).
var underTest = testing.Testing

// splitWhy says why this start runs as one process, "" when it can go behind a doorway.
func splitWhy(cfg Config, single, detachable bool) string {
	switch {
	case !detach.Supported:
		return "detaching is not available on this system"
	case underTest():
		return "it is a test"
	case single:
		return "it was started with --single"
	case envOr("WPMU_SINGLE", "") != "" && envOr("WPMU_SINGLE", "") != "0":
		return "WPMU_SINGLE is set"
	case len(cfg.Commands) > 0 && !detachable:
		return "it was started with -c (add --detachable to detach all the same)"
	}
	return ""
}

// reattaching and instanceRemote tell the two command lines that talk to a running wpmu.
func reattaching(args []string) bool {
	for i, a := range args {
		switch a {
		case "-r", "--reattach", "-rd", "-dr", "-rl", "--list":
			return true
		case "-d", "--take":
			if i == 0 {
				continue
			}
		}
		return false
	}
	return false
}

func instanceRemote(args []string) bool {
	return slices.ContainsFunc(args, func(a string) bool { return a == "--remote-off" || strings.HasPrefix(a, "instance=") })
}

const usage = `usage: wpmu [--headless] [--safe|--no-stdlib|--no-rc|--no-ext|--stdlib=<path>] [-L<dir>] [-f[file]] [-c<cmd>] [-nlq] [-v] [<world> | <host> <port>]
  --headless  run with no terminal: the rc (or -f<file>) script, squatter as configured, output
              logged under the data folder's logs/; stops on SIGINT or SIGTERM (or /quit)
  --devtools-remote=off|admin|operator
            which paired devices may debug this wpmu's scripts (default off: only this terminal)
  --single  run as one process, which cannot /detach (so do --headless and -c; --detachable
            overrides -c)
  -s, --reader[=on|off|auto]  screen-reader mode: plain lines that only append, no panels or redraws, and games told
            MTTS "screen reader" (also /set screenreader=on|off|auto, $WPMU_SCREENREADER; default off)
  --no-buffer  keep no scrollback on disk (the buffer under the data folder's buffer/; /scrollback)
  -L<dir>   use <dir> as the standard library's folder (default: gtflib, which comes with wpmu)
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
       wpmu --fetch-libs [--yes] [--all|<library>...]   download the script libraries wpmu needs to start (cairn-gtf, help) into the data folder; others by name or --all
       wpmu --libs                 list the libraries wpmu needs and where each is found, or why not
       wpmu --remote-bridge        what Claude Code starts as its MCP server: connects it to the remote control of the wpmu running for you
       wpmu --paths                every place wpmu looks for startup files, its scripts and libraries (yours, the
                                   administrator's, the distribution's), and which one is used
       wpmu --install-libs [--system] [folder|file...]   install the signed package files in folders, or named (an installer's step)
       wpmu --uninstall-libs [--system] name...          remove packages by name (an uninstaller's step)
  --no-system-rc  skip the administrator's startup files (root or developer mode only)
       wpmu --run [options] <file> [args...]   run a .js or .lua script's main(ctx) without the client: arguments,
                                   standard input, output and exit code as a shell command (wpmu --run --help)
       wpmu --pkg [options] <package> [command] [args...]   the same for a package's "cli" entry points,
                                   an installed package or a folder (./dir) (wpmu --pkg <package> --help lists them);
                                   options: --allow <perm> --env <NAME> --encoding latin1 (wpmu --run --help)
       wpmu --pair [role]          a one-time pairing code for the squatter of the wpmu running here
                                   (wpmu --headless has no screen for /pair; see wpmu --pair --help)
       wpmu --online status|login [--code]|logout|disconnect|connect
                                   Waypoint Online for the relay of this computer: list it in your account
       wpmu --relay-passphrase [off]   the passphrase your devices pair with from your account
       wpmu -r [-d] [pid|name]     come back to a wpmu in the background (/detach, or its window was
                                   closed); -d takes it over from the terminal that has it
       wpmu --list                 list the running wpmus and nothing else (also: -rl)
       wpmu --remote-inspect|--remote-act|--remote-off [--remote-port N] instance=<pid|name>
                                   switch remote control in a running wpmu; you confirm it
The data folder is ~/.wpmu (Windows: %APPDATA%\WaypointMU); $WPMU_HOME overrides it.`

// Main is the program entry point (cmd/wpmu is only a call to it). It returns
// the process exit status.
func Main(args []string) int {
	cfg := Config{Interactive: true, Buffer: true}
	headless := false
	var flags boot.Mode
	var rest []string
	single, detachable := false, false
	// --run and --pkg take everything after them as the script's own arguments, so they are found
	// first (as the first argument, or after only boot flags) and nothing below reads those
	if kind, at := shellEntry(args); kind != "" {
		if kind == "--run" {
			return RunMain(cfg, args[at+1:])
		}
		return PkgMain(cfg, args[at+1:])
	}
	if reattaching(args) {
		return reattachMain(args)
	}
	if len(args) > 0 && args[0] == "--remote-bridge" {
		return remotecontrol.BridgeMain(remoteSocket(""))
	}
	if instanceRemote(args) {
		return remoteMain(args)
	}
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
				fmt.Println("engine: gtfparser " + ev)
			}
			return 0
		case a == "--fetch-libs":
			return FetchLibsMain(args[i+1:], os.Stdin, os.Stdout)
		case a == "--libs":
			return LibsMain(cfg, os.Stdout)
		case a == "--paths":
			return PathsMain(cfg, os.Stdout)
		case a == "--install-libs":
			return InstallLibsMain(cfg, args[i+1:], os.Stdout)
		case a == "--uninstall-libs":
			return UninstallLibsMain(cfg, args[i+1:], os.Stdout)
		case a == "--pair":
			return PairMain(args[i+1:], os.Stdout, os.Stderr)
		case a == "--online":
			return OnlineMain(args[i+1:], os.Stdin, os.Stdout, os.Stderr)
		case a == "--relay-passphrase":
			return PassphraseMain(args[i+1:], os.Stdin, os.Stdout, os.Stderr)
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
		case a == "--no-system-rc":
			if os.Geteuid() != 0 && !pkg.Developer(wpmuHome("")) {
				fmt.Fprintln(os.Stderr, "wpmu: --no-system-rc is for root or developer mode (/package developer on): the administrator's startup files may restrict what wpmu does")
				return 2
			}
			cfg.NoSystemRC = true
		case strings.HasPrefix(a, "--devtools-remote="):
			_, v, _ := strings.Cut(a, "=")
			switch debug.Policy(v) {
			case debug.PolicyOff, debug.PolicyAdmin, debug.PolicyOperator:
				cfg.DevtoolsRemote = debug.Policy(v)
			default:
				fmt.Fprintln(os.Stderr, "wpmu: --devtools-remote takes off, admin or operator")
				return 2
			}
		case a == "--headless":
			headless = true
		case a == "-s" || a == "--reader" || strings.HasPrefix(a, "--reader="):
			v := "on"
			if k, w, ok := strings.Cut(a, "="); ok && k == "--reader" {
				if v = readerWord(w); v == "auto" && strings.ToLower(strings.TrimSpace(w)) != "auto" {
					fmt.Fprintln(os.Stderr, "wpmu: --reader takes on, off or auto")
					return 2
				}
			}
			cfg.Reader = v
			os.Setenv("WPMU_SCREENREADER", v) // the client that runs behind the doorway reads it
		case a == "--single":
			single = true
		case a == "--detachable":
			detachable = true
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
	if note := migrateInstallDir(home, exePath()); note != "" {
		cfg.MigrateNote = strings.TrimPrefix(cfg.MigrateNote+"\n"+note, "\n")
	}
	recordRun(&cfg)                                        // which wpmu ran last, before anything writes there
	cfg.LibsNote = seedShippedLibs(cfg)                    // the libraries that came with the program, before anything looks for them
	_, _ = defaultworlds.Seed(wpmuHome(cfg.HomeDir), home) // the default world, on a fresh install only
	libsAsked := false
	// the ordinary start is split in two (internal/detach): the client in the background, and this
	// command as the doorway that shows it here
	if spec == nil && !headless && os.Getenv(detach.EnvServer) == "" && ui.IsTerminal() {
		why := splitWhy(cfg, single, detachable)
		if why == "" {
			firstRunLibs(cfg, os.Stdin, os.Stdout) // asks, so before anything takes the terminal
			libsAsked = true
			handRun(cfg)
			status, err := launchSplit(cfg)
			os.Unsetenv(envLastRun)
			if err == nil {
				return status
			}
			why = err.Error()
		}
		cfg.SingleWhy = why
	}
	// the diagnostics log (diaglog.go): an earlier crash goes in, this run's is caught
	cfg.DiagLog = OpenDiagLog(cfg.HomeDir)
	defer func() {
		cfg.DiagLog.Summary()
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
	// what this client starts (/sh, system(), ...) is marked, and cannot switch remote control in a
	// running wpmu (internal/detach)
	os.Setenv(detach.EnvChild, strconv.Itoa(os.Getpid()))
	if headless {
		cfg.SingleWhy = "it runs with --headless"
		if cfg.Remote.On() {
			fmt.Fprintln(os.Stderr, "wpmu: remote control needs a terminal; it stays off with --headless")
		}
		return runHeadless(cfg, restoration)
	}
	if serverMode(restoration) {
		return runServer(cfg, restoration)
	}
	if !ui.IsTerminal() {
		fmt.Fprintln(os.Stderr, "wpmu: standard input and output must be a terminal")
		return 1
	}
	if restoration == nil && !libsAsked {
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
	if restoration != nil && !restoration.Full() {
		cfg.Restore = restoration
	}
	c, err := New(cfg)
	if err != nil && cfg.Restore != nil {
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
