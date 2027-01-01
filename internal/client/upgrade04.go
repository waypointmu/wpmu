// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// upgrade04.go is /restart from a wpmu 0.4.x (docs/RESTART.md, "Coming from wpmu 0.4"). The 0.4
// engine's state cannot be loaded, so the connections, screens and attached clients are restored
// as at any restart, the libraries, wpmu's scripts and the startup files are loaded fresh, and
// what was the player's own in the old state (upgrade04_state.go) is defined again on top.
//
// The rehearsal does all of this except running the player's files, so that anything that would
// stop it leaves the old process running. It runs no command, writes no file and starts no timer.

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	gtfengine "github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/waypointmu/tfe"
)

type upgrade04 struct {
	old     *oldState
	probe   bool
	booting bool     // the startup files are running: nothing they do may touch a connection
	notes   []string // what the start-up said, shown with the report

	macros, vars, worlds int
	failed               []string // what could not be defined again
	dropped              []string // what is not carried, and why
	unknown              string   // why the old macros and variables were not loaded ("": they were)
	file                 string   // upgrade-047.tf
	withheld             int      // lines kept out of it because they hold a password
}

// upgradeBooting says that an upgrade is running the startup files: a connection they ask for is
// not made (the old ones are carried over), and they cannot restart or open the relay.
func (c *Client) upgradeBooting() bool { return c.upg != nil && c.upg.booting }

// upgradeNote keeps a line of the start-up for the report; the screen it went to is replaced.
func (u *upgrade04) note(line string) {
	if u.booting && strings.HasPrefix(line, "% ") && !strings.HasPrefix(line, "% Loading commands") &&
		!strings.HasPrefix(line, "% c/") && !strings.Contains(line, "Redefined ") && len(u.notes) < 12 && !slices.Contains(u.notes, line) {
		u.notes = append(u.notes, line)
	}
}

// upgradeFrom04 builds the interpreter of a restart from 0.4, before the screens and sessions are
// restored. An error leaves the old process running (in the rehearsal).
func (c *Client) upgradeFrom04(r *Restoration, old *oldState) (err error) {
	u := &upgrade04{old: old, probe: r.Probe}
	c.upg = u
	defer func() {
		if p := recover(); p != nil {
			if u.probe {
				err = fmt.Errorf("upgrading from wpmu 0.4: %v", p)
				return
			}
			// after the exec there is no way back: keep the connections whatever happened
			u.failed = append(u.failed, fmt.Sprintf("the upgrade stopped early (%v)", p))
		}
		u.booting = false
		c.in.Quit = false // a /quit in a startup file must not end the carried connections
	}()

	// the worlds first: the startup files may name them, and the sessions need them
	c.upgradeWorlds()

	saved := c.cfg
	c.cfg.Quiet = true // no banner
	if u.probe {
		c.cfg.NoRC, c.cfg.RCFile, c.cfg.NoSystemRC, c.cfg.Interactive = true, "", true, false
	}
	u.booting = true
	err = c.loadLibrary()
	c.cfg = saved
	if err != nil {
		return fmt.Errorf("loading the libraries: %w", err)
	}
	// without its library the new program is no place to move a session to (seen by the rehearsal,
	// which is what can still refuse)
	if u.probe && c.cfg.LibDir == "" && (c.libDir == "" || !fileExists(filepath.Join(c.libDir, "stdlib.tf"))) {
		return errors.New("the standard library (cairn-gtf) did not load; run `wpmu --fetch-libs`, then /restart again")
	}
	// still booting: setting "squatter" again must not open a relay before the carried one is here
	c.upgradeApply(r.bundle.File.Writer)
	return nil
}

func (c *Client) upgradeWorlds() {
	u := c.upg
	u.worlds = 0
	for _, w := range u.old.Worlds {
		opts := map[string]string{}
		for k, v := range w.Opts {
			opts[k] = string(v)
		}
		info := tfe.WorldInfo{Name: string(w.Name), Type: string(w.Type), Host: string(w.Host), Port: string(w.Port),
			Character: string(w.Character), Password: string(w.Password), MFile: string(w.MFile), SrcHost: string(w.SrcHost),
			Charset: string(w.Charset), NoProxy: w.NoProxy, SSL: w.SSL, Echo: w.Echo, Temp: w.Temp, ID: w.ID,
			Link: string(w.Link), Opts: opts}
		if _, err := c.in.PutWorld(info); err != nil {
			u.failed = append(u.failed, "world "+string(w.Name))
			continue
		}
		u.worlds++
	}
}

// variables that describe the old program, this machine or the moment: never carried
var oldOwnVar = regexp.MustCompile(`^(HOME|TERM|LANG|LC_\w+|MAIL|SHELL|TFLIBDIR|TFLIBRARY|GTFLIBDIR|WPMULIBDIR|TFHELP|_loaded_libs|fg_world|world_\w+|wpmu_\w+|wpstate_\w+|TFVERSION|version|app_\w+|prev_worlds|squatter_(state|addr|error|fingerprint|peers))$`)

// the library's own temporary macros of a connection under way (world type detection): the
// connections are carried over, so they have nothing left to do
func oldTransient(m *oldMacro) bool {
	return strings.HasPrefix(string(m.Name), "~detect_worldtype_") ||
		(m.Name == "WORLDFILE" && m.Invisible) || // this program defines its own
		(m.Name == "" && m.Invisible && m.Shots == 1 && oldPurge.MatchString(string(m.Body)))
}

var oldPurge = regexp.MustCompile(`^/purge -i #\d+(%; /purge -i #\d+)*$`)

var (
	secretName    = regexp.MustCompile(`(?i)(pass|pwd|secret|token|api_?key|cred)`)
	oldSecretLine = regexp.MustCompile(`(?i)(pass(word|wd)?|\bpwd|secret|token|api_?key)|(^|[;=]\s*|/send\s+(-\S+\s+)*)(connect|co|login)\s+\S+\s+\S+`)
)

// upgradeApply defines the player's own worlds, variables, macros, histories, logs and timers
// over the freshly loaded libraries.
func (c *Client) upgradeApply(writer string) {
	u, st := c.upg, c.upg.old
	stock := loadStock04()
	u.unknown = stock.unknownLibs(writer, st)
	rep := st.paths()

	// what the start-up files may have changed of the worlds: the running state is the truth
	c.upgradeWorlds()

	type oldVar struct{ name, value string }
	var vars []oldVar
	wrap := ""
	if w := st.variable("wrapsize"); w != "" {
		wrap = w
	}
	for _, v := range st.Vars {
		name, val := string(v.N), v.V.String()
		if oldOwnVar.MatchString(name) || stock.vars[fingerprint(name+"="+rep.Replace(val))] {
			continue
		}
		if name == "wrapsize" && wrap == strconv.Itoa(c.ui.W-1) {
			continue // the client's own, following the terminal
		}
		vars = append(vars, oldVar{name, val})
	}
	var macros []*oldMacro
	packaged := map[string]bool{}
	for i := range st.Macros {
		m := &st.Macros[i]
		switch {
		case m.Native, oldTransient(m):
		case m.origin != "":
			packaged[m.origin] = true
		case !stock.macros[fingerprint(rep.Replace(m.def()))]:
			macros = append(macros, m)
		}
	}
	for _, p := range slices.Sorted(maps.Keys(packaged)) {
		u.dropped = append(u.dropped, "the macros of package "+strings.TrimPrefix(p, "pkg:")+" (it starts again and defines them itself)")
	}

	warn := c.in.Warn
	var warned bool
	c.in.Warn = func(string) { warned = true } // a warning may quote a value: never shown
	defer func() { c.in.Warn = warn }()
	for _, v := range vars {
		if u.unknown != "" && !strings.HasPrefix(v.name, "squatter") {
			continue
		}
		warned = false
		c.in.SetVar(v.name, v.value)
		if warned {
			u.failed = append(u.failed, "variable "+v.name)
		} else {
			u.vars++
		}
	}
	if u.unknown == "" {
		for _, m := range macros {
			if !c.upgradeMacro(m) {
				name := string(m.Name)
				if name == "" {
					name = fmt.Sprintf("without a name (number %d)", m.ID)
				}
				u.failed = append(u.failed, "macro "+name)
				continue
			}
			u.macros++
		}
	}
	c.in.Warn = warn

	c.startPeerLevel() // squatter_restrict as carried

	if !u.probe {
		c.upgradeHistories()
		c.upgradeProcs()
		u.file = c.upgradeFile(writer, macros, func(yield func(string, string) bool) {
			for _, v := range vars {
				if !yield(v.name, v.value) {
					return
				}
			}
		})
	}
	// last: a restriction forbids some of what is above
	if n := st.Restriction; n > 0 && n <= 3 {
		c.in.Exec("/restrict " + []string{"SHELL", "FILE", "WORLD"}[n-1])
	}
}

// upgradeMacro defines m again, unless the startup files have just made the same one.
func (c *Client) upgradeMacro(m *oldMacro) bool {
	name, body := string(m.Name), strings.TrimSpace(string(m.Body))
	trig := ""
	if m.Trig != nil {
		trig = string(m.Trig.S)
	}
	same := func(x *tfe.Macro) bool {
		return x.Name == name && strings.TrimSpace(x.Body) == body && x.Trigger == trig && x.Bind == string(m.Bind) &&
			(x.Hook != "") == m.IsHook && (x.World == string(m.World))
	}
	if name != "" {
		if x := c.in.FindMacro(name); x != nil {
			if same(x) {
				return true
			}
			c.in.UndefID(x.ID) // replaced without a "Redefined" for each
		}
		c.in.Exec(m.def())
		x := c.in.FindMacro(name)
		return x != nil
	}
	ms := c.in.Macros()
	if slices.ContainsFunc(ms, same) {
		return true
	}
	last := 0
	for _, x := range ms {
		last = max(last, x.ID)
	}
	c.in.Exec(m.def())
	return slices.ContainsFunc(c.in.Macros(), func(x *tfe.Macro) bool { return x.ID > last })
}

// upgradeHistories carries the input, local, global and world histories (/recall, the up arrow)
// and reopens the /log files. A line typed with echo off was never saved.
func (c *Client) upgradeHistories() {
	st, e := c.upg.old, c.in.Engine()
	put := func(id gtfengine.HistoryID, h *oldHistory, logFlag string) {
		if h == nil {
			return
		}
		lines := make([]gtfengine.HistoryLine, 0, len(h.Lines))
		for i, l := range h.Lines {
			t, _ := time.Parse(time.RFC3339Nano, l.Time)
			lines = append(lines, gtfengine.HistoryLine{Num: i + 1, Text: string(l.T), Time: t, Attrs: string(l.A)})
		}
		if len(lines) > 0 {
			e.RestoreHistory(id, lines)
		}
		if h.Log != "" {
			c.in.Exec("/log " + logFlag + " " + string(h.Log))
		}
	}
	put(gtfengine.HistoryID{Kind: gtfengine.HistoryInput}, st.Input, "-i")
	put(gtfengine.HistoryID{Kind: gtfengine.HistoryLocal}, st.Local, "-l")
	put(gtfengine.HistoryID{Kind: gtfengine.HistoryGlobal}, st.Global, "-g")
	for _, w := range st.Worlds {
		put(gtfengine.HistoryID{Kind: gtfengine.HistoryWorld, World: string(w.Name)}, w.Hist, "-w"+string(w.Name))
	}
}

// upgradeProcs starts the /repeat timers again. A /quote under way cannot be carried.
func (c *Client) upgradeProcs() {
	u := c.upg
	var running []string // what the startup files have already started
	saved := c.capture
	c.capture = &running
	c.in.Exec("/ps")
	c.capture = saved
	for _, p := range u.old.Procs {
		cmd := string(p.Cmd)
		switch {
		case p.origin != "": // its package starts it again
		case p.Count == 1 && strings.HasPrefix(cmd, "/purge ") || strings.HasPrefix(cmd, "/wpmu_"): // the old libraries' own
		case p.Kind != "r":
			u.dropped = append(u.dropped, "a /quote that was still running")
		case slices.ContainsFunc(running, func(l string) bool { return strings.HasSuffix(l, " "+cmd) }):
		case u.unknown != "":
			u.dropped = append(u.dropped, "a /repeat timer")
		default:
			line := "/repeat"
			if p.World != "" {
				line += " -w" + string(p.World)
			}
			if p.OnPrompt {
				line += " -P"
			}
			count := "i"
			if p.Count >= 0 {
				count = strconv.Itoa(p.Count)
			}
			c.in.Exec(fmt.Sprintf("%s -%s %s %s", line, strconv.FormatFloat(time.Duration(p.Delay).Seconds(), 'f', -1, 64), count, cmd))
		}
	}
}

// upgradeFile writes what was the player's own as commands, for them to keep: passwords and
// lines that may hold one are left out. It returns the file's path ("" when it could not).
func (c *Client) upgradeFile(writer string, macros []*oldMacro, vars func(func(string, string) bool)) string {
	u := c.upg
	var passwords []string
	for _, w := range u.old.Worlds {
		if len(w.Password) >= 3 {
			passwords = append(passwords, string(w.Password))
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "; What was your own in the %s that /restart replaced, as commands.\n", writer)
	b.WriteString("; Nothing loads this file: copy what you want to keep into your startup file.\n")
	b.WriteString("; Lines that may hold a password are left out.\n")
	put := func(what, line string) {
		switch {
		case strings.ContainsAny(line, "\r\n"):
			fmt.Fprintf(&b, "; left out (more than one line): %s\n", what)
		case oldSecretLine.MatchString(line) || slices.ContainsFunc(passwords, func(p string) bool { return strings.Contains(line, p) }):
			u.withheld++
			fmt.Fprintf(&b, "; left out (may hold a password): %s\n", what)
		default:
			b.WriteString(line + "\n")
		}
	}
	b.WriteString("\n; macros, triggers, hooks and key bindings\n")
	for _, m := range macros {
		what := "a macro without a name"
		if m.Name != "" && !slices.ContainsFunc(passwords, func(p string) bool { return strings.Contains(string(m.Name), p) }) {
			what = "macro " + string(m.Name)
		}
		put(what, m.def())
	}
	b.WriteString("\n; variables\n")
	vars(func(name, value string) bool {
		if secretName.MatchString(name) {
			u.withheld++
			fmt.Fprintf(&b, "; left out (may hold a password): variable %s\n", name)
		} else {
			put("variable "+name, "/set "+name+"="+value)
		}
		return true
	})
	if len(u.failed) > 0 {
		b.WriteString("\n; could not be defined again: " + strings.Join(u.failed, ", ") + "\n")
	}
	dir := dataDir(c.cfg.HomeDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}
	// never over another instance's file
	for n := 1; n < 100; n++ {
		name := "upgrade-047.tf"
		if n > 1 {
			name = fmt.Sprintf("upgrade-047-%d.tf", n)
		}
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return ""
		}
		_, err = f.WriteString(b.String())
		if f.Close() != nil || err != nil {
			return ""
		}
		return filepath.Join(dir, name)
	}
	return ""
}

// upgradeReport says on the screen what an upgrade did.
func (c *Client) upgradeReport() {
	u := c.upg
	if u == nil || u.probe {
		return
	}
	say := func(format string, args ...any) { c.echoLine(fmt.Sprintf("%% "+format, args...)) }
	say("/restart: upgraded from wpmu 0.4; the libraries, wpmu's scripts and your startup files were loaded fresh.")
	if u.unknown == "" {
		say("Carried over as yours: macros %d, variables %d, worlds %d.", u.macros, u.vars, u.worlds)
	} else {
		say("Your own macros and variables were NOT loaded: %s.", u.unknown)
	}
	for _, d := range u.dropped {
		say("Not carried: %s.", d)
	}
	if len(u.failed) > 0 {
		say("Could not be defined again: %s.", strings.Join(u.failed, ", "))
	}
	for _, n := range u.notes {
		c.echoLine(n)
	}
	switch {
	case u.file == "":
		say("The copy of your definitions could not be written: /save them before you quit.")
	case u.withheld > 0:
		say("Your definitions are also in %s (left out as they may hold a password: %d).", u.file, u.withheld)
	default:
		say("Your definitions are also in %s", u.file)
	}
	say("Put what you want to keep in your startup file; /saveworld keeps worlds you typed.")
	c.upg = nil
}
