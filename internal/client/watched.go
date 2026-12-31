// SPDX-License-Identifier: GPL-3.0-or-later

package client

// watched.go: whether anyone can see this terminal's screen. Drawings stand still while nobody
// can, and take up at the time it then is when somebody looks again. Only what is known counts: a
// window that merely lost the focus may well be in sight.

import (
	"os"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/tfe"
)

// shownTerminal is a terminal that knows whether anything shows what is written to it
// (detach_server.go: not while the client is in the background or stopped with Ctrl-Z).
type shownTerminal interface{ Shown() bool }

// shown reports whether there is a terminal that takes the screen. Displays attached to this
// wpmu (squatter, relay) draw their own and are not this screen's.
func (c *Client) shown() bool {
	if c.cfg.Headless {
		return false
	}
	t, ok := c.cfg.Term.(shownTerminal)
	return !ok || t.Shown()
}

// watched reports whether a moving drawing of the presentation would be seen.
func (c *Client) watched() bool {
	return c.shown() && !c.tmux.away && !(c.dtv != nil && c.dtv.zoom) // zoomed DevTools covers it all
}

// How often tmux is asked whether the pane is in sight, while something moves: seldom while it is,
// and soon enough after it went that coming back is not noticed. A key or a focus report answers
// at once.
const (
	tmuxSeenEvery = 5 * time.Second
	tmuxAwayEvery = time.Second
)

// tmuxWatch asks tmux, now and then, whether any of its clients has this pane in sight: none has
// when tmux is detached, another window is in front everywhere, or another pane is zoomed. It goes
// on for as long as the world in front has a moving drawing.
func (c *Client) tmuxWatch() {
	t := &c.tmux
	pane := os.Getenv("TMUX_PANE")
	if t.watching || !c.term.on || !inTmux() || pane == "" {
		return
	}
	t.watching = true
	every := tmuxSeenEvery
	if t.away {
		every = tmuxAwayEvery
	}
	time.AfterFunc(every, func() {
		var out string
		var err error
		if c.run.started.Load() {
			out, err = tmuxRun(nil, "display-message", "-p", "-t", pane, "#{window_active_clients} #{window_zoomed_flag} #{pane_active}")
		}
		c.Post(func(*tfe.Interp) {
			// an older tmux says nothing for what it does not know: in sight
			f := strings.Fields(out)
			away := err == nil && len(f) == 3 && (f[0] == "0" || f[1] == "1" && f[2] == "0")
			back := c.tmux.away && !away
			c.tmux.watching, c.tmux.away = false, away
			s := c.fg()
			switch {
			case s == nil || s.gpv == nil || !s.gpv.result.Animating || !c.shown():
				c.tmux.away = false
			case back:
				c.scheduleRender() // the frame of this moment, and the drawings move again
			default:
				c.tmuxWatch()
			}
		})
	})
}

// seen is a sign that the player is looking: a key or a focus report.
func (c *Client) seen() {
	if c.tmux.away {
		c.tmux.away = false
		c.scheduleRender()
	}
}
