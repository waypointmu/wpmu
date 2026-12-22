// SPDX-License-Identifier: GPL-3.0-or-later

package client

// remotectl.go: the terminal's side of waypointmu/remotecontrol, the local MCP server by which
// Claude Code on this computer can look into the running wpmu. It is off unless wpmu was started
// with --remote-inspect or --remote-act, or the player typed /remote and pressed y. The status
// line shows a marker while it is on. Nothing is remembered: the next start is off again.
// Its tools are in remotetools.go, what it may type and run in remoteinput.go.

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/devtools"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/paths"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/waypointmu/remotecontrol"

	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/registry"
	"github.com/waypointmu/wpmu/internal/ui"
)

// remotePort is wpmu's default port (the desktop client's is 47700).
const remotePort = 47701

type rcState struct {
	ctl atomic.Pointer[remotecontrol.Control]
	hub *devtools.Hub // set before the control, then only read
	// on the client's goroutine
	on, act bool
	ask     string // /remote inspect|act waiting for the player's y
	// chosen is what the player last switched to with /remote (nil: nothing yet): /restart keeps
	// no more than that
	chosen *remoteRec
	// injecting marks the server's own input being handled; blocked that it tried to answer
	injecting, blocked bool
}

// rcStart makes the switch, and starts the server when wpmu was started with the options. It is
// posted before any connection so that the traffic is recorded from the first byte.
func (c *Client) rcStart() {
	if c.cfg.Headless {
		return
	}
	c.Post(func(*gtfparser.Interp) {
		c.rc.hub = c.devtoolsHub()
		ctl := remotecontrol.NewControl(c.rcConfig(c.cfg.Remote))
		c.rc.ctl.Store(ctl)
		if c.cfg.Remote.On() {
			c.rcShow(ctl.State())
		}
	})
}

// remoteSocket is wpmu's remote-control socket: in this user's own run folder, so no other account can
// reach it, and no port is taken. (With --remote-port the loopback port is used instead.)
func remoteSocket(home string) string {
	e := pathsEnv(home)
	return remotecontrol.SocketPath(paths.RunDirFor(e, "remote-wpmu.sock"), "wpmu")
}

func (c *Client) rcConfig(o remotecontrol.Options) remotecontrol.Config {
	return remotecontrol.Config{Options: o, App: "wpmu", Version: Version,
		Dir: wpmuHome(c.cfg.HomeDir), DefaultPort: remotePort, Host: rcHost{c},
		Socket: remoteSocket(c.cfg.HomeDir), Bridge: exePath() + " --remote-bridge",
		Changed: func() { c.Post(func(*gtfparser.Interp) { c.scheduleRender() }) }}
}

func (c *Client) rcClose() { c.rc.ctl.Load().Close() }

// rcShow takes over a state and prints it.
func (c *Client) rcShow(st remotecontrol.State) {
	c.rc.on, c.rc.act = st.On, st.On && st.Act
	for _, l := range remotecontrol.Describe(st) {
		c.privateLine(l)
	}
	c.privateLine("% Token file: " + st.TokenPath)
	c.scheduleRender()
}

// cmdRemote is /remote: the player's alone, and only as a line typed at this keyboard.
func (c *Client) cmdRemote(_ *gtfparser.Interp, args string) gtfparser.Value {
	if !tf.PlayerTyped(c, args, "remote") {
		c.echoLine(mpkg.NotTyped)
		return gtfparser.Int(0)
	}
	verb, err := remotecontrol.ParseCommand(args)
	if err != nil {
		c.echoLine(err.Error())
		return gtfparser.Int(0)
	}
	ctl := c.rc.ctl.Load()
	if ctl == nil || c.cfg.Headless {
		c.echoLine("% /remote: not available here")
		return gtfparser.Int(0)
	}
	c.rc.ask = ""
	switch verb {
	case "":
		c.rcShow(ctl.State())
	case "off":
		c.rcSwitch(ctl, false, false)
	default:
		if len(c.asks) > 0 {
			c.echoLine("% /remote: answer the question that is waiting first.")
			return gtfparser.Int(0)
		}
		title, text := remotecontrol.Question(verb, ctl.State().Port)
		c.rc.ask = verb
		c.privateLine("% " + title)
		c.privateLine("%   " + text)
		c.privateLine("% Press y to allow it; n, Esc or Enter leaves it as it is. (one key)")
	}
	return gtfparser.Int(1)
}

// rcSwitch changes the server away from the client's goroutine: closing it waits for requests in
// progress, which may be waiting for that goroutine.
func (c *Client) rcSwitch(ctl *remotecontrol.Control, inspect, act bool) {
	c.rc.chosen = &remoteRec{Inspect: inspect || act, Act: act}
	if !inspect {
		c.rc.on, c.rc.act = false, false
	}
	go func() {
		st := ctl.Set(inspect, act)
		c.Post(func(*gtfparser.Interp) { c.rcShow(st); c.afterTask() })
	}()
}

// rcAnswer takes the player's answer to /remote's question. Only keyboardKeys calls it, with what
// was read from the terminal: nothing else in the client can answer.
func (c *Client) rcAnswer(s string) bool {
	if c.rc.ask == "" || s == "" || strings.HasPrefix(s, "\x1b") && len(s) > 1 {
		return false
	}
	verb := c.rc.ask
	cancel := func(why string) {
		c.rc.ask = ""
		c.privateLine("% Remote control was not changed" + why + ".")
	}
	if len(c.asks) > 0 { // which question would a y answer? Neither is guessed
		cancel(": another question arrived; type /remote " + verb + " again")
		return false
	}
	if c.in.Input().Text() != "" {
		cancel("")
		return false
	}
	switch s {
	case "y", "Y":
		c.rc.ask = ""
		if ctl := c.rc.ctl.Load(); ctl != nil {
			c.rcSwitch(ctl, true, verb == "act")
		}
	case "n", "N", "\r", "\n", "\x1b":
		cancel("")
	default:
		if s[0] >= 0x20 { // other typing withdraws the question and goes to the input line
			cancel("")
		}
		return false
	}
	return true
}

// rcMarker puts the marker on the status line, left of the clock, while the server is on.
func (c *Client) rcMarker(u *ui.UI, rows [][]layout.Cell) [][]layout.Cell {
	if !c.rc.on {
		return rows
	}
	text := " REMOTE "
	if c.rc.act {
		text = " REMOTE ACT "
	}
	u.StatH = max(u.StatH, 1)
	if len(rows) == 0 {
		rows = [][]layout.Cell{ui.PlainCells(strings.Repeat(" ", u.W), layout.Attr{Reverse: true})}
	}
	mark := ui.PlainCells(text, layout.Attr{Bold: true, FG: layout.Color{Kind: layout.ANSI, N: 15}, BG: layout.Color{Kind: layout.ANSI, N: 1}})
	row := append([]layout.Cell(nil), rows[0]...)
	for len(row) < u.W {
		row = append(row, layout.Cell{R: ' '})
	}
	at := max(u.W-len(mark)-8, 0)
	copy(row[at:], mark)
	rows[0] = row
	return rows
}

// ---- the host ----

type rcHost struct{ c *Client }

var errClosing = errors.New("wpmu is closing")

// Do runs fn on the client's goroutine.
func (h rcHost) Do(fn func()) (err error) {
	done := make(chan error, 1)
	h.c.Post(func(*gtfparser.Interp) {
		defer func() {
			if r := recover(); r != nil {
				h.c.cfg.DiagLog.Errorf("remote", "", "a request failed: %v", r)
				done <- fmt.Errorf("the request failed inside wpmu: %v", r)
				return
			}
			done <- nil
		}()
		fn()
		h.c.afterTask()
	})
	select {
	case err = <-done:
		return err
	case <-h.c.done:
		return errClosing
	case <-time.After(15 * time.Second):
		return errors.New("wpmu is busy and did not answer")
	}
}

// do is Do for work that can fail.
func (h rcHost) do(fn func() error) error {
	var ferr error
	if err := h.Do(func() { ferr = fn() }); err != nil {
		return err
	}
	return ferr
}

func (h rcHost) session(world string) (*Session, error) {
	if s := h.c.sess(world); s != nil {
		return s, nil
	}
	return nil, fmt.Errorf("there is no world %q", world)
}

func (h rcHost) Gplus(world string) (remotecontrol.GplusInfo, error) {
	s, err := h.session(world)
	if err != nil {
		return remotecontrol.GplusInfo{}, err
	}
	if s.gpv == nil {
		return remotecontrol.GplusInfo{}, errors.New("this world has no GMCP+ presentation")
	}
	info := remotecontrol.GplusInfo{World: s.gpv.world, GNext: h.c.gp.gnext}
	if !s.gpv.dirty {
		info.Model = s.gpv.model
	}
	return info, nil
}

func (h rcHost) Packages() *mpkg.Manager { return h.c.pkgManager() }

func (h rcHost) DevTools() *devtools.Hub { return h.c.rc.hub }

func (h rcHost) Worlds() ([]remotecontrol.World, error) {
	out := []remotecontrol.World{}
	err := h.Do(func() {
		for _, s := range h.c.socketSessions(registry.Control) {
			state := "ended"
			switch {
			case s.open():
				state = "connected"
			case !s.dead():
				state = "connecting"
			}
			w := remotecontrol.World{Name: s.sockKey(), Host: s.World.Host, TLS: s.World.SSL, State: state,
				Foreground: s == h.c.fg(), EchoOff: !h.c.localEchoOf(s), Unread: s.scr.Unseen}
			w.Port = atoi(s.World.Port, 0)
			if s.remote != nil {
				w.Relay = "attached"
			}
			if state == "ended" {
				w.EndedReason = s.endReason
			}
			out = append(out, w)
		}
	})
	return out, err
}

func (h rcHost) Scrollback(world string, before uint64, limit int) ([]remotecontrol.Line, error) {
	var out []remotecontrol.Line
	err := h.do(func() error {
		scr := h.c.base
		if world != "" {
			s, err := h.session(world)
			if err != nil {
				return err
			}
			scr = s.scr
		}
		end := scr.SB.Logical()
		if before > 0 && before-1 < uint64(end) {
			end = int(before - 1)
		}
		for i := max(end-limit, 0); i < end; i++ {
			kind := ""
			if scr.SB.IsLocal(i) {
				kind = "client"
			}
			out = append(out, remotecontrol.Line{Seq: uint64(i + 1), Kind: kind, Text: scr.SB.Text(i)})
		}
		return nil
	})
	return out, err
}

// Secrets are the passwords of every world the client knows.
func (h rcHost) Secrets() []string {
	var out []string
	_ = h.Do(func() {
		for _, w := range h.c.worldList(registry.WorldsForPeers) {
			out = append(out, w.Password)
		}
		for _, s := range h.c.order() {
			out = append(out, s.World.Password)
		}
	})
	return out
}

// Send is a click on a link: the line goes to the game, never to the interpreter.
func (h rcHost) Send(world, line string) error {
	return h.do(func() error {
		s, err := h.session(world)
		if err != nil {
			return err
		}
		if !s.open() {
			return errors.New("that world is not connected")
		}
		if s.remote != nil && strings.HasPrefix(strings.TrimSpace(line), "/") {
			return errors.New("a line starting with / is not sent to a relay's world")
		}
		text, ok := h.c.atSend(s.World.Name, line) // scripts belong to the world, not the socket
		if !ok {
			return nil
		}
		return s.sendLine(text)
	})
}

func (h rcHost) Focus(world string) error {
	return h.do(func() error {
		s, err := h.session(world)
		if err == nil {
			h.c.foreground(s, false)
		}
		return err
	})
}

func (h rcHost) Reconnect(world string) error {
	return h.do(func() error {
		s, err := h.session(world)
		if err != nil {
			return err
		}
		if s.remote != nil {
			return errors.New("a relay's world is not reconnected from here")
		}
		w, o := s.World, s.opts
		if !s.dead() {
			if err := h.c.Disconnect(world); err != nil {
				return err
			}
		}
		return h.c.connect(w, o)
	})
}

func (h rcHost) Redraw() error {
	return h.Do(func() { h.c.ui.Redraw(); h.c.Render() })
}
