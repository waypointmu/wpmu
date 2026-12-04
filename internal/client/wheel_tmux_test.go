// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"strings"
	"sync"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/wpmu/internal/ui"
)

// fakeTmux replaces the tmux command: opts are its option values, loadErr makes load-buffer fail
// (tmux before 3.2). It records the commands and what load-buffer was given.
type fakeTmux struct {
	mu      sync.Mutex
	opts    map[string]string
	loadErr bool
	cmds    []string
	loaded  []string
}

func useFakeTmux(t *testing.T, opts map[string]string) *fakeTmux {
	t.Helper()
	f := &fakeTmux{opts: opts}
	old := tmuxRun
	tmuxRun = func(stdin []byte, args ...string) (string, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.cmds = append(f.cmds, strings.Join(args, " "))
		switch args[0] {
		case "show-options":
			if args[1] == "-v" { // the session's own value: unset here, so the global one is read
				return "", nil
			}
			return f.opts[args[2]], nil
		case "load-buffer":
			if f.loadErr {
				return "", errFake
			}
			f.loaded = append(f.loaded, string(stdin))
			return "", nil
		}
		return "", errFake
	}
	t.Cleanup(func() { tmuxRun = old })
	return f
}

type fakeErr struct{}

func (fakeErr) Error() string { return "fake tmux error" }

var errFake = fakeErr{}

func noLocalClipboard(t *testing.T, has bool) {
	old := localClipboard
	localClipboard = func() bool { return has }
	t.Cleanup(func() { localClipboard = old })
}

func plainMouseState(t *testing.T, env map[string]string, tmuxOpts map[string]string, local bool) (on, plain bool) {
	t.Helper()
	if env["TERM"] == "" {
		env["TERM"] = "xterm-256color"
	}
	setTermEnv(t, env)
	t.Setenv("SSH_TTY", env["SSH_TTY"])
	useFakeTmux(t, tmuxOpts)
	noLocalClipboard(t, local)
	c, _, _ := newProbeClient(t)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/set term_probe=off") })
	fillHistory(c, 5)
	c.Do(func(*gtfparser.Interp) { on, plain = c.mouseOn, c.mousePlain })
	return
}

// The owner's case: wpmu in tmux on a server, viewed from a Mac. With tmux's mouse off (its
// default) a plain drag is the terminal's own selection in every tmux window, so %mouse auto must not
// ask for mouse reports over plain output: Cmd+C works in wpmu as in the other windows.
func TestAutoMouseLeavesTmuxSelectionAlone(t *testing.T) {
	on, _ := plainMouseState(t, map[string]string{"TMUX": "/tmp/tmux-1/default,1,0", "SSH_CONNECTION": "1 2 3 4"},
		map[string]string{"mouse": "off"}, false)
	if on {
		t.Fatal("mouse reporting on inside tmux with tmux's mouse off: the terminal's selection is gone")
	}
}

// With tmux's mouse on a plain drag is tmux's anyway: wpmu takes the mouse so the wheel scrolls
// its history.
func TestAutoMouseWithTmuxMouseOn(t *testing.T) {
	on, plain := plainMouseState(t, map[string]string{"TMUX": "/tmp/tmux-1/default,1,0", "SSH_CONNECTION": "1 2 3 4"},
		map[string]string{"mouse": "on"}, false)
	if !on || !plain {
		t.Fatalf("tmux mouse on: wpmu mouse on %v plain %v", on, plain)
	}
}

// Over SSH without tmux the clipboard wpmu could reach is only OSC 52, which many terminals refuse:
// auto keeps the terminal's own selection.
func TestAutoMouseOverSSH(t *testing.T) {
	on, _ := plainMouseState(t, map[string]string{"SSH_CONNECTION": "1 2 3 4"}, nil, true)
	if on {
		t.Fatal("mouse reporting on over SSH")
	}
}

// Locally without a clipboard tool wpmu's copy would go nowhere: auto keeps the terminal's selection.
func TestAutoMouseNoLocalClipboard(t *testing.T) {
	on, _ := plainMouseState(t, map[string]string{}, nil, false)
	if on {
		t.Fatal("mouse reporting on with no way to reach the clipboard")
	}
}

// /set mouse=on still takes the mouse everywhere.
func TestMouseOnInTmuxWithTmuxMouseOff(t *testing.T) {
	setTermEnv(t, map[string]string{"TERM": "xterm-256color", "TMUX": "/tmp/tmux-1/default,1,0"})
	useFakeTmux(t, map[string]string{"mouse": "off"})
	c, _, _ := newProbeClient(t)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/set term_probe=off"); in.Exec("/set mouse=on") })
	fillHistory(c, 5)
	var on bool
	c.Do(func(*gtfparser.Interp) { on = c.mouseOn })
	if !on {
		t.Fatal("/set mouse=on did not take the mouse")
	}
}

// Inside tmux a copy goes to tmux (load-buffer -w: its buffer and, by tmux's own OSC 52, the
// attached terminal's clipboard), and a one-time hint names set-clipboard when it is off.
func TestCopyThroughTmux(t *testing.T) {
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	t.Setenv("SSH_CONNECTION", "1 2 3 4") // never the real local clipboard in a test
	f := useFakeTmux(t, map[string]string{"set-clipboard": "off"})
	c, scr, _ := newTestClient(t)
	var path string
	c.Do(func(*gtfparser.Interp) { path = c.copyText("hello tmux") })
	if path != "tmux" || len(f.loaded) != 1 || f.loaded[0] != "hello tmux" {
		t.Fatalf("copy path %q loaded %q (cmds %q)", path, f.loaded, f.cmds)
	}
	c.Do(func(*gtfparser.Interp) { c.copyText("again") })
	c.Flush()
	if n := strings.Count(scr.Text(), "set-clipboard is off"); n != 1 {
		t.Fatalf("the set-clipboard hint shown %d times:\n%s", n, scr.Text())
	}
}

// No hint when tmux's set-clipboard reaches the terminal (external is tmux's default).
func TestCopyThroughTmuxNoHint(t *testing.T) {
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	t.Setenv("SSH_CONNECTION", "1 2 3 4")
	useFakeTmux(t, map[string]string{"set-clipboard": "external"})
	c, scr, _ := newTestClient(t)
	c.Do(func(*gtfparser.Interp) { c.copyText("x") })
	c.Flush()
	if strings.Contains(scr.Text(), "set-clipboard") {
		t.Fatalf("hint shown with set-clipboard external:\n%s", scr.Text())
	}
}

// An older tmux (no load-buffer -w) gets OSC 52 from wpmu: plain (tmux takes it with set-clipboard
// on) and wrapped for passthrough (allow-passthrough on).
func TestCopyOldTmuxOSC52(t *testing.T) {
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	t.Setenv("SSH_CONNECTION", "1 2 3 4")
	f := useFakeTmux(t, map[string]string{"set-clipboard": "on"})
	f.loadErr = true
	c, _, _ := newTestClient(t)
	var got string
	c.Do(func(*gtfparser.Interp) {
		rec := &osc52Term{Terminal: c.cfg.Term}
		c.cfg.Term = rec
		c.copyText("hi")
		c.cfg.Term = rec.Terminal
		got = rec.out.String()
	})
	plain := "\x1b]52;c;aGk=\x07"
	wrapped := "\x1bPtmux;\x1b\x1b]52;c;aGk=\x07\x1b\\"
	if !strings.Contains(got, plain) || !strings.Contains(got, wrapped) {
		t.Fatalf("OSC 52 for an older tmux: %q", got)
	}
}

// osc52Term records what is written to the terminal.
type osc52Term struct {
	ui.Terminal
	out strings.Builder
}

func (r *osc52Term) Write(p []byte) (int, error) { r.out.Write(p); return len(p), nil }

func TestOSC52Forms(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("STY", "")
	if seq, path := osc52("hi"); seq != "\x1b]52;c;aGk=\x07" || path != "osc52" {
		t.Fatalf("plain: %q %q", seq, path)
	}
	t.Setenv("STY", "1.pts")
	if seq, _ := osc52("hi"); seq != "\x1bP\x1b]52;c;aGk=\x07\x1b\\" {
		t.Fatalf("screen: %q", seq)
	}
}
