// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"io"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/display"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

func setTermEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, k := range []string{"TERM", "COLORTERM", "TERM_PROGRAM", "TERM_PROGRAM_VERSION", "TMUX", "STY", "NO_COLOR", "WPMU_COLOR", "SSH_CONNECTION"} {
		t.Setenv(k, env[k])
	}
}

// newProbeClient is a client that believes it draws on a real terminal; keys come from the pipe.
func newProbeClient(t *testing.T) (*Client, *io.PipeWriter, *vt.Screen) {
	t.Helper()
	scr := vt.New(100, 30)
	r, w := io.Pipe()
	c, err := New(Config{Term: scr, Keys: r, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Interactive: true,
		NoUpdateCheck: true, ProbeTerminal: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close(); c.Close() })
	return c, w, scr
}

func caps(c *Client) (out display.Caps) {
	c.Do(func(*gtfparser.Interp) { out = c.term.caps })
	return
}

// Probe replies typed into the same read as keystrokes are taken out: the input line gets only the keys,
// and the probe's findings reach the display record.
func TestProbeRepliesNeverReachTheInputLine(t *testing.T) {
	setTermEnv(t, map[string]string{"TERM": "xterm-256color"})
	c, w, _ := newProbeClient(t)
	c.Start()
	deadline := time.Now().Add(3 * time.Second)
	for {
		var active bool
		c.Do(func(*gtfparser.Interp) { active = c.term.prober.Active() })
		if active {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no probe started")
		}
		time.Sleep(5 * time.Millisecond)
	}
	// a key, a truecolor XTGETTCAP reply split across two reads, another key, then DA1 with sixel
	w.Write([]byte("h\x1bP1+r5247"))
	w.Write([]byte("42=31\x1b\\i\x1b[?62;4;22c"))
	for time.Now().Before(deadline) {
		var text string
		var done bool
		c.Do(func(*gtfparser.Interp) { text, done = c.in.Input().Text(), c.term.res != nil })
		if done && text == "hi" {
			got := caps(c)
			if got.Depth != display.Depth24 || got.Images != "sixel" {
				t.Fatalf("caps after probe: depth %d images %q", got.Depth, got.Images)
			}
			var d layout.Depth
			c.Do(func(*gtfparser.Interp) { d = c.ui.Depth })
			if d != layout.DepthTrue {
				t.Fatalf("renderer depth %d, want true colour", d)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	var text string
	c.Do(func(*gtfparser.Interp) { text = c.in.Input().Text() })
	t.Fatalf("input line %q (want \"hi\"), probe finished: %v", text, caps(c).Probe.State)
}

// The depth comes from the environment, then the user's /set; an invalid value keeps the last one.
func TestDepthFromEnvironmentAndOverride(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
		set  string
		want layout.Depth
	}{
		{"truecolor env", map[string]string{"TERM": "xterm-256color", "COLORTERM": "truecolor"}, "", layout.DepthTrue},
		{"256 env", map[string]string{"TERM": "xterm-256color"}, "", layout.Depth256},
		{"16 env", map[string]string{"TERM": "xterm"}, "", layout.Depth16},
		{"NO_COLOR", map[string]string{"TERM": "xterm-256color", "COLORTERM": "truecolor", "NO_COLOR": "1"}, "", layout.DepthMono},
		{"override wins", map[string]string{"TERM": "xterm-256color", "COLORTERM": "truecolor"}, "/set color_depth=16", layout.Depth16},
		{"invalid kept", map[string]string{"TERM": "xterm-256color"}, "/set color_depth=lots", layout.Depth256},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setTermEnv(t, tc.env)
			c, _, _ := newProbeClient(t)
			c.Do(func(in *gtfparser.Interp) {
				in.Exec("/set term_probe=off")
				if tc.set != "" {
					in.Exec(tc.set)
				}
				c.afterTask()
			})
			var d layout.Depth
			var tc24 bool
			c.Do(func(*gtfparser.Interp) { d, tc24 = c.ui.Depth, c.trueColor() })
			if d != tc.want {
				t.Fatalf("depth %d, want %d", d, tc.want)
			}
			if tc24 != (tc.want == layout.DepthTrue) {
				t.Fatalf("game told truecolor=%v at depth %d", tc24, d)
			}
		})
	}
}

// term_probe=off never writes the query batch.
func TestTermProbeOffSendsNoQueries(t *testing.T) {
	setTermEnv(t, map[string]string{"TERM": "xterm-256color"})
	c, _, _ := newProbeClient(t)
	var active bool
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/set term_probe=off")
		c.afterTask()
		active = c.term.prober.Active()
	})
	if active || caps(c).Probe.State != "skipped" {
		t.Fatalf("probe ran with term_probe=off: %+v", caps(c).Probe)
	}
}

// Without detection (tests, headless, embedding) nothing changes: depth stays 256, keys pass untouched.
func TestNoDetectionKeepsDefaults(t *testing.T) {
	c, _, _ := newTestClient(t)
	var d layout.Depth
	var s string
	c.Do(func(*gtfparser.Interp) { d, s = c.ui.Depth, c.termFilter("\x1b[?62;4c") })
	if d != layout.Depth256 || s != "\x1b[?62;4c" {
		t.Fatalf("depth %d, filter %q", d, s)
	}
	if c.term.on {
		t.Fatal("detection on in a test client")
	}
}
