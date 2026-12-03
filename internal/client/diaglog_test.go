// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/devtools"
	"github.com/itsnotyoutoday/waypointmu/diaglog"
	"github.com/itsnotyoutoday/waypointmu/ledger"
	"github.com/itsnotyoutoday/waypointmu/net/nettest"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

// newDiagClient is a test client with a diagnostics log in a temporary data folder (never the
// user's ~/.wpmu).
func newDiagClient(t *testing.T) (*Client, *vt.Screen, *fakeDialer, string) {
	t.Helper()
	data := t.TempDir()
	t.Setenv("WPMU_HOME", data)
	t.Setenv("WPMU_DIAGLOG", "")
	home := t.TempDir()
	l := OpenDiagLog(home)
	t.Cleanup(func() { l.ReleaseCrashes(); l.Close() })
	d := &fakeDialer{t: t, srv: make(chan *nettest.Server, 4)}
	scr := vt.New(120, 40)
	c, err := New(Config{Term: scr, HomeDir: home, NoRC: true, Quiet: true, Dialer: d, Interactive: true, NoUpdateCheck: true, DiagLog: l})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, scr, d, data
}

func diagText(t *testing.T, data string) string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(diaglog.Dir(data), "tui-*.log"))
	var b strings.Builder
	for _, f := range files {
		s, _ := os.ReadFile(f)
		b.Write(s)
	}
	return b.String()
}

func waitDiag(t *testing.T, data, want string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		s := diagText(t, data)
		if strings.Contains(s, want) {
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("%q not in the diagnostics log:\n%s", want, s)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestDiagLogRecordsScriptErrorsAndConnections(t *testing.T) {
	c, _, d, data := newDiagClient(t)
	waitDiag(t, data, "INFO  run     tui "+Version+" started")
	c.Do(func(in *gtfparser.Interp) {
		c.devtoolsHub().Log(devtools.LogEntry{Level: devtools.LevelError, Source: "lua", Owner: "gauges", Session: "w",
			Text: "bad login line: connect god hunter2", Stack: []devtools.StackFrame{{Func: "update", File: "gauges.lua", Line: 12}}})
		c.devtoolsHub().Log(devtools.LogEntry{Level: devtools.LevelInfo, Source: "lua", Text: "a script's chatter"})
		in.Exec("/addworld w god sekritpw localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Expect([]byte("connect god sekritpw\r\n"))
	s := waitDiag(t, data, "INFO  conn    w: connected to localhost 4000")
	if !strings.Contains(s, "ERROR script  w: [lua gauges] bad login line: connect god "+diaglog.Hidden+"\n    update (gauges.lua:12)\n") {
		t.Fatalf("script error:\n%s", s)
	}
	if strings.Contains(s, "a script's chatter") {
		t.Fatal("a script's info message was written at normal")
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec("/dc w") })
	s = waitDiag(t, data, "w: connection closed")
	if strings.Contains(s, "hunter2") || strings.Contains(s, "sekritpw") {
		t.Fatalf("a password reached the disk:\n%s", s)
	}
}

func TestDiagLogLevelFollowsSetAndCommand(t *testing.T) {
	c, scr, _, data := newDiagClient(t)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/set diaglog=errors"); c.afterTask() })
	if lv := c.diag().Level(); lv != diaglog.Errors {
		t.Fatalf("after /set: %s", lv)
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec("/diaglog level verbose"); c.afterTask() })
	waitScreen(t, c, scr, "level verbose (recorded for this client)")
	if lv := c.diag().Level(); lv != diaglog.Verbose {
		t.Fatalf("after /diaglog level: %s", lv)
	}
	if v := ledger.Open(data).String("tui", "diaglog"); v != "verbose" {
		t.Fatalf("state.json: %q", v)
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec("/diaglog") })
	waitScreen(t, c, scr, "diaglog: level verbose")
	waitScreen(t, c, scr, "(being written)")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/diaglog tail 3") })
	waitScreen(t, c, scr, "level errors -> verbose")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/set diaglog=loud"); c.afterTask() })
	waitScreen(t, c, scr, `"loud" is not off, errors, normal or verbose`)
}

func TestBugreportCarriesTheDiagLogUnlessN(t *testing.T) {
	c, scr, _, _ := newDiagClient(t)
	if err := os.MkdirAll(filepath.Join(c.cfg.HomeDir, "Downloads"), 0o700); err != nil {
		t.Fatal(err)
	}
	c.Do(func(*gtfparser.Interp) {
		c.devtoolsHub().Log(devtools.LogEntry{Level: devtools.LevelError, Source: "tf", Text: "macro failed"})
	})
	c.Do(func(in *gtfparser.Interp) { in.Exec("/bugreport") })
	waitScreen(t, c, scr, "diaglog.txt")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/bugreport log") })
	waitScreen(t, c, scr, "ERROR script  [tf] macro failed")
	names := func(zipPath string) string {
		zr, err := zip.OpenReader(zipPath)
		if err != nil {
			t.Fatal(err)
		}
		defer zr.Close()
		var n []string
		for _, f := range zr.File {
			n = append(n, f.Name)
		}
		return strings.Join(n, " ")
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec("/bugreport save with the log") })
	waitScreen(t, c, scr, "contact Nveid at startrekkin.net port 1701")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/bugreport save -n without it") })
	waitScreen(t, c, scr, "Diagnostics log: left out (-n)")
	zips, _ := filepath.Glob(filepath.Join(c.cfg.HomeDir, "Downloads", "wpmu-bugreport-*.zip"))
	if len(zips) != 2 {
		t.Fatalf("zips %v", zips)
	}
	got := names(zips[0]) + " | " + names(zips[1])
	if strings.Count(got, "diaglog.txt") != 1 {
		t.Fatalf("diaglog.txt in exactly one zip: %s", got)
	}
}
