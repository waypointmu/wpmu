// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/lang/tf"
	gnet "github.com/waypointmu/waypointmu/net"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/wpmu/internal/readerfilter"
)

// reader.go is wpmu's screen-reader mode (docs/design/04, section 8; the plan in
// ~/mush/plans/accessibility-console-client-research-20261221.md).
//
// The setting, in the order it is read:
//
//  1. /set screenreader=on|off typed after start;
//  2. the command line: --reader (on), --reader=on|off|auto, -s (on);
//  3. /set screenreader=... in a startup file (~/.wpmurc);
//  4. $WPMU_SCREENREADER (on, off, auto, 1, 0);
//  5. auto, the default when nothing says: ON only when the environment carries a reader hint
//     (readerHints), and OFF otherwise. A reader is never guessed from the terminal.
//
// What it changes is how THIS client presents: the append-only reader screen (internal/ui/reader.go),
// no panels, no status line, no mouse, no busy animation. What the game is told changes in one place
// only, MTTS bit 64 (setEnv), and a game learns nothing else (not which reader, not any setting).
// With the setting off nothing here runs and the screen is exactly as before.
//
// Variables: screenreader (auto), reader_bar (once), reader_collapse (off).

// readerHints are environment variables that say a reader is in use, when set to 1/true/yes/on (or,
// for EMACSPEAK_DIR, to anything).
var readerHints = []string{"SCREENREADER", "SCREEN_READER", "EMACSPEAK_DIR"}

// readerState is the client's reader bookkeeping.
type readerState struct {
	startDone bool   // the startup files have run
	startVar  string // what screenreader was then
	userSet   bool   // it has been changed since (a /set typed after the start)
	applied   bool   // the value last applied (to the screen, the resolver and the games)
	known     bool   // applied has a value
	bar       bool   // the command bar was printed already
	keys      bool   // the default keys are bound (readerplus.go)
	hidden    bool   // typing was hidden when last looked at
	hiddenFor *Session
	seen      map[string]*announced // widgets /announce watches
}

// readerOnValue reads on/off words.
func readerWord(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "on", "1", "yes", "true", "always":
		return "on"
	case "off", "0", "no", "false", "never":
		return "off"
	}
	return "auto"
}

// readerSetting is the setting as it stands: "on", "off" or "auto".
func (c *Client) readerSetting() string {
	v := readerWord(c.in.Var("screenreader"))
	if c.rdr.startDone && strings.TrimSpace(c.in.Var("screenreader")) != c.rdr.startVar {
		c.rdr.userSet = true
	}
	if f := c.cfg.Reader; f != "" && !c.rdr.userSet {
		return readerWord(f) // the command line beats the startup files, not a /set typed later
	}
	if v != "auto" {
		return v
	}
	return readerWord(os.Getenv("WPMU_SCREENREADER"))
}

// readerOn is whether reader mode is on now.
func (c *Client) readerOn() bool {
	switch c.readerSetting() {
	case "on":
		return true
	case "off":
		return false
	}
	return readerHint(os.Getenv)
}

func readerHint(get func(string) string) bool {
	for _, k := range readerHints {
		v := strings.ToLower(strings.TrimSpace(get(k)))
		if k == "EMACSPEAK_DIR" && v != "" {
			return true
		}
		if v == "1" || v == "true" || v == "yes" || v == "on" {
			return true
		}
	}
	return false
}

// readerStarted records that the startup files have run (the command line is compared with what
// they left).
func (c *Client) readerStarted() {
	c.rdr.startDone = true
	c.rdr.startVar = strings.TrimSpace(c.in.Var("screenreader"))
}

// readerMTTS is what a connection this head opens says about the reader: MTTS bit 64.
func (c *Client) readerMTTS() bool { return c.readerOn() }

// readerSync applies the setting where it matters, on every repaint (cheap when nothing changed).
func (c *Client) readerSync() {
	on := c.readerOn()
	c.ui.SetReader(on)
	lv := c.readerFilterLevel()
	c.ui.RFilter = lv
	c.ui.RCollapse = on && (readerWord(c.in.Var("reader_collapse")) == "on" || lv == readerfilter.Summary)
	c.readerKeys(on)
	if on {
		c.readerEchoWatch()
		c.announceWatch()
	} else {
		c.rdr.hidden, c.rdr.hiddenFor, c.rdr.seen = false, nil, nil
	}
	if c.rdr.known && c.rdr.applied == on {
		return
	}
	first := !c.rdr.known
	c.rdr.known, c.rdr.applied = true, on
	if first && !on {
		return // never on: nothing to undo and nothing to say
	}
	if c.term.on {
		c.termResolve() // the resolver drops colour depth, the mouse and the probe's extras for a reader
	}
	// the games: a live connection learns it through NEW-ENVIRON (an INFO), best effort; TTYPE
	// cannot be pushed, so the next connection carries it from the start
	for _, s := range c.order() {
		if s.conn != nil && s.open() {
			s.write(func(cn *gnet.Conn) error { cn.SetScreenReader(on); return nil })
		}
	}
	if !first {
		if on {
			c.out("Screen reader mode is on. /status says where you are, /last repeats the last line.")
		} else {
			c.out("Screen reader mode is off.")
		}
	}
	if on {
		c.readerBar(false)
	}
}

// readerBarMode is reader_bar: "once" (the default), "on" or "off".
func (c *Client) readerBarMode() string {
	switch strings.ToLower(strings.TrimSpace(c.in.Var("reader_bar"))) {
	case "on", "1", "yes":
		return "on"
	case "off", "0", "no":
		return "off"
	}
	return "once"
}

// readerBarText names its items as the commands that work.
const readerBarText = "Commands: Status: /status (F2)   Last: /last (F3)   Room: /room (F4)   Vitals: /vitals (F5)   Widgets: /readwidget (Ctrl+F6)   Activity: /activity   Raw: /raw   Bar: /bar"

// readerBar prints the command bar: asked for (/bar), or because something started (a start, a
// connection, a world switch). once prints it the first time only; on prints it each time; off never.
func (c *Client) readerBar(asked bool) {
	if !asked {
		switch m := c.readerBarMode(); {
		case m == "off", m == "once" && c.rdr.bar:
			return
		}
	}
	c.rdr.bar = true
	c.out(readerBarText)
}

// readerNote prints a notice in plain words when reader mode is on.
func (c *Client) readerNote(format string, a ...any) {
	if c.readerOn() {
		c.out(fmt.Sprintf(format, a...))
	}
}

// readerMacros runs after the standard library is loaded: its /last macro (the last word of its arguments) would
// shadow the /last command, which replaces it and keeps tf's meaning for anything but the player
// typing /last or /last N.
func (c *Client) readerMacros() {
	// The library's macro goes and the command is registered after it: a macro and a command of
	// one name make the engine warn "conflicts with the builtin command".
	if m := c.in.FindMacro("last"); m != nil {
		c.in.UndefID(m.ID)
	}
	c.in.RegisterCommand("last", c.cmdLast)
}

// ---- commands ----

func (c *Client) installReader() {
	c.in.RegisterCommand("status", c.cmdStatus)
	c.in.RegisterCommand("wpmu_last", c.cmdLast)
	c.in.RegisterCommand("room", c.cmdRoom)
	c.in.RegisterCommand("vitals", c.cmdVitals)
	c.in.RegisterCommand("bar", c.cmdBar)
	c.installReaderPlus()
}

func (c *Client) cmdBar(_ *tfe.Interp, _ string) tfe.Value {
	c.readerBar(true)
	return tfe.Int(1)
}

// since says how long ago in words.
func since(d time.Duration) string {
	d = d.Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d seconds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d minutes", int(d.Minutes()))
	}
	return fmt.Sprintf("%d hours %d minutes", int(d.Hours()), int(d.Minutes())%60)
}

// cmdStatus is /status: where you are, in plain lines.
func (c *Client) cmdStatus(_ *tfe.Interp, _ string) tfe.Value {
	s := c.fg()
	if s == nil {
		c.out("Status: no world is in the foreground. /connect or /listworlds starts one.")
	} else {
		conn := "not connected"
		switch {
		case s.open():
			conn = "connected"
			if !s.connectedAt.IsZero() {
				conn += " for " + since(c.cfg.Now().Sub(s.connectedAt))
			}
		case s.dead():
			conn = "disconnected"
		case s.state != tfe.SockNew:
			conn = "connecting"
		}
		c.out("World: " + s.World.Name + ", " + conn + ".")
		if s.World.Host != "" {
			c.out("Address: " + s.World.Host + " " + s.World.Port + ".")
		}
	}
	if c.sq != nil && c.sq.active() {
		n := len(c.sq.sq.Presence())
		c.out(fmt.Sprintf("Relay: on, %d %s attached.", n, pl(n, "client", "clients")))
		if s != nil && s.squatID != "" {
			who := controlWords(c.sq.sq.ControlOf(s.squatID))
			if who == "" {
				who = "this relay"
			}
			c.out("Control: " + who + ".")
		}
	} else {
		c.out("Relay: off.")
	}
	var un []string
	for _, o := range c.order() {
		if o != s && o.scr.Unseen > 0 {
			un = append(un, fmt.Sprintf("%s %d %s", o.World.Name, o.scr.Unseen, pl(o.scr.Unseen, "line", "lines")))
		}
	}
	if len(un) == 0 {
		c.out("Unread in other worlds: none.")
	} else {
		c.out("Unread in other worlds: " + strings.Join(un, ", ") + ".")
	}
	if c.readerOn() {
		c.out("Screen reader mode: on.")
	} else {
		c.out("Screen reader mode: off.")
	}
	return tfe.Int(1)
}

func pl(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// cmdLast is /last [N]: the last N lines the game sent (default 1), as plain lines.
//
// The standard library has a /last of its own (the last word of its arguments, used by its macros), so this is the
// reader's only when the player typed it with no argument or one number; anything else is tf's.
func (c *Client) cmdLast(in *tfe.Interp, args string) tfe.Value {
	n := 1
	a := strings.TrimSpace(args)
	v, err := strconv.Atoi(a)
	if (a != "" && (err != nil || v < 1)) || !tf.PlayerTyped(c, args, "last") {
		f := strings.Fields(args)
		if len(f) == 0 {
			return in.Run("/result {L}")
		}
		return in.Run("/result " + strings.ReplaceAll(f[len(f)-1], "%", "%%"))
	}
	if a != "" {
		n = min(v, 200)
	}
	var got []string
	for _, l := range c.readerGameLines(n, false) {
		got = append(got, l.res.Text)
	}
	if len(got) == 0 {
		c.out("Last: nothing from the game yet.")
		return tfe.Int(0)
	}
	for _, l := range got {
		c.out(l)
	}
	return tfe.Int(1)
}

// gmcpMap is the GMCP package as a map, if the game sent one.
func (c *Client) gmcpMap(pkg string) (map[string]any, bool) {
	s := c.fg()
	if s == nil {
		return nil, false
	}
	v, ok := s.store.Resolve("gmcp:" + pkg)
	if !ok {
		return nil, false
	}
	m, ok := v.(map[string]any)
	return m, ok && len(m) > 0
}

func gmcpText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "yes"
		}
		return "no"
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

// cmdRoom is /room: the room the game described with GMCP Room.Info, if it does.
func (c *Client) cmdRoom(_ *tfe.Interp, _ string) tfe.Value {
	m, ok := c.gmcpMap("Room.Info")
	if !ok {
		c.out("Room: not provided by this game.")
		return tfe.Int(0)
	}
	if n := gmcpText(m["name"]); n != "" {
		c.out("Room: " + n + ".")
	}
	if a := gmcpText(m["area"]); a != "" {
		c.out("Area: " + a + ".")
	}
	if e, ok := m["exits"].(map[string]any); ok && len(e) > 0 {
		var ex []string
		for d := range e {
			ex = append(ex, d)
		}
		sort.Strings(ex)
		c.out("Exits: " + strings.Join(ex, ", ") + ".")
	}
	return tfe.Int(1)
}

// cmdVitals is /vitals: Char.Vitals as "name value" pairs.
func (c *Client) cmdVitals(_ *tfe.Interp, _ string) tfe.Value {
	m, ok := c.gmcpMap("Char.Vitals")
	if !ok {
		c.out("Vitals: not provided by this game.")
		return tfe.Int(0)
	}
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, k+" "+gmcpText(m[k]))
	}
	c.out("Vitals: " + strings.Join(parts, ", ") + ".")
	return tfe.Int(1)
}
