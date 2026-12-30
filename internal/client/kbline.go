// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"strings"
	"unicode/utf8"

	"github.com/waypointmu/waypointmu/lang/tf"
)

// kbline.go: which line the player is submitting at the terminal's own keyboard. A few commands
// (/package yes, grant, developer on; /pair) act only when they are that line, so that no macro,
// trigger or script can give consent in the player's place.
//
// Scripts, links and completions can write the input line too, so the line counts only when
// everything on it came from the player's own keys: typed or pasted text, deletions, cursor keys
// and recall of a command the player entered before. The line is compared before and after every
// key; any other change taints it until it is empty again (or the player recalls an own command).

// inputGuard is the provenance of the input line.
type inputGuard struct {
	tainted bool
	text    string // the line and cursor as the player's last key left them
	cursor  int
	pending string          // the held-back prefix of a key sequence the player's keys left
	draft   string          // the player's own unfinished line while history is browsed
	entered map[string]bool // commands the player entered, for recall
}

// maxEntered bounds the commands remembered for recall.
const maxEntered = 2000

// KeyboardLine implements lang/tf Keyboard.
func (c *Client) KeyboardLine() string { return c.kbLine }

// UsedKeyboardLine: one typed line is one such command (lang/tf PlayerTyped).
func (c *Client) UsedKeyboardLine() { c.kbLine = "" }

// keyboardKeys takes what was read from the terminal, one key (or run of text) at a time.
func (c *Client) keyboardKeys(s string) {
	if c.rcAnswer(s) { // /remote's question is answered from here and nowhere else (remotectl.go)
		return
	}
	if strings.Contains(s, "\x1b[200~") { // a bracketed paste is taken whole
		c.playerKeys(s, func() { c.onKeys(s) })
		return
	}
	if !strings.HasPrefix(s, "\x1b[<") && !strings.HasPrefix(s, "\x1b[M") {
		defer func() { c.consent.typed = c.cfg.Now() }() // a dialog waits for a pause in typing
	}
	// several keys read at once (a paste, type-ahead) are no answer to a question's dialog
	if d := c.dlg; d != nil && d.single && s != "" && firstKey(s) < len(s) && !strings.HasPrefix(s, "\x1b[<") {
		c.playerKeys(s, func() { c.onKeys(s) })
		return
	}
	for s != "" {
		k := s[:firstKey(s)]
		s = s[len(k):]
		if k == "\r" || k == "\n" {
			c.playerEnter(k)
		} else {
			c.playerKeys(k, func() { c.onKeys(k) })
		}
	}
}

// firstKey is the length of the first key in s: a run of text, one control byte, or one escape
// sequence.
func firstKey(s string) int {
	if s[0] >= 0x20 && s[0] != 0x7f {
		n := 1
		for n < len(s) && s[n] >= 0x20 && s[n] != 0x7f {
			n++
		}
		return n
	}
	if s[0] != 0x1b || len(s) == 1 {
		return 1
	}
	switch s[1] {
	case '[':
		if len(s) > 2 && s[2] == 'M' { // an X10 mouse report: three more bytes
			return min(len(s), 6)
		}
		for n := 2; n < len(s); n++ {
			if s[n] >= 0x40 && s[n] <= 0x7e {
				return n + 1
			}
		}
		return len(s)
	case 'O':
		return min(len(s), 3)
	case 0x1b: // Alt with a key that is itself a sequence
		return 1 + firstKey(s[1:])
	}
	_, w := utf8.DecodeRuneInString(s[1:])
	return 1 + w
}

// guardBefore notes what changed since the player's last key.
func (c *Client) guardBefore() (text string, cursor int, pending string) {
	g, ib := &c.guard, c.in.Input()
	text, cursor, pending = ib.Text(), ib.Cursor(), c.in.PendingKeys()
	switch {
	case text == "":
		g.tainted = false
	case text != g.text || cursor != g.cursor:
		g.tainted = true
	}
	if pending != g.pending {
		pending = "" // not the player's
	}
	return text, cursor, pending
}

func (c *Client) guardAfter() {
	g, ib := &c.guard, c.in.Input()
	g.text, g.cursor, g.pending = ib.Text(), ib.Cursor(), c.in.PendingKeys()
	if g.text == "" {
		g.tainted = false
	}
}

// playerKeys runs f, which handles the player's key k, and judges what it did to the input line.
func (c *Client) playerKeys(k string, f func()) {
	t0, c0, pending := c.guardBefore()
	f()
	g := &c.guard
	if t1 := c.in.Input().Text(); t1 != t0 {
		switch key := pending + k; {
		case recallKeys[key]:
			if !g.tainted && !g.entered[t0] {
				g.draft = t0
			}
			g.tainted = !g.entered[t1] && t1 != g.draft
		case deleteKeys[key] && cut(t0, t1):
		case typedInto(key, t0, c0, t1):
		default:
			g.tainted = true
		}
	}
	c.guardAfter()
}

// playerEnter submits the line, which is the player's while the guard says so.
func (c *Client) playerEnter(k string) {
	t0, c0, pending := c.guardBefore()
	g := &c.guard
	mine := !g.tainted && pending == ""
	if mine {
		c.kbLine = t0
		c.choices.Typed(t0)
	}
	c.onKeys(k)
	c.kbLine = ""
	if mine && (k == "\r" || k == "\n") {
		c.ownLine(t0)
	}
	if ib := c.in.Input(); ib.Text() != t0 || ib.Cursor() != c0 { // the line was submitted
		if mine && strings.HasPrefix(t0, "/") {
			if g.entered == nil || len(g.entered) >= maxEntered {
				g.entered = map[string]bool{}
			}
			g.entered[t0] = true
		}
		g.draft = ""
		g.tainted = ib.Text() != "" // what is there now, the player did not put there
	}
	c.guardAfter()
}

// flushKeys gives up on a held-back key sequence; what it types is the player's when they left it.
func (c *Client) flushKeys() {
	if p := c.in.PendingKeys(); p != "" && p == c.guard.pending {
		c.guard.pending = "" // the keys are judged here, whole
		c.playerKeys(p, c.in.FlushKeys)
	} else {
		c.in.FlushKeys()
	}
	c.afterTask()
}

// recallKeys and deleteKeys are the terminal's bytes of TF's usual history and erase keys.
var recallKeys = map[string]bool{"\x10": true, "\x0e": true, "\x1b[A": true, "\x1b[B": true, "\x1bOA": true,
	"\x1bOB": true, "\x1bp": true, "\x1bn": true, "\x1b<": true, "\x1b>": true}

var deleteKeys = map[string]bool{"\x7f": true, "\b": true, "\x04": true, "\x1b[3~": true, "\x15": true, "\x0b": true,
	"\x17": true, "\x1bd": true, "\x1b\x7f": true, "\x1b\b": true}

// typedInto reports whether t1 is t0 with the text key typed (or pasted) at the cursor.
func typedInto(key string, t0 string, at int, t1 string) bool {
	key = strings.NewReplacer("\x1b[200~", "", "\x1b[201~", "").Replace(key)
	if key == "" || at < 0 || at > len(t0) || strings.ContainsFunc(key, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return false
	}
	head := t0[:at] + key
	if t1 == head+t0[at:] {
		return true
	}
	rest := t0[at:] // overwrite mode (%insert off)
	for range utf8.RuneCountInString(key) {
		_, w := utf8.DecodeRuneInString(rest)
		rest = rest[w:]
	}
	return t1 == head+rest
}

// cut reports whether t1 is t0 with one stretch taken out.
func cut(t0, t1 string) bool {
	n := len(t0) - len(t1)
	if n <= 0 {
		return false
	}
	for i := 0; i <= len(t1); i++ {
		if t0[:i] == t1[:i] && t0[i+n:] == t1[i:] {
			return true
		}
	}
	return false
}

// ---- the settings that say what a game or package may do (lang/tf choices.go) ----

// armChoices ends the start-up, before the first world's packages run: the values in force are the
// player's own.
func (c *Client) armChoices() {
	if c.choices.Armed() {
		return
	}
	for _, n := range tf.ChoiceNames() {
		c.choices.Set("", n, c.in.Var(n))
		for _, w := range c.ws.book.SettingWorlds() {
			if v, ok := c.ws.book.Setting(w, n); ok {
				c.choices.Set(w, n, v)
			}
		}
	}
	c.choices.Arm()
}

// guardedSetting is a world's value of one of those settings, as it is in force.
func (c *Client) guardedSetting(world, name string) string {
	c.armChoices()
	cur := c.in.Var(name)
	if v, ok := c.ws.book.Setting(world, name); ok && strings.TrimSpace(v) != "" {
		cur = v
	}
	v, held := c.choices.Effective(world, name, cur)
	if held {
		if k := world + " " + name + "=" + cur; !c.heldSaid[k] {
			if c.heldSaid == nil {
				c.heldSaid = map[string]bool{}
			}
			c.heldSaid[k] = true
			c.echoLine(tf.HeldNotice(name, strings.TrimSpace(cur), v))
		}
	}
	return v
}

// worldsetLoosens reports whether /worldset a would let a game or package do more than the player
// chose: a script may not write that to worldsets.tf.
func (c *Client) worldsetLoosens(worldName string, removed []string, pairs [][2]string) string {
	for _, p := range pairs {
		if n := strings.ToLower(p[0]); tf.Guarded(n) {
			if _, held := c.choices.Effective(worldName, n, p[1]); held {
				return n
			}
		}
	}
	for _, r := range removed {
		if n := strings.ToLower(r); tf.Guarded(n) {
			old, ok := c.ws.book.Setting(worldName, r)
			if !ok {
				continue
			}
			was, _ := c.choices.Effective(worldName, n, old)
			var probe tf.Choices
			probe.Set("", n, was)
			probe.Arm()
			if _, looser := probe.Effective("", n, c.in.Var(n)); looser {
				return n
			}
		}
	}
	return ""
}
