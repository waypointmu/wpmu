// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/waypointmu/waypointmu/lang/tf/boot"
	"github.com/waypointmu/waypointmu/perm"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
)

// scope.go: a package's reach comes from its activation (waypointmu docs/design/25 2.1, 3.5,
// phase F). A package active in a world runs in that world's context as a world package, confined
// to the world: the context's port refuses a send, echo or wpmu.tf naming another world
// (lua.Worlds.SetContexts with mpkg.Confined, luastage.go). A package the user made client-wide
// (/package scope <pkg> global, behind its prompt) is a client extension; a world excluded from its
// activation is refused to it in every context (core.ContextsOptions.Excluded, contexts.go). The
// user's own scripts are never confined. Permission questions get wpmu's text prompt (permAsk).

// pkgExcluded is the contexts' Excluded hook: owner ("pkg:<id>") may not act on world because the
// world is excluded from the package's client-wide or every-world activation. Called on the loop
// (contexts are inline); with no package manager yet no package runs, so nothing is excluded.
func (c *Client) pkgExcluded(owner, world string) bool {
	if c.pkgs == nil {
		return false
	}
	return c.pkgs.Excluded(owner, world)
}

// principal is who runtime owner is in world's context (mpkg.Manager.Principal): a package active
// in the world is a world package of it (pushed when a game delivered it), one the user made
// client-wide in the global context a client extension, anything else the user's own scripts.
func (c *Client) principal(world, owner string) perm.Principal {
	return c.pkgManager().Principal(world, owner)
}

// newPerm makes the permission manager scripts are checked against (one per client: the JS
// stage's, or the HTTP state's when JavaScript is not available).
func (c *Client) newPerm() *perm.Manager {
	var pm *perm.Manager
	pm = perm.NewManager(perm.Options{Asker: jsAsker{c}, Logf: c.permLogf, Records: pkgRecords{c},
		Changed: func() { c.saveGrants(pm) }})
	pm.Load(c.loadGrants())
	c.permSettingsApply(pm)
	return pm
}

// perms is the client's permission manager.
func (c *Client) perms() *perm.Manager {
	if st, err := c.jsStageGet(); err == nil && st.pm != nil {
		return st.pm
	}
	c.httpGate()
	return c.http.pm
}

// permLogf shows perm's log lines (a refused client-reach request of a world package, a grant
// dropped at load): in the Console when DevTools is open, else as a % line.
func (c *Client) permLogf(format string, args ...any) {
	text := fmt.Sprintf(format, args...)
	show := func() {
		if !c.devtoolsLog("warn", "perm", "", text) {
			c.privateLine("% permissions: " + text)
		}
	}
	if c.run.OnLoop() {
		show()
		return
	}
	c.run.loop.Post(srcEngine, show)
}

// permSettingsApply gives pm speech_packages (allow | ask | deny; /set for every world, /worldset
// for one), which decides speech:speak for packages the user installed (25 D7).
func (c *Client) permSettingsApply(pm *perm.Manager) {
	// not guardedSetting: this runs during start-up too, which it must not end
	set := func(w, cur string) {
		v, held := c.choices.Effective(w, "speech_packages", cur)
		if held {
			c.guardedSetting(w, "speech_packages") // says why, once
		}
		d, err := perm.ParseDecision(v)
		if err != nil {
			d = perm.Allow
		}
		pm.SetSpeechPackages(w, d)
	}
	set("", c.in.Var("speech_packages"))
	for _, s := range c.order {
		w := s.World.Name
		if v, ok := c.ws.book.Setting(w, "speech_packages"); ok && strings.TrimSpace(v) != "" {
			set(w, v)
		} else if c.choices.Armed() && c.choices.Allowed(w, "speech_packages") != c.choices.Allowed("", "speech_packages") {
			set(w, c.in.Var("speech_packages"))
		} else {
			pm.ClearSpeechPackages(w)
		}
	}
}

// permSettingsCheck applies the settings again when the variables changed (after every command,
// as the script limits are read).
func (c *Client) permSettingsCheck() {
	var pm *perm.Manager
	switch {
	case c.js != nil:
		pm = c.js.pm
	case c.http != nil:
		pm = c.http.pm
	}
	if pm == nil {
		return
	}
	sig := c.in.Var("speech_packages")
	for _, s := range c.order {
		v, _ := c.ws.book.Setting(s.World.Name, "speech_packages")
		sig += "\x00" + s.World.Name + "=" + v
	}
	if sig == c.permSig {
		return
	}
	c.permSig = sig
	c.permSettingsApply(pm)
}

// reflectPermission is a world's Mudlet layer's ReflectPermission: lua_debug_reflection=ask makes
// Lua's debug reflection functions the per-package grant lua:reflect, asked at the first call.
func (c *Client) reflectPermission(world string) func(owner string, answer func(bool)) perm.Decision {
	return func(owner string, answer func(bool)) perm.Decision {
		p := c.principal(world, owner)
		pm := c.perms()
		mode := c.WorldScriptLimits(world).LuaDebugReflection
		d := pm.ReflectDecision(p, mode)
		if d == perm.Ask {
			pm.Request(p, perm.LuaReflect, "Lua's debug reflection functions", answer)
		}
		return d
	}
}

// checkExtManifest refuses an extension whose manifest asks for more than its scope may (25 7.1):
// the engine's mpkg.CheckExtManifest, the check its own installs make.
func checkExtManifest(dir string) error { return mpkg.CheckExtManifest(filepath.Base(dir), dir) }

// permAsk is wpmu's text permission prompt (25 phase E): one key answers it. "Every world where it
// is active" (perm.AllowEveryWorld, 25 D4) is offered to packages the user installed; a package a
// game delivered gets "always" in its world only.
func (c *Client) permAsk(q perm.Question, answer func(perm.Answer)) {
	who := q.Principal.ID
	if who == "" {
		who = "a script"
	}
	where := ""
	if q.Principal.World != "" {
		where = " in " + q.Principal.World
	}
	title := fmt.Sprintf("%s%s asks to %s", who, where, permWording(q.Cap))
	var details []string
	if q.Why != "" {
		details = append(details, "Why: "+q.Why)
	}
	choices := []keyChoice{{'1', "once", func() { answer(perm.AllowOnce) }}}
	always := "always"
	if q.Principal.World != "" {
		always = "always in " + q.Principal.World
	}
	choices = append(choices, keyChoice{'2', always, func() { answer(perm.AllowAlways) }})
	if q.Principal.Kind == perm.WorldPkg && !q.Principal.Pushed && q.Principal.World != "" {
		choices = append(choices, keyChoice{'3', "in every world where it is active", func() { answer(perm.AllowEveryWorld) }})
	}
	choices = append(choices, keyChoice{'n', "no", func() { answer(perm.DenyAnswer) }})
	c.enqueueAsk(keyAsk{q: boot.Question{Title: title, Details: details, Text: "Allow it?"}, choices: choices, def: 'n',
		idle: true, world: q.Principal.World, wait: "It waits for your answer."})
}

// permWording is the prompt's line for a capability (the engine's wording; session:capture says it
// sends commands quietly and reads the game's replies).
func permWording(c perm.Capability) string { return perm.Prompt(c) }
