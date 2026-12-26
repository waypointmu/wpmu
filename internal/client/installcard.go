// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// installcard.go: an install's progress, a small box above the input line that takes no keys. It
// follows the engine's steps (mpkg/steps.go). No percentage is known, so the bar counts stages,
// and says so.

import (
	"fmt"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

const (
	cardFetch = iota // looking it and what it needs up, downloading, checking signatures
	cardAsk
	cardInstall
	cardStart
	cardStages
)

const (
	cardLinger = 3 * time.Second
	cardTick   = 120 * time.Millisecond
)

type installCard struct {
	name     string // the package's title and version ("" until known)
	stage    int    // the stage being worked on; cardStages: done
	detail   string // what that stage is at
	got, at  int    // packages of the plan, and how many are being installed
	failed   string
	on       bool
	until    time.Time // when a finished card goes away (zero: still working)
	ticking  bool
	worlds   []string
	finished bool
}

// pkgStep is mpkg.Options.Steps. The engine reports the steps of an install on the client
// goroutine, some just before work that holds it, so the card is painted at once.
func (c *Client) pkgStep(ev mpkg.StepEvent) {
	if !c.run.OnLoop() {
		c.Post(func(*gtfparser.Interp) { c.pkgStep(ev) })
		return
	}
	k := &c.card
	switch ev.Step {
	case mpkg.StepResolving:
		*k = installCard{on: true, ticking: k.ticking, name: gpcell.Clean(ev.Arg)}
		if i := strings.LastIndexAny(k.name, "/\\"); i >= 0 && mpkg.IsStdFile(k.name) {
			k.name = k.name[i+1:]
		}
	case mpkg.StepDownloaded:
		k.got++
		if !ev.Dependency {
			k.name = gpcell.Clean(strings.TrimSpace(nzs(ev.Title, ev.ID) + " " + ev.Version))
		}
	case mpkg.StepAsking:
		k.on, k.stage = true, cardAsk
	case mpkg.StepInstalling:
		k.on, k.stage = true, cardInstall
		k.at++
		k.detail = gpcell.Clean(ev.ID)
	case mpkg.StepActivating:
		k.on, k.stage = true, cardStart
		k.detail = gpcell.Clean(ev.Detail)
	case mpkg.StepDone:
		if !k.on || k.stage < cardAsk { // nothing was installed (it was there already): the output says so
			k.on = false
			break
		}
		k.stage, k.finished, k.detail = cardStages, true, gpcell.Clean(strings.TrimPrefix(ev.Detail, "% "))
		c.cardExpire()
	case mpkg.StepFailed:
		if !k.on {
			return
		}
		if k.stage <= cardAsk && strings.Contains(ev.Error, "was declined") {
			k.on = false // the player said no, and the output says so
			break
		}
		k.failed, k.finished = gpcell.Clean(ev.Error), true
		c.cardExpire()
	}
	c.paintNow()
}

func nzs(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func (c *Client) paintNow() {
	if c.run != nil && c.run.started.Load() {
		c.Render()
	}
}

func (c *Client) cardExpire() {
	linger := cardLinger
	if c.card.failed != "" {
		linger *= 2
	}
	c.card.until = c.cfg.Now().Add(linger)
	time.AfterFunc(linger+10*time.Millisecond, c.scheduleRender)
}

// pkgBusy shows the loading of a world's packages on the busy line.
func (c *Client) pkgBusy(_ string, ev mpkg.BusyEvent) {
	switch ev.Phase {
	case "begin":
		c.BusyBegin(ev.ID, ev.Label+"…", ev.Count)
	case "update":
		c.BusyUpdate(ev.ID, ev.N, "")
	default:
		c.BusyEnd(ev.ID)
	}
	if c.run.OnLoop() && c.run.started.Load() {
		c.BusyPaint()
	}
}

// cardShown says whether the card is to be drawn now (not under a question's dialog).
func (c *Client) cardShown() bool {
	k := &c.card
	if k.on && !k.until.IsZero() && !c.cfg.Now().Before(k.until) {
		k.on = false
	}
	return k.on && c.consent.dlg == nil && c.dialogCapable() && k.stage != cardAsk
}

// cardLines are the card's rows.
func (c *Client) cardLines(width int) []bodyLine {
	k := &c.card
	spin := ">"
	if !k.finished && c.term.caps.UTF8 && !strings.EqualFold(strings.TrimSpace(c.in.Var("reduced_motion")), "on") {
		frames := busyBraille
		if !c.term.caps.Glyphs.Braille {
			frames = busyASCII
		}
		spin = frames[int(c.cfg.Now().UnixNano()/int64(busyFrame))%len(frames)]
	}
	names := [cardStages]string{"Fetch and check the package", "Your permission", "Install", "Start it"}
	if k.stage == cardInstall && k.got > 1 {
		names[cardInstall] = fmt.Sprintf("Install %d of %d: %s", min(k.at, k.got), k.got, k.detail)
	}
	if k.stage == cardStart {
		names[cardStart] = "Start it in " + k.detail
	}
	var out []bodyLine
	for i, n := range names {
		l := bodyLine{text: "· " + n, a: cdDim}
		switch {
		case i < k.stage:
			l = bodyLine{text: "✓ " + n}
		case i == k.stage && k.failed != "":
			l = bodyLine{text: "✗ " + n, a: cdWarn}
		case i == k.stage:
			l = bodyLine{text: spin + " " + n, a: cdHead}
		}
		out = append(out, l)
	}
	const cells = 24
	fill := cells * k.stage / cardStages
	bar := "[" + strings.Repeat("█", fill) + strings.Repeat("░", cells-fill) + "]"
	switch {
	case k.failed != "":
		out = append(out, bodyLine{text: "Not installed: " + k.failed, a: cdWarn})
	case k.stage == cardStages:
		out = append(out, bodyLine{text: bar + " done"})
		if k.detail != "" {
			out = append(out, bodyLine{text: k.detail})
		}
	default:
		out = append(out, bodyLine{text: fmt.Sprintf("%s stage %d of %d", bar, k.stage+1, cardStages)})
	}
	return wrapBody(out, width)
}

// cardSyncSurface draws the card over the bottom of the output, at the right.
func (c *Client) cardSyncSurface() {
	w, full := c.ui.W, c.ui.OutRows()
	if !c.cardShown() {
		return
	}
	cw := min(56, w)
	lines := c.cardLines(cw - 4)
	ch := len(lines) + 2
	if ch > full {
		return
	}
	pre := c.ui.Surf
	if pre != nil && (pre.Grid == nil || pre.Grid.W != w || pre.Grid.H != full) {
		pre = nil
	}
	g := layout.NewGrid(w, full)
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
	gr := layout.NewGrid(cw, ch)
	box(gr, pickBorder)
	title := " Installing " + c.card.name + " "
	if c.card.finished && c.card.failed == "" {
		title = " " + c.card.name + " "
	}
	boxPut(gr, 2, 0, fitCells(title, cw-4), pickTitle)
	for i, l := range lines {
		boxPut(gr, 2+l.indent, 1+i, l.text, l.a)
	}
	x0, y0 := w-cw, max(at-ch, 0)
	for y := range ch {
		for x := range cw {
			g.Set(x0+x, y0+y, gr.Cells[y*cw+x])
			over[(y0+y)*w+x0+x] = true
		}
	}
	c.ui.Surf = &ui.Surface{Grid: g, Text: text, Over: over, InputAt: inputAt}
	if k := &c.card; !k.finished && !k.ticking {
		k.ticking = true
		time.AfterFunc(cardTick, func() {
			c.Post(func(*gtfparser.Interp) { c.card.ticking = false; c.scheduleRender() })
		})
	}
}

func fitCells(s string, width int) string {
	n := 0
	for i, r := range s {
		if n += max(ui.RuneWidth(r), 0); n > width {
			return s[:i]
		}
	}
	return s
}
