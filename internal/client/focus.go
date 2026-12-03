// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
	"github.com/itsnotyoutoday/wpmu/internal/ui"
)

// Panel focus (waypointmu docs/design/13-ui-api.md, "Panel focus: the standard for every
// panel"): the world's input and every focusable panel form a ring, moved with /winnav. The keys
// (Ctrl-O, the Ctrl-X family) are ordinary TF bindings to /winnav in cairn-tf's cairn-kbbind.tf,
// loaded after tf-lib and before the user's files (cairn.go).

// focusRing lists the focusable places in order: the world's input first, then the panels.
func (c *Client) focusRing() []string {
	ring := []string{"world"}
	if c.dtv != nil {
		ring = append(ring, "devtools")
	}
	return ring
}

// focused is the place that has focus.
func (c *Client) focused() string {
	if c.dtv != nil && c.dtFocus {
		return "devtools"
	}
	return "world"
}

// panelFocus moves the focus to a place of the ring.
func (c *Client) panelFocus(target string) bool {
	switch target {
	case "world":
		c.dtFocus = false
	case "devtools":
		if c.dtv == nil {
			return false
		}
		c.dtFocus = true
	default:
		return false
	}
	c.badges = false
	c.afterTask()
	return true
}

// focusLabel is the focus as the status line shows it: "World w", "DevTools › Network".
func (c *Client) focusLabel() string {
	if c.focused() == "devtools" {
		return c.dtv.focusText()
	}
	if c.fg != nil {
		return "World " + c.fg.World.Name
	}
	return "World"
}

// panelName is a ring place's name and title for /winnav: "world" / "World mygame",
// "devtools" / "DevTools".
func (c *Client) panelTitle(p string) string {
	switch p {
	case "devtools":
		return "DevTools"
	}
	if c.fg != nil {
		return "World " + c.fg.World.Name
	}
	return "World"
}

// panelByRef finds a ring place by number (1 = the world) or by name or title.
func (c *Client) panelByRef(ref string) (string, bool) {
	ring := c.focusRing()
	if n, err := strconv.Atoi(ref); err == nil {
		if n >= 1 && n <= len(ring) {
			return ring[n-1], true
		}
		return "", false
	}
	for _, p := range ring {
		if strings.EqualFold(ref, p) || strings.EqualFold(ref, c.panelTitle(p)) {
			return p, true
		}
	}
	return "", false
}

// /winnav next|prev|left|right|up|down|goto <n|name>|close [panel]|world|focus [on|off|toggle]|
// hints|zoom|list|keys: move between panels (13-ui-api.md, "Panel focus"). The panel keys call it.
func (c *Client) cmdWinnav(_ *gtfparser.Interp, args string) gtfparser.Value {
	verb, rest, _ := strings.Cut(strings.TrimSpace(args), " ")
	verb, rest = strings.ToLower(verb), strings.TrimSpace(rest)
	ring := c.focusRing()
	at := 0
	for i, p := range ring {
		if p == c.focused() {
			at = i
		}
	}
	ok := true
	switch verb {
	case "next":
		ok = c.panelFocus(ring[(at+1)%len(ring)])
	case "prev", "previous":
		ok = c.panelFocus(ring[(at+len(ring)-1)%len(ring)])
	case "world":
		ok = c.panelFocus("world")
	case "right":
		// the DevTools panel is docked on the right of the world
		ok = c.focused() == "world" && c.dtv != nil && c.panelFocus("devtools")
	case "left":
		ok = c.focused() == "devtools" && c.panelFocus("world")
	case "up", "down":
		ok = false // no panel above or below yet
	case "goto":
		if strings.EqualFold(rest, "devtools") && c.dtv == nil && c.ui.Visual && !c.cfg.Headless {
			c.devtoolsOpen(dtConsole, true) // open and focus in one step
			break
		}
		p, found := c.panelByRef(rest)
		ok = found && c.panelFocus(p)
	case "close":
		p := c.focused()
		if rest != "" {
			var found bool
			if p, found = c.panelByRef(rest); !found {
				p = ""
			}
		}
		switch p {
		case "devtools":
			c.devtoolsClose()
		default:
			ok = false // the world's own pane never closes
		}
	case "numbers", "hints": // hints: the old name
		c.showBadges()
	case "focus":
		on := !c.focusMode()
		switch strings.ToLower(rest) {
		case "on":
			on = true
		case "off":
			on = false
		case "", "toggle":
		default:
			c.echoLine("% usage: /winnav focus [on|off|toggle]")
			return gtfparser.Int(0)
		}
		c.in.Exec("/set focus_mode=" + onOff(on))
		c.afterTask()
	case "resize":
		ok = c.resizePanel(rest)
	case "dock":
		if d, good := dockArg(rest); good && c.dtv != nil {
			c.dtLay.Dock, c.dtLay.Size = d, 0
			saveDevtoolsLayout(c.cfg.HomeDir, c.dtLay)
			c.afterTask()
		} else {
			ok = false
		}
	case "float":
		if c.dtv != nil {
			c.dtLay.Dock = "float"
			saveDevtoolsLayout(c.cfg.HomeDir, c.dtLay)
			c.afterTask()
		} else {
			ok = false
		}
	case "mode":
		ok = c.enterWindowMode()
	case "menu":
		if c.dtv != nil {
			c.openPanelMenu()
			c.afterTask()
		} else {
			ok = false
		}
	case "zoom":
		if c.dtv == nil {
			ok = false
		} else {
			c.dtv.zoom = !c.dtv.zoom
			c.afterTask()
		}
	case "list":
		for i, p := range ring {
			mark := " "
			if p == c.focused() {
				mark = "*"
			}
			c.echoLine(fmt.Sprintf("%% %s %d  %-9s %s", mark, i+1, p, c.panelTitle(p)))
		}
	case "keys":
		// the bindings that run /winnav: cairn-tf's (cairn-kbbind.tf) and any of the user's
		n := 0
		for _, b := range c.in.Bindings() {
			if strings.Contains(b.Macro.Body, "/winnav") {
				c.echoLine(fmt.Sprintf("%% %-10s %s", gtfparser.AsciiToPrint(b.Seq), strings.TrimSpace(b.Macro.Body)))
				n++
			}
		}
		if n == 0 {
			c.echoLine(cairnMissingNote)
		}
	default:
		c.echoLine("% usage: /winnav next|prev|left|right|up|down|goto <n|name>|close [panel]|world|focus [on|off|toggle]|numbers|zoom|resize <+n|-n|N%|N>|dock <left|right|top|bottom>|float|mode|menu|list|keys")
		return gtfparser.Int(0)
	}
	if !ok {
		c.in.Exec("/beep")
	}
	return gtfparser.Bool(ok)
}

// focusMode is the %focus_mode setting: the focused panel is tinted.
func (c *Client) focusMode() bool {
	switch strings.ToLower(strings.TrimSpace(c.in.Var("focus_mode"))) {
	case "on", "1", "yes":
		return true
	}
	return false
}

// showBadges shows the panel numbers for about two seconds.
func (c *Client) showBadges() {
	c.badges = true
	c.badgeGen++
	gen := c.badgeGen
	time.AfterFunc(2*time.Second, func() {
		c.Post(func(*gtfparser.Interp) {
			if c.badges && c.badgeGen == gen {
				c.badges = false
				c.afterTask()
			}
		})
	})
	c.afterTask()
}

// badgeKey takes the key typed while the numbers show: a digit jumps there; anything else hides
// them, and Esc is used up doing it.
func (c *Client) badgeKey(s string) bool {
	if !c.badges {
		return false
	}
	c.badges = false
	c.afterTask()
	if len(s) == 1 && s[0] >= '1' && s[0] <= '9' {
		ring := c.focusRing()
		if n := int(s[0] - '0'); n <= len(ring) {
			c.panelFocus(ring[n-1])
		}
		return true
	}
	return s == "\x1b"
}

// drawBadges puts the panel numbers in the top-left corner of every panel: the world's output
// first, then the DevTools panel.
func (c *Client) drawBadges() {
	if !c.badges || !c.ui.Visual {
		return
	}
	w, h := c.ui.W, c.ui.OutRows()
	if w < 8 || h < 2 {
		return
	}
	sf := c.ui.Surf
	if sf == nil || sf.Grid == nil || sf.Grid.W != w || sf.Grid.H != h {
		sf = &ui.Surface{Grid: layout.NewGrid(w, h), Text: layout.Rect{W: w, H: h}}
		c.ui.Surf = sf
	}
	if len(sf.Over) != w*h {
		sf.Over = make([]bool, w*h)
	}
	badge := func(x int, n int) {
		a := layout.Attr{FG: dtBg, BG: dtFocusC, Bold: true}
		if c.ui.Depth < 256 {
			a = layout.Attr{Reverse: true, Bold: true}
		}
		for i, r := range " " + strconv.Itoa(n) + " " {
			sf.Grid.Set(x+i, 0, layout.Cell{R: r, A: a})
			sf.Over[x+i] = true
		}
	}
	badge(0, 1)
	if c.dtv != nil {
		r := c.dtPanelRect()
		if r.X == 0 && r.Y == 0 {
			badge(4, 2) // over the world's corner: beside its badge
		} else {
			badge(r.X, 2)
		}
	}
}

// focusStatus puts the focus at the right end of the status line while a panel is open:
// "[DevTools › Network]".
func (c *Client) focusStatus(rows [][]layout.Cell) {
	if c.dtv == nil || len(rows) == 0 {
		return
	}
	tag := "[" + c.focusLabel() + "]"
	row := rows[0]
	x := len(row) - cellWidth(tag)
	if x < 0 {
		return
	}
	a := layout.Attr{Bold: true}
	if len(row) > 0 {
		a = row[len(row)-1].A
		a.Bold = true
	}
	for _, r := range tag {
		if x < len(row) {
			row[x] = layout.Cell{R: r, A: a}
		}
		x += max(ui.RuneWidth(r), 1)
	}
}

// focusCursor puts the cursor where the focus is: in the bottom input line for the world, inside
// the panel otherwise, with the world's input line dimmed (13-ui-api.md, "Panel focus").
func (c *Client) focusCursor(u *ui.UI) {
	v := c.dtv
	u.InputAway = v != nil && c.dtFocus && u.Visual && u.Surf != nil
	if u.InputAway {
		u.Cursor = v.cursor
	}
}

// winnavAPI is wpmu.ui.focus(op, arg) for Lua and JavaScript: the /winnav operations. It returns
// the place that has focus afterwards, or for "list" the places ({n, id, title, focused}).
func (c *Client) winnavAPI(_ string, op, arg string) (any, error) {
	op = strings.ToLower(strings.TrimSpace(op))
	switch op {
	case "list":
		var out []any
		for i, p := range c.focusRing() {
			out = append(out, map[string]any{"n": i + 1, "id": p, "title": c.panelTitle(p), "focused": p == c.focused()})
		}
		return out, nil
	case "keys":
		return nil, fmt.Errorf("winnav keys is a command for people; use list")
	}
	if !c.cmdWinnav(c.in, strings.TrimSpace(op+" "+arg)).Truth() {
		return nil, fmt.Errorf("winnav %s: not possible here", op)
	}
	return c.focused(), nil
}

// cairnMissingNote is said once when panels are used and no key runs /winnav.
const cairnMissingNote = "% The panel keys (Ctrl-O, Ctrl-X o, Ctrl-X 0 ...) come with the cairn-tf library (cairn-kbbind.tf), which is not loaded; /winnav works without it."

// winnavBound reports whether any key binding runs /winnav (cairn-kbbind.tf, or the user's).
func (c *Client) winnavBound() bool {
	for _, b := range c.in.Bindings() {
		if strings.Contains(b.Macro.Body, "/winnav") {
			return true
		}
	}
	return false
}

// cairnNote says once, when a panel first opens, that its keys need cairn-tf.
func (c *Client) cairnNote() {
	if c.cairnNoted || c.winnavBound() {
		return
	}
	c.cairnNoted = true
	c.echoLine(cairnMissingNote)
}
