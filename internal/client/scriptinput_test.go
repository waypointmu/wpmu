// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
)

// wpmu.input reaches the terminal input line, wpmu.settings the world's /worldset values (a
// script's own scriptvar_ names only) and %kecho; Tab completes a suggested word.
func TestScriptInputAndSettings(t *testing.T) {
	c, _, _ := luaClient(t)
	var text, via, scriptvar, kecho string
	var refused bool
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/worldset w via=direct`)
		in.Exec(`/lua wpmu.input.set("say hel"); wpmu.input.suggest("hello")`)
		in.Exec(`/lua assert(wpmu.input.get() == "say hel")`)
		in.Exec(`/lua assert(wpmu.settings.set("scriptvar_seen", "yes")); assert(wpmu.settings.set("kecho", "on"))`)
		in.Exec(`/lua _G.r = select(2, wpmu.settings.set("via", "elsewhere"))`)
		in.Exec(`/lua if _G.r then wpmu.settings.set("scriptvar_refused", "1") end`)
		c.onKeys("\t")
		text = in.Input().Text()
		via, _ = c.ws.book.Setting("w", "via")
		scriptvar, _ = c.ws.book.Setting("w", "scriptvar_seen")
		_, refused = c.ws.book.Setting("w", "scriptvar_refused")
		kecho = in.Var("kecho")
	})
	if text != "say hello" {
		t.Errorf("input %q", text)
	}
	if via != "direct" || scriptvar != "yes" || !refused || kecho != "on" {
		t.Errorf("via %q scriptvar %q refused %v kecho %q", via, scriptvar, refused, kecho)
	}
}
