package client

// GNext.Sound in a terminal (SPEC.2 2.6.3, terminal fallback): wpmu plays no audio. With
// gmcpplus_bell on it asks for sound and rings the bell for the events that need attention.

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/gmcp/gnext"
)

func (c *Client) gpBellOn() bool {
	switch c.gpVar("gmcpplus_bell") {
	case "on", "1", "yes", "true":
		return !c.cfg.Headless
	}
	return false
}

// gpAttention reports whether a sound event, or a package's cue, asks for the player.
func gpAttention(name string) bool {
	parts := strings.Split(name, ".")
	last := parts[len(parts)-1]
	if last == "off" || last == "alert_off" {
		return false
	}
	return parts[0] == "alert" || slices.Contains([]string{"alert", "warning", "alarm", "notify"}, last)
}

// gpBell rings for an event, once a second at most. %beep off silences it, as for any bell.
func (c *Client) gpBell(event string) {
	if !c.gpBellOn() || !gpAttention(event) || time.Since(c.gp.belled) < time.Second {
		return
	}
	c.gp.belled = time.Now()
	c.bell()
}

// gpSoundListen follows a presented connection's GNext.Sound.Play.
func (c *Client) gpSoundListen(s *Session, name string) {
	s.gpv.offSound = c.gnextClient().OnMessage(name, "GNext.Sound.Play", func(raw json.RawMessage) {
		var m struct{ Event, Sound string }
		if json.Unmarshal(raw, &m) != nil {
			return
		}
		if m.Event == "" {
			m.Event = m.Sound
		}
		c.gpBell(m.Event)
	})
	c.gpSoundAsk(s, name)
}

// gpSoundAsk tells a world whether this connection has sound: with the bell off the terminal names
// GNext.Sound in the "unsupported" parts of GNext.Core.Client (SPEC.2 2.2.1), so the game is not asked
// to send sound it would only waste; with it on the part is not named. An attached world's GMCP is
// its relay's: gpAttachedCaps says it there.
func (c *Client) gpSoundAsk(s *Session, name string) {
	if s.remote != nil {
		return
	}
	if err := c.gnextClient().SetPart(name, gnext.PartSound, c.gpBellOn()); err != nil {
		c.devtoolsLog("", "warn", "gmcp+", name, err.Error())
	}
}
