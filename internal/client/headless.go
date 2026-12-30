// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

// headlessTerm is the terminal of `wpmu --headless`: nothing is drawn, the size is fixed.
type headlessTerm struct{ cols, rows int }

func (headlessTerm) Write(p []byte) (int, error) { return len(p), nil }
func (t headlessTerm) Size() (int, int)          { return t.cols, t.rows }

// headless window size: what a game is told until a head attaches and squatter_naws decides
const headlessCols, headlessRows = 100, 40

// runHeadless is `wpmu --headless`: no terminal and no local head. The rc file (or -f<file>) runs
// as usual, so `/set squatter=on` there makes wpmu the always-on session holder that clients attach
// to. Everything the screens would show is logged with tf's /log -g under the data folder's logs/ (~/.wpmu/logs; %APPDATA%\WaypointMU\logs on Windows); the
// process log (start, stop, signals) is logs/headless.log there. SIGINT and SIGTERM stop it
// cleanly, as /quit does.
func runHeadless(cfg Config, restoration *Restoration) int {
	home := cfg.HomeDir
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, "wpmu:", err)
			return 1
		}
		home = h
	}
	logDir := filepath.Join(dataDirFor(home), "logs")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, "wpmu:", err)
		return 1
	}
	lf, err := os.OpenFile(filepath.Join(logDir, "headless.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "wpmu:", err)
		return 1
	}
	defer lf.Close()
	log := slog.New(slog.NewTextHandler(lf, nil))

	cfg.Interactive = false
	cfg.Headless = true
	cfg.Term = headlessTerm{cols: headlessCols, rows: headlessRows}
	cfg.Keys, cfg.Resized, cfg.Suspend = nil, nil, nil
	if restoration != nil && !restoration.Full() {
		cfg.Restore = restoration
	}
	// the screens' text, in tf's own log format; restored sessions keep logging after /restart
	cfg.Commands = append([]string{"/log -g " + filepath.Join(logDir, "output.log")}, cfg.Commands...)

	c, err := New(cfg)
	if err != nil && cfg.Restore != nil {
		log.Warn("restart state unusable, starting fresh", "err", err)
		restoration.CloseFiles()
		cfg.Restore = nil
		c, err = New(cfg)
	}
	if err != nil {
		log.Error("start failed", "err", err)
		fmt.Fprintln(os.Stderr, "wpmu:", err)
		return 1
	}
	log.Info("started", "version", Version, "pid", os.Getpid(), "restored", cfg.Restore != nil)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sig)
	c.Start()
	go c.logSquatter(log, 30*time.Second) // where to attach, and how to pair (wpmu --pair)
	select {
	case <-c.Done():
		log.Info("stopped", "why", "quit")
	case s := <-sig:
		log.Info("stopped", "why", s.String())
	}
	done := make(chan struct{})
	go func() { c.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		log.Warn("close took over 10s; exiting")
	}
	return 0
}

var _ io.Writer = headlessTerm{}
