// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// consentdlg.go: package and permission questions as dialogs. A waiting question of the foreground
// world (a permission question, a game's offer, or what /package asked) opens a dialog over the
// output; the question itself, and who may answer it, are unchanged.
//
// Nothing is granted by accident: the focus starts on the refusing button; the dialog opens only
// when the input line is empty and the player has paused typing; keys and clicks that arrive just
// after it opens, or keep arriving, are thrown away, as is anything read several keys at once; and
// only the terminal's own keys and clicks act on it (dialog.guard). Typing "/" sets it aside, so
// that /package yes|no and the other commands can be typed; Enter on an empty line, or the Review
// button above the input line, brings it back.
//
// Where no dialog can be drawn (screen-reader mode, /visual off, a very small terminal) the
// question is asked in the output as before.

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/emoji"
	"github.com/waypointmu/waypointmu/perm"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
)

const (
	consentArm   = 500 * time.Millisecond // keys and clicks this soon after it opens do not count
	consentQuiet = 700 * time.Millisecond // and it opens only after this long without a key
	consentMinW  = 40
	consentMinH  = 12
)

type consentState struct {
	dlg   *dialog
	key   string        // the question dlg shows
	aside string        // the question the player set aside
	typed time.Time     // the player's last key
	asked bool          // the player asked for the dialog: no pause is waited for
	ready time.Time     // when the open dialog starts to listen
	arm   time.Duration // consentArm
	quiet time.Duration // consentQuiet
	wake  bool          // a repaint is due when the pause is long enough
	hush  bool          // the engine's text prompt is being swallowed
	off   bool          // ask in the output only (tests of that path)
	nudge bool          // words were typed at the dialog: it says how it is answered
}

// consentView is a waiting question as its dialog shows it.
type consentView struct {
	key     string
	title   string // the box's title: the client's own words
	short   string // one line, for the bar when it is set aside
	body    []bodyLine
	choices []consentChoice
	safe    int // the choice the focus starts on: the refusing one
	stack   bool
	command bool   // /package yes|no answers it too
	esc     func() // nil: set it aside (nothing is answered)
	escName string // what Esc does, when esc is set
}

type consentChoice struct {
	label, desc string
	pick        func()
}

// bodyLine is a paragraph of a dialog's text.
type bodyLine struct {
	text   string
	a      layout.Attr
	indent int
	hang   int // how much further the rows after the first are indented
}

// wrapBody wraps each paragraph to width, its later rows indented as the first; a word longer than
// a row (an address, a key) is broken, never cut off.
func wrapBody(lines []bodyLine, width int) []bodyLine {
	var out []bodyLine
	for _, l := range lines {
		indent, room := l.indent, max(width-l.indent, 4)
		row, used := []rune{}, 0
		flush := func() {
			out = append(out, bodyLine{text: string(row), a: l.a, indent: indent})
			row, used = row[:0], 0
			indent, room = l.indent+l.hang, max(width-l.indent-l.hang, 4)
		}
		for _, word := range strings.Fields(l.text) {
			n := cellWidth(word)
			if used > 0 && used+1+n > room {
				flush()
			}
			if used > 0 {
				row, used = append(row, ' '), used+1
			}
			for _, r := range word {
				rw := emoji.RuneWidth(r)
				if used+rw > room {
					flush()
				}
				row, used = append(row, r), used+rw
			}
		}
		flush()
	}
	return out
}

func (c *Client) scrollBody(f *dlgField, by int) {
	f.top = max(min(f.top+by, f.total-f.height), 0)
}

// dialogable says whether the question has a dialog.
func (a keyAsk) dialogable() bool { return a.idle && (a.perm != nil || a.con != nil) }

// dialogCapable says whether questions are asked in dialogs on this terminal now.
func (c *Client) dialogCapable() bool {
	return !c.consent.off && !c.cfg.Headless && c.ui.Visual && !c.readerOn() && c.ui.W >= consentMinW && c.ui.OutRows() >= consentMinH
}

// consentAsker is the package manager's text prompt (Commands, which /package yes|no answers),
// its many lines kept out of the output when the dialog is going to show them.
type consentAsker struct{ c *Client }

func (a consentAsker) Confirm(con mpkg.Consent, answer func(bool)) {
	c := a.c
	cmds := c.pkgs.Commands()
	if !c.dialogCapable() {
		cmds.Confirm(con, answer)
		return
	}
	if _, ok := cmds.Pending(con.World); ok {
		c.pkgOutput(con.World, "% (the earlier question was dropped: not installed)")
	}
	c.consent.hush = true
	cmds.Confirm(con, answer)
	c.consent.hush = false
	c.pkgOutput(con.World, "% "+gpcell.Clean(con.Title)+" Answer in the box (or type / and then /package yes or no).")
}

// consentPending is the question the dialog is for now, nil when there is none.
func (c *Client) consentPending() *consentView {
	if i := c.frontAsk(); i >= 0 {
		a := c.asks[i]
		switch {
		case !a.dialogable():
			return nil
		case a.perm != nil:
			return c.permView(a)
		}
		return consentViewOf(fmt.Sprintf("ask:%d", a.id), *a.con,
			func() { c.pickAsk(a.id, 'y') }, func() { c.pickAsk(a.id, 'n') })
	}
	if c.pkgs == nil {
		return nil
	}
	world := ""
	if c.fg() != nil {
		world = c.fg().scriptWorld()
	}
	con, ok := c.pkgs.Commands().Pending(world)
	if !ok {
		return nil
	}
	answer := func(yes bool) func() {
		return func() {
			if c.rcBlocks() {
				return
			}
			// only the question the dialog showed
			if now, ok := c.pkgs.Commands().Pending(world); ok && consentKey(now) == consentKey(con) {
				c.pkgs.Commands().Answer(world, yes)
			}
		}
	}
	return consentViewOf(consentKey(con), con, answer(true), answer(false))
}

func consentKey(con mpkg.Consent) string {
	return "pkg:" + con.World + "\x00" + con.Title + "\x00" + con.Warn + "\x00" + strings.Join(con.Lines, "\n")
}

// consentSync opens, replaces or closes the dialog to match what is waiting. On the client
// goroutine, before every repaint.
func (c *Client) consentSync() {
	st := &c.consent
	var v *consentView
	if c.dialogCapable() {
		v = c.consentPending()
	}
	if st.dlg != nil {
		open := false
		for d := c.dlg; d != nil; d = d.parent {
			open = open || d == st.dlg
		}
		if !open {
			st.dlg = nil
		} else if v == nil || v.key != st.key {
			c.consentClose()
		}
	}
	if v == nil || st.dlg != nil || v.key == st.aside {
		return
	}
	if c.dlg != nil || c.emo.picker != nil || c.pmenu != nil || c.in.Input().Text() != "" {
		return // it opens when that is done; the bar says it waits
	}
	if wait := st.quiet - c.cfg.Now().Sub(st.typed); wait > 0 && !st.asked {
		if !st.wake {
			st.wake = true
			time.AfterFunc(wait, func() {
				c.Post(func(*gtfparser.Interp) { st.wake = false; c.scheduleRender() })
			})
		}
		return
	}
	st.asked = false
	c.consentOpen(v)
}

func (c *Client) consentOpen(v *consentView) {
	st := &c.consent
	body := &dlgField{kind: fBody, lines: v.body}
	d := &dialog{title: v.title, fields: []*dlgField{body}, width: 76, guard: true, single: true, stack: v.stack}
	armed := func() bool {
		now := c.cfg.Now()
		if now.Before(st.ready) {
			st.ready = now.Add(st.arm) // still arriving: it was not meant for this
			return false
		}
		return true
	}
	d.armed = armed
	d.dropped = func(s string) {
		armed() // still arriving: keys after it do not count either, for a moment
		st.nudge = !strings.HasPrefix(s, "\x1b")
	}
	for _, ch := range v.choices {
		d.fields = append(d.fields, &dlgField{kind: fButton, label: ch.label, act: func() {
			c.consentClose()
			ch.pick()
			c.scheduleRender()
		}})
	}
	d.focus = 1 + v.safe
	setAside := func() {
		st.aside = v.key
		c.consentClose()
		c.scheduleRender()
	}
	d.onEsc = setAside
	if v.esc != nil {
		d.onEsc = func() { c.consentClose(); v.esc(); c.scheduleRender() }
	}
	esc := "Esc later"
	if v.esc != nil {
		esc = "Esc " + v.escName
	}
	arrows := "↑↓ scroll · ←→ choose"
	if v.stack {
		arrows, d.noteMin = "↑↓ choose", 2
	}
	st.nudge = false
	d.before = func() {
		switch i := d.focus - 1; {
		case st.nudge:
			d.setNote("Typing does not answer this: choose with the arrows and press Enter, or click. / types a command.", true)
		case v.stack && i >= 0 && i < len(v.choices):
			d.setNote(v.choices[i].desc, false)
		default:
			d.setNote("", false)
		}
	}
	d.keys = " " + arrows + " · Enter select · " + esc + " · / type "
	if c.ui.W < 70 {
		d.keys = " Enter select · " + esc + " · / type "
	}
	d.onKey = func(k string) bool {
		if !armed() {
			return true
		}
		page := max(body.height-1, 1)
		// a word typed as an answer ("yes"): say how this is answered
		r, n := utf8.DecodeRuneInString(k)
		if st.nudge && (k == "\r" || k == "\n" || k == " ") {
			return true // the Enter after "yes" answers nothing
		}
		st.nudge = n == len(k) && r > ' ' && r != '/'
		switch k {
		case "/":
			setAside()
			c.onKeys(k) // the player's "/" starts their command (kbline.go)
		case "\x1b[5~":
			c.scrollBody(body, -page)
		case "\x1b[6~", " ":
			if k == " " && d.focused() != body {
				return false
			}
			c.scrollBody(body, page)
		case "\x1b[H", "\x1bOH", "\x1b[1~":
			c.scrollBody(body, -body.total)
		case "\x1b[F", "\x1bOF", "\x1b[4~":
			c.scrollBody(body, body.total)
		case "\x1b[A", "\x1bOA", "\x1b[B", "\x1bOB":
			by := 1
			if k == "\x1b[A" || k == "\x1bOA" {
				by = -1
			}
			if !v.stack {
				c.scrollBody(body, by)
			} else { // among the buttons only
				n := len(v.choices)
				d.focus = 1 + (d.focus-1+by+n)%n
			}
		case "\t", "\x1b[Z", "\x1b[C", "\x1bOC", "\x1b[D", "\x1bOD":
			by, n := 1, len(v.choices)
			if k == "\x1b[Z" || k == "\x1b[D" || k == "\x1bOD" {
				by = -1
			}
			d.focus = 1 + (d.focus-1+by+n)%n
		default:
			return false
		}
		return true
	}
	st.dlg, st.key, st.ready = d, v.key, c.cfg.Now().Add(st.arm)
	if !c.openDialog(d) { // no room after all: the bar asks
		st.dlg, st.aside = nil, v.key
	}
}

// consentClose takes the dialog down.
func (c *Client) consentClose() {
	d := c.consent.dlg
	if d == nil {
		return
	}
	c.consent.dlg = nil
	if c.dlg == d {
		c.closeDialog()
		return
	}
	for p := c.dlg; p != nil; p = p.parent {
		if p.parent == d {
			p.parent = d.parent
		}
	}
}

// consentReopen brings a set-aside dialog back on Enter at an empty input line. It answers
// nothing.
func (c *Client) consentReopen(s string) bool {
	if s != "\r" && s != "\n" || c.consent.aside == "" || c.dlg != nil || !c.dialogCapable() || c.in.Input().Text() != "" {
		return false
	}
	v := c.consentPending()
	if v == nil || v.key != c.consent.aside {
		return false
	}
	c.consentReview()
	return true
}

func (c *Client) consentReview() {
	c.consent.aside, c.consent.asked = "", true
	c.scheduleRender()
}

// consentNotice is the bar while a dialog question is not on screen.
func (c *Client) consentNotice(v *consentView, typing bool) *askNotice {
	if c.consent.dlg != nil {
		return nil
	}
	n := &askNotice{title: v.short}
	switch {
	case typing:
		n.hint = "Waiting for your answer. It opens when the input line is empty."
	case v.key == c.consent.aside:
		n.hint = "Waiting for your answer. Press Enter on the empty line, or click Review."
	default:
		n.hint = "Waiting for your answer."
	}
	if v.command {
		n.hint += " Or type /package yes or no."
	}
	n.buttons = []askButton{{"Review", func() {
		if !c.rcBlocks() {
			c.consentReview()
		}
	}}}
	return n
}

// ---- what the dialogs say ----

var (
	cdHead = layout.Attr{Bold: true}
	cdDim  = layout.Attr{Dim: true}
	cdWarn = layout.Attr{FG: dtWarn, Bold: true}
)

func (c *Client) permView(a keyAsk) *consentView {
	q := *a.perm
	who := gpcell.Clean(q.Principal.ID)
	if who == "" {
		who = "A script"
	}
	wording := gpcell.Clean(permWording(q.Cap))
	body := []bodyLine{{text: who, a: cdHead}, {text: "wants to:"}, {text: wording, a: cdHead, indent: 3}, {}}
	if _, warn := perm.Warning(q.Principal, q.Cap); warn != "" {
		body = append(body, bodyLine{text: gpcell.Clean(warn), a: cdWarn}, bodyLine{})
	}
	world := gpcell.Clean(q.Principal.World)
	if world != "" {
		body = append(body, bodyLine{text: "Game: " + world})
	} else {
		body = append(body, bodyLine{text: "Game: all of them (your whole client)"})
	}
	if q.Why != "" {
		body = append(body, bodyLine{text: "The reason it gives:"}, bodyLine{text: gpcell.Clean(q.Why), a: cdDim, indent: 3})
	}
	more := 0
	for _, x := range c.asks {
		if x.world == a.world && x.id != a.id {
			more++
		}
	}
	if more > 0 {
		body = append(body, bodyLine{}, bodyLine{text: fmt.Sprintf("After this one, %d more waiting.", more), a: cdDim})
	}
	v := &consentView{key: fmt.Sprintf("ask:%d", a.id), title: "Permission request", short: who + " asks to " + wording,
		body: body, stack: true}
	for _, k := range a.choices {
		ch := consentChoice{pick: func() { c.pickAsk(a.id, k.key) }}
		switch k.key {
		case '1':
			ch.label, ch.desc = "Just this time", "Allowed until the package stops. Not remembered."
		case '2':
			ch.label, ch.desc = "Always in this game", "Remembered for this game. /package revoke takes it back."
			if world == "" {
				ch.label, ch.desc = "Always", "Remembered. /package revoke takes it back."
			}
		case '3':
			ch.label, ch.desc = "In every game that uses it", "Remembered for every game where this package is switched on."
		default:
			ch.label, ch.desc = "Don't allow", "Not allowed for now. The package may ask again another time."
			v.safe = len(v.choices)
			v.esc, v.escName = ch.pick, "don't allow"
		}
		v.choices = append(v.choices, ch)
	}
	return v
}

// permission lines of a consent, as mpkg words them: "May ask to <what> (<when>): <reason>".
var consentGroups = []struct{ mark, head string }{
	{" (allowed by installing): ", "Allowed as soon as you install:"},
	{" (asked when it is first used): ", "You are asked later, when it first needs to:"},
	{" (already allowed): ", "Already allowed:"},
}

// splitAsk reads a permission line. A line with more than one of the marks (a reason written to
// look like another entry) is not split: it is shown whole.
func splitAsk(line string) (group int, what, why string, ok bool) {
	rest, found := strings.CutPrefix(line, "May ask to ")
	if !found {
		return 0, "", "", false
	}
	n := 0
	for i, g := range consentGroups {
		if k := strings.Count(rest, g.mark); k > 0 {
			n += k
			group = i
		}
	}
	if n != 1 {
		return 0, "", "", false
	}
	what, why, _ = strings.Cut(rest, consentGroups[group].mark)
	return group, what, why, true
}

// consentBody lays a consent out. An install of a package of the standard is grouped; anything else
// is its lines as they are. Every string is the package's or the engine's, cleaned, and wrapped
// inside the box under the client's own headings.
func consentBody(con mpkg.Consent) []bodyLine {
	body := []bodyLine{{text: gpcell.Clean(con.Title), a: cdHead}, {}}
	if con.Warn != "" {
		body = append(body, bodyLine{text: "WARNING", a: cdWarn}, bodyLine{text: gpcell.Clean(con.Warn), a: cdWarn, indent: 2}, bodyLine{})
	}
	// the signature line: what follows it is not the package's to write at the start of a line
	signed := -1
	if con.Kind == mpkg.KindStd && con.Question == "" {
		for i, l := range con.Lines {
			if strings.HasPrefix(l, "Signed with key ") || strings.HasPrefix(l, "Not signed (") {
				signed = i
			}
		}
	}
	if signed < 0 {
		for _, l := range con.Lines {
			body = append(body, bodyLine{text: gpcell.Clean(l), indent: 2})
		}
		return body
	}
	row := func(label, text string) {
		body = append(body, bodyLine{text: label + ": " + gpcell.Clean(text)})
	}
	row("Package", con.Name)
	var says []string
	for _, l := range con.Lines[:signed] {
		switch {
		case strings.HasPrefix(l, "From: "):
			row("From", l[len("From: "):])
		case strings.HasPrefix(l, "From the repository "):
			row("From", "the repository "+l[len("From the repository "):])
		case strings.HasPrefix(l, "Publisher: "):
			body = append(body, bodyLine{text: gpcell.Clean(l)})
		case strings.HasPrefix(l, "Replaces "):
			body = append(body, bodyLine{text: gpcell.Clean(l)})
		default:
			says = append(says, l)
		}
	}
	sig := gpcell.Clean(con.Lines[signed])
	a := layout.Attr{}
	if strings.HasPrefix(sig, "Not signed") {
		a = cdWarn
	}
	body = append(body, bodyLine{text: sig, a: a})
	rest := con.Lines[signed+1:]
	if len(rest) > 0 && strings.HasPrefix(rest[0], "Licence: ") {
		body = append(body, bodyLine{text: gpcell.Clean(rest[0])})
		rest = rest[1:]
	}
	for _, l := range says {
		body = append(body, bodyLine{}, bodyLine{text: "The package says about itself:"}, bodyLine{text: gpcell.Clean(l), a: cdDim, indent: 3})
	}
	groups := make([][]bodyLine, len(consentGroups))
	var other []bodyLine
	for _, l := range rest {
		g, what, why, ok := splitAsk(l)
		if !ok {
			other = append(other, bodyLine{text: gpcell.Clean(l), indent: 2})
			continue
		}
		groups[g] = append(groups[g], bodyLine{text: "• " + gpcell.Clean(what), indent: 1, hang: 2})
		if why != "" {
			groups[g] = append(groups[g], bodyLine{text: gpcell.Clean(why), a: cdDim, indent: 3})
		}
	}
	for i, g := range groups {
		if len(g) > 0 {
			body = append(body, bodyLine{}, bodyLine{text: consentGroups[i].head, a: cdHead})
			body = append(body, g...)
		}
	}
	if len(other) > 0 {
		body = append(body, bodyLine{}, bodyLine{text: "Also:", a: cdHead})
		body = append(body, other...)
	}
	return body
}

// consentViewOf is the dialog of a consent: installing, or one of the engine's other questions.
func consentViewOf(key string, con mpkg.Consent, yes, no func()) *consentView {
	title := gpcell.Clean(con.Title)
	v := &consentView{key: key, title: "Please confirm", short: title, body: consentBody(con), safe: 1, command: true}
	if w := gpcell.Clean(con.World); w != "" && !strings.Contains(title, w) {
		v.short = w + ": " + title
	}
	yl, nl := "Yes", "Cancel"
	install := false
	switch {
	case con.Question != "":
	case strings.HasPrefix(title, "Install "):
		v.title, yl, install = "Install package?", "Install", true
	case strings.HasPrefix(title, "Update "):
		v.title, yl, install = "Update package?", "Update", true
	}
	if con.Yes != "" {
		yl = gpcell.Clean(con.Yes)
	}
	if con.No != "" {
		nl = gpcell.Clean(con.No)
	}
	v.stack = cellWidth(yl)+cellWidth(nl) > 30
	v.choices = []consentChoice{{label: yl, pick: yes}, {label: nl, pick: no}}
	// Esc refuses what the player asked for themselves; a question that came from a game, or that
	// chooses between two things, waits instead
	if install && !con.Offer {
		v.esc, v.escName = no, "cancel"
	}
	return v
}
