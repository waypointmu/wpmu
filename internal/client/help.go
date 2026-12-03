// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	wpmuhelp "github.com/itsnotyoutoday/wpmu/help"
)

// helpData holds what /help reads: WaypointMU's shared help topics merged with wpmu's own (package help). TinyFugue's manual is not
// consulted; the only text /help still takes from the tf-lib library is TinyFugue's original copyright notice, shown by /help copyright
// after wpmu's own, because that library is TinyFugue's.
type helpData struct {
	loaded bool
	ix     *wpmuhelp.Index
	err    error
}

func (c *Client) loadHelp() *helpData {
	h := c.help
	if !h.loaded {
		h.loaded = true
		h.ix, h.err = wpmuhelp.Default()
	}
	return h
}

// helpWidth is the width topics are wrapped to: the window, but never wider than 78 so the text stays readable.
func (c *Client) helpWidth() int {
	return min(c.ui.W-1, 78)
}

// helpTopicsList is "/help topics": every topic by section, with the name to type.
func helpTopicsList(ix *wpmuhelp.Index) []string {
	out := []string{"Help topics  (/help <name>)"}
	cur := ""
	for _, t := range ix.Topics {
		if t.NoHelp {
			continue
		}
		if t.Section != cur {
			out = append(out, "")
			cur = t.Section
			out = append(out, "  "+cur)
		}
		n := ix.HelpName(t)
		if strings.EqualFold(n, t.Title) {
			out = append(out, "    "+t.Title)
			continue
		}
		out = append(out, "    "+n+strings.Repeat(" ", max(1, 24-len(n)))+t.Title)
	}
	out = append(out, "", "  A name that is not a topic is searched for in every topic: /help <words>.")
	return out
}

// helpSearchLimit is the most matches "/help <words>" lists.
const helpSearchLimit = 20

// showHelp implements /help: no argument shows the welcome page, "topics" (or "index") lists every topic, a topic name shows that topic,
// "copyright" adds the copyright notices, and anything else is searched for in all the topics.
func (c *Client) showHelp(topic string) {
	h := c.loadHelp()
	if h.ix == nil {
		c.echoLine(fmt.Sprintf("%% The help topics did not load: %v", h.err))
		return
	}
	ix := h.ix
	topic = strings.TrimSpace(topic)
	key := strings.ToLower(topic)
	switch key {
	case "":
		key = "intro"
	case "topics", "index", "contents":
		for _, l := range helpTopicsList(ix) {
			c.echoLine(l)
		}
		return
	case "copyright", "copying", "warranty":
		c.showCopyright()
		return
	}
	if t, ok := ix.Lookup(key); ok && !t.NoHelp {
		for _, l := range ix.RenderText(t, c.helpWidth()) {
			c.echoLine(l)
		}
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
		c.echoLine("% Help on subject " + topic + " not found. /help topics lists every topic.")
		return
	}
	if len(near) > 0 && len(near) <= 30 {
		sort.Strings(near)
		c.echoLine("% Topics named \"" + topic + "...\": " + strings.Join(near, " "))
	}
	if len(hits) > 0 {
		c.echoLine(fmt.Sprintf("%% Topics that mention \"%s\" (%d):", topic, len(hits)))
		for i, hit := range hits {
			if i == helpSearchLimit {
				c.echoLine(fmt.Sprintf("%%   ... and %d more; add a word to narrow the search.", len(hits)-i))
				break
			}
			n := ix.HelpName(hit.Topic)
			c.echoLine("%   " + n + strings.Repeat(" ", max(1, 24-len(n))) + hit.Topic.Title)
		}
	}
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
