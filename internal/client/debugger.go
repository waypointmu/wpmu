// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/waypointmu/waypointmu/debug"
	"github.com/waypointmu/waypointmu/devtools"
	"github.com/waypointmu/waypointmu/lang/js"
	"github.com/waypointmu/waypointmu/lang/lua"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/tfe"
)

// The debugger (waypointmu docs/design/24-execution-contexts.md, phase P1): the debug protocol's
// server with agents for TF, each world's Lua and each world's JS; /devtools' debugging commands
// use an in-process session; a remote head (the WaypointMU Client attached to this wpmu) debugs
// over ext.head feature devtools when the host's policy allows it (--devtools-remote=admin: Admin
// heads; operator: Operator heads too; off, the default: nobody remote). The policy is given by
// whoever starts wpmu and no script can change it. Ctrl-\ stops the running script even while
// the loop is busy with it.

type debugger struct {
	srv *debug.Server
	// the agents, one set per language (each binding keeps its own: bindings never import
	// each other)
	tfAgents  tf.DebugAgents
	luaAgents lua.DebugAgents
	jsAgents  js.DebugAgents
	local     *debug.Session
	echo      atomic.Bool // trace events are printed (/devtools trace on)

	// the Sources panel (debugui.go), on the loop
	ctx    string // the context picked
	srcID  string // the script whose text is cached
	src    debug.Source
	srcErr error
}

// debugInit makes the server and the local session; called in New, before any script loads.
func (c *Client) debugInit() {
	d := &debugger{}
	d.srv = debug.NewServer(debug.Options{
		Run: func(f func()) error {
			if c.run.OnLoop() {
				c.syncDebug()
				f()
				return nil
			}
			c.Do(func(*tfe.Interp) { c.syncDebug(); f() })
			return nil
		},
		Hub:      c.devtoolsHub(),
		Watchdog: c.run.loop.Watchdog(),
		Contexts: c.cx.cs, // which context is running, from its accounting (contexts.go)
		Policy:   c.devtoolsPolicy,
		Now:      c.cfg.Now,
	})
	c.dbgr = d
	d.local, _ = d.srv.Connect(debug.Principal{Role: debug.RoleLocal, Name: "wpmu"}, c.debugEvent)
	hub := c.devtoolsHub()
	for _, l := range devtoolsLangs() {
		lang := l
		hub.RegisterEval(lang, func(session, code string) devtools.Result { return c.evalForRemote(lang, session, code) })
	}
	c.syncDebug()
}

// debugRelease resumes what is paused, as closing the tools does on the desktop: nothing stays
// stopped, with what is typed held behind it, when nobody is there to see it.
func (c *Client) debugRelease() {
	if c.dbgr == nil {
		return
	}
	for _, ci := range c.dbgr.srv.Contexts() {
		if ci.State != debug.StatePaused {
			continue
		}
		if _, err := c.dbgr.local.Call("Debugger.resume", map[string]string{"ctx": ci.ID}); err != nil {
			c.echoLine("% devtools: " + err.Error())
		}
	}
}

// syncDebug brings the agents in step with the runtimes. On the loop (or before it starts).
func (c *Client) syncDebug() {
	if c.dbgr == nil {
		return
	}
	var lw *lua.Worlds
	if c.ls != nil {
		lw = c.ls.worlds
	}
	var rs *js.Runtimes
	if c.js != nil {
		rs = c.js.rs
	}
	c.dbgr.sync(c.in, lw, rs)
}

// sync brings every language's agents in step with the runtimes (any may be nil). On the loop.
func (d *debugger) sync(in *tfe.Interp, lw *lua.Worlds, rs *js.Runtimes) {
	d.tfAgents.Sync(d.srv, in)
	d.luaAgents.Sync(d.srv, lw)
	d.jsAgents.Sync(d.srv, rs)
}

// jsRuntimeDbg is st.rs.World(w), with the debugger's agent made before a package loads into it.
func (c *Client) jsRuntimeDbg(st *jsStage, w string) *js.Runtime {
	rt := st.rs.World(w)
	if c.dbgr != nil {
		var lw *lua.Worlds
		if c.ls != nil {
			lw = c.ls.worlds
		}
		c.dbgr.sync(c.in, lw, st.rs)
	}
	return rt
}

// devtoolsPolicy is who may debug from a remote head. It is the host's (Config.DevtoolsRemote),
// never a script variable. Safe off the loop: the config does not change after New.
func (c *Client) devtoolsPolicy() debug.Policy {
	return debug.ParsePolicy(string(c.cfg.DevtoolsRemote))
}

// debugServerForHeads is the server remote heads may use: nil while the policy is off, so
// ext.head does not offer the feature. Called off the loop.
func (c *Client) debugServerForHeads() *debug.Server {
	if c.dbgr == nil || c.devtoolsPolicy() == debug.PolicyOff {
		return nil
	}
	return c.dbgr.srv
}

// evalForRemote serves Runtime.evaluate from a remote DevTools: it runs on the loop as the user
// and waits for the answer (JS may answer later). Off the loop.
func (c *Client) evalForRemote(lang, session, code string) devtools.Result {
	ch := make(chan devtools.Result, 1)
	run := func(*tfe.Interp) {
		c.devtoolsEvalOpt(lang, session, code, false, func(r devtools.Result) {
			select {
			case ch <- r:
			default:
			}
		})
		c.afterTask()
	}
	if c.run.OnLoop() {
		run(c.in)
	} else {
		c.Post(run)
	}
	select {
	case r := <-ch:
		return r
	case <-time.After(30 * time.Second):
		return devtools.Result{Lang: lang, Session: session, Code: code, Error: &devtools.ScriptError{Message: "no answer in 30 s"}}
	}
}

// debugEvent shows the local session's events in the game window: pauses, logpoints, would-pause
// reports, stops and (with /devtools trace on) trace events. Any goroutine.
func (c *Client) debugEvent(m debug.Message) {
	var lines []string
	switch m.Method {
	case "Debugger.paused":
		var p debug.PausedParams
		_ = json.Unmarshal(m.Params, &p)
		at := ""
		if len(p.Frames) > 0 {
			at = frameText(p.Frames[0])
		}
		lines = append(lines, fmt.Sprintf("%% debugger: %s paused (%s) at %s; /devtools cont, step, next, out, stop", p.Ctx, p.Reason, at))
		for _, w := range p.Watches {
			if w.Value != nil {
				lines = append(lines, "%   watch "+w.Expr+" = "+w.Value.Text)
			}
		}
	case "Debugger.logpoint":
		var p debug.LogpointParams
		_ = json.Unmarshal(m.Params, &p)
		if p.WouldPause {
			lines = append(lines, fmt.Sprintf("%% debugger: [would pause] %s %s (%s)", p.Ctx, frameText(p.Frame), p.Why))
			for _, sc := range p.Scopes {
				var kv []string
				for _, f := range sc.Value.Children {
					kv = append(kv, f.Key+"="+f.Value.Text)
				}
				if len(kv) > 0 {
					lines = append(lines, "%   "+sc.Kind+": "+strings.Join(kv, " "))
				}
			}
		} else {
			lines = append(lines, fmt.Sprintf("%% [logpoint] %s %s: %s", p.Ctx, frameText(p.Frame), p.Text))
		}
	case "Debugger.stopped":
		var p map[string]string
		_ = json.Unmarshal(m.Params, &p)
		lines = append(lines, "% debugger: stopped "+p["call"]+" in "+p["ctx"])
	case "Trace.event":
		if !c.dbgr.echo.Load() {
			return
		}
		var e debug.TraceEvent
		_ = json.Unmarshal(m.Params, &e)
		lines = append(lines, traceText(e))
	case "Trace.stopped":
		if c.dbgr.echo.Swap(false) {
			lines = append(lines, "% debugger: trace stopped")
		}
	}
	if len(lines) == 0 {
		return
	}
	c.Post(func(*tfe.Interp) {
		for _, l := range lines {
			c.echoLine(l)
		}
		c.afterTask()
	})
}

func frameText(f debug.Frame) string {
	s := f.Script
	if s == "" {
		s = f.Name
	}
	switch {
	case f.Line > 0:
		s += ":" + strconv.Itoa(f.Line)
	case f.Row != nil:
		s += " statement " + strconv.Itoa(*f.Row+1)
	}
	if f.Name != "" && f.Script != "" {
		s += " (" + f.Name + ")"
	}
	return s
}

func traceText(e debug.TraceEvent) string {
	ind := strings.Repeat("  ", max(e.Depth-1, 0))
	switch e.Phase {
	case debug.PhaseCall:
		s := "% trace " + ind + "> " + e.Name
		if e.Args != "" {
			s += " " + e.Args
		}
		return s + "  [" + e.Kind + " " + e.Ctx + "]"
	case debug.PhaseReturn:
		s := "% trace " + ind + "< " + e.Name + " " + strconv.FormatInt(e.Dur, 10) + "µs"
		if e.Result != "" {
			s += " = " + e.Result
		}
		return s
	}
	return "% trace " + ind + "| " + e.Name + " " + e.Args
}

// debugStop stops the running script of ctx ("" = every context, TF included); safe off the loop.
// It returns how many runs were stopped.
func (c *Client) debugStop(ctx string) int {
	n := 0
	if ctx == "" || ctx == "tf" {
		if c.run.busy.Load() > 0 {
			c.in.Interrupt()
			n++
		}
	}
	if ctx == "" {
		for _, call := range c.run.loop.Watchdog().Running("") {
			if call.Stop() {
				n++
			}
		}
		return n
	}
	if ctx != "tf" {
		n += c.dbgr.srv.StopScript(ctx)
	}
	return n
}

// stopKey handles Ctrl-\ on the key reader's goroutine: when a script call is running on the
// loop (so the line editor cannot run /devtools stop), it stops every running call and reports
// true (the key is used up). With the loop idle the key goes on as typed.
func (c *Client) stopKey(b []byte) bool {
	if len(b) != 1 || b[0] != 0x1c || c.dbgr == nil {
		return false
	}
	if len(c.run.loop.Watchdog().Running("")) == 0 && c.run.busy.Load() == 0 {
		return false
	}
	n := c.debugStop("")
	c.Post(func(*tfe.Interp) {
		c.termNote(fmt.Sprintf("%% Ctrl-\\: stopped %d running script call(s).", n))
		c.afterTask()
	})
	return true
}

// cmdDevtoolsDebug serves the debugging verbs of /devtools; ok is false when verb is not one.
func (c *Client) cmdDevtoolsDebug(verb, rest string) (tfe.Value, bool) {
	call := func(method string, params any) (json.RawMessage, bool) {
		res, err := c.dbgr.local.Call(method, params)
		if err != nil {
			c.echoLine("% devtools " + verb + ": " + err.Error())
			return nil, false
		}
		return res, true
	}
	switch verb {
	case "contexts":
		for _, ci := range c.dbgr.srv.Contexts() {
			c.echoLine(fmt.Sprintf("%% %-24s %-9s %-8s %s", ci.ID, ci.Kind, ci.State, strings.Join(ci.Langs, ",")))
		}
		return tfe.Int(1), true
	case "scripts":
		res, ok := call("Debugger.listScripts", map[string]string{"ctx": rest})
		if !ok {
			return tfe.Int(0), true
		}
		var ss []debug.Script
		_ = json.Unmarshal(res, &ss)
		for _, s := range ss {
			c.echoLine(fmt.Sprintf("%% %-40s %s (%d lines)", s.ID, s.Ctx, s.Lines))
		}
		return tfe.Int(1), true
	case "break", "log":
		bp, err := parseBreak(verb == "log", rest)
		if err != nil {
			c.echoLine("% devtools " + verb + ": " + err.Error())
			return tfe.Int(0), true
		}
		res, ok := call("Debugger.setBreakpoint", bp)
		if !ok {
			return tfe.Int(0), true
		}
		var r struct {
			Breakpoint debug.Breakpoint `json:"breakpoint"`
		}
		_ = json.Unmarshal(res, &r)
		c.echoLine("% devtools: " + bpText(r.Breakpoint))
		return tfe.Int(1), true
	case "breaks":
		bps := c.dbgr.srv.Breakpoints()
		if len(bps) == 0 {
			c.echoLine("% devtools: no breakpoints.")
		}
		for _, b := range bps {
			c.echoLine("% " + bpText(b))
		}
		return tfe.Int(1), true
	case "unbreak":
		if rest == "" {
			rest = "*"
		}
		_, ok := call("Debugger.removeBreakpoint", map[string]string{"id": rest})
		return tfe.Bool(ok), true
	case "cont", "continue", "step", "next", "out":
		ctx := rest
		if ctx == "" {
			for _, ci := range c.dbgr.srv.Contexts() {
				if ci.State == debug.StatePaused {
					ctx = ci.ID
					break
				}
			}
		}
		if ctx == "" {
			c.echoLine("% devtools: nothing is paused.")
			return tfe.Int(0), true
		}
		method := map[string]string{"cont": "Debugger.resume", "continue": "Debugger.resume", "step": "Debugger.stepInto",
			"next": "Debugger.stepOver", "out": "Debugger.stepOut"}[verb]
		_, ok := call(method, map[string]string{"ctx": ctx})
		return tfe.Bool(ok), true
	case "pause":
		_, ok := call("Debugger.pause", map[string]string{"ctx": rest})
		return tfe.Bool(ok), true
	case "stop":
		// typed while the loop is free: a paused run, or a script that waits (Ctrl-\ stops a busy one)
		n := 0
		if rest != "" {
			n = c.dbgr.srv.StopScript(rest)
		} else {
			for _, ci := range c.dbgr.srv.Contexts() {
				if ci.State == debug.StatePaused {
					n += c.dbgr.srv.StopScript(ci.ID)
				}
			}
		}
		c.echoLine(fmt.Sprintf("%% devtools: stopped %d script run(s).", n))
		return tfe.Bool(n > 0), true
	case "trace":
		on, kinds, _ := strings.Cut(rest, " ")
		switch strings.ToLower(on) {
		case "on":
			var ks []string
			for _, k := range strings.FieldsFunc(kinds, func(r rune) bool { return r == ',' || r == ' ' }) {
				ks = append(ks, k)
			}
			if _, ok := call("Trace.start", map[string]any{"kinds": ks}); !ok {
				return tfe.Int(0), true
			}
			c.dbgr.echo.Store(true)
			c.echoLine("% devtools: tracing (" + orAll(kinds) + "); /devtools trace off to stop.")
		case "off":
			c.dbgr.echo.Store(false)
			call("Trace.stop", nil)
			c.echoLine("% devtools: trace off.")
		default:
			c.echoLine("% usage: /devtools trace on [tf.macro,tf.command,lua.call,js.call,engine.call] | off")
			return tfe.Int(0), true
		}
		return tfe.Int(1), true
	}
	return tfe.Int(0), false
}

func orAll(s string) string {
	if strings.TrimSpace(s) == "" {
		return "everything"
	}
	return s
}

func bpText(b debug.Breakpoint) string {
	what := ""
	switch {
	case b.Location != nil && b.Location.Row != nil:
		what = b.Location.Script + " statement " + strconv.Itoa(*b.Location.Row+1)
	case b.Location != nil:
		what = b.Location.Script + ":" + strconv.Itoa(b.Location.Line)
	case b.Function != nil:
		what = b.Function.Lang + " function " + b.Function.Name
	case b.TFMacro != nil:
		what = "TF macro " + b.TFMacro.Name
	case b.TFCommand != nil:
		what = "TF command /" + strings.TrimPrefix(b.TFCommand.Name, "/")
	}
	s := b.ID + " " + what
	if b.Ctx != "" {
		s += " in " + b.Ctx
	}
	if b.Condition != "" {
		s += " if " + b.Condition
	}
	if b.LogMessage != "" {
		s += " log \"" + b.LogMessage + "\""
	}
	return s
}

// parseBreak reads "/devtools break" and "/devtools log" arguments:
//
//	<script>:<line> [if <cond>]          lua:pkg/init.lua:12, js:pkg/main.js:30
//	tf:macro/<name>:<n> [if <cond>]      the macro's nth statement (1-based)
//	-m <macro> | -c <command> | -f <lua function>
//	[-x <ctx>] in front of any of them limits it to one context
//
// and for log, the message after the target (and after "if <cond>" when there is one, separated
// by " -- ").
func parseBreak(log bool, s string) (debug.Breakpoint, error) {
	b := debug.Breakpoint{Enabled: true}
	s = strings.TrimSpace(s)
	if rest, ok := strings.CutPrefix(s, "-x "); ok {
		ctx, r, _ := strings.Cut(strings.TrimSpace(rest), " ")
		b.Ctx, s = ctx, strings.TrimSpace(r)
	}
	target, rest, _ := strings.Cut(s, " ")
	rest = strings.TrimSpace(rest)
	switch target {
	case "-m", "-c", "-f":
		name, r, _ := strings.Cut(rest, " ")
		if name == "" {
			return b, fmt.Errorf("%s needs a name", target)
		}
		switch target {
		case "-m":
			b.TFMacro = &debug.Named{Name: name}
		case "-c":
			b.TFCommand = &debug.Named{Name: strings.TrimPrefix(name, "/")}
		case "-f":
			b.Function = &debug.FuncTarget{Lang: "lua", Name: name}
		}
		rest = strings.TrimSpace(r)
	default:
		i := strings.LastIndexByte(target, ':')
		if i <= 0 {
			return b, fmt.Errorf("give <script>:<line> (see /devtools scripts), or -m <macro>, -c <command>, -f <function>")
		}
		n, err := strconv.Atoi(target[i+1:])
		if err != nil || n <= 0 {
			return b, fmt.Errorf("%q is not a line number", target[i+1:])
		}
		b.Location = &debug.Location{Script: target[:i]}
		if strings.HasPrefix(target, "tf:") {
			row := n - 1
			b.Location.Row = &row
		} else {
			b.Location.Line = n
		}
	}
	if c, ok := strings.CutPrefix(rest, "if "); ok {
		cond, msg, _ := strings.Cut(c, " -- ")
		b.Condition, rest = strings.TrimSpace(cond), strings.TrimSpace(msg)
	}
	if log {
		if rest == "" {
			return b, fmt.Errorf("a logpoint needs a message ({expr} in Lua and JS, %%var or %%{expr} in TF)")
		}
		b.LogMessage = rest
	} else if rest != "" {
		return b, fmt.Errorf("unexpected %q (conditions start with if)", rest)
	}
	return b, nil
}
