// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || linux || freebsd

package client

// detach_cli.go: the command line's side of internal/detach: starting the client behind a doorway,
// `wpmu -r`, and `wpmu --remote-... instance=...`.

import (
	"errors"
	"fmt"
	"io"
	"os"
	osexec "os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/waypointmu/waypointmu/remotecontrol"

	"github.com/waypointmu/wpmu/internal/detach"
	"github.com/waypointmu/wpmu/internal/ui"
)

// launchSplit starts the client in the background and shows it here. An error means that nothing
// was started and wpmu should run as one process.
func launchSplit(cfg Config) (int, error) {
	dir := detach.RunDir(wpmuHome(cfg.HomeDir))
	if err := detach.EnsureDir(dir); err != nil {
		return 0, err
	}
	detach.PIDs(dir) // clears what dead instances left
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	conn, child, err := detach.Pair()
	if err != nil {
		return 0, err
	}
	defer child.Close()
	errf, err := os.CreateTemp(dir, "start-*.err")
	if err != nil {
		conn.Close()
		return 0, err
	}
	defer errf.Close()
	cmd := osexec.Command(exe)
	cmd.Args = os.Args
	cmd.Env = append(os.Environ(), detach.EnvServer+"=3")
	cmd.ExtraFiles = []*os.File{child}
	cmd.Stderr = errf // a crash is written here; the doorway shows it
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		conn.Close()
		os.Remove(errf.Name())
		return 0, err
	}
	child.Close()
	errPath := detach.ErrPath(dir, cmd.Process.Pid)
	if os.Rename(errf.Name(), errPath) != nil {
		errPath = errf.Name()
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	pid := cmd.Process.Pid
	door := &detach.Door{Conn: conn, Note: cfg.MigrateNote, PID: pid, Redial: func() (*detach.Conn, error) { return detach.Dial(dir, pid) }, Died: func() (string, int) {
		status := 0
		select {
		case err := <-ended:
			if ee, ok := errors.AsType[*osexec.ExitError](err); ok {
				if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
					status = 128 + int(ws.Signal())
				} else {
					status = ee.ExitCode()
				}
			}
		case <-time.After(2 * time.Second):
		}
		return crashText(errPath), status
	}}
	return door.Run(), nil
}

// crashText is the start of what a client that died wrote.
func crashText(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 8192))
	return strings.TrimRight(string(b), "\n")
}

const reattachUsage = "usage: wpmu -r [-d] [pid|name]   (-d: take it over from the terminal that has it)   or: wpmu --list (list them)"

// reattachMain is `wpmu -r`.
func reattachMain(args []string) int {
	take, listOnly, target := false, false, ""
	for _, a := range args {
		switch {
		case a == "-r" || a == "--reattach":
		case a == "-rl" || a == "-l" || a == "--list":
			listOnly = true
		case a == "-d" || a == "--take":
			take = true
		case a == "-rd" || a == "-dr":
			take = true
		case !strings.HasPrefix(a, "-") && target == "":
			target = a
		default:
			fmt.Fprintln(os.Stderr, reattachUsage)
			return 2
		}
	}
	if listOnly { // only reads: works from a script or a pipe too
		list := detach.List(detach.RunDir(wpmuHome("")), 0, 3*time.Second)
		if len(list) == 0 {
			fmt.Println("wpmu: no wpmu is running in the background")
			return 0
		}
		fmt.Println(detach.Table(list))
		return 0
	}
	if !ui.IsTerminal() {
		fmt.Fprintln(os.Stderr, "wpmu: standard input and output must be a terminal")
		return 1
	}
	dir := detach.RunDir(wpmuHome(""))
	list := detach.List(dir, 0, 3*time.Second)
	if len(list) == 0 {
		fmt.Fprintln(os.Stderr, "wpmu: no wpmu is running in the background")
		return 1
	}
	var pick detach.Info
	if target != "" {
		in, err := detach.Find(list, target)
		if err != nil {
			fmt.Fprintln(os.Stderr, "wpmu:", err)
			fmt.Fprintln(os.Stderr, detach.Table(list))
			return 1
		}
		pick = in
	} else {
		var free []detach.Info
		for _, in := range list {
			if in.State == detach.Detached {
				free = append(free, in)
			}
		}
		switch {
		case len(free) == 1:
			pick = free[0]
		case len(free) > 1:
			fmt.Println(detach.Table(list))
			fmt.Println("Name one: wpmu -r <pid|name>")
			return 1
		case take && len(list) == 1:
			pick = list[0]
		default:
			fmt.Println(detach.Table(list))
			fmt.Println("None is detached. wpmu -r -d <pid|name> takes one over.")
			return 1
		}
	}
	conn, err := detach.Dial(dir, pick.PID)
	if err != nil {
		fmt.Fprintln(os.Stderr, "wpmu:", err)
		return 1
	}
	door := &detach.Door{Conn: conn, Take: take, PID: pick.PID,
		Died:   func() (string, int) { return crashText(detach.ErrPath(dir, pick.PID)), 0 },
		Redial: func() (*detach.Conn, error) { return detach.Dial(dir, pick.PID) }}
	return door.Run()
}

const remoteInstanceUsage = "usage: wpmu --remote-inspect|--remote-act|--remote-off [--remote-port N] instance=<pid|name>"

// remoteMain is `wpmu --remote-... instance=...`.
func remoteMain(args []string) int {
	off, target := false, ""
	var rest []string
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "instance="); ok {
			target = v
		} else if a == "--remote-off" {
			off = true
		} else {
			rest = append(rest, a)
		}
	}
	opts, rest, err := remotecontrol.ParseArgs(rest)
	if err != nil {
		fmt.Fprintln(os.Stderr, "wpmu:", err)
		return 2
	}
	if len(rest) > 0 || target == "" || off == opts.On() {
		fmt.Fprintln(os.Stderr, remoteInstanceUsage)
		return 2
	}
	mode := "off"
	switch {
	case opts.Act:
		mode = "act"
	case opts.Inspect:
		mode = "inspect"
	}
	if os.Getenv(detach.EnvChild) != "" { // the client checks this too, and more
		fmt.Fprintln(os.Stderr, "wpmu: refused: this was started from inside wpmu. Remote control is switched by you, at your own terminal.")
		return 1
	}
	var files []*os.File
	if mode != "off" {
		if !ui.IsTerminal() {
			fmt.Fprintln(os.Stderr, "wpmu: refused: type it at a terminal, where you confirm it")
			return 1
		}
		files = []*os.File{os.Stdin}
	}
	dir := detach.RunDir(wpmuHome(""))
	in, err := detach.Find(detach.List(dir, 0, 3*time.Second), target)
	if err != nil {
		fmt.Fprintln(os.Stderr, "wpmu:", err)
		return 1
	}
	conn, err := detach.Dial(dir, in.PID)
	if err != nil {
		fmt.Fprintln(os.Stderr, "wpmu:", err)
		return 1
	}
	defer conn.Close()
	if err := conn.Send(detach.Msg{Op: "remote", Mode: mode, Port: opts.Port}, files...); err != nil {
		fmt.Fprintln(os.Stderr, "wpmu:", err)
		return 1
	}
	for {
		m, _, err := conn.Recv()
		if err != nil {
			fmt.Fprintln(os.Stderr, "wpmu: no answer from that wpmu")
			return 1
		}
		switch m.Ev {
		case "say":
			fmt.Println(m.Msg)
		case "done":
			return m.Status
		}
	}
}
