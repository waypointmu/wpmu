// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// detach.go: /detach, and what the client does when it gets a terminal (again). The background
// client's side of internal/detach is in detach_server.go, the command line's in detach_cli.go.

import (
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
)

// Doorway is what a client in the background can do with the terminal that shows it.
type Doorway interface {
	// Detach lets the terminal go, naming this instance alias ("" keeps its name). It is called
	// on the client's goroutine.
	Detach(alias string) error
}

// cmdDetach is /detach. While attached to an engine (/attach) it leaves the engine, as it always
// has. Otherwise it puts this whole client in the background: the player's alone, and only as a
// line typed at this keyboard, so no script, trigger or remote control takes the terminal away.
func (c *Client) cmdDetach(_ *gtfparser.Interp, args string) gtfparser.Value {
	if c.att != nil {
		return c.attachDetach()
	}
	if !tf.PlayerTyped(c, args, "detach") {
		c.echoLine(mpkg.NotTyped)
		return gtfparser.Int(0)
	}
	f := strings.Fields(args)
	if len(f) > 1 {
		c.out("% usage: /detach [name]")
		return gtfparser.Int(0)
	}
	if c.cfg.Door == nil {
		why := c.cfg.SingleWhy
		if why == "" {
			why = "it runs as one process"
		}
		c.out("% /detach: not attached to an engine (/attach), and this wpmu cannot go to the background: " + why + ".")
		return gtfparser.Int(0)
	}
	alias := ""
	if len(f) == 1 {
		alias = f[0]
	}
	if err := c.cfg.Door.Detach(alias); err != nil {
		c.out("% /detach: " + err.Error())
		return gtfparser.Int(0)
	}
	return gtfparser.Int(1)
}

// terminalReturned redraws on a terminal the client just got: one it was attached to, or its own
// after Ctrl-Z. Nothing of the old terminal's state is assumed.
func (c *Client) terminalReturned(notes []string) {
	// the modes are off in a new terminal: the next frame asks for what it needs
	c.mouseOn, c.mousePlain, c.motionOn, c.pointerShape = false, false, false, ""
	c.tmux = tmuxState{hinted: c.tmux.hinted}
	c.termReset()
	oldW, oldH := c.ui.W, c.ui.H
	if w, h := c.cfg.Term.Size(); w != oldW || h != oldH {
		c.onResize()
	} else {
		c.ui.Redraw()
	}
	for _, n := range notes {
		c.privateLine(n)
	}
	c.afterTask()
}

// detachHelp is /help detach.
var detachHelp = []string{
	"% /detach [name]   put the whole of wpmu (every world) in the background and get the",
	"%   shell back. Connections, scrollback, the input line, scripts and timers stay as",
	"%   they are. Typed at the keyboard only. Closing the window or losing SSH does the",
	"%   same. While /attach'ed to an engine, /detach leaves that engine instead.",
	"%",
	"% From a shell:",
	"%   wpmu -r [pid|name]      come back (with several, it lists them)",
	"%   wpmu -r -d [pid|name]   take it over from the terminal that has it",
	"%   wpmu --list             list them, and nothing else",
	"%   wpmu --remote-inspect|--remote-act|--remote-off instance=<pid|name>",
	"%                           remote control of a running wpmu; you confirm it there",
	"%   wpmu --single           run as one process, which cannot detach",
	"%",
	"% Not available with --headless, -c, or on Windows. See also /help attach.",
}
