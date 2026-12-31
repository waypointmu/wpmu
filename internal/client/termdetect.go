// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/wpmu/internal/layout"
)

// termdetect.go adapts wpmu to the terminal it runs in (docs/design/04-widget-display-standard.md,
// section 10): layer 1 reads the environment at start, layer 2 probes the terminal (the queries go
// out with the screen, the replies come back through the key reader and are taken out of it before
// the input line or the game sees them), layer 3 probes again on a resize, a focus-in or a theme
// report. The user's /set values always win. Everything here runs on the loop.

// termVars are the /set variables that override detection (06-preferences-security.md).
var termVars = []string{"color_depth", "mouse", "images", "links", "term_probe", "theme"}

type termState struct {
	on      bool // this client draws on a real terminal (wpmu with a TTY; never headless or tests)
	env     display.Env
	prober  *display.Prober
	res     *display.ProbeResult // the last finished probe; nil before one finishes or with term_probe=off
	over    display.Overrides
	sig     string
	warned  map[string]bool
	caps    display.Caps
	focusOn bool // focus reports (mode 1004) are enabled
	themeOn bool // theme reports (mode 2031) are enabled
	pending bool // a probe was asked for while one ran or within the throttle
}

// screenVersionEnv carries GNU screen's answer to the next process (display.Env.ScreenVersion).
const screenVersionEnv = "WPMU_SCREEN_VERSION"

// termInit runs layer 1 before anything is drawn, so the first frame already uses the right depth.
func (c *Client) termInit() {
	t := &c.term
	t.on = c.cfg.ProbeTerminal && !c.cfg.Headless
	if !t.on {
		return
	}
	t.env = display.ParseEnv(termEnv(runtime.GOOS, os.Getenv))
	t.env.TTY = true
	t.prober = display.NewProber(display.ProbeOptions{Mux: t.env.Mux(), ThemeChanged: c.termTheme})
	c.termResolve()
}

// termReset forgets what was found about the terminal and detects again: the client was attached to
// another terminal, or got this one back (detach.go).
func (c *Client) termReset() {
	if !c.term.on {
		return
	}
	c.term = termState{warned: c.term.warned}
	os.Unsetenv(screenVersionEnv) // another terminal: ask it again
	layout.SetPalette16(nil)
	c.termInit()
	c.termCheck() // the /set overrides again, and the probe
}

// termEnv is the environment layer 1 reads. A Windows console sets none of TERM, COLORTERM or
// LANG, yet wpmu only runs there with virtual terminal processing on (internal/ui term_windows.go),
// and every console that has it (Windows Terminal, conhost and ConPTY on Windows 10 1703 and later)
// draws xterm sequences in 24-bit colour and Unicode (wpmu writes UTF-16 to the console). So on
// Windows the missing ones read as xterm-256color, truecolor and UTF-8; what the user did set wins,
// the DA1 probe still runs, and /set color_depth still overrides.
func termEnv(goos string, get func(string) string) func(string) string {
	if goos != "windows" {
		return get
	}
	return func(k string) string {
		if v := get(k); v != "" {
			return v
		}
		switch k {
		case "TERM":
			return "xterm-256color"
		case "COLORTERM":
			return "truecolor"
		case "LANG":
			if get("LC_ALL") == "" && get("LC_CTYPE") == "" {
				return "en_US.UTF-8"
			}
		}
		return ""
	}
}

// termOverrides reads the six variables; an invalid value keeps the previous setting and is reported
// once. It reports whether anything changed.
func (c *Client) termOverrides() bool {
	t := &c.term
	var b strings.Builder
	for _, n := range termVars {
		b.WriteString(c.in.Var(n))
		b.WriteByte(0)
	}
	sig := b.String()
	if sig == t.sig {
		return false
	}
	t.sig = sig
	if t.warned == nil {
		t.warned = map[string]bool{}
	}
	o := display.Overrides{ColorDepth: c.in.Var("color_depth"), Mouse: c.in.Var("mouse"), Images: c.in.Var("images"),
		Links: c.in.Var("links"), TermProbe: c.in.Var("term_probe"), Theme: c.in.Var("theme")}
	if err := o.Validate(); err != nil {
		if msg := err.Error(); !t.warned[msg] {
			t.warned[msg] = true
			c.privateLine("% " + msg + "; keeping the previous setting")
		}
		return false
	}
	t.over = o
	return true
}

// termCheck is called after every command and on the tick: a changed variable re-resolves, and
// turning term_probe on probes.
func (c *Client) termCheck() {
	if !c.term.on || !c.termOverrides() {
		return
	}
	c.termResolve()
	if c.term.res == nil {
		c.termProbe()
	}
}

func (c *Client) probeAllowed() bool {
	return c.term.on && !strings.EqualFold(strings.TrimSpace(c.term.over.TermProbe), "off")
}

// termProbe starts a probe now, or remembers to run one when the current one ends.
func (c *Client) termProbe() {
	t := &c.term
	if !c.probeAllowed() {
		return
	}
	if !t.prober.ShouldReprobe() {
		t.pending = true
		return
	}
	t.pending = false
	if err := t.prober.Start(c.cfg.Term); err != nil {
		return
	}
	// a terminal that does not answer DA1 ends the probe at the cap (1 s); keys held meanwhile are delivered then
	c.run.loop.After(t.prober.Deadline().Sub(time.Now())+10*time.Millisecond, func() {
		if rest := t.prober.Poll(); len(rest) > 0 {
			c.onKeys(string(rest))
		}
		c.termProbeEnded()
		c.run.Post(func(*tfe.Interp) { c.afterTask() })
	})
}

// termFilter takes probe replies and focus reports out of what the terminal sent and returns the
// rest (keys, mouse) unchanged and in order.
func (c *Client) termFilter(s string) string {
	t := &c.term
	if !t.on {
		return s
	}
	wasActive := t.prober.Active()
	s = string(t.prober.Feed([]byte(s)))
	if wasActive && !t.prober.Active() {
		c.termProbeEnded()
	}
	if s != "" {
		c.seen() // keys and focus reports come from somebody looking (watched.go)
	}
	if t.focusOn && strings.Contains(s, "\x1b[") {
		if strings.Contains(s, "\x1b[I") {
			s = strings.ReplaceAll(s, "\x1b[I", "")
			c.termProbe() // focus-in: possibly a different terminal (tmux re-attach)
		}
		s = strings.ReplaceAll(s, "\x1b[O", "")
	}
	return s
}

// termProbeEnded keeps the result, re-resolves and runs a probe that was asked for meanwhile.
func (c *Client) termProbeEnded() {
	t := &c.term
	if !t.prober.Done() || t.prober.Active() {
		return
	}
	r := t.prober.Result()
	if t.res != nil && r.Partial && !t.res.Partial {
		return // a re-probe that timed out does not undo what a complete probe found
	}
	t.res = &r
	if r.ScreenVersion > 0 {
		os.Setenv(screenVersionEnv, strconv.Itoa(r.ScreenVersion)) // for after a /restart
	}
	c.termResolve()
	if t.pending {
		t.pending = false
		c.termProbe()
	}
}

// termTheme follows mode 2031 reports (and the probe's own) between probes.
func (c *Client) termTheme(theme string) {
	t := &c.term
	if t.res != nil {
		t.res.ThemeReport = theme
	}
	c.termResolve()
}

// termResize is layer 3's resize trigger.
func (c *Client) termResize() {
	if !c.term.on {
		return
	}
	c.termResolve()
	c.termProbe()
}

// termResolve combines the layers into the terminal head's record and applies it.
func (c *Client) termResolve() {
	t := &c.term
	in := display.TerminalInput{Env: t.env, Probe: t.res, Overrides: t.over, Cols: c.ui.W, Rows: c.ui.H}
	in.Client.Name, in.Client.Version = WireName, Version
	in.Reader = c.readerOn()
	caps := display.ResolveTerminal(in)
	if a := c.speechMgr().Availability(); a.Backend != "" {
		caps.Speech = a.Key
	} else {
		caps.SpeechWhy = a.Why
	}
	old := t.caps
	t.caps = caps
	if layout.Depth(caps.Depth) != c.ui.Depth {
		c.ui.Depth = layout.Depth(caps.Depth)
		c.ui.Redraw()
	}
	if caps.Color.HavePalette16 && (!old.Color.HavePalette16 || old.Color.Palette16 != caps.Color.Palette16) {
		p := caps.Color.Palette16
		layout.SetPalette16(&p)
		c.ui.Redraw()
	}
	if caps.Mouse == "off" && c.mouseOn {
		c.setMouse(false)
	}
	c.termReports(caps.Features.Focus, caps.Features.ThemeReports)
	if c.heads != nil && !c.cfg.Headless {
		c.heads.SetDisplay(localHeadID, caps)
	}
	c.scheduleRender()
}

// termReports enables focus and theme reports when the terminal supports them.
func (c *Client) termReports(focus, theme bool) {
	t := &c.term
	if focus == t.focusOn && theme == t.themeOn {
		return
	}
	t.focusOn, t.themeOn = focus, theme
	if r, ok := c.cfg.Term.(interface{ SetReports(focus, theme bool) }); ok {
		r.SetReports(focus, theme)
	}
}

// mouseAllowed is the mouse setting applied to the detected terminal (auto: on unless GNU screen,
// reader mode or no TTY). Without detection (tests, embedding) the mouse is allowed as before.
func (c *Client) mouseAllowed() bool {
	return !c.term.on || c.term.caps.Mouse != "off"
}

// trueColor is what the game is told about 24-bit colour (TTYPE/MTTS). With detection it follows the
// resolved depth, so /set color_depth and a probe that found truecolor count; without it (headless,
// tests) it is COLORTERM, as before. With COLORTERM=truecolor in a truecolor terminal both agree.
func (c *Client) trueColor() bool {
	if c.term.on {
		return c.ui.Depth >= layout.DepthTrue
	}
	ct := envOr("COLORTERM", "")
	return strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit")
}
