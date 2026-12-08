// SPDX-License-Identifier: GPL-3.0-or-later

package client

// widgetkeys.go: the widgets' short keys (a1, a2, ...). The engine gives and keeps them with the
// player's arrangement; here are whether the titles show them (/widget keys, /hints on|off) and
// how one is typed.

import (
	"maps"
	"slices"
	"strings"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ledger"
)

// gpKeysShown reports whether the titles show the keys: yes, unless the player turned it off.
func (c *Client) gpKeysShown() bool {
	if c.gp.keys == nil {
		on := ledger.Open(dataDirFor(c.cfg.HomeDir)).String(ledger.TUI, "widget_keys") != "off"
		c.gp.keys = &on
	}
	return *c.gp.keys
}

func (c *Client) gpSetKeys(on bool) {
	c.gp.keys = &on
	v := "on"
	if !on {
		v = "off"
	}
	if err := ledger.Open(dataDirFor(c.cfg.HomeDir)).Set(ledger.TUI, []string{"widget_keys"}, v); err != nil {
		c.out("% /widget: the choice could not be kept: " + err.Error())
	}
	c.scheduleRender()
}

// gpWidgetKeys is the key of each widget of a session's game, by id.
func (c *Client) gpWidgetKeys(s *Session) map[string]string {
	keys, err := s.gpv.world.Keys()
	if err != nil {
		c.gpError(s, err)
	}
	return keys
}

// gpKeyed is the id of the widget with a key, in either case; "": no widget has it.
func gpKeyed(keys map[string]string, typed string) string {
	for _, id := range slices.Sorted(maps.Keys(keys)) {
		if strings.EqualFold(keys[id], typed) {
			return id
		}
	}
	return ""
}

// gpPickerJump takes a key typed in the picker (a letter, then digits) and moves to its widget.
// s, p, v and q keep their own meaning.
func (c *Client) gpPickerJump(p *gpPicker, list []gplus.WidgetInfo, raw string) bool {
	typed := ""
	if len(raw) == 1 {
		b := raw[0] | 0x20
		switch {
		case b >= 'a' && b <= 'z' && !strings.ContainsRune("spvq", rune(b)):
			typed = string(rune(b))
		case raw[0] >= '0' && raw[0] <= '9' && p.typed != "":
			typed = p.typed + raw
		}
	}
	p.typed = typed
	if typed == "" {
		return false
	}
	keys := c.gpWidgetKeys(p.s)
	for i, x := range list {
		if strings.EqualFold(keys[x.ID], typed) {
			p.sel = i
		}
	}
	return true
}
