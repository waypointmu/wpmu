// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// onlinecli.go: wpmu --online and wpmu --relay-passphrase, the same as /online and /relay
// passphrase for a relay with no screen (wpmu --headless). The running wpmu notices within seconds.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/waypointmu/waypointmu/swp/wire"
	"github.com/waypointmu/wpmu/internal/online"
	"github.com/waypointmu/wpmu/internal/squatter"
)

const onlineCLIUsage = `usage: wpmu --online status | login [--code] | logout | disconnect | connect
  signs this computer in to Waypoint Online, so that its relay is listed in your account. On the
  computer you sit at, a browser does the rest; over SSH (or with --code) paste the line the page shows.`

const passphraseCLIUsage = `usage: wpmu --relay-passphrase [off] [--dir <squatter state folder>]
  sets (asked twice, never shown) or removes the passphrase your devices pair with from your account.`

// secretLine reads a line without showing it, from the terminal or, when there is none, from in.
func secretLine(in *bufio.Reader, out io.Writer, prompt string) (string, error) {
	fmt.Fprint(out, prompt)
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(out)
		return string(b), err
	}
	s, err := in.ReadString('\n')
	if s != "" && errors.Is(err, io.EOF) {
		err = nil
	}
	return strings.TrimRight(s, "\r\n"), err
}

// OnlineMain is `wpmu --online`.
func OnlineMain(args []string, in io.Reader, out, errw io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(out, onlineCLIUsage)
		return 0
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(errw, "wpmu --online:", err)
		return 1
	}
	o := onlineClient(home)
	ctx := context.Background()
	fail := func(err error) int { fmt.Fprintln(errw, "wpmu --online:", err); return 1 }
	switch args[0] {
	case "status":
		if email, ok := o.Who(); ok {
			fmt.Fprintln(out, "signed in as "+email)
		} else {
			fmt.Fprintln(out, "not signed in")
		}
		if o.Disconnected() {
			fmt.Fprintln(out, "disconnected: no pairing from the account (wpmu --online connect)")
		}
		if !wire.HasPassphrase(squatter.DefaultConfig(home).Dir) {
			fmt.Fprintln(out, "no relay passphrase (wpmu --relay-passphrase)")
		}
		fmt.Fprintf(out, "relays of this computer listed in the account: %d\n", len(o.Listed()))
	case "login":
		byCode := len(args) > 1 && args[1] == "--code" || online.Remote()
		if !byCode {
			a, err := o.BeginLoopback()
			if err != nil {
				return fail(err)
			}
			fmt.Fprintln(out, "Sign in in your browser:\n  "+a.Page)
			if err := online.OpenBrowser(a.Page); err != nil {
				fmt.Fprintln(out, "No browser could be opened here: open that address on this computer, or run wpmu --online login --code.")
			}
			if err := a.Wait(ctx); err != nil {
				return fail(err)
			}
		} else {
			a, err := o.BeginCode()
			if err != nil {
				return fail(err)
			}
			fmt.Fprintln(out, "Open this in any browser and sign in:\n  "+a.Page+"\nThe line it shows signs in as you: paste it only here, and never send it to anyone.")
			code, err := secretLine(bufio.NewReader(in), out, "Code (not shown): ")
			if err != nil {
				return fail(err)
			}
			if err := a.Redeem(ctx, code); err != nil {
				return fail(err)
			}
		}
		email, _ := o.Who()
		fmt.Fprintln(out, "signed in as "+email)
	case "logout":
		if err := o.SignOut(ctx); err != nil {
			return fail(err)
		}
		fmt.Fprintln(out, "signed out")
	case "disconnect":
		if err := o.Disconnect(ctx); err != nil {
			return fail(fmt.Errorf("no device can pair from the account now, but the relay may still show in its list: %w", err))
		}
		fmt.Fprintln(out, "disconnected. Devices already paired stay paired.")
	case "connect":
		if err := o.Connect(); err != nil {
			return fail(err)
		}
		fmt.Fprintln(out, "connected")
	default:
		fmt.Fprintln(errw, onlineCLIUsage)
		return 2
	}
	return 0
}

// PassphraseMain is `wpmu --relay-passphrase`.
func PassphraseMain(args []string, in io.Reader, out, errw io.Writer) int {
	dir, off := "", false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "off":
			off = true
		case a == "--dir" && i+1 < len(args):
			i++
			dir = args[i]
		case strings.HasPrefix(a, "--dir="):
			dir = strings.TrimPrefix(a, "--dir=")
		case a == "-h" || a == "--help":
			fmt.Fprintln(out, passphraseCLIUsage)
			return 0
		default:
			fmt.Fprintln(errw, passphraseCLIUsage) // the passphrase is never taken from the command line
			return 2
		}
	}
	fail := func(err error) int { fmt.Fprintln(errw, "wpmu --relay-passphrase:", err); return 1 }
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fail(err)
		}
		dir = squatter.DefaultConfig(home).Dir
	}
	if off {
		if err := wire.RemovePassphrase(dir); err != nil {
			return fail(err)
		}
		fmt.Fprintln(out, "passphrase removed")
		return 0
	}
	r := bufio.NewReader(in)
	one, err := secretLine(r, out, "Relay passphrase: ")
	if err != nil {
		return fail(err)
	}
	if err := wire.CheckPassphrase(one); err != nil {
		return fail(err)
	}
	two, err := secretLine(r, out, "Again: ")
	if err != nil {
		return fail(err)
	}
	if one != two {
		return fail(errors.New("the two do not match"))
	}
	if err := wire.SetPassphrase(dir, one); err != nil {
		return fail(err)
	}
	fmt.Fprintln(out, "passphrase set")
	return 0
}
