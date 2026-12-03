// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"archive/zip"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/devtools"
)

func TestBugreportShowWritesNothingAndSaveWritesTheZip(t *testing.T) {
	c, scr, _ := newTestClient(t)
	downloads := filepath.Join(c.cfg.HomeDir, "Downloads")
	if err := os.MkdirAll(downloads, 0o700); err != nil {
		t.Fatal(err)
	}
	c.Do(func(*gtfparser.Interp) {
		c.devtoolsHub().Log(devtools.LogEntry{Level: devtools.LevelError, Source: "lua", Text: "login failed: password=hunter2 for connect bob s3cretpw"})
		c.devtoolsHub().Log(devtools.LogEntry{Level: devtools.LevelInfo, Source: "lua", Text: "just chatter"})
	})
	c.Do(func(in *gtfparser.Interp) { in.Exec("/bugreport") })
	waitScreen(t, c, scr, "nothing has been written")
	waitScreen(t, c, scr, "not available in wpmu")
	waitScreen(t, c, scr, "not recording")
	if l, _ := os.ReadDir(downloads); len(l) != 0 {
		t.Fatalf("/bugreport wrote %v", l)
	}

	c.Do(func(in *gtfparser.Interp) { in.Exec("/bugreport save the panel flickers") })
	waitScreen(t, c, scr, "bugreport: saved")
	waitScreen(t, c, scr, "https://github.com/itsnotyoutoday/wpmu/issues/new?template=bug-")
	l, _ := os.ReadDir(downloads)
	if len(l) != 1 || !strings.HasPrefix(l[0].Name(), "wpmu-bugreport-") || !strings.HasSuffix(l[0].Name(), ".zip") {
		t.Fatalf("zip: %v", l)
	}
	zr, err := zip.OpenReader(filepath.Join(downloads, l[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	got := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		got[f.Name] = string(b)
	}
	for _, name := range []string{"report.txt", "system.txt", "errors.txt"} {
		if _, ok := got[name]; !ok {
			t.Fatalf("%s missing: %v", name, got)
		}
	}
	if _, ok := got["devtools-capture"+devtools.CaptureExt]; ok {
		t.Fatal("the capture went in without recording")
	}
	if !strings.Contains(got["report.txt"], "the panel flickers") || !strings.Contains(got["system.txt"], Version) {
		t.Fatalf("report: %q system: %q", got["report.txt"], got["system.txt"])
	}
	all := strings.Join([]string{got["report.txt"], got["system.txt"], got["errors.txt"]}, "\n")
	if strings.Contains(all, "hunter2") || strings.Contains(all, "s3cretpw") || strings.Contains(all, "just chatter") {
		t.Fatalf("a secret or an info line went in:\n%s", got["errors.txt"])
	}
	if !strings.Contains(got["errors.txt"], "login failed") {
		t.Fatalf("errors: %q", got["errors.txt"])
	}
}

func TestBugreportCaptureOnlyWhenRecording(t *testing.T) {
	c, _, _ := newTestClient(t)
	var with, without *bugReport
	c.Do(func(*gtfparser.Interp) {
		h := c.devtoolsHub()
		h.SetRecording(true)
		tap := h.Session("w")
		tap.In([]byte("hello\r\n"), 7, false)
		with = c.gatherBugReport("", true)
		without = c.gatherBugReport("", false)
	})
	has := func(r *bugReport) bool {
		for _, f := range r.files {
			if f.name == "devtools-capture"+devtools.CaptureExt {
				return true
			}
		}
		return false
	}
	if !has(with) || has(without) {
		t.Fatalf("with recording: %v, with -n: %v (%s)", has(with), has(without), with.captureNo)
	}
}

func TestBugreportIssueURLStaysShort(t *testing.T) {
	r := &bugReport{summary: strings.Repeat("very long summary ", 200), files: []bugFile{{"system.txt",
		[]byte("version: WaypointMU version 1 (wpmu)\nos/arch: darwin/arm64\nterminal: " + strings.Repeat("x", 3000) + "\n")}}}
	u := r.issueURL()
	if len(u) > bugIssueURLMax {
		t.Fatalf("%d bytes", len(u))
	}
	q, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	if q.Query().Get("os") != "darwin/arm64" || !strings.HasPrefix(q.Query().Get("version"), "WaypointMU") {
		t.Fatalf("version and OS must survive: %v", q.Query())
	}
}
