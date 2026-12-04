// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/itsnotyoutoday/waypointmu/debug"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
)

// The DevTools Sources panel as the debugger's view (waypointmu docs/design 24 section 5): the
// execution contexts with their state, the selected context's scripts, the breakpoints, a paused
// context's stack and watches, and a source view with a breakpoint gutter (● a breakpoint, ◆ a
// logpoint, ▶ where a context is paused). Keys: Enter picks a context, script or frame; b toggles
// a breakpoint on the selected source line; c continue, n next, s step, o out, x stop the
// selected (or paused) context's script, t trace on/off. Logpoints and conditions: /devtools log,
// /devtools break ... if <cond>.

type srcRef struct {
	kind   string // ctx, script, frame, line, bp
	ctx    string
	script string
	line   int // 1-based line, or a TF macro's statement number
	id     string
}

const dtSourcesHelp = "Enter pick · b breakpoint · c cont · n next · s step · o out · x stop · t trace"

func (c *Client) sourcesRows(v *dtView) []dtRow {
	var rows []dtRow
	v.srcRef = v.srcRef[:0]
	add := func(text string, a layout.Attr, ref srcRef) {
		rows = append(rows, dtRow{text: text, attr: a})
		v.srcRef = append(v.srcRef, ref)
	}
	head := layout.Attr{FG: dtFg, BG: dtBg, Bold: true}
	if c.dbgr == nil {
		add("The debugger is not running.", dtA(dtDim), srcRef{})
		return rows
	}
	add(dtSourcesHelp, dtA(dtDim), srcRef{})
	ctxs := c.dbgr.srv.Contexts()
	add("Contexts", head, srcRef{})
	var paused *debug.PausedParams
	for _, ci := range ctxs {
		mark := "  "
		if ci.ID == c.dbgr.ctx {
			mark = "▸ "
		}
		a := dtA(dtFg)
		if ci.State == debug.StatePaused {
			a = dtA(dtFocusC)
			if paused == nil {
				paused = ci.Paused
			}
		}
		add(fmt.Sprintf("%s%-22s %-9s %-8s %s", mark, ci.ID, ci.Kind, ci.State, strings.Join(ci.Langs, ",")), a, srcRef{kind: "ctx", ctx: ci.ID})
	}
	if c.dbgr.ctx != "" {
		var scripts []debug.Script
		if res, err := c.dbgr.local.Call("Debugger.listScripts", map[string]string{"ctx": c.dbgr.ctx}); err == nil {
			_ = json.Unmarshal(res, &scripts)
		}
		add("Scripts of "+c.dbgr.ctx, head, srcRef{})
		if len(scripts) == 0 {
			add("  (none)", dtA(dtDim), srcRef{})
		}
		for _, s := range scripts {
			mark := "  "
			if s.ID == v.src {
				mark = "▸ "
			}
			add(fmt.Sprintf("%s%s (%d)", mark, s.ID, s.Lines), dtA(dtFg), srcRef{kind: "script", ctx: s.Ctx, script: s.ID})
		}
	}
	bps := c.dbgr.srv.Breakpoints()
	add("Breakpoints", head, srcRef{})
	if len(bps) == 0 {
		add("  (none: b on a source line, or /devtools break)", dtA(dtDim), srcRef{})
	}
	for _, b := range bps {
		add("  "+bpText(b), dtA(dtFg), srcRef{kind: "bp", id: b.ID})
	}
	show := v.src
	pausedLine := map[string]int{}
	if paused != nil {
		add("Paused: "+paused.Ctx+" ("+paused.Reason+")", head, srcRef{})
		for _, f := range paused.Frames {
			add("  "+frameText(f), dtA(dtFg), srcRef{kind: "frame", ctx: paused.Ctx, script: f.Script, line: f.Line})
		}
		for _, w := range paused.Watches {
			val := "?"
			if w.Value != nil {
				val = w.Value.Text
			} else if w.Error != nil {
				val = "<" + w.Error.Message + ">"
			}
			add("  watch "+w.Expr+" = "+val, dtA(dtDim), srcRef{})
		}
		if len(paused.Frames) > 0 {
			pausedLine[paused.Frames[0].Script] = paused.Frames[0].Line
			if show == "" {
				show = paused.Frames[0].Script
			}
		}
	}
	if show == "" {
		return rows
	}
	src, err := c.dbgr.source(show)
	add("Source "+show, head, srcRef{})
	if err != nil {
		add("  "+err.Error(), dtA(dtDim), srcRef{})
		return rows
	}
	lines := src.Rows
	tf := len(src.Rows) > 0
	if !tf {
		lines = strings.Split(src.Text, "\n")
	}
	marks := map[int]string{}
	for _, b := range bps {
		if b.Location == nil || b.Location.Script != show {
			continue
		}
		n := b.Location.Line
		if b.Location.Row != nil {
			n = *b.Location.Row + 1
		}
		if b.IsLogpoint() {
			marks[n] = "◆"
		} else {
			marks[n] = "●"
		}
	}
	for i, l := range lines {
		n := i + 1
		m := marks[n]
		if m == "" {
			m = " "
		}
		a := dtA(dtFg)
		if pausedLine[show] == n {
			m, a = "▶", dtA(dtFocusC)
		}
		add(fmt.Sprintf("%s%4d │ %s", m, n, l), a, srcRef{kind: "line", script: show, line: n})
	}
	return rows
}

// source fetches a script's text, cached while it stays the one shown.
func (d *debugger) source(id string) (debug.Source, error) {
	if d.srcID == id && d.srcErr == nil {
		return d.src, nil
	}
	res, err := d.local.Call("Debugger.getSource", map[string]string{"script": id})
	var s debug.Source
	if err == nil {
		err = json.Unmarshal(res, &s)
	}
	d.srcID, d.src, d.srcErr = id, s, err
	return s, err
}

// dtSourcesKey serves the Sources panel's keys; it reports whether it used the key.
func (c *Client) dtSourcesKey(v *dtView, name string) bool {
	if c.dbgr == nil {
		return false
	}
	p := dtSources
	var ref srcRef
	if i := v.sel[p]; i >= 0 && i < len(v.srcRef) {
		ref = v.srcRef[i]
	}
	target := func() string {
		for _, ci := range c.dbgr.srv.Contexts() {
			if ci.State == debug.StatePaused {
				return ci.ID
			}
		}
		if ref.ctx != "" {
			return ref.ctx
		}
		return c.dbgr.ctx
	}
	note := func(s string) { v.note = s }
	call := func(method string, params any) {
		if _, err := c.dbgr.local.Call(method, params); err != nil {
			note(err.Error())
		}
	}
	switch name {
	case "enter":
		switch ref.kind {
		case "ctx":
			c.dbgr.ctx = ref.ctx
		case "script":
			v.src = ref.script
		case "frame":
			v.src = ref.script
		default:
			return false
		}
	case "b":
		if ref.kind != "line" {
			note("b: select a source line")
			return true
		}
		for _, b := range c.dbgr.srv.Breakpoints() {
			if b.Location != nil && b.Location.Script == ref.script && bpLine(b.Location) == ref.line {
				call("Debugger.removeBreakpoint", map[string]string{"id": b.ID})
				return true
			}
		}
		target := ref.script + ":" + strconv.Itoa(ref.line)
		bp, err := parseBreak(false, target)
		if err != nil {
			note(err.Error())
			return true
		}
		call("Debugger.setBreakpoint", bp)
	case "c", "n", "s", "o":
		m := map[string]string{"c": "Debugger.resume", "n": "Debugger.stepOver", "s": "Debugger.stepInto", "o": "Debugger.stepOut"}[name]
		call(m, map[string]string{"ctx": target()})
	case "x":
		ctx := target()
		if ctx == "" {
			note("x: pick a context")
			return true
		}
		note(fmt.Sprintf("stopped %d run(s) in %s", c.dbgr.srv.StopScript(ctx), ctx))
	case "t":
		if c.dbgr.echo.Load() {
			c.dbgr.echo.Store(false)
			call("Trace.stop", nil)
			note("trace off")
		} else {
			call("Trace.start", map[string]any{})
			c.dbgr.echo.Store(true)
			note("tracing everything into the game window; t again stops")
		}
	default:
		return false
	}
	c.afterTask()
	return true
}

func bpLine(l *debug.Location) int {
	if l.Row != nil {
		return *l.Row + 1
	}
	return l.Line
}
