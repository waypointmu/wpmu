// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"errors"
	"os"
	osexec "os/exec"
	"runtime"
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/devtools"
	"github.com/waypointmu/waypointmu/diaglog"
)

// The diagnostics log (waypointmu docs/design/20-bug-reports.md, "The diagnostics log"): wpmu
// writes tui-YYYYMMDD.log in the data folder's diagnostics folder. Main opens it (tests and
// embedders get none unless they pass Config.DiagLog); the client feeds it the Console's script
// errors, its connection events and the boot's library events, and /diaglog looks at it.

// diagFront is wpmu's name in the log's file names and in state.json.
const diagFront = "tui"

// OpenDiagLog opens wpmu's diagnostics log for the data folder of home ("" = the user's) and
// starts it: an earlier crash goes in, this run's crash report is caught.
func OpenDiagLog(home string) *diaglog.Log {
	data := dataDirFor(home)
	l := diaglog.Open(diaglog.Config{
		Dir:     diaglog.Dir(data),
		Front:   diagFront,
		Level:   diaglog.StartLevel(data, diagFront, os.Getenv("WPMU_DIAGLOG")),
		Version: Version,
	})
	l.Begin()
	return l
}

// diagInstall connects the log to the Console and to %diaglog. Called in New, on the interpreter's
// goroutine.
func (c *Client) diagInstall() {
	l := c.cfg.DiagLog
	if l == nil {
		return
	}
	c.devtoolsHub().SetLogSink(func(e devtools.LogEntry) {
		var stack []string
		for _, f := range e.Stack {
			stack = append(stack, f.String())
		}
		l.Script(e.Level, e.Source, e.Owner, e.Session, e.Text, stack)
	})
	diaglog.Bind(c.in, l, func(s string) { c.privateLine("% " + s) })
	l.Watch(c.run.loop.Watchdog())
}

// diag is the log (nil: none; every method of a nil log does nothing).
func (c *Client) diag() *diaglog.Log { return c.cfg.DiagLog }

// diagConnected and diagEnded note a connection's start and end.
func (c *Client) diagConnected(s *Session) {
	if l := c.diag(); l.Keeps(diaglog.Info) {
		tls := ""
		if s.World.SSL {
			tls = " (tls)"
		}
		l.Infof("conn", s.World.Name, "connected to %s %s%s%s", s.World.Host, s.World.Port, viaAddr(s.World.Host, s.addr), tls)
	}
}

func (c *Client) diagEnded(s *Session) {
	l := c.diag()
	if l == nil {
		return
	}
	l.Summary()
	why := s.endReason
	if s.endDetail != "" {
		why += ": " + s.endDetail
	}
	switch s.endReason {
	case "connect_failed":
		l.Warnf("conn", s.World.Name, "could not connect to %s %s: %s", s.World.Host, s.World.Port, s.endDetail)
	case "send_queue_full":
		l.Warnf("conn", s.World.Name, "connection closed: %s", why)
	case "":
		l.Infof("conn", s.World.Name, "connection closed")
	default:
		l.Infof("conn", s.World.Name, "connection closed: %s", why)
	}
}

// /diaglog [status|open|clear|tail [N]|level [<level>]]
func (c *Client) cmdDiaglog(_ *gtfparser.Interp, args string) gtfparser.Value {
	l := c.diag()
	if l == nil {
		c.echoLine("% diaglog: this wpmu was started without a diagnostics log")
		return gtfparser.Int(0)
	}
	ok := diaglog.Command(l, args, diaglog.Host{
		Echo: c.echoLine,
		Open: openFolder,
		SetLevel: func(lv diaglog.Level) error {
			if err := diaglog.RecordLevel(dataDirFor(c.cfg.HomeDir), diagFront, lv); err != nil {
				return err
			}
			c.in.SetVar(diaglog.Var, lv.String())
			return nil
		},
	})
	return b2i(ok)
}

// openFolder shows a folder in the desktop's file manager. Over SSH, or with no desktop, it fails
// and /diaglog prints the path instead.
func openFolder(dir string) error {
	if os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" {
		return errors.New("over SSH there is no file manager here; the folder is " + dir)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	var cmd *osexec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = osexec.Command("open", dir)
	case "windows":
		cmd = osexec.Command("explorer", dir)
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return errors.New("no desktop; the folder is " + dir)
		}
		cmd = osexec.Command("xdg-open", dir)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// diagAddWorldSecret keeps a world's password out of the log, whatever text surrounds it.
func (c *Client) diagAddWorldSecret(pw string) {
	if pw = strings.TrimSpace(pw); pw != "" {
		c.diag().AddSecret(pw)
	}
}
