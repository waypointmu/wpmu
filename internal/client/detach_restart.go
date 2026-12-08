// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || linux || freebsd

package client

// detach_restart.go: /restart of a background client. It execs in place, so the process number and
// the socket's name stay; the listening socket and the connection to the doorway go along. The
// terminal's descriptors do not: the new process asks the doorway to send them again.

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"sync/atomic"
	"time"

	"github.com/waypointmu/wpmu/internal/detach"
)

const secDoor = "door"

// doorRuns says that this process is a background client, whose restart must not go to a binary that
// does not know how to carry on without a terminal of its own.
var doorRuns atomic.Bool

type doorSection struct {
	Present   bool      `json:"present,omitempty"`
	Listener  int       `json:"listener"`
	Conn      int       `json:"conn"` // -1: detached
	Suspended bool      `json:"suspended,omitempty"`
	Pending   []byte    `json:"pending,omitempty"` // read from the doorway and not used yet
	Orig      []byte    `json:"orig,omitempty"`    // the terminal settings to restore
	TTY       string    `json:"tty,omitempty"`
	Alias     string    `json:"alias,omitempty"`
	State     string    `json:"state,omitempty"`
	Since     time.Time `json:"since"`
	W         int       `json:"w"`
	H         int       `json:"h"`
	Notes     []string  `json:"notes,omitempty"`
}

type doorCarrier struct{}

func init() { RegisterRestartSection(secDoor, doorCarrier{}) }

func doorOf(c *Client) *doorServer { s, _ := c.cfg.Door.(*doorServer); return s }

func (doorCarrier) Version() int                                      { return 1 }
func (doorCarrier) Required() bool                                    { return doorRuns.Load() }
func (doorCarrier) RestartPlan(*Client) (carried, ends []RestartItem) { return nil, nil }

// RestartQuiesce stops taking connections and reading the doorway, so nothing is lost in a process
// that is about to be replaced.
func (doorCarrier) RestartQuiesce(c *Client) error {
	s := doorOf(c)
	if s == nil || s.ln == nil {
		return nil
	}
	s.mu.Lock()
	s.paused = true
	_ = s.ln.SetDeadline(time.Unix(1, 0))
	if s.att != nil {
		_ = s.att.conn.U.SetReadDeadline(time.Unix(1, 0))
	}
	s.mu.Unlock()
	for end := time.Now().Add(2 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		s.mu.Lock()
		still := s.acceptParked && (s.att == nil || s.att.parked)
		s.mu.Unlock()
		if still {
			return nil
		}
		if time.Now().After(end) {
			doorCarrier{}.RestartRollback(c)
			return errors.New("the socket did not stop in time")
		}
	}
}

func (doorCarrier) RestartRollback(c *Client) {
	if s := doorOf(c); s != nil {
		s.mu.Lock()
		s.paused = false
		s.cond.Broadcast()
		s.mu.Unlock()
	}
}

func (doorCarrier) RestartSave(c *Client, w *RestartWriter) (any, error) {
	s := doorOf(c)
	if s == nil || s.ln == nil {
		return doorSection{}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sec := doorSection{Present: true, Conn: -1, Alias: s.alias, State: s.state, Since: s.since, W: s.w, H: s.h, Notes: s.notes}
	f, err := s.ln.File()
	if err != nil {
		return nil, err
	}
	sec.Listener = w.AddFile("listener", f)
	if a := s.att; a != nil {
		f, err := a.conn.U.File()
		if err != nil {
			return nil, err
		}
		sec.Conn = w.AddFile("doorway", f)
		sec.Suspended, sec.Pending, sec.TTY, sec.Orig = a.suspended, a.conn.Pending(), a.ttyName, a.orig
		if a.tty != nil {
			sec.Orig = a.tty.State()
		}
	}
	return sec, nil
}

// The new process takes the sockets before the client is built (adopt); the rehearsal only has to
// find them.
func (doorCarrier) RestartRestore(_ *Client, ctx *RestoreContext, _ int, data json.RawMessage) error {
	var sec doorSection
	if err := json.Unmarshal(data, &sec); err != nil {
		return err
	}
	if !sec.Present || !ctx.Probe {
		return nil
	}
	if _, err := ctx.File(sec.Listener); err != nil {
		return err
	}
	if sec.Conn >= 0 {
		_, err := ctx.File(sec.Conn)
		return err
	}
	return nil
}

// adopt takes over the sockets of the process /restart replaced, and gets the terminal back from the
// doorway before anything is drawn.
func (s *doorServer) adopt(r *Restoration) error {
	var sec doorSection
	if r == nil {
		return errors.New("no state")
	}
	if err := r.optional(secDoor, &sec); err != nil {
		return err
	}
	take := func(slot int) (*os.File, error) {
		if slot < 0 || slot >= len(r.files) || r.files[slot] == nil {
			return nil, errors.New("a socket is missing")
		}
		return r.files[slot], nil
	}
	f, err := take(sec.Listener)
	if err != nil {
		return err
	}
	l, err := net.FileListener(f)
	f.Close() // FileListener has its own copy
	if err != nil {
		return err
	}
	ln, ok := l.(*net.UnixListener)
	if !ok {
		return errors.New("not a Unix socket")
	}
	ln.SetUnlinkOnClose(false)
	s.ln, s.alias, s.since, s.notes = ln, sec.Alias, sec.Since, sec.Notes
	s.w, s.h = sec.W, sec.H
	if sec.Conn < 0 {
		return nil
	}
	f, err = take(sec.Conn)
	if err != nil {
		return err
	}
	conn, err := detach.FromFile(f, sec.Pending)
	f.Close()
	if err != nil {
		return nil // detached, then
	}
	a := &attachment{conn: conn, orig: sec.Orig, ttyName: sec.TTY, suspended: sec.Suspended}
	if conn.Send(detach.Msg{Ev: "resend"}) != nil {
		conn.Close()
		return nil
	}
	s.att, s.state = a, sec.State
	if sec.Suspended {
		return nil // the doorway is stopped: it answers after fg (regain)
	}
	_ = conn.U.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		m, files, err := conn.Recv()
		if err != nil {
			if ne, ok := errors.AsType[net.Error](err); !ok || !ne.Timeout() {
				conn.Close()
				s.att, s.state = nil, detach.Detached
			}
			break
		}
		if m.Op != "fds" {
			for _, f := range files {
				f.Close()
			}
			continue
		}
		if n, err := openAttachment(conn, files, m, sec.Orig); err == nil {
			s.att, s.state = n, detach.Attached
		}
		break
	}
	_ = conn.U.SetReadDeadline(time.Time{})
	return nil
}
