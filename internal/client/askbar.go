// SPDX-License-Identifier: GPL-3.0-or-later

package client

// askbar.go keeps a waiting package, trust, developer or permission question in sight: rows
// directly above the status line, for the foreground world, until it is answered, with buttons the
// mouse can press. A press is the player's: mouse reports come only from the terminal's own input
// (onKeys), never from /dokey, a script or an attached display (remote control's clicks are turned
// away: rcBlocks). It also says once, per connection,
// that a game's screens were not installed and how to get them.

import (
	"encoding/json"
	"strings"

	"github.com/waypointmu/waypointmu/perm"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

// askSession is the session a question's world names, nil when there is none.
func (c *Client) askSession(world string) *Session {
	for _, s := range c.order() {
		if s.scriptWorld() == world || s.World.Name == world {
			return s
		}
	}
	return nil
}

// frontAsk is the one-key question the keys answer now: the first of the foreground world, or of
// no world (or of one that is gone). -1: none. A background world's question waits for /fg.
func (c *Client) frontAsk() int {
	for i := range c.asks {
		if w := c.asks[i].world; w == "" {
			return i
		} else if s := c.askSession(w); s == nil || s == c.fg() {
			return i
		}
	}
	return -1
}

// takeAsk removes question i; the next one of the same world is then printed.
func (c *Client) takeAsk(i int) {
	world := c.asks[i].world
	c.asks = append(c.asks[:i:i], c.asks[i+1:]...)
	c.scheduleRender()
	for _, a := range c.asks {
		if a.world == world {
			c.run.loop.Post(srcEngine, c.showAskOf(a.id))
			return
		}
	}
}

func (c *Client) showAskOf(id int) func() {
	return func() {
		for _, a := range c.asks {
			if a.id == id {
				c.showAsk(a)
				return
			}
		}
	}
}

// pickAsk answers question id with its choice of key. It reports whether it was still waiting.
func (c *Client) pickAsk(id int, key byte) bool {
	if c.rcBlocks() {
		return false
	}
	for i, a := range c.asks {
		if a.id != id {
			continue
		}
		for _, k := range a.choices {
			if k.key == key {
				c.takeAsk(i)
				c.echoTo(c.askScreen(a), "", "% "+strings.ToUpper(k.label[:1])+k.label[1:]+".")
				k.pick()
				return true
			}
		}
	}
	return false
}

func (c *Client) askScreen(a keyAsk) *ui.Screen {
	if s := c.askSession(a.world); a.world != "" && s != nil {
		return s.scr
	}
	return c.screenFor()
}

// answerByCommand answers a waiting one-key package question with /package yes or /package no.
// The caller has checked that the player typed it.
func (c *Client) answerByCommand(args string) bool {
	var key byte
	switch strings.ToLower(strings.TrimSpace(args)) {
	case "yes", "y":
		key = 'y'
	case "no", "n":
		key = 'n'
	default:
		return false
	}
	i := c.frontAsk()
	return i >= 0 && c.asks[i].pkg && c.pickAsk(c.asks[i].id, key)
}

type askButton struct {
	label string
	press func()
}

type askNotice struct {
	title   string
	hint    string
	buttons []askButton
}

// askNotice is what the bar shows now, nil for nothing.
func (c *Client) askNotice() *askNotice {
	if c.cfg.Headless {
		return nil
	}
	typing := c.in.Input().Text() != ""
	if c.dialogCapable() {
		if v := c.consentPending(); v != nil {
			return c.consentNotice(v, typing)
		}
	}
	if i := c.frontAsk(); i >= 0 {
		a := c.asks[i]
		if !a.idle {
			return nil // a start-up question: any y or n answers it
		}
		n := &askNotice{title: a.q.Title}
		var keys []string
		for _, k := range a.choices {
			label := k.label
			switch {
			case a.pkg && k.key == 'y':
				label = "yes"
			case a.pkg:
				label = "no"
			case k.key == 'n':
				label = "don't allow"
			case k.key == '1':
				label = "just this time"
			case k.key == '2':
				label = "always"
			case k.key == '3':
				label = "every game"
			}
			keys = append(keys, string(k.key))
			id, key := a.id, k.key
			n.buttons = append(n.buttons, askButton{label, func() { c.pickAsk(id, key) }})
		}
		list := strings.Join(keys[:len(keys)-1], ", ") + " or " + keys[len(keys)-1]
		cmd := ""
		if a.pkg {
			cmd = ", or /package yes|no"
		}
		if typing {
			n.hint = a.wait + " The input line is not empty, so " + list + " only types: empty it first, or click"
		} else {
			n.hint = a.wait + " Press " + list + " (Enter: " + string(a.def) + ")" + cmd
		}
		return n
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
	n := &askNotice{title: gpcell.Clean(con.Title), hint: waitText(con) + " Type /package yes or /package no"}
	if con.World != "" {
		n.title = gpcell.Clean(con.World) + ": " + n.title
	}
	for _, yes := range []bool{true, false} {
		label := "no"
		if yes {
			label = "yes"
		}
		n.buttons = append(n.buttons, askButton{label, func() {
			if c.rcBlocks() {
				return
			}
			// only the question that was on screen
			if now, ok := c.pkgs.Commands().Pending(world); ok && now.Title == con.Title && strings.Join(now.Lines, "\n") == strings.Join(con.Lines, "\n") {
				c.pkgs.Commands().Answer(world, yes)
			}
		}})
	}
	return n
}

// waitText says what waits for the answer.
func waitText(con mpkg.Consent) string {
	if con.Offer {
		return "Screens are waiting for your answer."
	}
	return "Nothing changes until you answer."
}

type askWord struct {
	text   string
	button int // 1-based, 0: plain text
}

// askRows lays the words out in rows of w cells, a word too long for a row cut.
func askRows(words []askWord, w int, rows [][]askWord) [][]askWord {
	var row []askWord
	used := 0
	for _, x := range words {
		n := 0
		for _, r := range x.text {
			n += ui.RuneWidth(r)
		}
		if len(row) > 0 && used+1+n > w-2 {
			rows, row, used = append(rows, row), nil, 0
		}
		row = append(row, x)
		used += n + 1
	}
	return append(rows, row)
}

// setProgress is what a package install says it is doing ("" when done). It may be called from
// any goroutine: it keeps the latest text and asks for a repaint, which coalesces the rest.
func (c *Client) setProgress(_, text string) {
	c.progMu.Lock()
	same := c.prog == text
	c.prog = text
	c.progMu.Unlock()
	if !same {
		c.scheduleRender()
	}
}

func (c *Client) progress() string {
	c.progMu.Lock()
	defer c.progMu.Unlock()
	return c.prog
}

// askSyncSurface draws the bar over the output area's last rows (or the rows above a status line
// that a screen keeps higher up), and gives the text pane that much less.
func (c *Client) askSyncSurface() {
	n := c.askNotice()
	if n == nil && !c.cardShown() {
		// an install's progress is one line above the input, with no buttons: it never takes focus
		if t := c.progress(); t != "" && c.transferShown() == nil { // a download has its own line (transfer.go)
			n = &askNotice{title: t}
		}
	}
	w, full := c.ui.W, c.ui.OutRows()
	if n == nil || !c.ui.Visual || w < 20 || full < 5 {
		return
	}
	var head []askWord
	for i, b := range n.buttons {
		label := "[" + b.label + "]"
		if !c.asciiOnly() {
			label = " " + b.label + " "
		}
		head = append(head, askWord{label, i + 1})
	}
	for _, f := range strings.Fields(n.title) {
		head = append(head, askWord{text: f})
	}
	var hint []askWord
	for _, f := range strings.Fields(n.hint) {
		hint = append(hint, askWord{text: f})
	}
	rows := askRows(hint, w, askRows(head, w, nil))
	rows = rows[:min(len(rows), full/2)]

	pre := c.ui.Surf
	if pre != nil && (pre.Grid == nil || pre.Grid.W != w || pre.Grid.H != full) {
		pre = nil
	}
	g := layout.NewGrid(w, full) // a copy: a screen keeps its grid between frames
	over := make([]bool, w*full)
	text := layout.Rect{W: w, H: full}
	inputAt, at := 0, full
	if pre != nil {
		copy(g.Cells, pre.Grid.Cells)
		if len(pre.Over) == w*full {
			copy(over, pre.Over)
		}
		text = pre.Text
		if pre.InputAt > 0 && pre.InputAt <= full {
			inputAt, at = pre.InputAt, pre.InputAt
		}
	}
	y0 := max(at-len(rows), 0)
	if text.Y < at && text.Y+text.H > y0 {
		text.H = max(y0-text.Y, 1)
	}
	base := layout.Attr{FG: layout.Color{Kind: layout.ANSI, N: 0}, BG: layout.Color{Kind: layout.ANSI, N: 11}}
	button := gpcell.Chip(c.ui.Depth, gpcell.ChipFront)
	if c.ui.Depth < layout.Depth256 {
		base, button = layout.Attr{Reverse: true}, layout.Attr{Bold: true, Underline: true}
	}
	for i, row := range rows {
		y := y0 + i
		if y >= at {
			break
		}
		dtFill(g, 0, w, y, base)
		for x := range w {
			over[y*w+x] = true
		}
		x := 1
		for _, word := range row {
			a := base
			if word.button > 0 {
				a = button
			}
			x0 := x
			x = dtPut(g, x, y, w, word.text, a)
			if word.button > 0 && c.mouseOn {
				c.hits = append(c.hits, hitRegion{r: layout.Rect{X: x0, Y: y, W: x - x0, H: 1}, click: n.buttons[word.button-1].press})
			}
			x++
		}
	}
	c.ui.Surf = &ui.Surface{Grid: g, Text: text, Over: over, InputAt: inputAt}
}

// ---- screens that were not installed ----

// gpNotInstalled follows what this client tells a game of its packages: the first one of a
// connection that is refused or fails is explained.
func (c *Client) gpNotInstalled(s *Session, data []byte) {
	var m struct{ ID, State, Reason string }
	if json.Unmarshal(data, &m) != nil || m.State == mpkg.OfferRunning || m.State == "" {
		return
	}
	v := s.gpv
	if v == nil || v.refusalSaid || c.cfg.Headless {
		return
	}
	v.refusalSaid = true
	world := s.scriptWorld()
	name := s.World.Name
	again := "reconnect (/dc " + name + ", then /connect " + name + ")"
	if strings.HasPrefix(name, "(") { // an unnamed world: /connect host port made it
		again = "reconnect (/dc, then /connect " + s.World.Host + " " + s.World.Port + ")"
	}
	var how string
	switch {
	case c.gpPolicy(c.tfWorld(world)) == perm.PushNever:
		how = "this world takes none (gmcpplus_packages=never). To get them: /worldset " + name + " gmcpplus_packages=ask, then " + again + "."
	case strings.Contains(v.refusal, "not an https address") && !c.pkgManager().Developer():
		how = "the game serves them over plain http, which is taken only in developer mode and only from a game on this computer. To get them: /package developer on, then " + again + "."
	case strings.Contains(v.refusal, "switched it off"):
		how = "you switched " + m.ID + " off. To get them: /package enable " + m.ID + "."
	case strings.Contains(v.refusal, "declined"):
		how = "you said no. To be asked again, " + again + "."
	default:
		how = "the reason is above. To try again, " + again + "."
	}
	text := gpcell.Clean("% GMCP+: this game's screens are not installed: " + how)
	c.run.loop.Post(srcEngine, func() { c.gpSay(world, text) })
}
