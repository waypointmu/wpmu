// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// buffer.go: the persistent scrollback (waypointmu bufstore; waypointmu
// docs/design/23-persistent-scrollback.md). Every line shown on a world's screen is recorded as
// an object (spans with colours, attributes and whole links; its kind; gagged lines flagged; the
// raw line when a hilite changed it), plus echoes and prompts for the displays, so that history
// survives /restart, a crash and, with %scrollback_restore, a normal quit and start.
//
// What is never recorded: a line typed while the game has echo off (a password), what is shown
// only to whoever ran a command (privateLine: pairing codes), what a remote tf.exec captures, and
// lines drawn back from the buffer itself.
//
// Settings: %scrollback_store (default on), %scrollback_restore (default on headless, off
// interactive), %scrollback_store_mb (the file's cap, default 256).

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/bufstore"
	"github.com/itsnotyoutoday/waypointmu/front/remote"
	"github.com/itsnotyoutoday/waypointmu/line"
	"github.com/itsnotyoutoday/waypointmu/swp/proto"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
	"github.com/itsnotyoutoday/wpmu/internal/ui"
)

const (
	bufMarkUnread = "unread:local" // the first line of a world the terminal had not seen at quit
	bufInputWorld = "*"            // the keyboard history is TinyFugue's, not a world's
	bufLines      = 20000          // a world screen's scrollback
)

type bufState struct {
	st        *bufstore.Store
	err       error         // why it could not open
	restoring bool          // drawing lines back: not recorded again
	raw       []layout.Cell // the game line as received, while showWorldLine draws it changed
	lastInput string        // the newest keyboard history line already stored
	mb        string        // %scrollback_store_mb last applied
}

// bufferPath is the buffer file in the data folder: one per kind of wpmu, so a headless squatter
// and an interactive wpmu on the same data folder each keep their own (each file is held by one
// process at a time).
func (c *Client) bufferPath() string {
	name := "wpmu.sqlite"
	if c.cfg.Headless {
		name = "headless.sqlite"
	}
	return filepath.Join(dataDir(c.cfg.HomeDir), "buffer", name)
}

// bufOpen opens the buffer when the configuration asks for it (Main does; tests and the
// compatibility gate do not). It runs in New, before a /restart's state takes over connections.
func (c *Client) bufOpen() {
	if !c.cfg.Buffer {
		return
	}
	st, err := bufstore.Open(c.bufferPath(), bufstore.Options{MaxLines: bufLines, Now: c.cfg.Now, Exclusive: true})
	if err != nil {
		c.bf.err = err
		if errors.Is(err, bufstore.ErrInUse) {
			c.echoLine("% scrollback: another wpmu keeps its history in " + c.bufferPath() + "; this one keeps none")
		}
		return
	}
	c.bf.st = st
	if in, err := st.Inputs(bufInputWorld, 1); err == nil && len(in) == 1 {
		c.bf.lastInput = in[0]
	}
}

func varDefault(v string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "":
		return def
	case "on", "1", "yes", "true":
		return true
	}
	return false
}

// bufOn reports whether lines are recorded now.
func (c *Client) bufOn() bool {
	return c.bf.st != nil && !c.bf.restoring && varDefault(c.in.Var("scrollback_store"), true)
}

// bufRestoreOn is %scrollback_restore: on by default for a headless wpmu (a squatter's displays
// want the history), off for a terminal (TinyFugue starts clean) until the owner decides.
func (c *Client) bufRestoreOn() bool {
	return c.bf.st != nil && varDefault(c.in.Var("scrollback_restore"), c.cfg.Headless)
}

// bufLimits applies %scrollback_store_mb when it changed.
func (c *Client) bufLimits() {
	if c.bf.st == nil {
		return
	}
	v := strings.TrimSpace(c.in.Var("scrollback_store_mb"))
	if v == c.bf.mb {
		return
	}
	c.bf.mb = v
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		c.bf.st.SetLimits(0, int64(n)<<20)
	} else if v == "" {
		c.bf.st.SetLimits(0, bufstore.DefaultMaxBytes)
	}
}

// bufWorld is the world a screen belongs to ("" for the base screen and any other).
func (c *Client) bufWorld(scr *ui.Screen) string {
	if scr == nil || scr.Name == "" || c.wscreens[scr.Name] != scr {
		return ""
	}
	return scr.Name
}

// bufLine records a line shown on a screen (from addLine).
func (c *Client) bufLine(scr *ui.Screen, cells []layout.Cell) {
	if !c.bufOn() || c.noTap {
		return
	}
	w := c.bufWorld(scr)
	if w == "" {
		return
	}
	k := bufstore.System
	switch {
	case c.tapGame:
		k = bufstore.Game
	case c.inLine:
		k = bufstore.Script
	}
	rec := bufstore.Record{World: w, Kind: k, Spans: c.lineSpans(cells)}
	if k == bufstore.Game && c.bf.raw != nil && !sameCells(c.bf.raw, cells) {
		rec.Raw = c.lineSpans(c.bf.raw)
	}
	if s := c.sessions[w]; s != nil {
		rec.Session = s.squatID
	}
	c.bf.st.Append(rec)
}

// bufGagged records a game line that was received and not shown.
func (c *Client) bufGagged(s *Session, cells []layout.Cell) {
	if c.bufOn() {
		c.bf.st.Append(bufstore.Record{World: s.World.Name, Kind: bufstore.Game, Spans: c.lineSpans(cells), Gagged: true, Session: s.squatID})
	}
}

// bufEcho records a line sent to the game, unless the game has echo off (a password).
func (c *Client) bufEcho(s *Session, text string) {
	if !c.bufOn() || !c.in.LocalEcho(s.World.Name) {
		return
	}
	rec := bufstore.Record{World: s.World.Name, Kind: bufstore.Echo, Spans: []line.Span{{Text: text}}, Session: s.squatID}
	if c.remoteSend {
		rec.Author = "remote"
	}
	c.bf.st.Append(rec)
}

// bufPrompt records a prompt.
func (c *Client) bufPrompt(s *Session, cells []layout.Cell) {
	if c.bufOn() && len(cells) > 0 {
		c.bf.st.Append(bufstore.Record{World: s.World.Name, Kind: bufstore.Prompt, Spans: c.lineSpans(cells), Session: s.squatID})
	}
}

func sameCells(a, b []layout.Cell) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func lineColor(k layout.Color) line.Color {
	switch k.Kind {
	case layout.ANSI, layout.Indexed:
		return line.IndexColor(k.N)
	case layout.RGB:
		return line.RGBColor(uint32(k.R)<<16 | uint32(k.G)<<8 | uint32(k.B))
	}
	return line.Color{}
}

func bufCellColor(c line.Color) layout.Color {
	switch c.Kind {
	case line.Indexed:
		if c.Index < 16 {
			return layout.Color{Kind: layout.ANSI, N: c.Index}
		}
		return layout.Color{Kind: layout.Indexed, N: c.Index}
	case line.RGB:
		return layout.Color{Kind: layout.RGB, R: uint8(c.RGB >> 16), G: uint8(c.RGB >> 8), B: uint8(c.RGB)}
	}
	return layout.Color{}
}

func lineAttr(a layout.Attr) line.Attr {
	var out line.Attr
	for _, b := range []struct {
		on bool
		a  line.Attr
	}{{a.Bold, line.Bold}, {a.Dim, line.Dim}, {a.Italic, line.Italic}, {a.Underline, line.Underline}, {a.Reverse, line.Reverse}} {
		if b.on {
			out |= b.a
		}
	}
	return out
}

func cellAttr(sp line.Span) layout.Attr {
	return layout.Attr{FG: bufCellColor(sp.Fg), BG: bufCellColor(sp.Bg), Bold: sp.Attr&line.Bold != 0, Dim: sp.Attr&line.Dim != 0,
		Italic: sp.Attr&line.Italic != 0, Underline: sp.Attr&line.Underline != 0, Reverse: sp.Attr&line.Reverse != 0}
}

// lineSpans turns screen cells into the engine's spans, with each cell's link resolved to the
// whole link (MXP, Pueblo). A Mudlet link names Lua code, which a stored or forwarded line must
// never carry: it stays styled text.
func (c *Client) lineSpans(cells []layout.Cell) []line.Span {
	var out []line.Span
	var lastL uint32
	for _, cl := range cells {
		if cl.R == 0 {
			continue
		}
		if n := len(out); n > 0 && cl.L == lastL && cellAttr(out[n-1]) == cl.A {
			out[n-1].Text += string(cl.R)
			continue
		}
		sp := line.Span{Text: string(cl.R), Fg: lineColor(cl.A.FG), Bg: lineColor(cl.A.BG), Attr: lineAttr(cl.A)}
		if cl.L != 0 {
			if k, ok := c.mx.links[cl.L]; ok && k.mudletHref == "" {
				l := k.l
				sp.Link = &l
			}
		}
		lastL = cl.L
		out = append(out, sp)
	}
	return out
}

// cellsOf draws spans back as cells; links become live links of session s again.
func (c *Client) cellsOf(s *Session, spans []line.Span) []layout.Cell {
	var out []layout.Cell
	for _, sp := range spans {
		cells := ui.PlainCells(sp.Text, cellAttr(sp))
		if sp.Link != nil && s != nil {
			id := c.mxpAddLink(s, *sp.Link)
			for i := range cells {
				cells[i].L = id
			}
		}
		out = append(out, cells...)
	}
	return out
}

// bufRestoreScreen fills a new world screen from the buffer (%scrollback_restore): what the
// screen showed, as it showed it (gagged lines and prompts are not screen lines), then a dim
// separator. The lines are remembered for the squatter (bufSeedSquatter).
func (c *Client) bufRestoreScreen(s *Session) {
	if !c.bufRestoreOn() || s.scr.SB.Logical() > 0 {
		return
	}
	recs, err := c.bf.st.Tail(s.World.Name, bufLines)
	if err != nil || len(recs) == 0 {
		return
	}
	marks, _ := c.bf.st.Marks(s.World.Name)
	c.bf.restoring = true
	c.noTap = true // not to the squatter now: bufSeedSquatter seeds it with kinds and links
	defer func() { c.bf.restoring, c.noTap = false, false }()
	n, unseen := 0, 0
	var last time.Time
	for _, r := range recs {
		if r.Gagged && r.Kind == bufstore.Game {
			s.restored = append(s.restored, r) // not on this screen, but the game sent it: the displays get it
		}
		if r.Gagged || r.Kind == bufstore.Echo || r.Kind == bufstore.Prompt {
			continue
		}
		c.ui.AddLine(s.scr, c.cellsOf(s, r.Spans))
		s.restored = append(s.restored, r)
		if u := marks[bufMarkUnread]; u != 0 && r.Seq >= u {
			unseen++
		}
		n++
		last = r.Time
	}
	if n == 0 {
		return
	}
	note := fmt.Sprintf("--- restored %d line%s from %s ---", n, plural(n), last.Local().Format("2006-01-02 15:04"))
	c.ui.AddLine(s.scr, ui.PlainCells(note, layout.Attr{Dim: true}))
	s.scr.Unseen = unseen
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// bufSeedSquatter gives a new squatter session the lines its screen was restored with, so a
// display that attaches sees the history (once: a reconnect is a new connection). As live
// (squatGame, tapKind): the game's lines as the game sent them, gagged ones included; this wpmu's
// own text only with squatter_local=on.
func (c *Client) bufSeedSquatter(s *Session) {
	if s.squatID == "" || len(s.restored) == 0 {
		return
	}
	keepLocal := c.sq.sq.Config().Local
	for _, r := range s.restored {
		kind, spans := proto.KindGame, r.Spans
		if r.Kind == bufstore.Game {
			if r.Raw != nil {
				spans = r.Raw // the line as received, before a hilite or substitution
			}
		} else if keepLocal {
			kind = proto.KindSystem
		} else {
			continue
		}
		c.sq.sq.Line(s.squatID, kind, remote.ProtoSpans(spans), false, "")
	}
	s.restored = nil
}

// bufSave writes what the buffer must know before the process goes (quit, /restart): the
// keyboard history lines not stored yet, each world's unread position, then everything queued.
func (c *Client) bufSave() {
	st := c.bf.st
	if st == nil {
		return
	}
	if varDefault(c.in.Var("scrollback_store"), true) {
		hist := c.in.InputHistory()
		from := 0
		if c.bf.lastInput != "" {
			for i := len(hist) - 1; i >= 0; i-- {
				if hist[i] == c.bf.lastInput {
					from = i + 1
					break
				}
			}
		}
		for _, h := range hist[from:] {
			st.AddInput(bufInputWorld, h, false) // the keyboard history never holds an echo-off line
		}
		if len(hist) > 0 {
			c.bf.lastInput = hist[len(hist)-1]
		}
		for name, scr := range c.wscreens {
			if last := st.LastSeq(name); last > 0 {
				if scr.Unseen > 0 {
					st.SetMark(name, bufMarkUnread, last-uint64(scr.Unseen)+1)
				} else {
					st.DeleteMark(name, bufMarkUnread)
				}
			}
		}
	}
	if err := st.Flush(); err != nil {
		c.echoLine("% scrollback: " + err.Error())
	}
}

// bufRestoreInputs puts the stored keyboard history in /recall's input history at a normal start.
func (c *Client) bufRestoreInputs() {
	if !c.bufRestoreOn() {
		return
	}
	in, err := c.bf.st.Inputs(bufInputWorld, 1000)
	if err != nil {
		return
	}
	for _, l := range in {
		c.in.RecordInput(l)
	}
}

// bufClose saves and closes the buffer (Close).
func (c *Client) bufClose() {
	if c.bf.st == nil {
		return
	}
	c.bufSave()
	c.bf.st.Close()
	c.bf.st = nil
}

// cmdScrollback is /scrollback status|clear [world|-all]|export <world> <file> [text|ansi|ndjson].
func (c *Client) cmdScrollback(_ *gtfparser.Interp, args string) gtfparser.Value {
	f := strings.Fields(args)
	if len(f) == 0 {
		f = []string{"status"}
	}
	st := c.bf.st
	if st == nil {
		switch {
		case c.bf.err != nil:
			c.out("% scrollback: the buffer could not be opened: " + c.bf.err.Error())
		default:
			c.out("% scrollback: not kept (wpmu --no-buffer, or a build without a database)")
		}
		return gtfparser.Int(0)
	}
	switch f[0] {
	case "status":
		ws, total, err := st.Status()
		if err != nil {
			c.out("% scrollback: " + err.Error())
			return gtfparser.Int(0)
		}
		on := "on"
		if !varDefault(c.in.Var("scrollback_store"), true) {
			on = "off"
		}
		restore := "off"
		if c.bufRestoreOn() {
			restore = "on"
		}
		c.out(fmt.Sprintf("%% scrollback: %s, restore at start %s, %s of %s in %s", on, restore, mib(total), mib(c.bufCap()),
			c.bufferPath()))
		for _, w := range ws {
			name := w.World
			if name == bufInputWorld {
				name = "(keyboard history)"
			}
			if w.Lines == 0 {
				c.out(fmt.Sprintf("%%   %-20s %d input lines", name, w.Inputs))
				continue
			}
			c.out(fmt.Sprintf("%%   %-20s %6d lines %9s  %s .. %s", name, w.Lines, mib(w.Bytes),
				w.First.Local().Format("2006-01-02 15:04"), w.Last.Local().Format("2006-01-02 15:04")))
		}
		if err := st.Err(); err != nil {
			c.out("% scrollback: last write failed: " + err.Error())
		}
		return gtfparser.Int(1)
	case "clear":
		w := ""
		switch {
		case len(f) > 1 && f[1] == "-all":
		case len(f) > 1:
			w = f[1]
		case c.fg != nil:
			w = c.fg.World.Name
		default:
			c.out("% usage: /scrollback clear [world|-all]")
			return gtfparser.Int(0)
		}
		if err := st.Clear(w); err != nil {
			c.out("% scrollback: " + err.Error())
			return gtfparser.Int(0)
		}
		if w == "" {
			w = "every world"
		}
		c.out("% scrollback: cleared the stored history of " + w + " (the screen is unchanged)")
		return gtfparser.Int(1)
	case "export":
		if len(f) < 3 {
			c.out("% usage: /scrollback export <world> <file> [text|ansi|ndjson]")
			return gtfparser.Int(0)
		}
		format := bufstore.FormatText
		if len(f) > 3 {
			format = f[3]
		}
		switch format {
		case bufstore.FormatText, bufstore.FormatANSI, bufstore.FormatNDJSON:
		default:
			c.out("% scrollback: the format is text, ansi or ndjson")
			return gtfparser.Int(0)
		}
		path := f[2]
		if rest, ok := strings.CutPrefix(path, "~/"); ok {
			path = filepath.Join(c.cfg.HomeDir, rest)
		}
		fh, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			c.out("% scrollback: " + err.Error())
			return gtfparser.Int(0)
		}
		n, err := st.Export(fh, f[1], format)
		if cerr := fh.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			c.out("% scrollback: " + err.Error())
			return gtfparser.Int(0)
		}
		c.out(fmt.Sprintf("%% scrollback: %d lines of %s written to %s", n, f[1], path))
		return gtfparser.Int(1)
	}
	c.out("% usage: /scrollback status|clear [world|-all]|export <world> <file> [text|ansi|ndjson]")
	return gtfparser.Int(0)
}

func (c *Client) bufCap() int64 {
	if n, err := strconv.Atoi(strings.TrimSpace(c.in.Var("scrollback_store_mb"))); err == nil && n > 0 {
		return int64(n) << 20
	}
	return bufstore.DefaultMaxBytes
}

func mib(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
