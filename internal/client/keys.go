// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"time"

	"github.com/waypointmu/gtfparser"
)

// onKeys feeds raw terminal bytes to the engine, which owns the key bindings
// (/bind, /def -b, the library's kbbind.tf), the input buffer and /dokey.
// The only thing the client adds is the input window's memory of entered
// lines (tf shows them scrolled up in the input window) and the timeout
// that gives up on a held-back prefix such as a lone ESC.
func (c *Client) onKeys(s string) {
	if c.raSecretKeys(s) { // a password being typed for /relayadmin takes every key (relayadmin.go)
		return
	}
	if c.keyTimer != nil {
		c.keyTimer.Stop()
		c.keyTimer = nil
	}
	if rest, took := c.mouseEvents(s); took {
		if rest == "" {
			return
		}
		s = rest
	}
	if c.consentReopen(s) { // Enter on an empty line brings a set-aside dialog back (consentdlg.go)
		return
	}
	if len(c.asks) > 0 { // a start-up question (/wpask, /lib offer) takes the next key
		if s = c.answerKey(s); s == "" {
			return
		}
	}
	if c.dialogKeys(s) { // a dialog (/addworld, /listworlds -g) is modal: dialog.go
		c.afterTask()
		return
	}
	if c.helpPagerKey(s) { // the help pager is modal while it waits (help.go)
		return
	}
	if c.emojiPickerKeys(s) { // the emoji picker is modal: every key is its own while it is open (emojipick.go)
		c.afterTask()
		return
	}
	if c.gp.picker != nil { // the widget picker is modal (widgetcmd.go)
		for s != "" && c.gp.picker != nil {
			n := gpFirstKey(s)
			c.gpPickerKeys(s[:n])
			s = s[n:]
		}
		if s == "" {
			c.afterTask()
			return
		}
	}
	if c.inputSizeKeys(s) { // Alt-Up and Alt-Down (inputsize.go)
		c.afterTask()
		return
	}
	if c.ui.Sel.On {
		c.ui.Sel.On = false // a key ends the selection's highlight (the text stays copied)
		c.scheduleRender()
	}
	if s == "\x1b" && (c.dragCancel() || c.gpDragCancel() || c.elDragCancel()) { // Esc during a mouse drag restores the layout (wmmouse.go)
		return
	}
	if c.entryKey(s) { // a package window's text box has the keyboard (entry.go)
		c.afterTask()
		return
	}
	if c.snapKey(s) {
		return
	}
	if c.windowModeKey(s) {
		return
	}
	if c.panelMenuKey(s) { // the panel menu is modal while open (panelmenu.go)
		return
	}
	if c.escapeKey(s) {
		return
	}
	if c.badgeKey(s) {
		return
	}
	if c.devtoolsInput(s) {
		c.afterTask()
		return
	}
	if c.wheelHold {
		c.wheelHold = false // typing returns to the live bottom, as it does today
	}
	if s = c.gpKeys(s); s == "" { // a GMCP+ screen (gmcpplusscr.go)
		c.afterTask()
		return
	}
	if c.mxpLinkKey(s) {
		return
	}
	if c.mudletKey(s) {
		return
	}
	if c.scriptKey(s) { // wpmu.keys (scriptkeys.go)
		return
	}
	if c.panelKey(s) {
		return
	}
	if c.pageKeys(s) {
		return
	}
	if c.suggestKeys(s) { // the shortcode list above the input line, while shown (emojisuggest.go)
		return
	}
	if c.emoticonKeys(s) { // Backspace right after an emoticon conversion undoes it (emoji.go)
		return
	}
	if c.emojiTab(s) { // Tab after :sm completes an emoji shortcode (emoji.go)
		return
	}
	if c.scriptTab(s) { // Tab completes a word scripts suggested (scriptinput.go)
		return
	}
	for len(s) > 0 {
		// split after each Enter so we can see the line that was submitted
		n := len(s)
		for i := 0; i < len(s); i++ {
			if s[i] == '\r' || s[i] == '\n' {
				n = i + 1
				break
			}
		}
		seg := s[:n]
		s = s[n:]
		last := seg[len(seg)-1]
		if last == '\r' || last == '\n' {
			if len(seg) > 1 {
				c.keyEcho(func() { c.in.KeyPressed(seg[:len(seg)-1]) })
			}
			seg = seg[len(seg)-1:]
		}
		if (last == '\r' || last == '\n') && !c.guard.tainted && c.pastedPackage(c.in.Input().Text()) {
			c.in.Input().Set("", 0)
			continue
		}
		before := c.in.Input().Text()
		at := c.ui.Scr.Vis()
		wasHidden := c.fg() != nil && !c.localEchoOf(c.fg())
		secret := (last == '\r' || last == '\n') && c.secretInputLine(before)
		if secret { // a /package settings line setting a secret: kept out of the history (pkgsettings.go)
			w := c.ForegroundWorld() // the world LocalEcho("") reads
			was := c.in.LocalEcho(w)
			c.in.SetLocalEcho(w, false)
			c.in.KeyPressed(seg)
			c.in.SetLocalEcho(w, was)
			before = ""
		} else if last == '\r' || last == '\n' {
			c.attachTyped(c.fg(), func() { c.keyEcho(func() { c.in.KeyPressed(seg) }) }) // in an attached world, the user's sends (attachlocal.go)
		} else {
			c.keyEcho(func() { c.in.KeyPressed(seg) })
		}
		if last == '\r' || last == '\n' {
			c.readerSent(wasHidden)
		}
		c.emoticonTyped(seg)
		c.suggestUpdate()
		if last == '\r' || last == '\n' {
			c.squatLocalInput()
		}
		if (last == '\r' || last == '\n') && c.in.Input().Text() == "" {
			if c.ui.Hidden {
				before = ""
			}
			c.ui.NoteSubmittedAt(before, at)
		}
	}
	c.squatLocalTyping()
	if c.in.PendingKeys() != "" {
		c.keyTimer = time.AfterFunc(250*time.Millisecond, func() {
			c.run.Post(func(*gtfparser.Interp) { c.flushKeys() })
		})
	}
}
