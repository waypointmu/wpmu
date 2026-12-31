// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || linux || freebsd

package client

// detach_server.go: the client that runs in the background (internal/detach). It has no terminal of
// its own: while a doorway is connected it draws on the doorway's, and otherwise nowhere, keeping
// the last size so the screen stays as it was. Taking and letting go of a terminal happens on the
// client's goroutine; the socket's goroutines only post to it.

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/waypointmu/waypointmu/tfe"

	"github.com/waypointmu/wpmu/internal/detach"
	"github.com/waypointmu/wpmu/internal/ui"
)

type doorServer struct {
	dir     string
	pid     int
	resized chan struct{}

	mu     sync.Mutex
	cond   *sync.Cond
	c      *Client
	ln     *net.UnixListener
	att    *attachment
	w, h   int // the last window size
	alias  string
	state  string
	since  time.Time
	worlds []string // as last asked
	notes  []string // for the next attach
	closed bool
	asking bool // a question about remote control is open
	status int  // the exit status a signal asked for
	// /restart: nothing is accepted or read while paused; the two loops say when they are still
	paused       bool
	acceptParked bool
}

// attachment is one doorway's terminal. tty is nil while a restarted client waits for the doorway to
// send the descriptors again.
type attachment struct {
	conn      *detach.Conn
	in, out   *os.File
	tty       *ui.TTY
	w         *termWriter
	suspended bool // Ctrl-Z: the terminal is the shell's
	ttyName   string
	orig      []byte // the terminal settings to restore, while tty is nil
	parked    bool   // its reader is still, for /restart
}

func newDoorServer(dir string) *doorServer {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs // /lcd moves the working folder
	}
	s := &doorServer{dir: dir, pid: os.Getpid(), resized: make(chan struct{}, 1), w: 80, h: 24, state: detach.Detached, since: time.Now()}
	s.cond = sync.NewCond(&s.mu)
	return s
}

// ---- the terminal the client sees ----

type doorTerm struct{ s *doorServer }

// live is the attachment that may be drawn on, nil for none.
func (s *doorServer) live() *attachment {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a := s.att; a != nil && a.tty != nil && !a.suspended {
		return a
	}
	return nil
}

// Write draws, or throws away what there is no terminal for.
func (t doorTerm) Write(p []byte) (int, error) {
	if a := t.s.live(); a != nil {
		return a.w.Write(p)
	}
	return len(p), nil
}

// Shown reports whether a terminal takes what is drawn (watched.go).
func (t doorTerm) Shown() bool { return t.s.live() != nil }

// Size is the window's, and the last one while there is none.
func (t doorTerm) Size() (int, int) {
	s := t.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if a := s.att; a != nil && a.tty != nil && !a.suspended {
		s.w, s.h = a.tty.Size()
	}
	return s.w, s.h
}

func (t doorTerm) SetMouse(on bool) {
	if a := t.s.live(); a != nil {
		a.tty.SetMouse(on)
	}
}

func (t doorTerm) SetReports(focus, theme bool) {
	if a := t.s.live(); a != nil {
		a.tty.SetReports(focus, theme)
	}
}

type doorKeys struct{ s *doorServer }

// Read reads the keys of whichever terminal is attached, and waits while there is none. A terminal
// that ends detaches instead of ending the client.
func (k doorKeys) Read(b []byte) (int, error) {
	s := k.s
	for {
		s.mu.Lock()
		for !s.closed && (s.att == nil || s.att.tty == nil) {
			s.cond.Wait()
		}
		if s.closed {
			for { // the process is ending: an error here would be taken for the keyboard's
				s.cond.Wait()
			}
		}
		a := s.att
		s.mu.Unlock()
		n, err := a.tty.Input().Read(b)
		if n > 0 {
			return n, nil
		}
		if err != nil && !errors.Is(err, ui.ErrInputStopped) {
			s.lost(a)
		}
		s.mu.Lock()
		for s.att == a && !s.closed {
			s.cond.Wait()
		}
		s.mu.Unlock()
	}
}

// Pause and Resume are /restart's (keyPauser).
func (k doorKeys) Pause(d time.Duration) bool {
	if a := k.s.live(); a != nil {
		return a.tty.Pause(d)
	}
	return false
}

func (k doorKeys) Resume() {
	if a := k.s.live(); a != nil {
		a.tty.Resume()
	}
}

// termWriter writes to a terminal that may stop taking output (a hung connection): once hurried, a
// write that does not finish is left behind, so that the terminal can be given up.
type termWriter struct {
	f           *os.File
	mu          sync.Mutex
	ch          chan []byte
	done        chan error
	hurried     chan struct{}
	gone        chan struct{}
	hurry, drop sync.Once
}

func newTermWriter(f *os.File) *termWriter {
	w := &termWriter{f: f, ch: make(chan []byte), done: make(chan error, 1), hurried: make(chan struct{}), gone: make(chan struct{})}
	go func() {
		for {
			select {
			case b := <-w.ch:
				_, err := w.f.Write(b)
				w.done <- err
			case <-w.gone:
				return
			}
		}
	}()
	return w
}

func (w *termWriter) Hurry()   { w.hurry.Do(func() { close(w.hurried) }) }
func (w *termWriter) Abandon() { w.drop.Do(func() { close(w.gone) }) }

func (w *termWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	select {
	case <-w.gone:
		return len(p), nil
	default:
	}
	select {
	case w.ch <- bytes.Clone(p):
	case <-w.gone:
		return len(p), nil
	}
	select {
	case err := <-w.done:
		return len(p), err
	case <-w.gone:
		return len(p), nil
	case <-w.hurried:
	}
	select {
	case err := <-w.done:
		return len(p), err
	case <-time.After(500 * time.Millisecond):
		w.Abandon()
	case <-w.gone:
	}
	return len(p), nil
}

// ---- taking and letting go ----

// open puts a doorway's terminal in raw mode.
func openAttachment(conn *detach.Conn, files []*os.File, m detach.Msg, orig []byte) (*attachment, error) {
	if len(files) != 2 {
		for _, f := range files {
			f.Close()
		}
		return nil, errors.New("no terminal was passed")
	}
	detach.ApplyTerminalEnv(m.Env, os.Setenv, os.Unsetenv)
	w := newTermWriter(files[1])
	tty, err := ui.OpenTTYOn(files[0], files[1], w, orig)
	if err != nil {
		w.Abandon()
		files[0].Close()
		files[1].Close()
		return nil, fmt.Errorf("the terminal could not be set up: %w", err)
	}
	return &attachment{conn: conn, in: files[0], out: files[1], tty: tty, w: w, ttyName: m.TTY}, nil
}

// leaveScreen is written to a terminal being let go: the modes off, the cursor below the picture.
const leaveScreen = "\x1b[?1003l\x1b[?2004l\x1b[0m\x1b[?25h"

// release gives a terminal up and tells its doorway. On the client's goroutine.
func (s *doorServer) release(a *attachment, ev, msg string) {
	s.mu.Lock()
	if s.att != a {
		s.mu.Unlock()
		return
	}
	if a.tty != nil && !a.suspended {
		s.w, s.h = a.tty.Size()
	}
	rows := s.h
	s.att = nil
	s.state, s.since = detach.Detached, time.Now()
	s.cond.Broadcast()
	s.mu.Unlock()
	if a.tty != nil {
		a.w.Hurry()
		stopped := a.tty.StopInput(time.Second)
		if !a.suspended { // a suspended terminal is the shell's: nothing of it is touched
			fmt.Fprintf(a.w, "%s\x1b[%d;1H\r\n", leaveScreen, rows)
			a.tty.Close()
		}
		a.w.Abandon()
		if stopped {
			a.tty.Dispose()
			a.in.Close()
			a.out.Close()
		}
	}
	_ = a.conn.Send(detach.Msg{Ev: ev, Msg: msg})
	a.conn.Close()
}

// Detach is /detach (Doorway).
func (s *doorServer) Detach(alias string) error {
	s.mu.Lock()
	a := s.att
	s.mu.Unlock()
	if a == nil {
		return errors.New("no terminal is attached")
	}
	if alias != "" {
		if err := detach.ValidAlias(alias); err != nil {
			return err
		}
		for _, in := range detach.List(s.dir, s.pid, 300*time.Millisecond) {
			if strings.EqualFold(in.Alias, alias) {
				return fmt.Errorf("wpmu %d already has the name %s", in.PID, in.Alias)
			}
		}
		s.mu.Lock()
		s.alias = alias
		s.mu.Unlock()
	}
	s.release(a, "detached", s.detachedLine())
	s.writeInfo()
	return nil
}

func (s *doorServer) detachedLine() string {
	s.mu.Lock()
	name := s.alias
	s.mu.Unlock()
	who, back := strconv.Itoa(s.pid), strconv.Itoa(s.pid)
	if name != "" {
		who, back = who+" ("+name+")", name
	}
	line := "[wpmu " + who + " is in the background. Come back with: wpmu -r " + back + "]"
	if exe, err := os.Executable(); err == nil && strings.Contains(exe, "go-build") {
		line += "\r\n[it was started by go run, which deletes its program now: it runs on, but cannot /restart; use go run again with -r]"
	}
	return line
}

// lost detaches a terminal that ended: the window was closed, or its doorway is gone.
func (s *doorServer) lost(a *attachment) {
	if a.w != nil {
		a.w.Hurry()
	}
	s.post(func(c *Client) {
		s.mu.Lock()
		cur := s.att == a
		s.mu.Unlock()
		if !cur {
			return
		}
		s.release(a, "detached", "")
		s.writeInfo()
		c.afterTask()
	})
}

// suspend is Ctrl-Z: the terminal goes back to the shell and the doorway stops. The client carries
// on, so connections and timers do not stall.
func (s *doorServer) suspend(a *attachment) {
	s.mu.Lock()
	ok := s.att == a && a.tty != nil && !a.suspended
	s.mu.Unlock()
	if !ok {
		return
	}
	a.tty.Hold(time.Second)
	a.tty.Release()
	s.mu.Lock()
	a.suspended = true
	s.state, s.since = detach.Stopped, time.Now()
	s.mu.Unlock()
	_ = a.conn.Send(detach.Msg{Ev: "stop"})
	s.writeInfo()
}

// resume takes the terminal back after fg.
func (s *doorServer) resume(c *Client, a *attachment) {
	s.mu.Lock()
	ok := s.att == a && a.tty != nil
	if ok {
		a.suspended = false
		s.state, s.since = detach.Attached, time.Now()
	}
	s.mu.Unlock()
	if !ok {
		return
	}
	a.tty.Reclaim()
	a.tty.Resume()
	s.writeInfo()
	c.terminalReturned(nil)
}

// attach takes a new doorway's terminal. On the client's goroutine.
func (s *doorServer) attach(c *Client, conn *detach.Conn, files []*os.File, m detach.Msg) {
	s.mu.Lock()
	old, closed := s.att, s.closed
	s.mu.Unlock()
	refuse := func(ev, why string) {
		for _, f := range files {
			f.Close()
		}
		_ = conn.Send(detach.Msg{Ev: ev, Msg: why})
		conn.Close()
	}
	if closed {
		refuse("error", "that wpmu is quitting")
		return
	}
	if old != nil && !m.Take {
		refuse("busy", s.busyLine(old))
		return
	}
	if old != nil {
		s.release(old, "taken", "[wpmu "+strconv.Itoa(s.pid)+" was taken over by another terminal "+m.TTY+"]")
	}
	a, err := openAttachment(conn, files, m, nil)
	if err != nil {
		_ = conn.Send(detach.Msg{Ev: "error", Msg: err.Error()})
		conn.Close()
		return
	}
	s.mu.Lock()
	s.att = a
	s.state, s.since = detach.Attached, time.Now()
	notes := s.notes
	s.notes = nil
	s.cond.Broadcast()
	s.mu.Unlock()
	_ = conn.Send(detach.Msg{Ev: "attached"})
	go s.read(a)
	s.writeInfo()
	c.terminalReturned(notes)
}

func (s *doorServer) busyLine(a *attachment) string {
	where := "another terminal"
	if a.ttyName != "" {
		where = a.ttyName
	}
	s.mu.Lock()
	name := s.alias
	if a.suspended {
		where += " (stopped there with Ctrl-Z)"
	}
	s.mu.Unlock()
	if name == "" {
		name = strconv.Itoa(s.pid)
	}
	return fmt.Sprintf("wpmu %d is attached to %s. wpmu -r -d %s takes it over.", s.pid, where, name)
}

// regain finishes a restart: the doorway sent its terminal again.
func (s *doorServer) regain(c *Client, a *attachment, files []*os.File, m detach.Msg) {
	s.mu.Lock()
	ok := s.att == a && a.tty == nil
	s.mu.Unlock()
	if !ok {
		for _, f := range files {
			f.Close()
		}
		return
	}
	n, err := openAttachment(a.conn, files, m, a.orig)
	if err != nil {
		s.release(a, "error", err.Error())
		return
	}
	s.mu.Lock()
	a.in, a.out, a.tty, a.w, a.ttyName, a.suspended = n.in, n.out, n.tty, n.w, n.ttyName, false
	s.state, s.since = detach.Attached, time.Now()
	s.cond.Broadcast()
	s.mu.Unlock()
	c.terminalReturned(nil)
}

// post runs f on the client's goroutine, unless the client is ending.
func (s *doorServer) post(f func(*Client)) {
	s.mu.Lock()
	c, closed := s.c, s.closed
	s.mu.Unlock()
	if c == nil || closed {
		return
	}
	c.Post(func(*tfe.Interp) {
		s.mu.Lock()
		closed := s.closed
		s.mu.Unlock()
		if !closed {
			f(c)
		}
	})
}

// ---- the socket ----

// read takes what an attached doorway says.
func (s *doorServer) read(a *attachment) {
	for {
		s.mu.Lock()
		for s.paused && s.att == a {
			a.parked = true
			s.cond.Wait()
		}
		a.parked = false
		if s.att != a {
			s.mu.Unlock()
			return
		}
		_ = a.conn.U.SetReadDeadline(time.Time{})
		s.mu.Unlock()
		m, files, err := a.conn.Recv()
		if err != nil {
			if ne, ok := errors.AsType[net.Error](err); ok && ne.Timeout() {
				continue // paused
			}
			s.lost(a)
			return
		}
		if m.Op != "fds" {
			for _, f := range files {
				f.Close()
			}
		}
		switch m.Op {
		case "resize":
			select {
			case s.resized <- struct{}{}:
			default:
			}
		case "tstp":
			s.post(func(c *Client) { s.suspend(a); c.afterTask() })
		case "cont":
			s.post(func(c *Client) { s.resume(c, a) })
		case "hup":
			s.lost(a)
			return
		case "fds":
			s.post(func(c *Client) { s.regain(c, a, files, m) })
		case "term":
			s.mu.Lock()
			s.status = 128 + int(syscall.SIGTERM)
			s.mu.Unlock()
			s.post(func(c *Client) { c.quit() })
		}
	}
}

func (s *doorServer) accept() {
	for {
		s.mu.Lock()
		for s.paused && !s.closed {
			s.acceptParked = true
			s.cond.Wait()
		}
		s.acceptParked = false
		if s.closed {
			s.mu.Unlock()
			return
		}
		_ = s.ln.SetDeadline(time.Time{})
		ln := s.ln
		s.mu.Unlock()
		u, err := ln.AcceptUnix()
		if err != nil {
			if ne, ok := errors.AsType[net.Error](err); !ok || !ne.Timeout() {
				time.Sleep(100 * time.Millisecond)
			}
			continue
		}
		go s.handle(detach.NewConn(u))
	}
}

// handle serves one connection of the socket.
func (s *doorServer) handle(conn *detach.Conn) {
	uid, pid, err := conn.Peer()
	if err != nil || uid != os.Getuid() {
		conn.Close()
		return
	}
	_ = conn.U.SetReadDeadline(time.Now().Add(5 * time.Second))
	m, files, err := conn.Recv()
	if err != nil {
		conn.Close()
		return
	}
	switch m.Op {
	case "attach":
		_ = conn.U.SetReadDeadline(time.Time{})
		s.mu.Lock()
		old := s.att
		s.mu.Unlock()
		if old != nil && m.Take && old.w != nil {
			old.w.Hurry() // the client may be stuck writing to it
		}
		s.post(func(c *Client) { s.attach(c, conn, files, m) })
		return
	case "info":
		in := s.info()
		_ = conn.Send(detach.Msg{Ev: "info", Info: &in})
	case "remote":
		s.remote(conn, pid, m, files)
	}
	for _, f := range files {
		f.Close()
	}
	conn.Close()
}

// info describes this instance, asking the client for its worlds when it has time to say.
func (s *doorServer) info() detach.Info {
	got := make(chan []string, 1)
	s.post(func(c *Client) { got <- c.worldNames() })
	select {
	case w := <-got:
		s.mu.Lock()
		s.worlds = w
		s.mu.Unlock()
	case <-time.After(300 * time.Millisecond):
	}
	return s.describe()
}

func (s *doorServer) describe() detach.Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	in := detach.Info{PID: s.pid, Alias: s.alias, Worlds: s.worlds, State: s.state, Since: s.since, Version: Version}
	if s.att != nil {
		in.TTY = s.att.ttyName
	}
	return in
}

// writeInfo keeps the description beside the socket. On the client's goroutine.
func (s *doorServer) writeInfo() {
	s.mu.Lock()
	c := s.c
	s.mu.Unlock()
	if c != nil {
		w := c.worldNames()
		s.mu.Lock()
		s.worlds = w
		s.mu.Unlock()
	}
	detach.WriteInfo(s.dir, s.describe())
}

func (c *Client) worldNames() []string {
	var out []string
	for _, s := range c.order() {
		if !s.dead() {
			out = append(out, s.World.Name)
		}
	}
	return out
}

// ---- running ----

// serverMode says whether this process is the background client: started by a doorway, or by
// /restart of one (also of one whose state turned out unusable).
func serverMode(r *Restoration) bool {
	if os.Getenv(detach.EnvServer) != "" || os.Getenv(detach.EnvRunning) == strconv.Itoa(os.Getpid()) {
		return true
	}
	var sec doorSection
	return r != nil && r.optional(secDoor, &sec) == nil && sec.Present
}

// runServer is Main for the background client.
func runServer(cfg Config, restoration *Restoration) int {
	s := newDoorServer(detach.RunDir(wpmuHome(cfg.HomeDir)))
	// signals: asked for, not ignored, so that what the client starts gets the usual ones. It has no
	// controlling terminal; a SIGHUP is nothing to it.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM, syscall.SIGINT)
	signal.Notify(make(chan os.Signal, 1), syscall.SIGHUP, syscall.SIGPIPE)
	doorRuns.Store(true)
	os.Setenv(detach.EnvRunning, strconv.Itoa(s.pid))

	var first *detach.Conn
	if v := os.Getenv(detach.EnvServer); v != "" {
		os.Unsetenv(detach.EnvServer)
		conn, note, err := s.firstDoorway(v)
		if err != nil {
			fmt.Fprintln(os.Stderr, "wpmu:", err)
			if conn != nil {
				_ = conn.Send(detach.Msg{Ev: "error", Msg: err.Error()})
			}
			detach.Remove(s.dir, s.pid)
			return 1
		}
		first = conn
		if note != "" {
			cfg.MigrateNote = note
		}
	} else if restoration == nil {
		// the state could not be used and its sockets are closed: start fresh, with a new socket. The
		// doorway, if there was one, connects again.
		if err := s.listenAnew(); err != nil {
			fmt.Fprintln(os.Stderr, "wpmu: after /restart:", err)
			return 1
		}
	} else if err := s.adopt(restoration); err != nil {
		fmt.Fprintln(os.Stderr, "wpmu: after /restart:", err)
		return 1
	}
	cfg.Term, cfg.Keys, cfg.Resized = doorTerm{s}, doorKeys{s}, s.resized
	cfg.ProbeTerminal = true
	cfg.Suspend = func() {
		if a := s.live(); a != nil {
			s.suspend(a)
		}
	}
	cfg.Door = s
	if restoration != nil && !restoration.Full() {
		cfg.Restore = restoration
	}
	c, err := New(cfg)
	if err != nil && cfg.Restore != nil {
		cfg.RestartLost = restartLost(err)
		fmt.Fprintln(os.Stderr, "wpmu:", cfg.RestartLost)
		restoration.CloseFiles()
		cfg.Restore = nil
		c, err = New(cfg)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "wpmu:", err)
		s.mu.Lock()
		a := s.att
		s.mu.Unlock()
		if a != nil {
			s.release(a, "error", err.Error())
		}
		detach.Remove(s.dir, s.pid)
		return 1
	}
	if first != nil {
		_ = first.Send(detach.Msg{Ev: "attached"})
	}
	s.mu.Lock()
	s.c = c
	a := s.att
	s.mu.Unlock()
	c.Start()
	if a != nil {
		go s.read(a)
	}
	go s.accept()
	c.Post(func(*tfe.Interp) { s.writeInfo() })
	status := 0
	select {
	case <-c.Done():
		s.mu.Lock()
		status = s.status
		s.mu.Unlock()
	case sig := <-quit:
		status = 128 + int(sig.(syscall.Signal))
	}
	s.finish(c, status)
	return status
}

// firstDoorway takes the terminal of the command that started this process, and makes the socket.
func (s *doorServer) firstDoorway(fdVar string) (*detach.Conn, string, error) {
	n, err := strconv.Atoi(fdVar)
	if err != nil || n < 3 {
		return nil, "", errors.New("bad " + detach.EnvServer)
	}
	f := os.NewFile(uintptr(n), "doorway")
	conn, err := detach.FromFile(f, nil)
	f.Close()
	if err != nil {
		return nil, "", err
	}
	_ = conn.U.SetReadDeadline(time.Now().Add(time.Minute))
	m, files, err := conn.Recv()
	if err != nil || m.Op != "attach" {
		return conn, "", errors.New("the doorway did not say hello")
	}
	_ = conn.U.SetReadDeadline(time.Time{})
	if err := detach.EnsureDir(s.dir); err != nil {
		return conn, "", err
	}
	ln, err := detach.Listen(s.dir, s.pid)
	if err != nil {
		return conn, "", err
	}
	a, err := openAttachment(conn, files, m, nil)
	if err != nil {
		ln.Close()
		return conn, "", err
	}
	s.ln, s.att = ln, a
	s.w, s.h = a.tty.Size()
	s.state = detach.Attached
	return conn, m.Note, nil
}

func (s *doorServer) listenAnew() error {
	if err := detach.EnsureDir(s.dir); err != nil {
		return err
	}
	ln, err := detach.Listen(s.dir, s.pid)
	s.ln = ln
	return err
}

// finish ends the client: the terminal is restored and the doorway told the exit status.
func (s *doorServer) finish(c *Client, status int) {
	s.mu.Lock()
	s.closed = true
	a := s.att
	ln := s.ln
	s.cond.Broadcast()
	s.mu.Unlock()
	if ln != nil {
		ln.Close()
	}
	detach.Remove(s.dir, s.pid)
	live := a != nil && a.tty != nil && !a.suspended
	if live {
		a.w.Hurry()
		fmt.Fprint(a.w, "\x1b[0m\x1b[?25h\r\n") // leave the cursor below the screen contents
	}
	done := make(chan struct{})
	go func() { c.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
	}
	if a == nil {
		return
	}
	if live {
		a.tty.Close()
	}
	_ = a.conn.Send(detach.Msg{Ev: "exit", Status: status})
	a.conn.Close()
}
