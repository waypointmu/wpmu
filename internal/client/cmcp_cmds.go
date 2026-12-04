// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"github.com/itsnotyoutoday/cmcp/sdks/go/textport"
	"strconv"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
	"github.com/itsnotyoutoday/gtfparser"
)

// cmcpUsage is the one-line usage shown for a mistake; the full text is /help cmcp.
const cmcpUsage = `usage: /cmcp [status | keys | screens | close | width <cols|auto|+N|-N> | packs | themes | screen [id] | send <verb> [k=v ...] | focus | log | hide | show | on | off]`

func (c *Client) cmdCmcp(in *gtfparser.Interp, args string) gtfparser.Value {
	args = strings.TrimSpace(args)
	sub, rest, _ := strings.Cut(args, " ")
	rest = strings.TrimSpace(rest)
	s := c.fg
	switch sub {
	case "", "status":
		for _, l := range c.cmcpStatus(s) {
			in.Host.Echo(l)
		}
	case "help", "?":
		c.showHelp("cmcp") // the full text lives in /help cmcp; the usage constant is the short form for errors
		return gtfparser.Int(1)
	case "on", "off":
		in.SetVar("cmcp", sub)
		in.Host.Echo("% cmcp=" + sub + " (applies to connections opened from now on)")
		if sub == "off" && s != nil && s.cm != nil {
			s.cm.Disable(c.cfg.Now())
			c.cmcpPump(s)
		}
		if sub == "off" && s != nil && s.cmcpJS {
			c.jsCmcpStop(s.World.Name, "cmcp off")
		}
	default:
		if !c.cmcpSubcommand(in, s, sub, rest) {
			in.Host.Echo("% /cmcp: unknown subcommand " + sub)
			in.Host.Echo(cmcpUsage)
			in.Host.Echo("% /help cmcp explains them.")
			return gtfparser.Int(0)
		}
	}
	return gtfparser.Int(1)
}

// cmcpReply shows the outcome of a command that failed (a success needs no line: the game's own
// text output and the data change show it).
func (c *Client) cmcpReply(s *Session, n session.Note) {
	r := n.Result
	if r == nil || (r.OK && !r.TimedOut) {
		return
	}
	txt := r.Hint
	if txt == "" {
		txt = r.Err
	}
	if r.TimedOut {
		txt = "no answer"
	}
	line := "% " + r.Cmd + ": " + txt
	if r.HintCmd != "" {
		line += " (try: " + r.HintCmd + ")"
	}
	c.echoTo(s.scr, "", line)
}

// cmcpSounds: gtf plays nothing; with %cmcp_bell on it rings the terminal bell for the events
// of spec 9.9 (and for the Cobra.Event alert types, since a client without audio is not sent Sound.*).
func (c *Client) cmcpSounds(s *Session, reqs []session.SoundRequest) {
	c.hostCues(s, reqs) // a host relays them to the displays that play sound (hostdisplays.go)
	for _, r := range reqs {
		if r.Kind == session.SoundPlay && r.Play != nil && bellEvents[r.Play.Event] {
			c.cmcpBell()
		}
	}
}

var bellEvents = map[string]bool{"red_alert": true, "yellow_alert": true, "proximity_warning": true, "comm_beep": true, "hail": true}

func (c *Client) cmcpBell() {
	switch strings.ToLower(c.in.Var("cmcp_bell")) {
	case "on", "1", "yes", "true":
		c.ui.Beep()
	}
}

func (c *Client) cmcpTheme() string {
	if t := strings.TrimSpace(c.in.Var("cmcp_theme")); t != "" {
		return t
	}
	return "plain"
}

func cmcpThemeNames() []string {
	return []string{"plain", "tng", "klingon", "romulan", "ferengi"}
}

func (c *Client) cmcpSubcommand(in *gtfparser.Interp, s *Session, sub, rest string) bool {
	echo := in.Host.Echo
	switch sub {
	case "screens":
		if s == nil || s.cmcore() == nil {
			echo("% /cmcp screens: no CMCP connection in the foreground")
			break
		}
		u := s.cmcore().UI()
		echo("% screens (the menu shows the ones marked *; the others need another console):")
		for _, o := range u.Screens {
			mark, tail := "*", ""
			if !o.Available {
				mark, tail = " ", "   "+o.HintCmd+" to use"
			}
			echo(fmt.Sprintf("%%  %s %-22s %s%s", mark, o.ID, o.Title, tail))
		}
	case "width":
		if s != nil && s.cmcore() != nil {
			c.cmcpSetWidth(s, rest)
		}
	case "close":
		c.cmcpClose(s)
	case "keys":
		for _, l := range cmcpKeysHelp {
			echo(l)
		}
	case "themes":
		for _, l := range c.cmcpThemesList(s) {
			echo(l)
		}
	case "packs":
		for _, l := range c.cmcpPacksList(s) {
			echo(l)
		}
	case "pack":
		verb, id, _ := strings.Cut(rest, " ")
		id = strings.TrimSpace(id)
		if s == nil || s.cm == nil {
			echo("% /cmcp pack: no CMCP connection in the foreground")
			break
		}
		switch verb {
		case "allow", "deny":
			if !c.packDecide(s, id, verb == "allow") {
				echo("% no pack is waiting for an answer")
			}
		default:
			echo("% usage: /cmcp pack allow|deny [id]")
		}
	case "screen":
		// the same for both clients: a local choice until the game names another screen
		if s == nil || s.cmcore() == nil {
			echo("% /cmcp screen: no CMCP connection in the foreground")
			break
		}
		cs := s.cmScr()
		if rest == "" {
			u := s.cmcore().UI()
			shown := u.Screen.Resolved
			if cs.override != "" {
				shown = cs.override
			}
			echo("% screen: server " + u.Screen.ID + ", showing " + shown)
			break
		}
		cs.override = rest
		c.scheduleRender()
	case "send":
		return c.cmcpSend(in, s, rest)
	case "log":
		if s != nil && s.cmcore() != nil {
			c.cmcpToggleLog(s)
		}
	case "hide", "show":
		if s != nil && s.cmcore() != nil {
			cs := s.cmScr()
			if (cs.view.State() == textport.Off) != (sub == "hide") {
				c.cmcpToggleHide(s)
			}
		}
	case "focus":
		c.cmcpToggleFocus(s)
	default:
		return false
	}
	return true
}

// cmcpSend is /cmcp send <verb> [k=v ...]: the same path as a button (validated against the
// catalogue and the console's verbs, echoed, sent).
func (c *Client) cmcpSend(in *gtfparser.Interp, s *Session, rest string) bool {
	f := strings.Fields(rest)
	if len(f) == 0 || s == nil || s.cmcore() == nil {
		in.Host.Echo("% usage: /cmcp send <verb> [name=value ...]")
		return true
	}
	args := map[string]any{}
	for _, kv := range f[1:] {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			in.Host.Echo("% /cmcp send: " + kv + " is not name=value")
			return true
		}
		if n, err := strconv.ParseFloat(v, 64); err == nil {
			args[k] = n
		} else if v == "true" || v == "false" {
			args[k] = v == "true"
		} else {
			args[k] = v
		}
	}
	t, err := s.cmcore().Command(c.cfg.Now(), f[0], args)
	if err != nil {
		in.Host.Echo("% /cmcp send: " + err.Error())
		return true
	}
	if t.Mutating && t.Echo != "" {
		c.cmcpEcho(s, t.Echo)
	}
	c.cmcpPump(s)
	return true
}

// cmcpKeysHelp is the one key scheme of the screen (docs/CMCP.md "Keyboard").
var cmcpKeysHelp = []string{
	"CMCP screen keys. The areas, in reading order: SCREEN MENU, then the screen's panels; the input line is outside.",
	"  Tab (empty input line) / F2     enter: Tab lands on the screen menu, Shift+Tab on the last panel",
	"  Tab / Shift+Tab                 next / previous area or panel (wraps)",
	"  Esc                             step out to the input line (from a panel or from the menu)",
	"  In the MENU:  Up/Down           move the highlight (arrow + reverse video) through all screens; dim = not available",
	"                Home/End/PgUp/PgDn jump",
	"                Enter             open the highlighted screen and move into its first panel (an unavailable one says 'man <console>')",
	"  In a PANEL:   Up/Down           move in lists, tables and tab rows (they never leave the panel: use Tab)",
	"                Left/Right        move between tabs/buttons in a row, adjust sliders",
	"                Enter             activate;   a button's letter presses it",
	"  F5 or Alt+A                      alert control: choose green/yellow/red (Left/Right), Enter sends, Esc cancels (F5/F6 answer a pack question while one is pending)",
	"  F6 or /cmcp close                close the screen you are on: the game decides (a console is unmanned); wpmu waits for its answer. While a pack question is pending F6 refuses it instead",
	"  Alt+, / Alt+.  or /cmcp width    narrow / widen the game output by 4 columns (side layout), /cmcp width <cols|auto>; limits: 40 columns, and what leaves the widgets 40",
	"  wheel / PageUp / PageDown        scroll the game-output history (%cmcp_mouse off disables mouse reports; Shift selects text while they are on)",
	"  F3 log view, F4 screen off.   Quick aliases, from anywhere in focus mode: [ previous screen, ] next screen, 1-9 the nth screen.",
}
