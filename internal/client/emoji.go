// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/emoji"
	gnet "github.com/waypointmu/waypointmu/net"
)

// emoji.go is emoji shortcodes on the input line (docs/design/18-input-emoji-speech.md, A4): Tab
// completes `:sm`, and /emoji lists emoji. Only typed input changes; nothing is converted when a
// line is sent. The setting is the TF variable emoji (default on) and /worldset <world> emoji=.

const (
	emojiVar     = "emoji"
	emojitypeVar = "emojitype" // typed emoticons become emoji (on unless set off)
)

// emojiState is the client's emoji input state (Client.emo).
type emojiState struct {
	undo      *emoticonUndo // the last emoticon conversion, for Backspace
	picker    *emojiPicker  // the ^X e picker, while open (emojipick.go)
	recent    []string      // emoji picked this session, newest first
	sug       *emojiSuggest // the shortcode list above the input line, while shown (emojisuggest.go)
	dismissed int           // the word whose list Escape closed (its ':' offset)
}

// emoticonUndo restores the typed text when Backspace follows a conversion at once.
type emoticonUndo struct {
	after     string
	afterCur  int
	before    string
	beforeCur int
}

// emojiWorld reports whether the input line offers emoji now, and why not.
func (c *Client) emojiWorld() (bool, string) {
	on := !isOff(c.in.Var(emojiVar))
	if c.fg() != nil {
		if v, set := c.ws.book.SettingBool(c.fg().World.Name, emojiVar); set {
			on = v
		}
	}
	if !on {
		return false, "emoji are off (/set emoji=on, or /worldset)"
	}
	if c.fg() == nil {
		return true, ""
	}
	if c.fg().conn != nil {
		if !c.fg().conn.UTF8() {
			return false, "this world's text is not UTF-8 (" + c.fg().conn.Charset() + "): emoji would arrive as ?"
		}
		return true, ""
	}
	if !gnet.CharsetIsUTF8(c.fg().World.Charset) {
		return false, "this world's text is not UTF-8 (" + c.fg().World.Charset + "): emoji would arrive as ?"
	}
	return true, ""
}

func isOff(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "off", "0", "no", "false":
		return true
	}
	return false
}

// emojiTab completes a shortcode before the cursor when s is a lone Tab; true means it was used.
func (c *Client) emojiTab(s string) bool {
	if s != "\t" {
		return false
	}
	ib := c.in.Input()
	text, cur := ib.Text(), ib.Cursor()
	if _, _, ok := emoji.Word(text, cur, true); !ok {
		if !(cur > 0 && cur <= len(text) && text[cur-1] == ':') {
			return false
		}
		if _, _, ok := emoji.Word(text, cur-1, true); !ok {
			return false
		}
	}
	if ok, _ := c.emojiWorld(); !ok {
		return false // the Tab goes to TinyFugue as before; shortcodes stay literal
	}
	comp, ok := emoji.CompleteAt(text, cur, 10)
	if !ok {
		return false
	}
	if comp.Changed {
		ib.Set(comp.Text, comp.Cursor)
		c.scheduleRender()
		return true
	}
	if len(comp.Matches) > 0 {
		var b strings.Builder
		for i, m := range comp.Matches {
			if i > 0 {
				b.WriteString("  ")
			}
			fmt.Fprintf(&b, "%s :%s:", m.Emoji.Char, m.Code)
		}
		c.termNote(b.String()) // the input line's completions
	}
	return true // a shortcode word with no match: Tab does nothing rather than insert a tab
}

// /emoji [words] | /emoji -c <category> | /emoji pick
func (c *Client) cmdEmoji(in *gtfparser.Interp, args string) gtfparser.Value {
	args = strings.TrimSpace(args)
	if args == "pick" {
		return c.cmdEmojiPick(in) // emojipick.go
	}
	if ok, why := c.emojiWorld(); !ok && c.fg() != nil {
		c.echoLine("% " + why + ".")
	}
	if args == "" {
		c.echoLine("% Emoji categories (/emoji -c <category>): " + strings.Join(emoji.Categories(), ", ") + ".")
		c.echoLine("% Search with /emoji <words>; type :shortcode: or press Tab after :ab.")
		return gtfparser.Int(0)
	}
	var es []emoji.Emoji
	if rest, ok := strings.CutPrefix(args, "-c"); ok {
		want := strings.ToLower(strings.TrimSpace(rest))
		cat := ""
		for _, k := range emoji.Categories() {
			if strings.HasPrefix(strings.ToLower(k), want) {
				cat = k
				break
			}
		}
		if cat == "" || want == "" {
			c.echoLine("% /emoji: no category " + strings.TrimSpace(rest) + ".")
			return gtfparser.Int(0)
		}
		for _, e := range emoji.All() {
			if e.Category == cat {
				es = append(es, e)
			}
		}
	} else {
		es = emoji.Search(args, 0)
	}
	if len(es) == 0 {
		c.echoLine("% /emoji: nothing matches " + args + ".")
		return gtfparser.Int(0)
	}
	const most = 40
	for i, e := range es {
		if i == most {
			c.echoLine(fmt.Sprintf("%% ... and %d more: narrow the search.", len(es)-most))
			break
		}
		c.echoLine(fmt.Sprintf("%% %s :%s:  %s", e.Char, strings.Join(e.Codes, ": :"), e.Name))
	}
	return gtfparser.Int(int64(len(es)))
}

// /emojitype [on|off] sets or shows the emojitype variable. A /worldset value still wins in its world.
func (c *Client) cmdEmojitype(in *gtfparser.Interp, args string) gtfparser.Value {
	switch v := strings.ToLower(strings.TrimSpace(args)); v {
	case "":
	case "on", "off":
		in.SetVar(emojitypeVar, v)
	default:
		c.echoLine("% usage: /emojitype [on|off]")
		return gtfparser.Int(0)
	}
	state := "off"
	if c.emojitypeOn() {
		state = "on"
	}
	note := ""
	if c.emojitypeVarOn() != c.emojitypeOn() {
		note = " (set for this world with /worldset)"
	}
	c.echoLine("% emojitype is " + state + note + ".")
	if ok, why := c.emojiWorld(); !ok && state == "on" {
		c.echoLine("% Nothing is converted here: " + why + ".")
	}
	return b2i(state == "on")
}

// emojitypeOn reports whether typed emoticons are converted in the foreground world.
func (c *Client) emojitypeOn() bool {
	on := c.emojitypeVarOn()
	if c.fg() != nil {
		if v, set := c.ws.book.SettingBool(c.fg().World.Name, emojitypeVar); set {
			on = v
		}
	}
	return on
}

func (c *Client) emojitypeVarOn() bool {
	v := strings.TrimSpace(c.in.Var(emojitypeVar))
	return v == "" || isOn(v)
}

// codeLines start a command or MUSH building code (&attr, @desc): what is typed there stays as typed.
var codeLines = []string{"/", "&", "@"}

func isOn(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "on", "1", "yes", "true":
		return true
	}
	return false
}

// emoticonKeys runs before a key reaches TinyFugue: Backspace right after a conversion restores the
// emoticon. It reports whether it used the key.
func (c *Client) emoticonKeys(s string) bool {
	u := c.emo.undo
	c.emo.undo = nil
	if u == nil || (s != "\x7f" && s != "\b") {
		return false
	}
	ib := c.in.Input()
	if ib.Text() != u.after || ib.Cursor() != u.afterCur {
		return false
	}
	ib.Set(u.before, u.beforeCur)
	c.scheduleRender()
	return true
}

// emoticonTyped runs after a key reached TinyFugue: a space or tab just typed after a lone
// emoticon converts it, and so does the closing colon of a complete :shortcode: (shortcodeTyped) (emojitype=on, a UTF-8 world, never at the start of the line or in a
// /command line).
func (c *Client) emoticonTyped(s string) {
	// a keystroke or two read at once; a paste (longer) is never converted
	if len(s) == 0 || len(s) > 4 {
		return
	}
	if s[len(s)-1] == ':' {
		c.shortcodeTyped()
		return
	}
	if s[len(s)-1] != ' ' && s[len(s)-1] != '\t' {
		return
	}
	ib := c.in.Input()
	text, cur := ib.Text(), ib.Cursor()
	if cur < 1 || cur > len(text) || (text[cur-1] != ' ' && text[cur-1] != '\t') {
		return
	}
	if !c.emojitypeOn() {
		return
	}
	start, e, ok := emoji.EmoticonAt(text, cur-1, codeLines...)
	if !ok {
		return
	}
	if ok, _ := c.emojiWorld(); !ok {
		return
	}
	nt := text[:start] + e + text[cur-1:]
	nc := start + len(e) + 1
	ib.Set(nt, nc)
	c.emo.undo = &emoticonUndo{after: nt, afterCur: nc, before: text, beforeCur: cur}
	c.scheduleRender()
}

// shortcodeTyped converts a complete :name: when its closing colon was just typed (emojitype=on,
// a UTF-8 world, a word of its own, not at the start of the line or in a /command); Backspace at
// once undoes it.
func (c *Client) shortcodeTyped() {
	if !c.emojitypeOn() {
		return
	}
	ib := c.in.Input()
	text, cur := ib.Text(), ib.Cursor()
	start, e, ok := emoji.ShortcodeAt(text, cur, codeLines...)
	if !ok {
		return
	}
	if ok, _ := c.emojiWorld(); !ok {
		return
	}
	nt := text[:start] + e + text[cur:]
	nc := start + len(e)
	ib.Set(nt, nc)
	c.emo.undo = &emoticonUndo{after: nt, afterCur: nc, before: text, beforeCur: cur}
	c.rememberEmoji(e)
	c.suggestClose(true)
	c.scheduleRender()
}
