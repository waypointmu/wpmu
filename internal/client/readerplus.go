// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/readerfilter"
)

// readerplus.go is the rest of screen-reader mode (reader.go has the setting and the first commands):
//
//   - the speech filter: reader_filter=off|plain|summary (internal/readerfilter), applied to what the
//     reader screen prints and to what /last and /newest read back; the stored line is never changed,
//     and /raw shows the original and the rules that changed it;
//   - /newest, /activity, /raw, and the widget commands /readwidget and /announce;
//   - default keys (readerKeys), which only fill keys nothing else uses and only while the mode is on;
//   - plain words when the server turns echo off (a password) and when the line is sent;
//   - plain words in place of the drawn windows that are not on the common path (readerAlt).
//
// Variables: reader_filter (plain), reader_announce (empty).

// readerFilterLevel is reader_filter as the screen and the commands use it.
func (c *Client) readerFilterLevel() readerfilter.Level {
	return readerfilter.ParseLevel(c.in.Var("reader_filter"))
}

// readerStored is one line the game sent, as the reader commands see it.
type readerStored struct {
	raw string
	res readerfilter.Result
}

// readerGameLines walks back through the foreground screen's lines the game sent (not the client's own
// notices), newest first, and gives the lines the filter keeps, up to n, nearest last. all=true keeps
// the lines the filter would leave out as well (for /raw).
func (c *Client) readerGameLines(n int, all bool) []readerStored {
	scr := c.ui.Scr
	if s := c.fg(); s != nil {
		scr = s.scr
	}
	lv := c.readerFilterLevel()
	var got []readerStored
	for i := scr.SB.Logical() - 1; i >= 0 && len(got) < n; i-- {
		if scr.SB.IsLocal(i) {
			continue
		}
		raw := strings.TrimSpace(scr.SB.Text(i))
		if raw == "" {
			continue
		}
		res := readerfilter.Line(raw, lv)
		if (!res.Keep || res.Text == "") && !all {
			continue
		}
		got = append(got, readerStored{raw, res})
	}
	for i, j := 0, len(got)-1; i < j; i, j = i+1, j-1 {
		got[i], got[j] = got[j], got[i]
	}
	return got
}

// ---- commands ----

func (c *Client) installReaderPlus() {
	c.in.RegisterCommand("newest", c.cmdNewest)
	c.in.RegisterCommand("activity", c.cmdActivity)
	c.in.RegisterCommand("raw", c.cmdRaw)
	c.in.RegisterCommand("readwidget", c.cmdReadWidget)
	c.in.RegisterCommand("announce", c.cmdAnnounce)
}

// cmdNewest is /newest: the newest line the game sent, as the reader gets it.
func (c *Client) cmdNewest(_ *gtfparser.Interp, _ string) gtfparser.Value {
	l := c.readerGameLines(1, false)
	if len(l) == 0 {
		c.out("Newest: nothing from the game yet.")
		return gtfparser.Int(0)
	}
	c.out(l[0].res.Text)
	return gtfparser.Int(1)
}

// cmdActivity is /activity: the new lines waiting in every world, in the order of the world list.
func (c *Client) cmdActivity(_ *gtfparser.Interp, _ string) gtfparser.Value {
	var parts []string
	for _, s := range c.order() {
		switch n := s.scr.Unseen; {
		case s == c.fg():
			parts = append(parts, s.World.Name+" here")
		case n == 0:
			parts = append(parts, s.World.Name+" none")
		default:
			parts = append(parts, fmt.Sprintf("%s %d new %s", s.World.Name, n, pl(n, "line", "lines")))
		}
	}
	if len(parts) == 0 {
		c.out("Activity: no worlds are open.")
		return gtfparser.Int(0)
	}
	c.out("Activity: " + strings.Join(parts, "; ") + ".")
	return gtfparser.Int(1)
}

// cmdRaw is /raw [N]: the last N lines (default 1) exactly as the game sent them, with what the reader
// filter made of each and which rules did it.
func (c *Client) cmdRaw(_ *gtfparser.Interp, args string) gtfparser.Value {
	n := 1
	if a := strings.TrimSpace(args); a != "" {
		v, err := strconv.Atoi(a)
		if err != nil || v < 1 {
			c.out("Usage: /raw [N]  (the last N lines as the game sent them, default 1)")
			return gtfparser.Int(0)
		}
		n = min(v, 50)
	}
	got := c.readerGameLines(n, true)
	if len(got) == 0 {
		c.out("Raw: nothing from the game yet.")
		return gtfparser.Int(0)
	}
	for _, l := range got {
		c.out("Raw: " + l.raw)
		switch {
		case len(l.res.Rules) == 0:
			c.out("Read as: the same.")
		case !l.res.Keep || l.res.Text == "":
			c.out("Read as: left out (" + strings.Join(l.res.Rules, ", ") + ").")
		default:
			c.out("Read as: " + l.res.Text + " (" + strings.Join(l.res.Rules, ", ") + ").")
		}
	}
	return gtfparser.Int(1)
}

// ---- widgets ----
//
// A reader gets no drawn widgets. What a widget shows is read on demand (/readwidget, Ctrl+F6) and,
// for the ones the player marks (/announce NAME polite|assertive), as one line when it changes, at
// most once every two seconds per widget. Nothing is announced unless marked: the model a game's
// widgets arrive in carries no announce mark of its own in this version.

// readerWidget is the current text of one thing a reader can be told about.
type readerWidget struct {
	name string
	text string
	sub  bool // a field of the status line: read by name, not with the rest
}

// readerWidgets lists what the foreground world shows: its status line and the GMCP+ widgets and panels.
func (c *Client) readerWidgets() []readerWidget {
	var out []readerWidget
	var fields []string
	for _, r := range c.in.StatusRows(80) {
		for _, sp := range r.Spans {
			if sp.Field.Kind == gtfparser.StatusLiteral {
				continue
			}
			rs := []rune(sp.Text)
			if sp.ValueStart < 0 || sp.ValueStart+sp.ValueLen > len(rs) {
				continue
			}
			v := strings.TrimSpace(string(rs[sp.ValueStart : sp.ValueStart+sp.ValueLen]))
			if v == "" || sp.Field.Name == "" {
				continue
			}
			fields = append(fields, sp.Field.Name)
			out = append(out, readerWidget{name: sp.Field.Name, text: v, sub: true})
		}
	}
	if len(fields) > 0 {
		var parts []string
		for _, w := range out {
			parts = append(parts, w.name+" "+w.text)
		}
		out = append([]readerWidget{{name: "status", text: strings.Join(parts, ", ")}}, out...)
	}
	s := c.fg()
	if s == nil || s.gpv == nil {
		return out
	}
	m := c.gpModel(s.gpv)
	for _, p := range m.Widgets {
		res := gpcell.WidgetBody(m, p.ID, gpcell.Options{W: 60, H: 12, ASCII: true, Depth: 1})
		var lines []string
		if g := res.Grid; g != nil {
			for y := 0; y < g.H; y++ {
				var b strings.Builder
				for x := 0; x < g.W; x++ {
					if r := g.At(x, y).R; r != 0 {
						b.WriteRune(r)
					}
				}
				if t, keep := readerLineOf(b.String(), readerfilter.Plain); keep && t != "" {
					lines = append(lines, t)
				}
			}
		}
		name := p.Name
		if name == "" {
			name = p.ID
		}
		out = append(out, readerWidget{name: name, text: strings.Join(lines, "; ")})
	}
	for _, p := range m.Panels {
		var lines []string
		switch d := p.Data.(type) {
		case nil:
		case map[string]any:
			keys := make([]string, 0, len(d))
			for k := range d {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				lines = append(lines, k+" "+gplus.Text(d[k]))
			}
		case []any:
			for _, v := range d {
				lines = append(lines, gplus.Text(v))
			}
		default:
			lines = append(lines, gplus.Text(d))
		}
		if p.Unavailable != "" {
			lines = []string{p.Unavailable}
		}
		out = append(out, readerWidget{name: p.Title, text: strings.Join(lines, "; ")})
	}
	return out
}

func readerLineOf(s string, lv readerfilter.Level) (string, bool) {
	r := readerfilter.Line(s, lv)
	return r.Text, r.Keep
}

func sayWidget(w readerWidget) string {
	if w.text == "" {
		return w.name + ": empty."
	}
	return w.name + ": " + w.text + "."
}

// cmdReadWidget is /readwidget [NAME|list], on Ctrl+F6: what the widgets show now. A reader has no drawn
// focus, so with no name it reads every widget, one line each; with a name (or the start of one) just that.
func (c *Client) cmdReadWidget(_ *gtfparser.Interp, args string) gtfparser.Value {
	all := c.readerWidgets()
	a := strings.TrimSpace(args)
	if len(all) == 0 {
		c.out("Widgets: none here. The status line and a game's widgets are read with this command.")
		return gtfparser.Int(0)
	}
	if strings.EqualFold(a, "list") {
		var names []string
		for _, w := range all {
			names = append(names, w.name)
		}
		c.out("Widgets: " + strings.Join(names, ", ") + ". /readwidget NAME reads one.")
		return gtfparser.Int(1)
	}
	if a == "" {
		for _, w := range all {
			if !w.sub {
				c.out(sayWidget(w))
			}
		}
		return gtfparser.Int(1)
	}
	if w, ok := findWidget(all, a); ok {
		c.out(sayWidget(w))
		return gtfparser.Int(1)
	}
	c.out("Widgets: no widget called " + a + ". /readwidget list shows them.")
	return gtfparser.Int(0)
}

func findWidget(all []readerWidget, name string) (readerWidget, bool) {
	for _, w := range all {
		if strings.EqualFold(w.name, name) {
			return w, true
		}
	}
	for _, w := range all {
		if strings.HasPrefix(strings.ToLower(w.name), strings.ToLower(name)) {
			return w, true
		}
	}
	return readerWidget{}, false
}

// announceMarks reads reader_announce: "name=polite other=assertive" (a name of several words may be
// quoted by joining the words with underscores).
func (c *Client) announceMarks() map[string]string {
	m := map[string]string{}
	for _, f := range strings.Fields(c.in.Var("reader_announce")) {
		if k, v, ok := strings.Cut(f, "="); ok && (v == "polite" || v == "assertive") {
			m[strings.ReplaceAll(k, "_", " ")] = v
		}
	}
	return m
}

func (c *Client) setAnnounceMarks(m map[string]string) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, strings.ReplaceAll(k, " ", "_")+"="+m[k])
	}
	c.in.SetVar("reader_announce", strings.Join(parts, " "))
}

// cmdAnnounce is /announce [NAME polite|assertive|off]: which widgets say so when they change.
func (c *Client) cmdAnnounce(_ *gtfparser.Interp, args string) gtfparser.Value {
	f := strings.Fields(args)
	marks := c.announceMarks()
	if len(f) == 0 {
		if len(marks) == 0 {
			c.out("Announce: no widget is marked, so none speaks up when it changes. /announce NAME polite or /announce NAME assertive marks one; /readwidget reads them any time.")
			return gtfparser.Int(1)
		}
		keys := make([]string, 0, len(marks))
		for k := range marks {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			c.out("Announce: " + k + " " + marks[k] + ".")
		}
		return gtfparser.Int(1)
	}
	mode := strings.ToLower(f[len(f)-1])
	if len(f) < 2 || (mode != "polite" && mode != "assertive" && mode != "off") {
		c.out("Usage: /announce NAME polite|assertive|off")
		return gtfparser.Int(0)
	}
	name := strings.Join(f[:len(f)-1], " ")
	if w, ok := findWidget(c.readerWidgets(), name); ok {
		name = w.name
	}
	if mode == "off" {
		delete(marks, name)
		c.out("Announce: " + name + " off.")
	} else {
		marks[name] = mode
		c.out("Announce: " + name + " " + mode + ". A change is said as one line, at most every 2 seconds.")
	}
	c.setAnnounceMarks(marks)
	return gtfparser.Int(1)
}

// announceWatch says the marked widgets whose text changed. It runs on every repaint of reader mode;
// the first look at a widget only remembers it. A polite change waits out the two seconds and an
// assertive one does not.
func (c *Client) announceWatch() {
	marks := c.announceMarks()
	if len(marks) == 0 {
		c.rdr.seen = nil
		return
	}
	if c.rdr.seen == nil {
		c.rdr.seen = map[string]*announced{}
	}
	now := c.cfg.Now()
	for _, w := range c.readerWidgets() {
		mode, ok := marks[w.name]
		if !ok {
			continue
		}
		a := c.rdr.seen[w.name]
		if a == nil {
			c.rdr.seen[w.name] = &announced{text: w.text, said: w.text}
			continue
		}
		a.text = w.text
		if a.text == a.said {
			continue
		}
		if wait := 2*time.Second - now.Sub(a.at); mode == "polite" && wait > 0 {
			time.AfterFunc(wait, c.scheduleRender)
			continue
		}
		a.said, a.at = a.text, now
		if mode == "assertive" {
			c.out("Alert. " + sayWidget(w))
		} else {
			c.out(sayWidget(w))
		}
	}
}

type announced struct {
	text, said string
	at         time.Time
}

// ---- echo off ----

// readerEchoWatch tells a reader, in words, that typing is hidden (the server turned echo off for a
// password) and when it is shown again. What is typed with echo off is never kept: not in the history,
// not in /recall, not in a log, and not on the screen (the screen shows the row without it).
func (c *Client) readerEchoWatch() {
	s := c.fg()
	if s == nil {
		return
	}
	hidden := !c.localEchoOf(s)
	if hidden == c.rdr.hidden && c.rdr.hiddenFor == s {
		return
	}
	first := c.rdr.hiddenFor != s
	c.rdr.hidden, c.rdr.hiddenFor = hidden, s
	switch {
	case hidden:
		c.out("Typing is hidden now. Nothing you type is shown, and none of it is kept in history or logs. Press Enter to send it.")
	case !first:
		c.out("Typing is shown again.")
	}
}

// readerSent says "Sent." after a line typed while typing was hidden.
func (c *Client) readerSent(wasHidden bool) {
	if wasHidden && c.readerOn() {
		c.out("Sent.")
	}
}

// ---- keys ----

// readerKeyDefs are the keys the mode gives its commands. F2 to F5 are keys the libraries bind to
// do-nothing macros (tfkeys.go), so they are filled only while that is all they are; Ctrl+F6 is the
// documented widget-read key. The keys that terminals and readers use for themselves are left alone.
var readerKeyDefs = []struct{ key, cmd string }{
	{"f2", "/status"}, {"f3", "/last"}, {"f4", "/room"}, {"f5", "/vitals"}, {"ctrl_f6", "/readwidget"},
}

// readerKeys binds the keys while reader mode is on and takes them off again when it is turned off. tf-lib
// already binds the key sequences to macros called key_<name> (kbbind.tf), so a key is a macro of that
// name; one the player has defined is left alone.
func (c *Client) readerKeys(on bool) {
	if c.rdr.keys == on {
		return
	}
	c.rdr.keys = on
	for _, k := range readerKeyDefs {
		name := "key_" + k.key
		m := c.in.FindMacro(name)
		body := ""
		if m != nil {
			body = strings.TrimSpace(m.Body)
		}
		switch {
		case on && (m == nil || body == "/test 1"):
			c.in.Exec("/undef " + name)
			c.in.Exec("/def -q " + name + " = " + k.cmd)
		case !on && m != nil && body == k.cmd:
			c.in.Exec("/undef " + name)
			if k.key != "ctrl_f6" {
				c.in.Exec("/def -q " + name + " = /test 1")
			}
		}
	}
}

// ---- drawn windows, in words ----

// readerAlts say, for each drawn window not on the common path, what to type instead.
var readerAlts = map[string]string{
	"emoji":    "The emoji picker is a drawn window. /emoji WORDS searches the emoji by name and prints them, /emoji -c lists a category, and :shortcode: on the input line sends one.",
	"devtools": "DevTools is a drawn panel. /devtools eval LANG CODE runs code, /devtools export FILE saves a capture, /devtools record on|off controls recording; /help devtools lists the rest.",
	"menu":     "Panels are not drawn in screen-reader mode, so there is no panel menu. /winnav list lists the panels and /readwidget reads what a widget shows.",
	"widget":   "The widget picker is a drawn window. /widget list lists the widgets, /widget add NAME and /widget remove NAME change them, and /readwidget NAME reads one.",
	"dialog":   "Drawn windows are not used in screen-reader mode. /help reader says what to type instead.",
}

// readerAlt prints the plain-word alternative for window name and reports whether reader mode took it.
func (c *Client) readerAlt(name string) bool {
	if !c.readerOn() {
		return false
	}
	t, ok := readerAlts[name]
	if !ok {
		t = readerAlts["dialog"]
	}
	c.out(t)
	return true
}
