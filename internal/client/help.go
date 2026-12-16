// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	shared "github.com/waypointmu/waypointmu/help"
	wpmuhelp "github.com/waypointmu/wpmu/help"
)

// helpData holds what /help reads: the help package (the "help" library, installed like tf-lib), wpmu's own topics included; nothing of
// the help is compiled in. TinyFugue's manual is not consulted; the only text /help still takes from the tf-lib library is TinyFugue's original copyright
// notice, shown by /help copyright after wpmu's own, because that library is TinyFugue's.
type helpData struct {
	ix  *wpmuhelp.Index
	dir string // the help package it was read from
	err error
}

// helpLibID is the help package's library id.
const helpLibID = "help"

// helpMinVersion is the oldest help package wpmu accepts (libNeeds): the first that has a page for each of its commands.
const helpMinVersion = "0.2.2"

// helpNotInstalled is what /help says without the help package.
const helpNotInstalled = "% Help is not installed: /lib install help"

// findHelp locates the help package: $WPMU_HELP, the -L style script library folder ($WPMU_SCRIPTLIBS/help), the installer's library
// folder, the folder beside the program (share/waypointmu/libs/help), else the shared libraries folder (~/.wpmu/lib).
func findHelp(home string) (string, bool) {
	var dirs []string
	if d := override(home, "WPMU_HELP"); d != "" {
		dirs = append(dirs, d)
	}
	if d := override(home, "WPMU_SCRIPTLIBS"); d != "" {
		dirs = append(dirs, filepath.Join(d, helpLibID), filepath.Join(d, helpLibID, "files"))
	}
	dirs = append(dirs, besideDirs(home, helpLibID)...)
	for _, d := range dirs {
		if isHelpDir(d) {
			return d, true
		}
	}
	if f, ok := newLibs(home).Find(needFor(helpLibID)); ok && isHelpDir(f.Dir) {
		return f.Dir, true
	}
	return "", false
}

func isHelpDir(d string) bool {
	st, err := os.Stat(filepath.Join(d, "topics"))
	return err == nil && st.IsDir()
}

// loadHelp reads the help package, once it is found (it is looked for again after an install).
func (c *Client) loadHelp() *helpData {
	h := c.help
	if h.ix == nil {
		dir, ok := findHelp(c.cfg.HomeDir)
		if !ok {
			h.err = errHelpMissing
			return h
		}
		h.dir = dir
		h.ix, h.err = wpmuhelp.Load(dir, Version)
	}
	return h
}

var errHelpMissing = errors.New("the help package is not installed")

// helpWidth is the width topics are wrapped to: the window, but never wider than 78 so the text stays readable.
func (c *Client) helpWidth() int {
	return min(c.ui.W-1, shared.PageWidth)
}

// helpSearchLimit is the most matches "/help <words>" lists.
const helpSearchLimit = 20

// showHelp implements /help: no argument shows the contents page, a topic name shows its first page and "name2", "name3"... the next
// ones (each fits a 24-line terminal), "topics", "commands" and "entries" are indexes, "copyright" adds the copyright notices, and
// anything else is searched for in all the topics.
func (c *Client) showHelp(topic string) {
	// help is for whoever is at this terminal: never sent to attached displays (as termNote)
	defer c.keepLocal()()
	// ahead of the help library, whose page knows /detach only for /attach
	if k := strings.ToLower(strings.TrimSpace(topic)); k == "detach" || k == "/detach" {
		c.pageLines(detachHelp)
		return
	}
	if k := strings.ToLower(strings.TrimSpace(topic)); k == "relayadmin" || k == "/relayadmin" {
		c.pageLines(relayAdminHelp)
		return
	}
	h := c.loadHelp()
	if h.ix == nil {
		if errors.Is(h.err, errHelpMissing) {
			c.echoLine(helpNotInstalled)
		} else {
			c.echoLine(fmt.Sprintf("%% The help package in %s did not load: %v", h.dir, h.err))
		}
		return
	}
	ix := h.ix
	topic = strings.TrimSpace(topic)
	key := strings.ToLower(topic)
	switch key {
	case "", "summary": // gtfparser's /help with no topic asks for "summary" (TinyFugue's first page)
		key = "help-main"
	case "index", "contents":
		key = "topics"
	case "copyright", "copying", "warranty":
		c.showCopyright()
		return
	}
	if p, ok := ix.TerminalPage(key, c.helpWidth(), 0); ok {
		c.pageLines(p.Lines)
		return
	}
	hits := ix.Search(key)
	var near []string
	for _, n := range ix.Names() {
		if strings.HasPrefix(strings.TrimPrefix(n, "/"), strings.TrimPrefix(key, "/")) {
			near = append(near, n)
		}
	}
	if len(hits) == 0 && len(near) == 0 {
		c.echoLine("% Help on subject " + topic + " not found. /help topics lists the topics.")
		return
	}
	var out []string
	if len(near) > 0 && len(near) <= 30 {
		sort.Strings(near)
		out = append(out, "% Topics named \""+topic+"...\": "+strings.Join(near, " "))
	}
	if len(hits) > 0 {
		out = append(out, fmt.Sprintf("%% Topics that mention \"%s\" (%d):", topic, len(hits)))
		for i, hit := range hits {
			if i == helpSearchLimit {
				out = append(out, fmt.Sprintf("%%   ... and %d more; add a word to narrow the search.", len(hits)-i))
				break
			}
			n := ix.HelpName(hit.Topic)
			out = append(out, "%   "+n+strings.Repeat(" ", max(1, 24-len(n)))+hit.Topic.Title)
		}
	}
	c.pageLines(out)
}

// ---- the help pager ----

// helpPrompt is the pager's question, shown on the output window's last row with the cursor on it.
const helpPrompt = "(press space to continue or esc to cancel)"

// pageLines prints help text a window at a time: what fits, then helpPrompt until Space shows the next window or Esc drops the rest.
// A help page fits a 24-line terminal, so this only pages in a smaller window. It is the help's own pager; TinyFugue's %more is unchanged.
func (c *Client) pageLines(lines []string) {
	room := c.helpRoom()
	if c.capture != nil || len(lines) <= room+1 {
		for _, l := range lines {
			c.echoLine(l)
		}
		return
	}
	c.helpRest = lines
	c.helpPage(room)
}

// helpRoom is how many lines of help one window shows above the pager's prompt.
func (c *Client) helpRoom() int {
	if c.ui.Visual {
		return max(c.ui.Winlines()-1, 2)
	}
	return max(c.ui.H-2, 2)
}

// helpPage shows the next n held lines and keeps the prompt up while more are held.
func (c *Client) helpPage(n int) {
	defer c.keepLocal()()
	c.ui.Scr.ResetCount(c.ui.Winlines()) // the help's own pages do not trip %more
	k := min(n, len(c.helpRest))
	for _, l := range c.helpRest[:k] {
		c.echoLine(l)
	}
	c.helpRest = c.helpRest[k:]
	if len(c.helpRest) == 0 {
		c.helpRest = nil
		c.ui.PagerPrompt = ""
	} else {
		c.ui.PagerPrompt = helpPrompt
	}
	c.scheduleRender()
}

// helpPagerKey takes the keys while the help pager waits: Space shows the next window, Esc (or q) drops the rest; other keys ring the
// bell. It reports whether the pager had the key.
func (c *Client) helpPagerKey(s string) bool {
	if c.helpRest == nil {
		return false
	}
	switch s {
	case " ":
		c.helpPage(c.helpRoom())
	case "\x1b", "q", "Q":
		c.helpRest = nil
		c.ui.PagerPrompt = ""
		c.scheduleRender()
	default:
		c.ui.Beep()
	}
	return true
}

// showCopyright is /help copyright: wpmu's own notice, then TinyFugue's original copyright notice for the tf-lib library (TinyFugue's own
// standard library, downloaded separately), read from that library, then the help topic about licences.
func (c *Client) showCopyright() {
	for _, l := range ownNotice {
		c.echoLine(l)
	}
	if body, ok := c.tfLibNotice(); ok {
		for _, l := range body {
			c.echoLine(l)
		}
	} else {
		c.echoLine("(The tf-lib library is not installed here, so its notice cannot be shown; it is in the library's COPYING and TF-NOTICE files.)")
	}
	c.echoLine("")
	c.echoLine("More: /help licence and /help libraries.")
}

// tfLibNotice reads TinyFugue's copyright notice from the tf-lib library: the "copyright" entry of the library's manual file (makehelp
// format: "&name" header lines, then the body). Nothing else of that file is used.
func (c *Client) tfLibNotice() ([]string, bool) {
	path := c.in.Var("TFHELP")
	if path == "" && c.libDir != "" {
		path = filepath.Join(c.libDir, "tf-help")
	}
	if path == "" {
		return nil, false
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	var body []string
	inHeads, want, found := false, false, false
	for sc.Scan() {
		l := sc.Text()
		if strings.HasPrefix(l, "&") {
			if found && !inHeads {
				break // the next entry
			}
			if !inHeads {
				want = false
			}
			inHeads = true
			if strings.EqualFold(strings.TrimSpace(l[1:]), "copyright") {
				want = true
			}
			continue
		}
		inHeads = false
		if want {
			found = true
			body = append(body, l)
		}
	}
	return body, found && len(body) > 0
}
