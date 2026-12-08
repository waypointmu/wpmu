// SPDX-License-Identifier: GPL-3.0-or-later

package client

import "strings"

// kbline.go: which line the player is submitting at the terminal's own keyboard. A few commands
// (/package yes, grant, developer on; /remote) act only when they are that line, so that no
// macro, trigger or script can give consent in the player's place.

// KeyboardLine implements lang/tf Keyboard.
func (c *Client) KeyboardLine() string { return c.kbLine }

// keyboardKeys takes what was read from the terminal. Each Enter is handled on its own, with the
// line it submits noted while it runs.
func (c *Client) keyboardKeys(s string) {
	if strings.Contains(s, "\x1b[200~") { // a bracketed paste is taken whole
		c.onKeys(s)
		return
	}
	for {
		i := strings.IndexAny(s, "\r\n")
		if i < 0 || i > 0 && s[i-1] == '\x1b' {
			if s != "" {
				c.onKeys(s)
			}
			return
		}
		if i > 0 {
			c.onKeys(s[:i])
		}
		c.kbLine = c.in.Input().Text()
		c.onKeys(s[i : i+1])
		c.kbLine = ""
		s = s[i+1:]
	}
}
