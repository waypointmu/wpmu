// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"maps"
	"slices"

	"github.com/itsnotyoutoday/waypointmu/head"
	"github.com/itsnotyoutoday/waypointmu/world"
)

// scriptinput.go gives scripts the input line and the world's settings (wpmu.input and
// wpmu.settings in Lua and JS, Mudlet's command-line functions and getConfig/setConfig;
// docs/design/03-go-client-api.md, "The input line" and "Script settings").
//
// The terminal has one input line, the foreground world's: a script of that world reads and
// changes it; a background world's script reads "" and its changes are dropped, so it never
// clobbers what the player is typing elsewhere. While the game asks for hidden input (local echo
// off: a password) the text is never readable.

// termInput is head.InputLine over TF's keyboard buffer.
type termInput struct{ c *Client }

func (t termInput) mine(w string) bool { return t.c.fg != nil && t.c.fg.scriptWorld() == w }

func (t termInput) InputText(w string) string {
	if !t.mine(w) || !t.c.in.LocalEcho(t.c.tfWorld(w)) {
		return ""
	}
	return t.c.in.Input().Text()
}

func (t termInput) SetInputText(w, text string) {
	if !t.mine(w) {
		return
	}
	t.c.in.Input().Set(text, -1)
	t.c.scheduleRender()
}

func (t termInput) AppendInputText(w, text string) {
	if !t.mine(w) {
		return
	}
	ib := t.c.in.Input()
	ib.Set(ib.Text()+text, -1)
	t.c.scheduleRender()
}

// SelectInputText: the terminal input line has no selection; the cursor goes to the end, where
// typing continues as it would after Mudlet's select-all and an arrow key.
func (t termInput) SelectInputText(w string) {
	if !t.mine(w) {
		return
	}
	ib := t.c.in.Input()
	ib.Set(ib.Text(), -1)
	t.c.scheduleRender()
}

func (t termInput) Completions(w string) *head.Completions {
	if t.c.completions == nil {
		t.c.completions = map[string]*head.Completions{}
	}
	cp := t.c.completions[w]
	if cp == nil {
		cp = &head.Completions{}
		t.c.completions[w] = cp
	}
	return cp
}

// scriptSettings is world.ScriptSettings over the world's /worldset values (saved in
// worldsets.tf) and the preferences in world.ScriptPrefs (TF variables).
type scriptSettings struct{ c *Client }

func (s scriptSettings) Setting(w, name string) (string, bool) {
	w = s.c.tfWorld(w) // the world's settings are kept under its TF name
	if v, ok := s.c.ws.book.Setting(w, name); ok {
		return v, true
	}
	if world.ScriptPrefs[name] {
		if v := s.c.in.Var(name); v != "" {
			return v, true
		}
	}
	return "", false
}

func (s scriptSettings) SetSetting(w, name, value string) error {
	w = s.c.tfWorld(w) // the world's settings are kept under its TF name
	if err := world.CheckScriptWrite(name, value); err != nil {
		return err
	}
	if world.ScriptPrefs[name] {
		s.c.in.SetVar(name, value)
		return nil
	}
	if err := s.c.ws.book.Set(w, name, value); err != nil {
		return err
	}
	s.c.saveWorldsets()
	return nil
}

func (s scriptSettings) UnsetSetting(w, name string) error {
	w = s.c.tfWorld(w) // the world's settings are kept under its TF name
	if err := world.CheckScriptWrite(name, ""); err != nil {
		return err
	}
	if s.c.ws.book.Unset(w, name) {
		s.c.saveWorldsets()
	}
	return nil
}

func (s scriptSettings) SettingNames(w string) []string {
	w = s.c.tfWorld(w) // the world's settings are kept under its TF name
	return slices.Sorted(maps.Keys(s.c.ws.book.WorldSettings(w)))
}

// scriptTab completes the word before the cursor from the words scripts suggested for the
// foreground world (addCmdLineSuggestion, wpmu.input.suggest) when s is a lone Tab: the first
// match not blocked; true means it was used. Without suggestions, or with no match, Tab goes to
// TinyFugue as before.
func (c *Client) scriptTab(s string) bool {
	if s != "\t" || c.fg == nil {
		return false
	}
	cp := c.completions[c.fg.scriptWorld()]
	if cp == nil || len(cp.List(head.Suggest)) == 0 || !c.in.LocalEcho(c.fg.World.Name) {
		return false
	}
	ib := c.in.Input()
	text, cur := ib.Text(), ib.Cursor()
	start := cur
	for start > 0 && text[start-1] != ' ' && text[start-1] != '\t' {
		start--
	}
	if start == cur {
		return false
	}
	m := cp.Complete(text[start:cur], nil)
	if len(m) == 0 || m[0] == text[start:cur] {
		return false
	}
	ib.Set(text[:start]+m[0]+text[cur:], start+len(m[0]))
	c.scheduleRender()
	return true
}

// lua.SettingsHost and lua.InputHost on the Lua host.

func (h *luaHost) Setting(w, name string) (string, bool) { return scriptSettings{h.c}.Setting(w, name) }
func (h *luaHost) SetSetting(w, name, value string) error {
	return scriptSettings{h.c}.SetSetting(w, name, value)
}
func (h *luaHost) UnsetSetting(w, name string) error {
	return scriptSettings{h.c}.UnsetSetting(w, name)
}
func (h *luaHost) SettingNames(w string) []string { return scriptSettings{h.c}.SettingNames(w) }
func (h *luaHost) InputLine() head.InputLine      { return termInput{h.c} }
