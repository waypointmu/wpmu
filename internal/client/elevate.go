// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	osexec "os/exec"
	"strings"
)

// Elevation. A global install is root's, so changing it (an update, the system's libraries) needs
// root. When wpmu is refused, it can run itself again as root through pkexec (a desktop session) or
// sudo (a terminal), asking first. The rules:
//
//   - only the program's own command is run as root (--update, --install-libs --system), in a fresh
//     process with a clean environment: no startup files, no WPMU_* variables, no /detach;
//   - only a program that root owns and no one else can write: elevating a copy the user could have
//     changed would run the user's code as root;
//   - it is never done without a yes from the person, and never from a script (no terminal, no
//     desktop session: it prints the sudo command instead).

func dirOf(p string) string {
	if i := strings.LastIndexByte(p, '/'); i > 0 {
		return p[:i]
	}
	return "/"
}

// elevationCommand is the command that runs `exe args...` as root, or an error saying why it cannot.
// tty and desktop say what the person is at; lookPath finds the helpers.
func elevationCommand(exe string, args []string, tty, desktop bool, lookPath func(string) (string, error)) ([]string, error) {
	if err := rootOwned(exe); err != nil {
		return nil, fmt.Errorf("not elevating: %w (a program anyone could change must not run as root)", err)
	}
	clean := []string{"/usr/bin/env", "-i", "PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C", exe}
	clean = append(clean, args...)
	if desktop && !tty {
		if p, err := lookPath("pkexec"); err == nil {
			return append([]string{p}, clean...), nil
		}
	}
	if tty {
		if p, err := lookPath("sudo"); err == nil {
			return append([]string{p, "-H", "--"}, clean...), nil
		}
		if p, err := lookPath("pkexec"); err == nil && desktop {
			return append([]string{p}, clean...), nil
		}
	}
	return nil, errors.New("no way to ask for the administrator's password here (run it with sudo)")
}

func isTerminalFile(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// offerElevation asks whether to run `exe args...` as root and does it. It returns the exit status and
// false when it did not (nothing to ask, refused, or not possible), so the caller prints its hint.
func offerElevation(what, exe string, args []string, in io.Reader, out io.Writer) (int, bool) {
	if os.Geteuid() == 0 {
		return 0, false
	}
	tty := isTerminalFile(os.Stdin)
	desktop := os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
	if !tty && !desktop {
		return 0, false
	}
	argv, err := elevationCommand(exe, args, tty, desktop, osexec.LookPath)
	if err != nil {
		fmt.Fprintln(out, "wpmu:", err)
		return 0, false
	}
	if tty {
		fmt.Fprintf(out, "%s needs the administrator. Run it as root now? [y/N] ", what)
		line, _ := bufio.NewReader(in).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
			return 0, false
		}
	}
	cmd := osexec.Command(argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, os.Stderr
	if err := cmd.Run(); err != nil {
		var ee *osexec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode(), true
		}
		fmt.Fprintln(out, "wpmu:", err)
		return 1, true
	}
	return 0, true
}
