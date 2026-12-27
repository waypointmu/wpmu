// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// The download of a game's packages (mpkg.Transfer): one line just above the status line with the package,
// a text bar and the bytes, and a short stage message in a gap of the status line. Nothing of the player's
// status fields is written over. A failure stays until /package retry or dismiss. A screen reader, and
// non-visual mode, get a line at the start and one at the end, and nothing that changes in between.

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
)

const transferLinger = 6 * time.Second

type transferView struct {
	mpkg.Transfer
	until time.Time // when a finished one goes away (zero: it stays)
	said  bool      // the start was said in words
}

// setTransfer is mpkg.Options.Transfer, on the client goroutine.
func (c *Client) setTransfer(t mpkg.Transfer) {
	if c.transfers == nil {
		c.transfers = map[string]*transferView{}
	}
	old := c.transfers[t.World]
	if t.Stage == mpkg.TransferIdle {
		delete(c.transfers, t.World)
		c.scheduleRender()
		return
	}
	v := &transferView{Transfer: t}
	if old != nil {
		v.said = old.said && old.Active() || old.said && old.Stage == mpkg.TransferWaiting
	}
	quiet := !c.ui.Visual || c.readerOn()
	switch t.Stage {
	case mpkg.TransferDownloading:
		if quiet && !v.said {
			v.said = true
			c.transferSay(t.World, "% Downloading the game's packages. /package cancel stops it.")
		}
	case mpkg.TransferInstalled, mpkg.TransferCancelled:
		v.until = c.cfg.Now().Add(transferLinger)
		if quiet || t.Stage == mpkg.TransferCancelled {
			c.transferSay(t.World, "% "+t.Message)
		}
		time.AfterFunc(transferLinger+10*time.Millisecond, func() { c.Post(func(*gtfparser.Interp) { c.scheduleRender() }) })
	case mpkg.TransferFailed:
		c.transferSay(t.World, "% "+t.Message+" /package retry tries again; /package dismiss clears this.")
	}
	c.transfers[t.World] = v
	c.scheduleRender()
}

func (c *Client) transferSay(world, text string) {
	scr := c.screenFor()
	if s := c.sess(world); s != nil {
		scr = s.scr
	}
	c.echoTo(scr, "", gpcell.Clean(text))
}

// transferShown is the download of the world in front, nil when there is nothing to show.
func (c *Client) transferShown() *transferView {
	s := c.fg()
	if s == nil {
		return nil
	}
	v := c.transfers[s.World.Name]
	if v == nil {
		v = c.transfers[s.scriptWorld()]
	}
	if v == nil || v.Stage == mpkg.TransferWaiting || !v.until.IsZero() && !c.cfg.Now().Before(v.until) {
		return nil
	}
	return v
}

// transferLine is the row above the status line ("" none).
func (c *Client) transferLine(width int) string {
	v := c.transferShown()
	if v == nil {
		return ""
	}
	// non-visual mode shares the input's row, and a reader hears every rewrite: the words only there
	if !c.ui.Visual || c.readerOn() {
		if v.Active() {
			return "[downloading packages]"
		}
		return ""
	}
	return transferText(v.Transfer, width)
}

// transferText fits a transfer into one row of width columns. The bytes, then the bar's length, then the
// name give way as the row narrows.
func transferText(t mpkg.Transfer, width int) string {
	switch t.Stage {
	case mpkg.TransferFailed:
		return fitCells(gpcell.Clean(t.Message)+"  /package retry | dismiss", width)
	case mpkg.TransferDownloading:
	default:
		s := gpcell.Clean(t.Message)
		if t.CanCancel {
			if more := s + "  /package cancel"; utf8.RuneCountInString(more) <= width {
				return more
			}
		}
		return fitCells(s, width)
	}
	name := gpcell.Clean(t.Name)
	count := fmt.Sprintf(" (%d/%d)", t.N, t.Of)
	size := transferBytes(t.Done)
	if t.Total > 0 {
		size += " / " + transferBytes(t.Total)
	}
	hint := "  /package cancel"
	bar := func(cells int) string {
		if t.Total <= 0 {
			return ""
		}
		fill := int(int64(cells) * t.Done / t.Total)
		return fmt.Sprintf(" [%s%s] %3d%%", strings.Repeat("#", fill), strings.Repeat(".", cells-fill), 100*t.Done/t.Total)
	}
	for _, try := range []string{
		name + count + bar(24) + "  " + size + hint,
		name + count + bar(20) + "  " + size,
		name + count + bar(10) + "  " + size,
		name + count + bar(10),
		count[1:] + bar(8),
	} {
		if utf8.RuneCountInString(try) <= width {
			return try
		}
	}
	return fitCells(count[1:]+bar(4), width)
}

func transferBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d B", n)
}

// transferStatus writes the stage into the longest gap of the status line's first row (its padding), and
// only there: with no gap wide enough the row above says it.
func (c *Client) transferStatus(rows [][]layout.Cell) {
	if v := c.transferShown(); v != nil && c.ui.Visual {
		c.transferStatusFor(v, rows)
	}
}

func (c *Client) transferStatusFor(v *transferView, rows [][]layout.Cell) {
	if len(rows) == 0 {
		return
	}
	word := map[string]string{
		mpkg.TransferConnecting: "connecting", mpkg.TransferDownloading: "downloading", mpkg.TransferRetrying: "retrying",
		mpkg.TransferChecking: "checking", mpkg.TransferInstalling: "installing", mpkg.TransferInstalled: "installed",
		mpkg.TransferFailed: "failed", mpkg.TransferCancelled: "cancelled",
	}[v.Stage]
	text := []rune(" pkg: " + word + " ")
	row := rows[0]
	best, bestLen, start := 0, 0, 0
	for i := 0; i <= len(row); i++ {
		if i < len(row) && (row[i].R == ' ' || row[i].R == '_') {
			continue
		}
		if i-start > bestLen {
			best, bestLen = start, i-start
		}
		start = i + 1
	}
	if bestLen < len(text)+2 {
		return
	}
	row = append([]layout.Cell(nil), row...)
	a := row[best].A
	a.Bold = true
	for i, r := range text {
		row[best+1+i] = layout.Cell{R: r, A: a}
	}
	rows[0] = row
}
