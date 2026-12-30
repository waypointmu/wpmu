// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package ui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/readerfilter"
)

// UI composes the whole display: output window, status line(s), input window
// and docked panels. It is not safe for concurrent use; the client drives it
// from one goroutine.
type UI struct {
	term Terminal
	W, H int

	Depth  layout.Depth
	Visual bool
	// Reader is the screen-reader screen (reader.go): append-only output, no redraw, no cursor
	// addressing, plain text. It is drawn instead of both the visual and the non-visual screen.
	Reader bool
	// RCollapse, in the reader screen, holds back a line that repeats the one before and says how often.
	RCollapse bool
	// RFilter is how much of a line the reader screen rewrites (internal/readerfilter).
	RFilter readerfilter.Level
	ISize   int // input window height (tf: isize)
	StatH   int // status lines (tf: status_height)
	// ClearDone and ClearFull are tf's %cleardone and %clearfull: the input window is emptied when a line is
	// entered, or when the lines kept in it fill it, instead of scrolling them up.
	ClearDone, ClearFull bool
	Wrap                 WrapConfig

	Scr *Screen
	// MoreOn, if set, reports whether output pages (tf's %more); AddLine applies it to the
	// screen before each line, so paging follows the setting before any repaint.
	MoreOn func() bool
	In     *Input // the built-in editor (used when Ed is nil; tests)
	// Ed supplies the input line; a client that owns the editor elsewhere
	// (the engine's InputBuffer) plugs it in here.
	Ed     Editor
	Hidden bool // do not echo typed text (password mode)
	// Contrast lifts game text that would not show on the terminal's background (contrast.go).
	Contrast layout.Contrast
	contrast contrastCache
	// InputAway marks that a panel has the focus (DevTools' console has its own input line): the
	// world's input line is drawn dim and the cursor goes to Cursor instead.
	InputAway bool
	Cursor    [2]int // x, y of the cursor while InputAway
	// Sel is wpmu's own text selection (selection.go in the client): drawn reversed.
	Sel Selection

	last     *grid // the screen as last composed (for the selection's text)
	rowOwner []int // per screen row of the output: its scrollback logical line, -1 when none
	// HiLink is the MXP/Pueblo link selected with the link key (drawn reversed), 0 = none.
	HiLink uint32
	Prompt string // text shown before the input
	// PromptCells is the same prompt with its colours and attributes (the server's @prompt text is ANSI);
	// when set and equal to Prompt it is drawn instead of the plain text.
	PromptCells []layout.Cell

	status [][]layout.Cell
	old    []string // lines already entered, shown above the current one in the input window

	Layout   *layout.Layout
	Resolver layout.Resolver
	// Surf, when set (and sized for the current output area), is a drawn screen
	// that replaces the docked panels: its grid is painted first and the scrollback is drawn on
	// top inside Surf.Text, so the text pane is never covered.
	Surf *Surface
	// PagerPrompt, when set, is a pager's question ("(press space to continue or esc to cancel)"): it takes the output window's last
	// row, under the text, and the cursor waits at its end instead of in the input window.
	PagerPrompt string
	// Busy, when set, is the busy indicator's line (busy.go): it takes a row at the bottom of the
	// output window, above the pager's prompt, and is never part of the scrollback.
	Busy string
	// Overlay is drawn over everything (overlay.go); nil when none is open.
	Overlay *Overlay
	// OverlayAt is where the overlay was last drawn (for the mouse).
	OverlayAt layout.Rect
	frame     layout.Frame

	shadow   []layout.Cell
	shW      int
	shH      int
	curX     int
	curY     int
	needFull bool
	inputAt  int // Surface.InputAt of the last composed frame
	images   []shownImage

	// non-visual mode bookkeeping
	nvPrinted int
	nvScr     *Screen
	swScr     *Screen // the screen last switched to, and how far it was then (SetScreen)
	swVis     int
	hideAll   int      // physical lines hidden by dokey clear
	nvQueue   []nvItem // lines entered in non-visual mode, printed in order with the output
	rd        readerState
	painted   bool // a Render has run
	// Cursor position after the last render (for tests).
	CursorX, CursorY int
}

// Surface is a drawn screen around the text pane (see UI.Surf).
type Surface struct {
	Grid *layout.Grid // OutRows rows, full width; the Text rectangle is blank in it
	Text layout.Rect  // where the scrollback goes
	// Over, when set (one flag per Grid cell), marks cells painted again after the scrollback: a
	// layer over the game text (Mudlet's labels and miniconsoles, mudletui.go).
	Over []bool
	// InputAt, when positive, is the row of Grid before which the status line and the input
	// window are shown, so that they stay with a text pane the screen continues below. The
	// client keeps working in the usual coordinates (output window, status, input); only what is
	// on the terminal moves (see UI.AtCell).
	InputAt int
	// Images are pictures over cells of Grid, for a terminal that shows images (image.go).
	Images []SurfaceImage
}

// row is where a row of the usual arrangement is shown on the terminal.
func (u *UI) row(y int) int {
	at, out := u.inputAt, u.OutRows()
	switch {
	case at <= 0 || y < at:
		return y
	case y >= out:
		return at + y - out
	}
	return y + u.H - out
}

// AtCell turns a cell of the terminal (a mouse report) into the usual arrangement's.
func (u *UI) AtCell(x, y int) (int, int) {
	at, out := u.inputAt, u.OutRows()
	block := u.H - out
	if o := u.OverlayAt; at <= 0 || y < at || u.Overlay != nil && x >= o.X && x < o.X+o.W && y >= o.Y && y < o.Y+o.H {
		return x, y
	}
	if y < at+block {
		return x, out + y - at
	}
	return x, y - block
}

func (u *UI) surface() *Surface {
	if u.Surf != nil && u.Visual && u.Surf.Grid != nil && u.Surf.Grid.W == u.W && u.Surf.Grid.H == u.OutRows() && u.Surf.Text.W > 0 {
		return u.Surf
	}
	return nil
}

// Editor is the input line the UI displays.
type Editor interface {
	Text() string
	Cursor() int // byte offset
}

func (u *UI) editor() Editor {
	if u.Ed != nil {
		return u.Ed
	}
	return u.In
}

// New creates a UI drawing on term.
func New(term Terminal) *UI {
	w, h := term.Size()
	u := &UI{term: term, W: w, H: h, Depth: layout.Depth256, Visual: true, ISize: 3, StatH: 1, In: NewInput(), needFull: true}
	u.Wrap = WrapConfig{Wrap: true, Space: 4, Punct: 10}
	u.Scr = NewScreen("", 20000)
	return u
}

// Size returns the terminal size the UI believes in.
func (u *UI) Size() (int, int) { return u.W, u.H }

// OutRows is the height of the output window (tf: winlines()).
func (u *UI) OutRows() int {
	if !u.Visual {
		return u.H - 1
	}
	return max(u.H-u.StatH-u.ISize, 1)
}

// MainRect is the output region after docking panels.
func (u *UI) MainRect() layout.Rect {
	if f := u.computeFrame(); f.Main.W > 0 {
		return f.Main
	}
	return layout.Rect{X: 0, Y: 0, W: u.W, H: u.OutRows()}
}

// Winlines is the number of lines of the output window.
func (u *UI) Winlines() int { return u.MainRect().H }

func (u *UI) computeFrame() layout.Frame {
	if sf := u.surface(); sf != nil {
		return layout.Frame{W: u.W, H: u.OutRows(), Main: sf.Text}
	}
	if u.Layout == nil || !u.Visual || len(u.Layout.Panels()) == 0 {
		return layout.Frame{W: u.W, H: u.OutRows(), Main: layout.Rect{W: u.W, H: u.OutRows()}}
	}
	return u.Layout.Compute(u.W, u.OutRows(), u.Resolver)
}

// SetScreen shows another world's output.
func (u *UI) SetScreen(s *Screen) {
	if u.Scr != s {
		// Where the screen stood when it was switched to: a scrolling renderer (non-visual, reader)
		// starts from here, not from where the screen stands at the next render, which may be later.
		// A game's first lines can arrive between the switch (a /connect) and the render; counted
		// from the render they would never be written.
		u.swScr, u.swVis = s, s.vis
	}
	u.Scr = s
	u.needFull = true
}

// switchStart is the line a scrolling renderer starts from on a screen it has not been showing.
func (u *UI) switchStart(s *Screen) int {
	if u.swScr == s {
		u.swScr = nil
		return min(u.swVis, s.vis)
	}
	return s.vis
}

// SetStatus sets the status line rows (already laid out to the terminal width).
func (u *UI) SetStatus(rows [][]layout.Cell) { u.status = rows }

// SetVisual switches between visual and non-visual (scrolling) mode.
func (u *UI) SetVisual(v bool) {
	if u.Visual != v {
		u.Visual = v
		u.needFull = true
		u.nvScr = nil
	}
}

// SetReader switches the reader screen (reader.go). Turned on after the first paint it starts from what
// is on the screen now, so the scrollback is not written again; turned off it repaints.
func (u *UI) SetReader(on bool) {
	if u.Reader == on {
		return
	}
	u.Reader = on
	u.rd = readerState{}
	if on {
		if u.painted {
			u.nvScr, u.nvPrinted = u.Scr, u.Scr.vis
		}
		return
	}
	u.nvScr = nil
	u.needFull = true
}

// Resize re-reads the terminal size.
func (u *UI) Resize() {
	u.W, u.H = u.term.Size()
	u.needFull = true
}

// Redraw forces a full repaint at the next Render.
func (u *UI) Redraw() { u.needFull = true }

// Beep rings the terminal bell.
func (u *UI) Beep() { u.term.Write([]byte{7}) }

// Clear erases the output window (dokey clear).
func (u *UI) Clear() {
	u.Scr.vis = u.Scr.SB.Len()
	u.Scr.Paused = false
	u.hideAll = u.Scr.SB.Len()
	u.needFull = true
}

// AddLine appends a logical line to screen s (the foreground one is drawn).
func (u *UI) AddLine(s *Screen, cells []layout.Cell) {
	main := u.MainRect()
	s.rewrap(main.W, u.Wrap)
	if u.MoreOn != nil {
		s.More = u.MoreOn()
	}
	s.Add(cells, main.H)
	if s != u.Scr {
		s.Unseen++
	}
	if s.Tap != nil {
		s.Tap(cells)
	}
}

// Submit takes the built-in editor's line (see NoteSubmitted).
func (u *UI) Submit() string {
	hidden := u.Hidden
	line := u.In.Submit()
	if hidden {
		line = ""
	}
	u.NoteSubmitted(line)
	return line
}

// NoteSubmitted records that line was entered: it stays visible, scrolled up
// in the input window, as tf shows it, and the pager is re-armed.
func (u *UI) NoteSubmitted(line string) { u.NoteSubmittedAt(line, u.Scr.vis) }

// NoteSubmittedAt is NoteSubmitted for a line entered when the screen had
// shown `at` physical lines (output the line itself produced comes after it).
func (u *UI) NoteSubmittedAt(line string, at int) {
	if !u.Visual || u.Reader {
		u.nvQueue = append(u.nvQueue, nvItem{at: at, text: line})
	}
	if u.ClearDone {
		u.old = nil
		u.Scr.ResetCount(u.Winlines())
		return
	}
	if u.ClearFull && len(u.old)+1 >= u.ISize {
		u.old = nil
	}
	u.old = append(u.old, line)
	if len(u.old) > 64 {
		u.old = u.old[len(u.old)-64:]
	}
	u.Scr.ResetCount(u.Winlines())
}

// ---- composition ----

type nvItem struct {
	at   int // physical lines of output that precede it
	text string
}

type grid struct {
	w, h  int
	cells []layout.Cell
}

func newGrid(w, h int) *grid {
	g := &grid{w, h, make([]layout.Cell, w*h)}
	for i := range g.cells {
		g.cells[i].R = ' '
	}
	return g
}

func (g *grid) put(x, y int, c layout.Cell) {
	if x >= 0 && y >= 0 && x < g.w && y < g.h {
		g.cells[y*g.w+x] = c
	}
}

func (g *grid) putLine(x, y, maxw int, cells []layout.Cell) {
	for i, c := range cells {
		if i >= maxw {
			break
		}
		g.put(x+i, y, c)
	}
}

// inputRows lays out the input window: returns the rows (cells) and the
// cursor position inside the window.
func (u *UI) inputRows() ([][]layout.Cell, int, int) {
	w := max(u.W-1, 1) // tf wraps the input line one column short of the edge
	ph := []rune(u.Prompt)
	// cells as the output's: a double-width rune is followed by its filler, so that a column of
	// the grid is a column of the terminal; the prompt keeps its colours
	var text []layout.Cell
	if len(u.PromptCells) > 0 && StripCells(u.PromptCells) == u.Prompt {
		text = append(text, u.readable(u.PromptCells)...)
	} else {
		text = append(text, PlainCells(string(ph), layout.Attr{})...)
	}
	cur := len(text)
	if !u.Hidden {
		ed := u.editor()
		t := ed.Text()
		bc := min(max(ed.Cursor(), 0), len(t))
		text = append(text, PlainCells(t, layout.Attr{})...)
		cur += len(PlainCells(t[:bc], layout.Attr{}))
	}
	cur_rows, cy, cx := wrapInput(text, w, cur)
	var rows [][]layout.Cell
	for _, o := range u.old {
		oldRows, _, _ := wrapInput(PlainCells(o, layout.Attr{}), w, -1)
		rows = append(rows, oldRows...)
	}
	off := len(rows)
	rows = append(rows, cur_rows...)
	cy += off
	if len(rows) > u.ISize {
		// the end of the line, unless the cursor is further up a long one: then where it is
		drop := max(min(len(rows)-u.ISize, cy), 0)
		rows = rows[drop : drop+u.ISize]
		cy -= drop
	}
	if cy >= u.ISize {
		cy = u.ISize - 1
	}
	if cy < 0 {
		cy = 0
	}
	return rows, cx, cy
}

// wrapInput breaks the input window's text into rows of w columns, never between a double-width
// rune and its filler, and gives the row and column of cell cur (-1: there is no cursor).
func wrapInput(text []layout.Cell, w, cur int) (rows [][]layout.Cell, cy, cx int) {
	var row []layout.Cell
	for i := 0; i < len(text); {
		n := 1
		if i+1 < len(text) && text[i+1].R == 0 {
			n = 2
		}
		if len(row) > 0 && len(row)+n > w {
			rows, row = append(rows, row), nil
		}
		if cur >= i && cur < i+n {
			cy, cx = len(rows), len(row)
		}
		row = append(row, text[i:i+n]...)
		i += n
	}
	rows = append(rows, row)
	if cur == len(text) {
		cy, cx = len(rows)-1, len(row)
		if cx >= w { // the cursor just past a full row starts a fresh one
			rows, cy, cx = append(rows, nil), cy+1, 0
		}
	}
	return rows, cy, cx
}

func (u *UI) compose() (*grid, int, int) {
	g := newGrid(u.W, u.H)
	outRows := u.OutRows()
	f := u.computeFrame()
	main := f.Main
	if f.Main.W == 0 {
		main = layout.Rect{W: u.W, H: outRows}
	}
	if sf := u.surface(); sf != nil {
		for y := 0; y < sf.Grid.H; y++ {
			for x := 0; x < sf.Grid.W; x++ {
				g.put(x, y, sf.Grid.At(x, y))
			}
		}
	}
	s := u.Scr
	s.rewrap(main.W, u.Wrap)
	if len(u.rowOwner) != u.H {
		u.rowOwner = make([]int, u.H)
	}
	for i := range u.rowOwner {
		u.rowOwner[i] = -1
	}
	// output window: bottom-aligned physical lines [vis-n, vis), above the pager's prompt when one is up
	textH := main.H
	if u.PagerPrompt != "" && main.H > 1 {
		textH--
		g.putLine(main.X, main.Y+textH, main.W, PlainCells(u.PagerPrompt, layout.Attr{Bold: true}))
	}
	pagerY := main.Y + textH
	busy := u.Busy != "" && textH > 1
	if busy {
		textH--
	}
	n := max(min(s.vis-u.hideAll, textH), 0)
	ring := s.ring && textH > 3 && u.hideAll == 0
	if ring {
		// tf with scroll off: the window is a ring, filled from the bottom row, the two rows after the newest line blank
		n = max(min(n, textH-2, s.vis-s.ringBase), 0)
	}
	for i := range n {
		k := s.vis - n + i
		line := s.SB.Phys(k)
		if u.HiLink != 0 {
			line = highlightLink(line, u.HiLink)
		}
		line = u.readable(line)
		y := main.Y + textH - n + i
		if ring {
			y = main.Y + (k-s.ringBase+textH-1)%textH
		}
		g.putLine(main.X, y, main.W, line)
		if y >= 0 && y < len(u.rowOwner) {
			u.rowOwner[y] = s.SB.Owner(k)
		}
	}
	if sf := u.surface(); sf != nil && len(sf.Over) == sf.Grid.W*sf.Grid.H {
		for y := 0; y < sf.Grid.H; y++ {
			for x := 0; x < sf.Grid.W; x++ {
				if sf.Over[y*sf.Grid.W+x] {
					g.put(x, y, sf.Grid.At(x, y))
				}
			}
		}
	}
	if busy { // after the screen's own layers, so none covers it
		g.putLine(main.X, main.Y+textH, main.W, lineCells(u.Busy, main.W))
	}
	// status
	for r := 0; r < u.StatH && u.Visual; r++ {
		y := outRows + r
		if r < len(u.status) {
			g.putLine(0, y, u.W, u.status[r])
		}
	}
	// panels
	for _, p := range f.Panels { // (none while a Surface is shown)
		pg := u.Layout.Render(p.P, p.W, p.H, u.Resolver)
		for y := 0; y < pg.H; y++ {
			for x := 0; x < pg.W; x++ {
				g.put(p.X+x, p.Y+y, pg.At(x, y))
			}
		}
	}
	u.frame = f
	// input window
	rows, cx, cy := u.inputRows()
	top := u.H - u.ISize
	if !u.Visual {
		top = u.H - 1
		rows = rows[max(len(rows)-1, 0):]
		cy = 0
	}
	for i, r := range rows {
		if u.InputAway {
			r = append([]layout.Cell(nil), r...)
			for j := range r {
				r[j].A.Dim = true
			}
		}
		g.putLine(0, top+i, u.W, r)
	}
	u.inputAt = 0
	if sf := u.surface(); sf != nil && sf.InputAt >= sf.Text.Y+sf.Text.H && sf.InputAt < outRows {
		u.inputAt = sf.InputAt
	}
	if u.Overlay == nil {
		u.last = g
		u.Sel.paint(g)
	}
	if u.inputAt > 0 {
		moved := newGrid(u.W, u.H)
		for y := range u.H {
			copy(moved.cells[u.row(y)*u.W:][:u.W], g.cells[y*u.W:][:u.W])
		}
		g = moved
	}
	if ox, oy, ok := u.paintOverlay(g, u.row(top), cx); ok && u.Visual {
		return g, ox, oy
	}
	if u.InputAway && u.Visual {
		return g, u.Cursor[0], u.row(u.Cursor[1])
	}
	if u.PagerPrompt != "" && main.H > 1 {
		return g, min(main.X+utf8.RuneCountInString(u.PagerPrompt), main.X+main.W-1), pagerY
	}
	return g, cx, u.row(top + cy)
}

// Frame returns the last computed panel frame.
func (u *UI) Frame() layout.Frame { return u.frame }

// Render brings the terminal up to date.
func (u *UI) Render() {
	defer func() { u.painted = true }()
	if u.Reader {
		u.renderReader()
		return
	}
	if !u.Visual {
		u.renderNonVisual()
		return
	}
	g, cx, cy := u.compose()
	var b strings.Builder
	imgs := u.placeImages(g)
	if u.needFull || u.shW != u.W || u.shH != u.H || u.shadow == nil {
		u.dropImages(&b)
		b.WriteString("\x1b[0m\x1b[H\x1b[2J")
		u.shadow = newGrid(u.W, u.H).cells
		u.shW, u.shH = u.W, u.H
		u.needFull = false
	}
	b.WriteString("\x1b[?25l")
	u.retireImages(&b, imgs)
	cur := layout.Attr{}
	for y := 0; y < u.H; y++ {
		row := g.cells[y*u.W : (y+1)*u.W]
		old := u.shadow[y*u.W : (y+1)*u.W]
		first, last := -1, -1
		for x := 0; x < u.W; x++ {
			if row[x] != old[x] {
				if first < 0 {
					first = x
				}
				last = x
			}
		}
		if first < 0 {
			continue
		}
		// start on a wide cell's left half
		if first > 0 && row[first].R == 0 {
			first--
		}
		b.WriteString("\x1b[" + strconv.Itoa(y+1) + ";" + strconv.Itoa(first+1) + "H")
		for x := first; x <= last; x++ {
			c := row[x]
			if c.R == 0 {
				continue
			}
			if c.A != cur {
				b.WriteString(c.A.SGR(u.Depth))
				cur = c.A
			}
			b.WriteRune(c.R)
		}
		copy(old[first:last+1], row[first:last+1])
	}
	if cur != (layout.Attr{}) {
		b.WriteString("\x1b[0m")
	}
	u.drawImages(&b, imgs)
	b.WriteString("\x1b[" + strconv.Itoa(cy+1) + ";" + strconv.Itoa(cx+1) + "H\x1b[?25h")
	u.CursorX, u.CursorY = cx, cy
	u.term.Write([]byte(b.String()))
}

// renderNonVisual prints newly visible lines in the normal scrolling way and
// keeps the input line on the last row.
func (u *UI) renderNonVisual() {
	s := u.Scr
	s.rewrap(u.W, u.Wrap)
	var b strings.Builder
	if u.nvScr != s {
		first := u.nvScr == nil
		u.nvScr, u.nvPrinted = s, u.switchStart(s)
		if first {
			u.nvPrinted = 0
		}
		u.needFull = false
	}
	if u.needFull {
		b.WriteString("\x1b[0m\x1b[H\x1b[2J")
		u.nvPrinted = max(s.vis-(u.H-1), 0)
		u.needFull = false
	}
	b.WriteString("\r\x1b[K")
	flushQ := func(upto int) {
		for len(u.nvQueue) > 0 && u.nvQueue[0].at <= upto {
			b.WriteString(u.nvQueue[0].text + "\r\n")
			u.nvQueue = u.nvQueue[1:]
		}
	}
	for ; u.nvPrinted < s.vis; u.nvPrinted++ {
		flushQ(u.nvPrinted)
		cur := layout.Attr{}
		for _, c := range u.readable(s.SB.Phys(u.nvPrinted)) {
			if c.R == 0 {
				continue
			}
			if c.A != cur {
				b.WriteString(c.A.SGR(u.Depth))
				cur = c.A
			}
			b.WriteRune(c.R)
		}
		if cur != (layout.Attr{}) {
			b.WriteString("\x1b[0m")
		}
		b.WriteString("\r\n")
	}
	flushQ(s.vis)
	rows, cx, _ := u.inputRows()
	if u.PagerPrompt != "" {
		b.WriteString(u.PagerPrompt)
		cx = utf8.RuneCountInString(u.PagerPrompt)
	} else if len(rows) > 0 {
		last := rows[len(rows)-1]
		// the busy line shares the input's row, in front of it, only where both fit: a wrapped row
		// could not be cleared again
		if room := u.W - 2 - len(last); u.Busy != "" && room > 1 {
			busy := lineCells(u.Busy, room)
			for _, c := range busy {
				if c.R != 0 {
					b.WriteRune(c.R)
				}
			}
			b.WriteByte(' ')
			cx += len(busy) + 1
		}
		for _, c := range last {
			if c.R != 0 {
				b.WriteRune(c.R)
			}
		}
	}
	b.WriteString("\r")
	if cx > 0 {
		b.WriteString("\x1b[" + strconv.Itoa(cx) + "C")
	}
	u.CursorX, u.CursorY = cx, u.H-1
	u.term.Write([]byte(b.String()))
}

// highlightLink returns line with the cells of link id reversed (a copy only when it has any).
func highlightLink(line []layout.Cell, id uint32) []layout.Cell {
	var out []layout.Cell
	for i, c := range line {
		if c.L == id {
			if out == nil {
				out = append([]layout.Cell(nil), line...)
			}
			out[i].A.Reverse = !out[i].A.Reverse
		}
	}
	if out == nil {
		return line
	}
	return out
}
