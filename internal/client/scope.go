// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"strings"

	"github.com/itsnotyoutoday/waypointmu/lang/tf/boot"
	"github.com/itsnotyoutoday/waypointmu/perm"
	"github.com/itsnotyoutoday/waypointmu/pkg/mpkg"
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
	pm := perm.NewManager(perm.Options{Asker: jsAsker{c}, Logf: c.permLogf})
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
	if d, err := perm.ParseDecision(strings.TrimSpace(c.in.Var("speech_packages"))); err == nil {
		pm.SetSpeechPackages("", d)
	} else {
		pm.SetSpeechPackages("", perm.Allow)
	}
	for _, s := range c.order {
		w := s.World.Name
		if v, ok := c.ws.book.Setting(w, "speech_packages"); ok && strings.TrimSpace(v) != "" {
			if d, err := perm.ParseDecision(strings.TrimSpace(v)); err == nil {
				pm.SetSpeechPackages(w, d)
				continue
			}
		}
		pm.ClearSpeechPackages(w)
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

// checkExtManifest refuses an extension whose manifest asks for more than its scope may: running
// as a world package (a manifest whose default scope is world) it may declare no cross-world
// capability and never process (perm.CheckManifest, 25 7.1). ExtManifest.Scopes says which.
func checkExtManifest(dir string) error {
	m, ok := mpkg.ReadExtManifest(dir)
	if !ok {
		return nil // no manifest: it declares nothing
	}
	kind := perm.Extension
	if s := m.Scopes(); len(s) > 0 && s[0] == mpkg.ScopeWorld {
		kind = perm.WorldPkg
	}
	caps := make([]perm.Capability, 0, len(m.Permissions))
	for _, p := range m.Permissions {
		caps = append(caps, perm.Capability(strings.TrimSpace(p)))
	}
	return perm.CheckManifest(kind, caps)
}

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
	c.askChoice(boot.Question{Title: title, Details: details, Text: "Allow it?"}, choices, 'n')
}

// permWording is the prompt's line for a capability. session:capture is said as what it does: it
// sends commands to the world without showing them and reads their answers.
func permWording(c perm.Capability) string {
	if c == perm.SessionCapture {
		return "send commands to this world quietly and read their answers (" + string(c) + ")"
	}
	return perm.Prompt(c)
}
