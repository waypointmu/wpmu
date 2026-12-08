// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || linux || freebsd

package client

// detach_remote.go: `wpmu --remote-inspect|--remote-act|--remote-off instance=...`: remote control
// switched in a running client from another terminal. Scripts never enable developer-level things:
// a request from anything a client started is refused, and the client itself reads the yes from the
// terminal the request comes from (internal/detach guard_unix.go).

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/remotecontrol"

	"github.com/waypointmu/wpmu/internal/detach"
)

func (s *doorServer) remote(conn *detach.Conn, pid int, m detach.Msg, files []*os.File) {
	say := func(line string) { _ = conn.Send(detach.Msg{Ev: "say", Msg: line}) }
	done := func(status int) { _ = conn.Send(detach.Msg{Ev: "done", Status: status}) }
	s.mu.Lock()
	c := s.c
	s.mu.Unlock()
	refuse := func(why string) {
		if c != nil {
			c.cfg.DiagLog.Infof("remote", "", "a request from outside (process %d) was refused: %s", pid, why)
		}
		say("wpmu: refused: " + why + ".")
		done(1)
	}
	if c == nil || c.rc.ctl.Load() == nil {
		refuse("that wpmu is not ready")
		return
	}
	if m.Mode != "inspect" && m.Mode != "act" && m.Mode != "off" {
		refuse("unknown request")
		return
	}
	clients := map[int]bool{s.pid: true}
	for _, p := range detach.PIDs(s.dir) {
		clients[p] = true
	}
	if why := detach.StartedBy(pid, clients); why != "" {
		refuse(why + ". Remote control is switched by you, at your own terminal")
		return
	}
	s.mu.Lock()
	busy := s.asking
	s.asking = true
	s.mu.Unlock()
	if busy {
		refuse("another request is being answered")
		return
	}
	defer func() {
		s.mu.Lock()
		s.asking = false
		s.mu.Unlock()
	}()
	if m.Mode == "off" {
		s.remoteSwitched(c, c.rcOutside(false, false, 0), "off")
		say(fmt.Sprintf("Remote control is off in wpmu %d.", s.pid))
		done(0)
		return
	}
	if len(files) != 1 {
		refuse("it must be typed at a terminal, where you confirm it")
		return
	}
	if err := detach.ForegroundOf(files[0], pid); err != nil {
		refuse("it must be typed at a terminal, where you confirm it (" + err.Error() + ")")
		return
	}
	port, err := c.rcFreePort(m.Port)
	if err != nil {
		refuse(err.Error())
		return
	}
	in := s.info()
	who := "wpmu " + strconv.Itoa(s.pid)
	if in.Alias != "" {
		who += " (" + in.Alias + ")"
	}
	worlds := strings.Join(in.Worlds, ", ")
	if worlds == "" {
		worlds = "none"
	}
	title, text := remotecontrol.Question(m.Mode, port)
	q := fmt.Sprintf("%s, %s, worlds: %s\r\n%s\r\n  %s\r\nType yes and press Enter to allow it; anything else refuses: ",
		who, in.State, worlds, title, text)
	gone := func() bool {
		_ = conn.U.SetReadDeadline(time.Now().Add(time.Millisecond))
		_, _, err := conn.Recv()
		if err == nil {
			return false
		}
		ne, ok := errors.AsType[net.Error](err)
		return !ok || !ne.Timeout()
	}
	answer, err := detach.AskLine(files[0], q, 2*time.Minute, gone)
	if err != nil {
		refuse(err.Error())
		return
	}
	if !strings.EqualFold(answer, "yes") {
		say("Remote control was not changed.")
		done(1)
		return
	}
	st := c.rcOutside(true, m.Mode == "act", port)
	if st.Error != "" {
		refuse(st.Error)
		return
	}
	c.cfg.DiagLog.Infof("remote", "", "turned on (%s) on port %d, confirmed at a terminal outside wpmu", m.Mode, st.Port)
	s.remoteSwitched(c, st, m.Mode)
	say(fmt.Sprintf("Remote control is ON (%s) in %s.", m.Mode, who))
	say("URL: " + st.Address)
	say("Token file: " + st.TokenPath)
	say("Add it to Claude Code (once): " + rcAddCommand(st))
	say(fmt.Sprintf("Off again: wpmu --remote-off instance=%d (or /remote off in wpmu).", s.pid))
	done(0)
}

// rcAddCommand names the server by its port when it is not the usual one, so that several
// instances can be added.
func rcAddCommand(st remotecontrol.State) string {
	if st.Port == remotePort {
		return st.Command
	}
	return strings.Replace(st.Command, "--transport http wpmu ", fmt.Sprintf("--transport http wpmu-%d ", st.Port), 1)
}

// rcFreePort is the port for a server switched on from outside: the one asked for, the one already
// in use here, else the first free one from the usual port on.
func (c *Client) rcFreePort(want int) (int, error) {
	if want != 0 {
		return want, nil
	}
	if st := c.rc.ctl.Load().State(); st.On {
		return st.Port, nil
	}
	base := c.cfg.Remote.Port
	if base == 0 {
		base = remotePort
	}
	for p := base; p < base+100 && p <= 65535; p++ {
		l, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(p))
		if err == nil {
			l.Close()
			return p, nil
		}
	}
	return 0, fmt.Errorf("no free port from %d on", base)
}

// rcOutside switches the server. Away from the client's goroutine, as rcSwitch is.
func (c *Client) rcOutside(inspect, act bool, port int) remotecontrol.State {
	old := c.rc.ctl.Load()
	if !inspect {
		return old.Set(false, false)
	}
	old.Close()
	ctl := remotecontrol.NewControl(c.rcConfig(remotecontrol.Options{Inspect: true, Act: act, Port: port}))
	c.rc.ctl.Store(ctl)
	return ctl.State()
}

// remoteSwitched shows the change in the client, and again at the next attach when nobody is there
// to see it.
func (s *doorServer) remoteSwitched(c *Client, st remotecontrol.State, mode string) {
	shown := make(chan struct{})
	s.post(func(c *Client) {
		defer close(shown)
		c.rc.ask = ""
		var note string
		if st.On {
			note = fmt.Sprintf("%% Remote control was turned ON (%s) at %s from a terminal outside wpmu, %s. /remote off turns it off.",
				mode, st.Address, time.Now().Format("2006-01-02 15:04"))
		} else {
			note = "% Remote control was turned off from a terminal outside wpmu, " + time.Now().Format("2006-01-02 15:04") + "."
		}
		c.rc.on, c.rc.act = st.On, st.On && st.Act
		c.rc.chosen = &remoteRec{Inspect: c.rc.on, Act: c.rc.act} // /restart keeps no more than that
		c.privateLine(note)
		s.mu.Lock()
		if s.state != detach.Attached {
			s.notes = []string{"% While you were away: " + strings.TrimPrefix(note, "% ")}
		}
		s.mu.Unlock()
		c.afterTask()
	})
	select {
	case <-shown:
	case <-c.done:
	case <-time.After(5 * time.Second):
	}
}
