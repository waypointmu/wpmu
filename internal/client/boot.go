// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// boot.go: TF is the boot layer (waypointmu ruling R6a; docs/design/08, "Startup: TF is the boot
// layer"). wpmu finds and loads cairn-tf's entry point, stdlib.wpmu-tui.tf, which runs the start-up
// through waypointmu/lang/tf/boot's commands; the steps below are wpmu's part of it. Without
// cairn-tf (or with --no-stdlib) the same steps run in the fixed order, exactly as before.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/lang/tf/boot"
	"github.com/waypointmu/waypointmu/ledger"
	"github.com/waypointmu/waypointmu/perm"
	"github.com/waypointmu/waypointmu/pkg"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/wpmu/internal/update"
)

// cairnProbe is the file that marks a folder as cairn-tf.
const cairnProbe = boot.Common

// findCairn finds cairn-tf: $WPMU_SCRIPTLIBS (<dir>/cairn-tf or a waypointmu-libs checkout's
// <dir>/cairn-tf/files), the library an installer put next to the binary, a bundled copy, then
// ~/.wpmu/lib.
func findCairn(home string) (string, bool) {
	var dirs []string
	if d := override(home, "WPMU_SCRIPTLIBS"); d != "" {
		dirs = append(dirs, filepath.Join(d, boot.LibID), filepath.Join(d, boot.LibID, "files"))
	}
	dirs = append(dirs, besideDirs(home, boot.LibID)...)
	for _, d := range dirs {
		if fileExists(filepath.Join(d, cairnProbe)) {
			return d, true
		}
	}
	if f, ok := newLibs(home).Find(needFor(boot.LibID)); ok && fileExists(filepath.Join(f.Dir, cairnProbe)) {
		return f.Dir, true
	}
	return "", false
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// bootHost is wpmu's side of the boot (boot.Host).
type bootHost struct{ c *Client }

func (h bootHost) Echo(l string) { h.c.echoLine(l) }

func (h bootHost) Ask(q boot.Question, answer func(bool)) { h.c.askKey(q, answer) }

func (h bootHost) Background(work func(ctx context.Context), done func()) {
	asyncNet(h.c.run, func(ctx context.Context) (struct{}, error) {
		work(ctx)
		return struct{}{}, nil
	}, func(struct{}, error) {
		done()
		h.c.afterTask()
	})
}

func (h bootHost) Locate(id string) (string, string, bool) {
	c := h.c
	var dir string
	var ok bool
	switch id {
	case "tf-lib":
		dir = findTFLib(c.cfg)
		ok = dir != ""
	case boot.LibID:
		dir, ok = findCairn(c.cfg.HomeDir)
	case mudletLuaID:
		dir, ok = c.mudletLuaDir() // /set mudlet_lua_dir counts
	case helpLibID:
		dir, ok = findHelp(c.cfg.HomeDir)
	default:
		dir, ok = findScriptLib(c.cfg.HomeDir, id)
	}
	if !ok {
		return "", "", false
	}
	ver := ""
	if lf, err := newLibs(c.cfg.HomeDir).Lock(); err == nil {
		if e, found := lf.Libs[id]; found && sameDir(e.Dir, dir) {
			ver = e.Version
		}
	}
	return dir, ver, true
}

func (h bootHost) Installed(f pkg.Found, during bool) {
	c := h.c
	switch f.ID {
	case "tf-lib":
		if c.libDir == "" {
			c.setupLibDir()
			c.setLibVars()
			if !during {
				c.echoLine("% tf-lib is installed; it loads at the next start (or now: /load " + filepath.ToSlash(filepath.Join(c.libDir, "stdlib.tf")) + ").")
			}
		}
	case boot.LibID:
		if !during {
			c.echoLine("% cairn-tf is installed; it runs from the next start.")
		}
	case helpLibID:
		c.help = &helpData{} // /help reads the new one
	}
}

func (h bootHost) Step(name string) { h.c.bootStep(name) }

// UsedNow: /help reads an updated help library at once (Installed); the others load at start.
func (h bootHost) UsedNow(id string) bool { return id == helpLibID }

// newBootSource is the boot's library source for a home folder: the WaypointMU registry
// (tests replace it, so that no test reaches the network).
var newBootSource = func(home string) boot.Source { return newLibs(home) }

// newBoot makes the boot (its commands exist in every start, /restart included).
func (c *Client) newBoot() {
	home := c.cfg.HomeDir
	c.boot = boot.New(c.in, boot.Config{
		Front:       "tui",
		Needs:       libNeeds, // the boot offers only the start needs; the rest on demand (boot.Offer)
		Source:      newBootSource(home),
		Ledger:      ledger.Open(wpmuHome(home)),
		Interactive: c.cfg.Interactive && !c.cfg.Headless,
		Mode:        c.cfg.Mode,
		Host:        bootHost{c},
		Legacy: boot.Legacy{
			Declined:        declinedFile(home),
			UpgradeDeclined: upgradeDeclinedFile(home),
			UpdateState:     update.StatePath(dataDir(home)),
		},
		Now:  c.cfg.Now,
		Diag: c.cfg.DiagLog,
		CairnSearch: func(dir string) []string {
			l := newLibs(home)
			if f, ok := l.Find(needFor(boot.LibID)); ok && f.Dir == dir {
				return l.SearchDirs(boot.LibID, f)
			}
			return []string{dir}
		},
	})
}

// startBoot runs start-up through the boot: cairn-tf's entry point, or the fixed order.
func (c *Client) startBoot() {
	for _, n := range pkg.OverrideNotes(wpmuHome(c.cfg.HomeDir)) {
		c.echoLine(n)
	}
	c.shadowNotes()
	cairn, _ := findCairn(c.cfg.HomeDir)
	c.boot.Start(cairn)
}

// bootStep is wpmu's part of each boot step.
func (c *Client) bootStep(name string) {
	mode := c.boot.Mode()
	switch name {
	case boot.StepTFLib: // the fixed order: tf-lib's stdlib.tf, as wpmu always loaded it
		if c.libDir == "" {
			c.echoLine(libsMissingNote)
			return
		}
		std := filepath.Join(c.libDir, "stdlib.tf")
		if _, err := os.Stat(std); err == nil {
			c.echoLine("% Loading commands from " + std + ".")
			if err := c.in.LoadFile(std); err != nil {
				c.echoLine("% " + err.Error())
			}
		}
	case boot.StepWorlds:
		if mode.Safe { // no libraries: define WORLDFILE and load the saved worlds directly
			c.setWorldFile()
			if p := worldFilePath(c); p != "" && fileExists(p) {
				if err := c.in.LoadFile(p); err != nil {
					c.echoLine("% " + err.Error())
				}
			}
			return
		}
		c.loadGtfLib() // wpmu's own scripts (identity, layout, squatcap, startup.tf)
		c.setWorldFile()
		if c.boot.Cairn() { // the saved worlds before the startup files (step 5)
			c.runStartupMacro()
			c.worldsLoaded = true
		}
	case boot.StepStartup:
		if c.boot.Cairn() && c.libDir == "" {
			c.echoLine(libsMissingNote)
		}
		c.ownStartup = true
		c.readerMacros()
		c.loadSystemRC()
		switch {
		case mode.NoRC:
		case c.cfg.RCFile != "":
			if err := c.in.LoadFile(c.cfg.RCFile); err != nil {
				c.echoLine("% " + c.cfg.RCFile + ": " + err.Error())
			}
			c.loadWorldsets()
			if !c.worldsLoaded {
				c.runStartupMacro()
			}
		case !c.cfg.NoRC:
			c.loadRC()
			c.loadWorldsets()
			if !c.worldsLoaded {
				c.runStartupMacro()
			}
		}
		c.ownStartup = false
		c.readerStarted()
		c.startupArt(c.artAt)
	case boot.StepActivate:
		// Lua starts per world (docs/design/08); client-wide packages start here
		c.armChoices() // what runs from here on is not the player's own start-up
		c.startClientWide()
	case boot.StepRestore:
		c.restoreReady = true
		if c.startCalled { // a late restore (after a start-up question): run it now
			c.Post(func(*gtfparser.Interp) { c.runRestore(); c.afterTask() })
		}
	case boot.StepDone:
	}
}

// runStartCommands runs the -c commands, which are the player's own.
func (c *Client) runStartCommands(in *gtfparser.Interp) {
	c.ownStartup = true
	defer func() { c.ownStartup = false }()
	for _, cmd := range c.cfg.Commands {
		c.choices.Typed(cmd)
		in.Exec(cmd)
	}
}

// runRestore runs the restore step's work once: the -c commands and the world named on the
// command line (unless -n). It waits for Start, as these always ran after the screen started.
func (c *Client) runRestore() {
	if c.restoreRan {
		return
	}
	c.restoreRan = true
	c.runStartCommands(c.in)
	if w := c.cfg.World; w != "" && !c.cfg.NoAuto {
		c.in.Exec("/connect " + w)
	}
}

// worldFilePath is the file WORLDFILE names (worlds.tf in the data folder, or ~/tiny.world).
func worldFilePath(c *Client) string {
	if v := c.in.Exec("/test worldfile()"); v.String() != "" {
		return v.String()
	}
	return filepath.Join(wpmuHome(c.cfg.HomeDir), "worlds.tf")
}

// ---- one-key questions (/wpask, /lib offer) ----

type keyAsk struct {
	q       boot.Question
	answer  func(bool)
	choices []keyChoice // more than yes and no (askChoice); answer is then unused
	def     byte        // the choice Enter picks
	idle    bool        // keys answer only while the input line is empty: never from mid-typing
	id      int
	world   string // the world it is about ("": none); only the foreground world's is answered
	pkg     bool   // a y/n package question: /package yes|no answers it too
	wait    string // what waits for the answer, for the bar (askbar.go)
	// what the dialog shows (consentdlg.go): a permission question, or a consent
	perm *perm.Question
	con  *mpkg.Consent
}

// keyChoice is one answer of a question with choices: the key that picks it and what it does.
type keyChoice struct {
	key   byte
	label string
	pick  func()
}

// askChoice asks a question answered by one of choices' keys; Enter picks def, Esc the choice of
// key 'n' (or def when there is none). Questions queue with askKey's.
func (c *Client) askChoice(q boot.Question, choices []keyChoice, def byte) {
	c.enqueueAsk(keyAsk{q: q, choices: choices, def: def})
}

// askKey asks in the output and takes the answer from the next key: y, n, Enter for the default,
// Esc for no. Questions queue.
func (c *Client) askKey(q boot.Question, answer func(bool)) {
	c.enqueueAsk(keyAsk{q: q, answer: answer})
}

// enqueueAsk queues a question and prints it when no other of its world is waiting.
func (c *Client) enqueueAsk(a keyAsk) {
	c.askSeq++
	a.id = c.askSeq
	first := !slices.ContainsFunc(c.asks, func(x keyAsk) bool { return x.world == a.world })
	c.asks = append(c.asks, a)
	if first {
		c.showAsk(a)
		if s := c.askSession(a.world); a.world != "" && s != nil && s != c.fg() {
			c.echoLine("% " + s.World.Name + " has a question waiting for you: /fg " + s.World.Name)
		}
	}
	c.scheduleRender()
}

func (c *Client) showAsk(a keyAsk) {
	q, scr := a.q, c.askScreen(a)
	say := func(text string) { c.echoTo(scr, "", text) }
	if a.dialogable() && c.dialogCapable() { // the dialog asks: the output keeps one line of record
		say("% " + q.Title + ".")
		c.scheduleRender()
		return
	}
	if q.Title != "" {
		say("% " + q.Title + ":")
	}
	for _, d := range q.Details {
		say("%   " + d)
	}
	keys := "[y/N]"
	if q.Default {
		keys = "[Y/n]"
	}
	if ch := a.choices; ch != nil {
		var l []string
		for _, k := range ch {
			l = append(l, fmt.Sprintf("%c %s", k.key, k.label))
		}
		keys = "[" + strings.Join(l, ", ") + "; Enter: " + string(a.def) + "]"
	}
	say(fmt.Sprintf("%% %s %s (one key)", q.Text, keys))
	c.scheduleRender()
}

// answerKey takes the answer to the first waiting question from s; rest is what the input line
// gets. A key that does not answer goes on to the input line and the question stays.
func (c *Client) answerKey(s string) (rest string) {
	i := c.frontAsk()
	if i < 0 || s == "" {
		return s
	}
	if c.asks[i].dialogable() && c.dialogCapable() {
		return s // answered in its dialog only: no key typed at the input line grants anything
	}
	if c.asks[i].choices != nil {
		return c.answerChoice(i, s)
	}
	var yes bool
	switch s[0] {
	case 'y', 'Y':
		yes = true
	case 'n', 'N':
		yes = false
	case '\r', '\n':
		yes = c.asks[i].q.Default
	case 0x1b:
		if len(s) > 1 { // an escape sequence (an arrow key): not an answer
			return s
		}
		yes = false
	default:
		return s
	}
	a := c.asks[i]
	c.takeAsk(i)
	if yes {
		c.echoLine("% Yes.")
	} else {
		c.echoLine("% No.")
	}
	a.answer(yes)
	return s[1:]
}

// answerChoice answers a question with choices from the key at the start of s.
func (c *Client) answerChoice(i int, s string) (rest string) {
	a := c.asks[i]
	if a.idle && c.in.Input().Text() != "" {
		return s
	}
	k := s[0]
	switch {
	case k == '\r' || k == '\n':
		k = a.def
	case k == 0x1b:
		if len(s) > 1 {
			return s // an escape sequence (an arrow key): not an answer
		}
		k = 'n'
	case k >= 'A' && k <= 'Z':
		k += 'a' - 'A'
	}
	var pick *keyChoice
	for i := range a.choices {
		if a.choices[i].key == k {
			pick = &a.choices[i]
		}
	}
	if pick == nil && s[0] == 0x1b {
		for i := range a.choices {
			if a.choices[i].key == a.def {
				pick = &a.choices[i]
			}
		}
	}
	if pick == nil {
		return s
	}
	c.pickAsk(a.id, pick.key)
	return s[1:]
}

// ---- the start options in Main ----

const bootUsage = `  --safe      start with no libraries, startup files or extensions (only the saved worlds), to repair
  --no-stdlib start without cairn-tf (WaypointMU's TF library) and its library checks
  --no-rc     start without the startup files (as -f)
  --no-ext    start without extensions, enabled modules and automatic connections
  --stdlib=<path>  boot from another standard library: an entry file, or a folder with
              stdlib.wpmu.tf and stdlib.wpmu-tui.tf ($WPMU_STDLIB; $WPMU_BOOTMODE=safe|no-stdlib|...)`
