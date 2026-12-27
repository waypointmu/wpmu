// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"os"
	"strings"

	"github.com/waypointmu/wpmu/internal/layout"
)

// Mouse support for panels (waypointmu docs/design/13-ui-api.md, "Panel focus"): a panel registers
// hit regions as it draws (clickable tabs, chips, rows, buttons, a divider to drag, a wheel to
// scroll), and every mouse report is tried against them, topmost first, before the older handlers
// (Mudlet windows, MXP links). Any future panel gets the same by registering regions.

// hitRegion is one clickable or scrollable part of the screen, in screen cells.
type hitRegion struct {
	r     layout.Rect
	click func()
	wheel func(dir int) // -1 up, 1 down
	drag  bool          // a divider: pressing starts a resize, motion resizes
}

func inRect(r layout.Rect, x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// mouseHit handles a report (SGR button code b at 0-based x, y): the divider drag, the wheel
// over a region, and a left press, which starts a selection or, released without moving, clicks
// what is under it. It reports whether the report was used.
func (c *Client) mouseHit(b, x, y int) bool {
	if c.dlg != nil { // a dialog is modal (dialog.go)
		c.dialogMouse(b, x, y)
		c.afterTask()
		return true
	}
	if c.gp.picker != nil { // modal too (widgetcmd.go)
		c.gpPickerMouse(b, x, y)
		c.afterTask()
		return true
	}
	if b == 0 {
		c.mui.entry.on = false // a press anywhere takes the keyboard out of a package's text box
	}
	if c.immMouse(b, x, y) { // the player's widgets beside a game's screen (immersive.go)
		c.afterTask()
		return true
	}
	if c.snapMouse(b, x, y, false) { // widgets (snapui.go)
		return true
	}
	if c.wmMouse(b, x, y, false) { // panel edges and titles (wmmouse.go)
		return true
	}
	if c.gpMouse(b, x, y, false) { // a GMCP+ widget carried between zones (gpdrag.go)
		c.afterTask()
		return true
	}
	if c.elMouse(b, x, y, false) { // scripts' element windows (wmel.go)
		return true
	}
	motion := b&32 != 0
	if motion && c.dragging && b&3 == 0 {
		switch c.dtLay.dock() {
		case "left":
			c.resizePanel(itoa(x))
		case "top":
			c.resizePanel(itoa(y))
		case "bottom":
			c.resizePanel(itoa(c.ui.OutRows() - y - 1))
		default:
			c.resizePanel(itoa(c.ui.W - x - 1))
		}
		return true
	}
	if motion {
		return b&3 == 0 && c.selDrag(x, y)
	}
	c.dragging = false
	var top *hitRegion
	for i := len(c.hits) - 1; i >= 0; i-- {
		if inRect(c.hits[i].r, x, y) {
			h := c.hits[i]
			if b&64 != 0 {
				if h.wheel == nil {
					continue
				}
				dir := -1
				if b&3 == 1 {
					dir = 1
				}
				h.wheel(dir)
				c.afterTask()
				return true
			}
			if h.drag || h.click != nil {
				top = &h
				break
			}
		}
	}
	if b&64 != 0 || b&3 != 0 {
		return false // the wheel elsewhere, other buttons: the older handlers
	}
	if top != nil && top.drag {
		c.dragging = true
		return true
	}
	if c.pmenu != nil && !c.pmenu.over(x, y) {
		c.pmenu = nil // a click outside the panel menu closes it
		c.afterTask()
	}
	c.selPress(x, y, top)
	if c.sel.clicks > 1 {
		return true
	}
	return true
}

// mouseRelease ends a press: a selection is copied, a click without moving clicks.
func (c *Client) mouseRelease(x, y int) {
	if c.dlg != nil {
		return // presses act at once in a dialog
	}
	if c.snap.drag != nil && c.snapMouse(0, x, y, true) {
		return
	}
	if c.wmMouse(0, x, y, true) || c.gpMouse(0, x, y, true) || c.elMouse(0, x, y, true) {
		return
	}
	if c.dragging {
		c.dragging = false
		return
	}
	if c.selRelease(x, y) {
		return
	}
	// a plain click on nothing of ours: what a click always did (links, Mudlet labels, focus)
	c.devtoolsClick(x, y)
	if !c.mudletClick(x, y) {
		c.mxpClick(x, y)
	}
	c.afterTask()
}

func itoa(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

// terminalName is the terminal wpmu runs in, as far as it can tell: the XTVERSION reply (which
// works over SSH too) or the environment. "" when unknown.
func (c *Client) terminalName() string {
	name := ""
	if c.term.on {
		name = c.term.caps.Term.Name
	}
	env := func(k string) string { return os.Getenv(k) }
	switch {
	case name != "":
	case env("TERM_PROGRAM") != "":
		name = env("TERM_PROGRAM")
	case env("KITTY_WINDOW_ID") != "" || env("TERM") == "xterm-kitty":
		name = "kitty"
	case env("WT_SESSION") != "":
		name = "Windows Terminal"
	case env("VTE_VERSION") != "":
		name = "VTE"
	case strings.HasPrefix(env("TERM"), "xterm"):
		name = "xterm"
	}
	if env("TMUX") != "" {
		name = "tmux (" + orStr(name, "unknown") + ")"
	} else if env("STY") != "" {
		name = "screen (" + orStr(name, "unknown") + ")"
	}
	return name
}

// selectionHint says how to select text with the terminal while mouse reports are on.
func (c *Client) selectionHint() string {
	n := strings.ToLower(c.terminalName())
	switch {
	case strings.HasPrefix(n, "tmux"):
		return "inside tmux, hold Option (iTerm) or Fn (Terminal.app) or Shift (most others) while dragging to select with the terminal"
	case strings.HasPrefix(n, "screen"):
		return "inside screen, select with screen's copy mode"
	case strings.Contains(n, "apple_terminal") || n == "terminal.app":
		return "to select text, hold Fn while dragging"
	case strings.Contains(n, "iterm"):
		return "to select text, hold Option while dragging"
	case strings.Contains(n, "kitty"), strings.Contains(n, "wezterm"), strings.Contains(n, "alacritty"),
		strings.Contains(n, "vte"), strings.Contains(n, "gnome"), strings.Contains(n, "windows terminal"),
		strings.Contains(n, "xterm"), strings.Contains(n, "ghostty"), strings.Contains(n, "konsole"),
		strings.Contains(n, "foot"):
		return "to select text, hold Shift while dragging"
	}
	return "to select text, hold Shift (or Option or Fn on macOS) while dragging"
}
