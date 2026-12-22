// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/devtools"
	"github.com/waypointmu/waypointmu/lang/js"
	"github.com/waypointmu/waypointmu/net/telnet"
)

// Developer Tools (waypointmu docs/design/17-devtools.md): the engine's devtools hub is fed by
// every connection's telnet tap, the event buses and the Lua and JS logs; /devtools shows it as a
// full-screen set of panels drawn on the output area (devtoolsui.go).

// devtoolsHub is the client's hub, made on first use.
func (c *Client) devtoolsHub() *devtools.Hub {
	if c.dt == nil {
		c.dt = devtools.NewHub(devtools.Options{Client: "wpmu " + Version, Now: c.cfg.Now})
	}
	return c.dt
}

// devtoolsTap is the tap the dialer gives a new connection to world.
func (c *Client) devtoolsTap(world string) telnet.Tap {
	t := c.devtoolsHub().Session(world)
	t.Reset()
	return t
}

// devtoolsEvent records one raise on an event bus (cheap when DevTools is closed).
func (c *Client) devtoolsEvent(world, name, source string, args ...any) {
	if c.dt.Active() {
		c.dt.Event(world, name, source, args...)
	}
}

// devtoolsLog records a script message in the Console. It reports whether the message belongs to
// an evaluation DevTools is running, which shows it in its result instead of the game screen.
func (c *Client) devtoolsLog(level, source, owner, text string) bool {
	if c.dtEvaluating {
		return true
	}
	lv := devtools.LevelInfo
	switch level {
	case "error":
		lv = devtools.LevelError
	case "warn":
		lv = devtools.LevelWarn
	}
	msg, stack := text, []devtools.StackFrame(nil)
	if i := strings.Index(text, "\nstack traceback:"); i >= 0 {
		msg, stack = text[:i], devtools.ParseLuaStack(text[i:])
	}
	c.devtoolsHub().Log(devtools.LogEntry{Session: c.luaWorld(), Level: lv, Source: source, Owner: owner, Text: msg, Stack: stack})
	return false
}

// devtoolsConnected marks a new connection in the timeline and hands the tap the option states.
func (c *Client) devtoolsConnected(s *Session) {
	t := c.devtoolsHub().Session(s.World.Name)
	if s.conn != nil {
		t.SetStates(s.conn.OptionStates)
	}
	t.Note("connected to " + s.World.Host + " " + s.World.Port + viaAddr(s.World.Host, s.addr))
	c.devtoolsEvent(s.World.Name, "session.connected", "engine", s.World.Name, s.addr)
}

// devtoolsEval evaluates code in lang for world as the user and records the result; done (may be
// nil) gets it. JS may answer later (the world's console realm loads on first use).
func (c *Client) devtoolsEval(lang, world, code string, done func(devtools.Result)) {
	c.devtoolsEvalOpt(lang, world, code, true, done)
}

// devtoolsEvalOpt is devtoolsEval; record false leaves the Console entry to the caller (a remote
// evaluation through the hub records its own).
func (c *Client) devtoolsEvalOpt(lang, world, code string, record bool, done func(devtools.Result)) {
	start := time.Now()
	finish := func(r devtools.Result) {
		r.Lang, r.Session, r.Code = lang, world, code
		if r.Micros == 0 {
			r.Micros = time.Since(start).Microseconds()
		}
		if record {
			c.devtoolsHub().Record(r)
		}
		if done != nil {
			done(r)
		}
	}
	fail := func(msg string) { finish(devtools.Result{Error: &devtools.ScriptError{Message: msg}}) }
	switch lang {
	case "lua":
		rt := c.luaRuntime(world)
		if rt == nil {
			fail("Lua is off for this world (/scripts on)")
			return
		}
		c.dtEvaluating = true
		r := rt.Inspect(world, code)
		c.dtEvaluating = false
		finish(r)
	case "js":
		if !js.Available {
			fail("this wpmu was built without JavaScript")
			return
		}
		if c.scriptsDisabled(world) {
			fail("scripts are off for this world (/scripts on)")
			return
		}
		if err := c.jsConsole(world, func(r *js.Realm) {
			c.dtEvaluating = true
			res := r.Inspect(code)
			c.dtEvaluating = false
			finish(res)
			c.afterTask()
		}); err != nil {
			fail(err.Error())
		}
	case "tf":
		var v gtfparser.Value
		var err error
		run := func() {
			if expr, ok := strings.CutPrefix(strings.TrimSpace(code), "="); ok {
				v, err = c.in.EvalExpr(expr)
			} else {
				v = c.in.Exec(code)
			}
		}
		if s := c.sess(world); s != nil {
			c.withWorld(s, run)
		} else {
			run()
		}
		if err != nil {
			fail(err.Error())
			return
		}
		finish(devtools.Result{Values: []devtools.Value{{Type: "tf", Text: v.String()}}})
	default:
		fail("unknown language " + lang + " (tf, lua or js)")
	}
}

// devtoolsLangs are the languages this wpmu evaluates.
func devtoolsLangs() []string {
	if js.Available {
		return []string{"tf", "lua", "js"}
	}
	return []string{"tf", "lua"}
}

// /devtools [panel] | eval <lang> <code> | record on|off | export [file] | close
func (c *Client) cmdDevtools(_ *gtfparser.Interp, args string) gtfparser.Value {
	args = strings.TrimSpace(args)
	focus := false
	if a, ok := strings.CutPrefix(args, "-f"); ok && (a == "" || a[0] == ' ') {
		focus, args = true, strings.TrimSpace(a) // open and focus in one step
	}
	verb, rest, _ := strings.Cut(args, " ")
	rest = strings.TrimSpace(rest)
	if v, ok := c.cmdDevtoolsDebug(strings.ToLower(verb), rest); ok { // debugger.go
		return v
	}
	switch strings.ToLower(verb) {
	case "eval":
		lang, code, _ := strings.Cut(rest, " ")
		lang = strings.ToLower(lang)
		if strings.TrimSpace(code) == "" {
			c.echoLine("% usage: /devtools eval tf|lua|js <code>")
			return gtfparser.Int(0)
		}
		ok := true
		c.devtoolsEval(lang, c.luaWorld(), code, func(r devtools.Result) {
			for _, ln := range resultLines(r) {
				c.echoLine(ln)
			}
			ok = r.Error == nil
		})
		return gtfparser.Bool(ok)
	case "record":
		switch strings.ToLower(rest) {
		case "on":
			c.devtoolsHub().SetRecording(true)
			c.echoLine("% devtools: recording, also while the tools are closed.")
		case "off":
			c.devtoolsHub().SetRecording(false)
			c.echoLine("% devtools: recording only while the tools are open.")
		case "":
			c.echoLine(fmt.Sprintf("%% devtools: record is %s.", onOff(c.devtoolsHub().Recording())))
		default:
			c.echoLine("% usage: /devtools record on|off")
			return gtfparser.Int(0)
		}
		return gtfparser.Int(1)
	case "export":
		path, err := c.devtoolsExport(rest, "")
		if err != nil {
			c.echoLine("% devtools: export: " + err.Error())
			return gtfparser.Int(0)
		}
		c.echoLine("% devtools: saved " + path)
		return gtfparser.Int(1)
	case "close", "off":
		c.devtoolsClose()
		return gtfparser.Int(1)
	case "", "console", "net", "network", "events", "elements", "sources", "storage", "perf", "performance":
		if c.readerAlt("devtools") {
			return gtfparser.Int(1)
		}
		if c.cfg.Headless || !c.ui.Visual {
			c.termNote("% devtools: needs the visual screen (/visual on); /devtools eval and /devtools export work anywhere.")
			return gtfparser.Int(0)
		}
		c.devtoolsOpen(panelByName(strings.ToLower(verb)), focus)
		return gtfparser.Int(1)
	}
	c.echoLine("% usage: /devtools [-f] [console|net|events|elements|sources|storage|perf|close], /devtools eval <lang> <code>, /devtools record on|off, /devtools export [file]; debugging: /devtools contexts, scripts [ctx], break <script>:<line> [if <cond>], break -m <macro> | -c <command> | -f <function>, log <target> <message>, breaks, unbreak [id], cont|step|next|out [ctx], pause <ctx>, stop [ctx], trace on [kinds] | off; Ctrl-\\ stops a busy script")
	return gtfparser.Int(0)
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// devtoolsExport writes a capture of session ("" = every session) to path, or to the captures
// folder of the data folder when path is "".
func (c *Client) devtoolsExport(path, session string) (string, error) {
	h := c.devtoolsHub()
	if len(h.Frames(session)) == 0 {
		return "", fmt.Errorf("nothing recorded yet (open /devtools net, or /devtools record on, then connect)")
	}
	if path == "" {
		dir := filepath.Join(dataDirFor(c.cfg.HomeDir), "captures")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
		path = filepath.Join(dir, devtools.CaptureName(session, c.cfg.Now()))
	} else if strings.HasPrefix(path, "~/") {
		path = filepath.Join(c.cfg.HomeDir, path[2:])
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	if err := h.Export(f, session); err != nil {
		f.Close()
		return "", err
	}
	return path, f.Close()
}

// resultLines is an evaluation's result as text lines, trees opened two levels.
func resultLines(r devtools.Result) []string {
	var out []string
	if r.Error != nil {
		out = append(out, "% "+r.Lang+" error: "+r.Error.Message)
		for _, f := range r.Error.Stack {
			out = append(out, "%   at "+stackText(f))
		}
		return out
	}
	if len(r.Values) == 0 {
		return []string{"(no value)"}
	}
	for i, v := range r.Values {
		open := map[string]bool{}
		markOpen(v, fmt.Sprint(i), 2, open)
		for _, row := range devtools.Flatten(v, "", fmt.Sprint(i), open) {
			out = append(out, strings.Repeat("  ", row.Depth)+rowText(row))
		}
	}
	return out
}

func markOpen(v devtools.Value, path string, levels int, open map[string]bool) {
	if levels <= 0 || len(v.Children) == 0 {
		return
	}
	open[path] = true
	for _, ch := range v.Children {
		markOpen(ch.Value, path+"/"+ch.Key, levels-1, open)
	}
}

func rowText(row devtools.TreeLine) string {
	t := row.Value.Text
	if !row.Leaf && !row.Open {
		t += "  " + devtools.Preview(row.Value)
	}
	if row.Key == "" {
		return t
	}
	return row.Key + " = " + t
}

func stackText(f devtools.StackFrame) string {
	s := f.File
	if f.Line > 0 {
		s += fmt.Sprintf(":%d", f.Line)
	}
	if f.Func != "" {
		s = f.Func + " (" + s + ")"
	}
	return s
}

// dtFeed collects messages from the hub (any goroutine) and wakes the client loop once per batch.
type dtFeed struct {
	mu      sync.Mutex
	pending []devtools.Msg
	posted  bool
}
