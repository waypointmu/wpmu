// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || linux

package client

// The real thing: wpmu in a pseudo-terminal, split in a doorway and a background client.

import (
	"bytes"
	"net"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/waypointmu/wpmu/internal/detach"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

type ptyRun struct {
	t      *testing.T
	master *os.File
	cmd    *osexec.Cmd
	mu     sync.Mutex
	scr    *vt.Screen
	all    bytes.Buffer
	done   chan int
}

type detachHome struct {
	t     *testing.T
	home  string
	extra []string // more environment
}

func newDetachHome(t *testing.T) *detachHome {
	if testing.Short() {
		t.Skip("starts processes")
	}
	// short: a Unix socket's path has about 100 characters
	d, err := os.MkdirTemp("/tmp", "wpd")
	if err != nil {
		t.Fatal(err)
	}
	h := &detachHome{t: t, home: d}
	t.Cleanup(func() {
		for _, pid := range detach.PIDs(detach.RunDir(filepath.Join(d, "w"))) {
			syscall.Kill(pid, syscall.SIGKILL)
		}
		os.RemoveAll(d)
	})
	return h
}

func (h *detachHome) env() []string {
	lib, _ := filepath.Abs("../../testdata/libs/tf-lib")
	return append([]string{"PATH=/usr/bin:/bin", "TERM=xterm-256color", "LANG=en_US.UTF-8", "HOME=" + h.home,
		"WPMU_HOME=" + filepath.Join(h.home, "w"), "TFLIBDIR=" + lib, "GTF_TEST_HELPER=main", "GORACE=" + os.Getenv("GORACE")}, h.extra...)
}

func (h *detachHome) run() string { return detach.RunDir(filepath.Join(h.home, "w")) }

// instance is the one running client.
func (h *detachHome) instance() detach.Info {
	h.t.Helper()
	l := detach.List(h.run(), 0, 5*time.Second)
	if len(l) != 1 {
		h.t.Fatalf("instances: %+v", l)
	}
	return l[0]
}

func (h *detachHome) start(cols, rows int, args ...string) *ptyRun {
	h.t.Helper()
	master, slave := openTestPTY(h.t)
	unix.IoctlSetWinsize(int(master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: uint16(rows), Col: uint16(cols)})
	exe, err := os.Executable()
	if err != nil {
		h.t.Fatal(err)
	}
	p := &ptyRun{t: h.t, master: master, scr: vt.New(cols, rows), done: make(chan int, 1)}
	p.cmd = osexec.Command(exe, args...)
	p.cmd.Env = h.env()
	p.cmd.Dir = h.home
	p.cmd.Stdin, p.cmd.Stdout, p.cmd.Stderr = slave, slave, slave
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := p.cmd.Start(); err != nil {
		h.t.Fatal(err)
	}
	slave.Close()
	go func() {
		b := make([]byte, 65536)
		for {
			n, err := master.Read(b)
			if n > 0 {
				p.mu.Lock()
				p.scr.Write(b[:n])
				p.all.Write(b[:n])
				p.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		p.cmd.Wait()
		p.done <- p.cmd.ProcessState.ExitCode()
	}()
	h.t.Cleanup(func() { p.cmd.Process.Kill(); master.Close() })
	return p
}

func (p *ptyRun) text() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.scr.Text()
}

// expect waits for want among everything written to the terminal.
func (p *ptyRun) expect(want string) {
	p.t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		p.mu.Lock()
		ok := strings.Contains(p.scr.Text(), want) || bytes.Contains(p.all.Bytes(), []byte(want))
		p.mu.Unlock()
		if ok {
			return
		}
	}
	p.t.Fatalf("no %q on the terminal:\n%s", want, p.text())
}

func (p *ptyRun) forget() {
	p.mu.Lock()
	p.all.Reset()
	p.mu.Unlock()
}

// line types a command; its echo or effect is what to expect next.
func (p *ptyRun) line(s string) {
	p.t.Helper()
	if _, err := p.master.WriteString(s + "\r"); err != nil {
		p.t.Fatal(err)
	}
}

func (p *ptyRun) exit(want int) {
	p.t.Helper()
	select {
	case got := <-p.done:
		if got != want {
			p.t.Fatalf("exit status %d, want %d:\n%s", got, want, p.text())
		}
	case <-time.After(20 * time.Second):
		p.t.Fatalf("the command did not return:\n%s", p.text())
	}
}

func waitState(t *testing.T, h *detachHome, state string) detach.Info {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		in := h.instance()
		if in.State == state {
			return in
		}
		if time.Now().After(end) {
			t.Fatalf("state %q, want %q", in.State, state)
		}
	}
}

func TestDetachAndReattach(t *testing.T) {
	h := newDetachHome(t)
	game, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer game.Close()
	conns := make(chan net.Conn, 4)
	go func() {
		for {
			c, err := game.Accept()
			if err != nil {
				return
			}
			conns <- c
		}
	}()
	_, port, _ := net.SplitHostPort(game.Addr().String())

	a := h.start(90, 24, "--no-stdlib", "-f", "127.0.0.1", port)
	var g net.Conn
	select {
	case g = <-conns:
	case <-time.After(20 * time.Second):
		t.Fatal("no connection:\n" + a.text())
	}
	g.Write([]byte("FIRST-LINE\r\n"))
	a.expect("FIRST-LINE")
	in := waitState(t, h, detach.Attached)
	if in.PID == a.cmd.Process.Pid {
		t.Fatal("the client is the command itself")
	}
	for path, mode := range map[string]os.FileMode{h.run(): 0o700, detach.SockPath(h.run(), in.PID): 0o600} {
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != mode {
			t.Errorf("%s: %v %v", path, st.Mode(), err)
		}
	}
	a.line("/detach one")
	a.expect("wpmu -r one")
	a.exit(0)
	waitState(t, h, detach.Detached)
	g.Write([]byte("WHILE-AWAY\r\n"))

	// another terminal, another size
	b := h.start(70, 18, "-r")
	b.expect("WHILE-AWAY")
	b.line("/eval /echo size $[columns()]")
	b.expect("size 70")

	c := h.start(80, 20, "-r", "one")
	c.expect("takes it over")
	c.exit(1)
	d := h.start(80, 20, "-r", "-d", "one")
	d.expect("WHILE-AWAY")
	b.expect("taken over")
	b.exit(0)

	// Ctrl-Z by signal: the doorway stops, the client carries on, SIGCONT brings it back
	d.cmd.Process.Signal(syscall.SIGTSTP)
	waitState(t, h, detach.Stopped)
	g.Write([]byte("WHILE-STOPPED\r\n"))
	time.Sleep(200 * time.Millisecond)
	d.cmd.Process.Signal(syscall.SIGCONT)
	waitState(t, h, detach.Attached)
	d.expect("WHILE-STOPPED")

	// the terminal goes away
	d.master.Close()
	waitState(t, h, detach.Detached)

	// /restart keeps the process, the socket, the doorway and the connection
	e := h.start(90, 24, "-r")
	e.expect("WHILE-STOPPED")
	e.line("/restart")
	time.Sleep(500 * time.Millisecond)
	e.line("/eval /echo back-$[1+1]")
	e.expect("back-2")
	if now := waitState(t, h, detach.Attached); now.PID != in.PID || now.Alias != "one" {
		t.Fatalf("after /restart: %+v", now)
	}
	g.Write([]byte("AFTER-RESTART\r\n"))
	e.expect("AFTER-RESTART")
	e.line("/detach")
	e.exit(0)
	waitState(t, h, detach.Detached)
	f := h.start(90, 24, "-r", "one")
	f.expect("AFTER-RESTART")
	f.line("typed-to-game")
	g.SetReadDeadline(time.Now().Add(10 * time.Second))
	var got []byte
	for !bytes.Contains(got, []byte("typed-to-game")) {
		p := make([]byte, 4096)
		n, err := g.Read(p)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, p[:n]...)
	}

	// SIGTERM reaches the client, and the command ends as the signal asked
	f.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-f.done:
	case <-time.After(20 * time.Second):
		t.Fatal("SIGTERM did not end it")
	}
	for end := time.Now().Add(10 * time.Second); len(detach.PIDs(h.run())) > 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the client is still running")
		}
	}
	if es, _ := os.ReadDir(h.run()); len(es) > 0 {
		t.Errorf("left in the run folder: %v", es)
	}
}

// A /restart whose new process cannot use the state still leaves a client the doorway shows.
func TestRestartWithSpoiltStateKeepsTheDoorway(t *testing.T) {
	h := newDetachHome(t)
	h.extra = []string{"GTF_TEST_BREAK_STATE=1"}
	a := h.start(90, 24, "--no-stdlib", "-f")
	a.expect("/quit")
	before := waitState(t, h, detach.Attached)
	a.line("/restart")
	a.expect("started fresh")
	a.line("/eval /echo alive-$[2+3]")
	a.expect("alive-5")
	if now := waitState(t, h, detach.Attached); now.PID != before.PID {
		t.Fatalf("pid %d, was %d", now.PID, before.PID)
	}
	a.line("/detach")
	a.exit(0)
	b := h.start(90, 24, "-r")
	b.expect("alive-5")
	b.line("/quit")
	b.exit(0)
}

// Remote control of a running client is the player's: nothing a client started, and nothing without
// the player's own terminal, switches it.
func TestRemoteOfARunningClient(t *testing.T) {
	h := newDetachHome(t)
	a := h.start(100, 30, "--no-stdlib", "-f")
	a.expect("/quit")
	in := waitState(t, h, detach.Attached)
	inst := "instance=" + strconv.Itoa(in.PID)
	exe, _ := os.Executable()
	token := filepath.Join(h.home, "w", "remote-control", "wpmu-token")

	// from a script, with the mark taken away; and again after its parent has gone
	a.line("/sh " + exe + " --remote-off " + inst)
	a.expect("started from inside wpmu")
	a.forget()
	a.line("/sh /usr/bin/env -u " + detach.EnvChild + " " + exe + " --remote-off " + inst)
	a.expect("Remote control is switched by you")
	out := filepath.Join(h.home, "out")
	a.line("/sh (sleep 1; /usr/bin/env -u " + detach.EnvChild + " " + exe + " --remote-off " + inst + " >" + out + " 2>&1) >/dev/null 2>&1 &")
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		b, _ := os.ReadFile(out)
		if strings.Contains(string(b), "refused:") {
			break
		}
		if time.Now().After(end) || strings.Contains(string(b), "is off") {
			t.Fatalf("an orphaned script: %q", b)
		}
	}

	// speaking the protocol without a terminal, or with one that is not the requester's
	ask := func(files ...*os.File) string {
		conn, err := detach.Dial(h.run(), in.PID)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if err := conn.Send(detach.Msg{Op: "remote", Mode: "act"}, files...); err != nil {
			t.Fatal(err)
		}
		conn.U.SetReadDeadline(time.Now().Add(20 * time.Second))
		var said []string
		for {
			m, _, err := conn.Recv()
			if err != nil {
				t.Fatalf("%v after %q", err, said)
			}
			if m.Ev == "done" {
				if m.Status == 0 {
					t.Fatalf("allowed: %q", said)
				}
				return strings.Join(said, "\n")
			}
			said = append(said, m.Msg)
		}
	}
	if s := ask(); !strings.Contains(s, "at a terminal") {
		t.Errorf("no terminal: %s", s)
	}
	master, slave := openTestPTY(t)
	defer master.Close()
	defer slave.Close()
	go master.WriteString("yes\n")
	if s := ask(slave); !strings.Contains(s, "refused") {
		t.Errorf("a made-up terminal: %s", s)
	}
	// piped
	cmd := osexec.Command(exe, "--remote-act", inst)
	cmd.Env, cmd.Stdin = h.env(), strings.NewReader("yes\n")
	if b, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(b), "refused") {
		t.Errorf("piped: %v %s", err, b)
	}
	if _, err := os.Stat(token); err == nil {
		t.Fatal("a refused request made the token")
	}

	a.line("/detach")
	a.exit(0)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	no := h.start(100, 30, "--remote-act", "--remote-port", port, inst)
	no.expect("anything else refuses")
	no.line("y")
	no.expect("not changed")
	no.exit(1)
	yes := h.start(100, 30, "--remote-inspect", "--remote-port", port, inst)
	yes.expect("anything else refuses")
	yes.line("yes")
	yes.expect("127.0.0.1:" + port + "/mcp")
	yes.expect("claude mcp add")
	yes.exit(0)
	secret, err := os.ReadFile(token)
	if err != nil {
		t.Fatal(err)
	}
	back := h.start(100, 30, "-r")
	back.expect("While you were away")
	back.expect(" REMOTE ")
	back.line("/restart")
	back.expect("that ended with the restart")
	back.line("/quit")
	back.exit(0)
	key := strings.TrimSpace(string(secret))
	filepath.WalkDir(filepath.Join(h.home, "w"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && p != token {
			if b, _ := os.ReadFile(p); bytes.Contains(b, []byte(key)) {
				t.Errorf("the token is in %s", p)
			}
		}
		return nil
	})
	for _, r := range []*ptyRun{a, yes, back} {
		r.mu.Lock()
		if bytes.Contains(r.all.Bytes(), []byte(key)) {
			t.Error("the token was shown")
		}
		r.mu.Unlock()
	}
}
