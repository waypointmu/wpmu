// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
	"github.com/itsnotyoutoday/wpmu/internal/ui"
)

type uiSelection = ui.Selection

// copyHook replaces the clipboard in tests.
var copyHook func(string) string

// wpmu's own text selection, while it has the mouse: a drag selects (inside the region it started
// in: the world's output or one panel), a double click a word, a triple click a line; the text is
// copied to the system clipboard on release. A click that does not move still clicks.

type selState struct {
	pressed  bool
	moved    bool
	at       [2]int
	region   layout.Rect
	hit      *hitRegion // what a plain click would run
	lastAt   time.Time
	lastPos  [2]int
	clicks   int
	lastText string // the last selection copied (/copy selection)
}

// selRegion is the region a point belongs to: a panel, or the world's output.
func (c *Client) selRegion(x, y int) layout.Rect {
	if c.dtv != nil {
		if r := c.dtPanelRect(); inRect(r, x, y) {
			return r
		}
	}
	if sf := c.ui.Surf; sf != nil {
		return sf.Text
	}
	return layout.Rect{W: c.ui.W, H: c.ui.OutRows()}
}

func clampTo(r layout.Rect, x, y int) [2]int {
	return [2]int{max(min(x, r.X+r.W-1), r.X), max(min(y, r.Y+r.H-1), r.Y)}
}

// selPress starts a possible selection (or click) at x, y.
func (c *Client) selPress(x, y int, hit *hitRegion) {
	s := &c.sel
	now := c.cfg.Now()
	if now.Sub(s.lastAt) < 400*time.Millisecond && s.lastPos == [2]int{x, y} {
		s.clicks++
	} else {
		s.clicks = 1
	}
	s.lastAt, s.lastPos = now, [2]int{x, y}
	s.pressed, s.moved, s.at, s.hit = true, false, [2]int{x, y}, hit
	s.region = c.selRegion(x, y)
	c.ui.Sel.On = false
	switch s.clicks {
	case 2: // a word
		row := c.ui.RowText(y, s.region.X, s.region.X+s.region.W-1)
		rs := []rune(row)
		i := x - s.region.X
		if i < 0 || i >= len(rs) || unicode.IsSpace(rs[i]) {
			return
		}
		a, b := i, i
		for a > 0 && !unicode.IsSpace(rs[a-1]) {
			a--
		}
		for b+1 < len(rs) && !unicode.IsSpace(rs[b+1]) {
			b++
		}
		c.selectAndCopy([2]int{s.region.X + a, y}, [2]int{s.region.X + b, y})
		s.pressed = false
	case 3: // the line (a wrapped output line whole)
		from, to := y, y
		if o := c.ui.RegionOwner(y); o >= 0 && s.region.X == 0 {
			for from > s.region.Y && c.ui.RegionOwner(from-1) == o {
				from--
			}
			for to < s.region.Y+s.region.H-1 && c.ui.RegionOwner(to+1) == o {
				to++
			}
		}
		c.selectAndCopy([2]int{s.region.X, from}, [2]int{s.region.X + s.region.W - 1, to})
		s.pressed = false
	}
}

// selDrag extends the selection; past the top or bottom of the world's output it scrolls.
func (c *Client) selDrag(x, y int) bool {
	s := &c.sel
	if !s.pressed {
		return false
	}
	if !s.moved && [2]int{x, y} == s.at {
		return true
	}
	s.moved = true
	r := s.region
	if c.dtv == nil || !inRect(c.dtPanelRect(), s.at[0], s.at[1]) {
		if y < r.Y {
			c.historyScroll(-1)
		} else if y >= r.Y+r.H {
			c.historyScroll(1)
		}
	}
	c.ui.Sel = c.uiSel(r, s.at, clampTo(r, x, y))
	c.scheduleRender()
	return true
}

// selRelease ends a drag (copying it) or runs the click it was.
func (c *Client) selRelease(x, y int) bool {
	s := &c.sel
	if !s.pressed {
		return false
	}
	s.pressed = false
	if s.moved {
		c.selectAndCopy(s.at, clampTo(s.region, x, y))
		return true
	}
	if s.hit != nil && s.hit.click != nil {
		s.hit.click()
		if c.dtv != nil && inRect(c.dtPanelRect(), x, y) {
			c.dtFocus = true
		}
		c.afterTask()
		return true
	}
	return false // a plain click: the older handlers (links, panel focus)
}

func (c *Client) uiSel(r layout.Rect, from, to [2]int) (sel uiSelection) {
	sel.On, sel.Region, sel.From, sel.To = true, r, from, to
	return sel
}

// selectAndCopy shows a selection and puts its text on the clipboard.
func (c *Client) selectAndCopy(from, to [2]int) {
	c.ui.Sel = c.uiSel(c.sel.region, from, to)
	c.scheduleRender()
	text := c.ui.SelectionText()
	if text == "" {
		return
	}
	c.sel.lastText = text
	path := c.copyText(text)
	if path == "none" {
		c.echoLine("% Nothing here can reach the clipboard; /set mouse=off gives the terminal its own selection back.")
	}
}

// copyText puts s on the system clipboard and says how: inside tmux through tmux (its paste buffer
// and, by OSC 52 from tmux, the attached terminal's clipboard: tmuxclip.go) and the local tool when
// not over SSH; elsewhere a local tool or the system clipboard when not over SSH; else OSC 52
// (wrapped for tmux or screen when inside one, and when allowed by %clipboard_osc52), else nothing.
// The way is in %wpmu_clipboard.
func (c *Client) copyText(s string) string {
	if copyHook != nil { // tests: never the real clipboard
		path := copyHook(s)
		c.in.SetVar("wpmu_clipboard", path)
		return path
	}
	var ways []string
	if !overSSH() {
		if winSetClipboardText(s) == nil {
			ways = append(ways, "windows")
		} else {
			_, set := clipTools()
			for _, args := range set {
				if _, err := runClip(args, []byte(s)); err == nil {
					ways = append(ways, args[0])
					break
				}
			}
		}
	}
	if inTmux() {
		c.tmuxClipHint()
		if tmuxCopy(s) {
			ways = append(ways, "tmux")
		}
	}
	if len(ways) == 0 && !strings.EqualFold(strings.TrimSpace(c.in.Var("clipboard_osc52")), "off") {
		if w, ok := c.cfg.Term.(io.Writer); ok && w != nil && len(s) <= 75000 {
			seq, way := osc52(s)
			_, _ = io.WriteString(w, seq)
			ways = append(ways, way)
		}
	}
	path := "none"
	if len(ways) > 0 {
		path = strings.Join(ways, " + ")
	}
	c.in.SetVar("wpmu_clipboard", path)
	return path
}

// /copy [lines N | selection | panel]: put text on the clipboard from the keyboard.
func (c *Client) cmdCopy(_ *gtfparser.Interp, args string) gtfparser.Value {
	what, rest, _ := strings.Cut(strings.TrimSpace(args), " ")
	var text string
	switch strings.ToLower(what) {
	case "", "selection":
		text = c.sel.lastText
		if t := c.ui.SelectionText(); t != "" {
			text = t
		}
	case "lines":
		n, err := strconv.Atoi(strings.TrimSpace(rest))
		if err != nil || n <= 0 {
			n = 1
		}
		sb := c.ui.Scr.SB
		var lines []string
		for i := max(sb.Logical()-n, 0); i < sb.Logical(); i++ {
			lines = append(lines, strings.TrimRight(sb.Text(i), " "))
		}
		text = strings.Join(lines, "\n")
	case "panel":
		if v := c.dtv; v != nil {
			var lines []string
			for _, r := range c.dtRows(v, 1<<20) {
				lines = append(lines, strings.Repeat("  ", r.depth)+r.text)
			}
			text = strings.Join(lines, "\n")
		}
	default:
		c.echoLine("% usage: /copy [lines N | selection | panel]")
		return gtfparser.Int(0)
	}
	if text == "" {
		c.echoLine("% /copy: nothing to copy.")
		return gtfparser.Int(0)
	}
	path := c.copyText(text)
	if path == "none" {
		c.echoLine("% /copy: no way to reach the clipboard here.")
		return gtfparser.Int(0)
	}
	c.echoLine(fmt.Sprintf("%% Copied %d characters (%s).", len([]rune(text)), path))
	return gtfparser.Int(1)
}

// scriptClipboard is wpmu.clipboard.set for Lua: the player's own scripts (the console, files
// loaded with /loadlua) may write the clipboard; a package needs the player's consent.
func (c *Client) scriptClipboard(owner, _ string, text string) error {
	if owner != "console" && !strings.HasSuffix(owner, ".lua") {
		return fmt.Errorf("permission: a package may not write to the clipboard without your consent")
	}
	return c.clipFromScript(text)
}

func (c *Client) clipFromScript(text string) error {
	if c.copyText(text) == "none" {
		return fmt.Errorf("no way to reach the clipboard here")
	}
	return nil
}
