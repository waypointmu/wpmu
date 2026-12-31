// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// packages.go: packages in wpmu (waypointmu pkg/mpkg, shared with the WaypointMU Client).
// /package and /mudletrepo come from waypointmu's TF host (this client implements tf.Packager);
// installed Mudlet packages go to ~/.wpmu/mudlet/<world>/packages/<name>/, packages of the
// gmcpkg standard (.mudcpk) to ~/.wpmu/gmcpkg. A world with packages gets its Lua state or
// JavaScript realms when it connects, so they run without a /lua first; client-wide packages
// start with the client. Pasting a package file's path on the input line offers to
// install it. Games' Client.GUI offers follow mudlet_push (never, ask or automatic; default never),
// /set for every world and /worldset for one.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/waypointmu/gmcpkg"
	"github.com/waypointmu/waypointmu/fetch"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/lang/lua"
	"github.com/waypointmu/waypointmu/lang/lua/mudlet"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/perm"
	"github.com/waypointmu/waypointmu/pkg"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
)

// pkgManager returns the package manager, creating it on first use.
func (c *Client) pkgManager() *mpkg.Manager {
	if c.pkgs != nil {
		return c.pkgs
	}
	home := wpmuHome(c.cfg.HomeDir)
	c.pkgs = mpkg.NewManager(mpkg.Options{
		DataDir: home,
		Width: func() int {
			if c.ui == nil {
				return 0
			}
			return c.ui.W
		},
		Perms:      c.perms,
		MudletHome: c.mudletHome,
		Loop:       c.run.loop,
		Fetch: func() *fetch.Client {
			return fetch.New(fetch.Config{CacheDir: filepath.Join(home, "cache", "fetch"), UserAgent: "wpmu/" + Version, MaxSize: mpkg.MaxArchive, HTTP: c.cfg.HTTP})
		},
		Target: func(world string) mpkg.Target {
			if world == "" {
				return nil
			}
			rt := c.luaRuntime(world)
			if rt == nil {
				return nil
			}
			return mudlet.TargetFor(rt)
		},
		// client-wide Lua packages run in the client's own state
		Global: func() mpkg.Target {
			rt := c.luaRuntime("")
			if rt == nil {
				return nil
			}
			return mudlet.TargetFor(rt)
		},
		JS: c.jsPackageTarget,
		TF: clientTF{c},
		Std: mpkg.StdOptions{HTTP: gmcpkg.HTTPOptions{Client: c.cfg.HTTP}, Version: Version, Skins: true, Shipped: pkg.ShippedIDs(),
			NoScreens: true}, // GMCP+ looks are drawn too; desktop-only extensions are left alone
		Stopped:    c.scriptsDisabled,
		Forget:     c.forgetPackageGrant,
		Output:     c.pkgOutput,
		Progress:   c.setProgress,
		Transfer:   c.setTransfer,    // the download line and its status message (transfer.go)
		Record:     c.diag().Package, // and both in the diagnostics log
		Steps:      c.pkgStep,        // the progress card (installcard.go)
		Busy:       c.pkgBusy,        // "Loading packages 1 of 3" while they start
		Asker:      consentAsker{c},  // the text prompt of Commands, quietly when a dialog asks
		PushPolicy: c.mudletPush,
		// what the game signed installs without a question, as in the window, unless the player turned that off
		AutoInstallSigned: func(world string) bool { return c.guardedSetting(c.tfWorld(world), "gmcpplus_signed") != "off" },
		MudletMode:        c.packageMudletMode,
		Extensions:        extHost{c},       // /package install|-e|-d of a client extension
		ForceMudlet:       c.luaForceMudlet, // lua_force_mudlet: the resolver's forced Mudlet modules
	})
	if c.boot != nil {
		c.pkgs.SetLibraries(c.boot) // which Lua library a Mudlet package runs on; mudlet-lua on demand
	}
	// what an installer put in the shared folders (the administrator's, or your own data folder) and is for
	// this program is its to use, read where it is
	c.pkgs.AdoptShared(func(msg string, err error) {
		switch {
		case err != nil:
			c.pkgOutput("", "% "+err.Error())
		case msg != "":
			c.pkgOutput("", msg)
		}
	})
	return c.pkgs
}

// packageHost serves the package manager to attached displays (ext.head pkg): a world attached
// from the WaypointMU Client or another wpmu runs its scripts here, so its packages are installed,
// listed and changed here, and every display and this terminal share one package state.
func (c *Client) packageHost() *remote.PkgHost {
	if c.pkgHost != nil {
		return c.pkgHost
	}
	c.pkgHost = &remote.PkgHost{
		Manager: c.pkgManager,
		World:   c.packageWorld,
		Session: func(world string) string {
			if s := c.sess(world); s != nil {
				return s.squatID
			}
			return ""
		},
		Hub: func() *head.Hub { return c.heads },
		// displays see this engine's packages read-only: "Runs on <squatter_name>: manage it there"
		Relay: func() string {
			if c.sq == nil {
				return ""
			}
			return c.sq.sq.Config().Name
		},
	}
	return c.pkgHost
}

// packageWorld is the world a display names: a session's squatter id, or a world's name.
func (c *Client) packageWorld(session string) (string, bool) {
	if rec := c.reg().BySquat(session); rec != nil {
		return rec.Obj.World.Name, true
	}
	if s := c.sess(session); s != nil {
		return s.World.Name, true
	}
	return "", false
}

// Packages implements tf.Packager.
func (c *Client) Packages() *mpkg.Commands { return c.pkgManager().Commands() }

// pkgOutput shows a package notice in the world's window.
func (c *Client) pkgOutput(world, text string) {
	if c.consent.hush {
		return // the dialog shows it (consentdlg.go)
	}
	scr := c.screenFor()
	if s := c.sess(world); s != nil && world != "" {
		scr = s.scr
	}
	c.echoTo(scr, "", plainText(text)) // a package's own words are in it
	c.scheduleRender()
	c.gpPackagesChanged()
	if c.pkgHost != nil && world != "" {
		c.pkgHost.Changed(world) // the attached displays read the world's packages again
	}
}

// plainText keeps what a package or a game says from reaching the terminal as controls.
func plainText(text string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || gpcell.Printable(r) {
			return r
		}
		return -1
	}, text)
}

// mudletPush is a world's setting for packages a game offers (Client.GUI): /worldset
// mudlet_push, else /set mudlet_push, else never.
func (c *Client) mudletPush(world string) perm.PushPolicy {
	if p, err := perm.ParsePushPolicy(c.guardedSetting(world, "mudlet_push")); err == nil {
		return p
	}
	return perm.PushNever
}

// packagesConnect starts what a connecting world's packages run in: its Lua state, and its
// JavaScript realms for the JavaScript ones.
func (c *Client) packagesConnect(world string) {
	c.armChoices() // what runs from here on is not the player's own start-up
	c.packagesStart(world)
}

// packagesStart is the starting alone, which a connection waits for before it dials
// (extstart.go); what runs already is left as it is.
func (c *Client) packagesStart(world string) {
	if c.scriptsDisabled(world) {
		return
	}
	m := c.pkgManager()
	lua, js := false, false
	for _, r := range m.List(world) {
		if r.Enabled {
			js = js || r.Lang == "js"
			lua = lua || r.Lang != "js"
		}
	}
	if lua && !c.luaActive(world) {
		c.luaRuntime(world)
	}
	if js {
		if t := c.jsPackageTarget(world); t != nil {
			m.Attach(world, t)
		}
	}
	c.syncUserWidgets(world) // the player's widgets that are on here (userwidgets.go)
	c.startClientWide()
}

// startClientWide runs the client-wide packages, unless the start is safe or without
// extensions.
func (c *Client) startClientWide() {
	if c.boot != nil {
		if mode := c.boot.Mode(); mode.Safe || mode.NoExt {
			return
		}
	}
	c.pkgManager().RefreshTrustOnce() // a revoked signing key reaches what is installed here
	c.pkgManager().StartClientWide()
}

// installShipped installs the packages that came with the program (the standard widgets), as the
// graphical client does: all but the libraries, which seedShippedLibs has put in place. Call it
// on the loop.
func (c *Client) installShipped() {
	if c.boot != nil {
		if mode := c.boot.Mode(); mode.Safe || mode.NoExt {
			return
		}
	}
	var archives [][]byte
	for _, sp := range pkg.ReadShipped() {
		if !slices.ContainsFunc(libNeeds, func(n pkg.Need) bool { return sp.ID == pkg.LibNamespace+n.ID }) {
			archives = append(archives, sp.Data)
		}
	}
	if len(archives) == 0 {
		return
	}
	c.pkgManager().InstallShippedSet(archives, func(id, msg string, err error) {
		switch {
		case err != nil:
			c.pkgOutput("", "% The package "+id+" that came with wpmu could not be installed: "+err.Error())
		case msg != "":
			c.pkgOutput("", msg)
		}
	}, func([]string) {
		c.startClientWide()
		for _, world := range (widgetHost{c}).Worlds() {
			c.syncUserWidgets(world)
		}
		c.afterTask()
	})
}

// jsPackageTarget is a world's JavaScript runtime as the package manager loads into it (""
// the client-wide one); nil in a build without JavaScript.
func (c *Client) jsPackageTarget(world string) mpkg.Target {
	st, err := c.jsStageGet()
	if err != nil {
		return nil
	}
	c.jsRuntimeDbg(st, world)
	return st.rs.PackageTarget(world)
}

// clientTF runs the TF of packages in the client's interpreter of the moment.
type clientTF struct{ c *Client }

func (t clientTF) LoadTF(owner, file string) error {
	return tf.PackageRunner(t.c.in).LoadTF(owner, file)
}
func (t clientTF) UnloadTF(owner string) { tf.PackageRunner(t.c.in).UnloadTF(owner) }

// packagesNative loads a world's Lua packages of the standard into a native (not Mudlet mode) Lua state; a
// Mudlet layer loads every package itself when it is installed.
func (c *Client) packagesNative(world string, rt *lua.Runtime) {
	if world == "" || c.ls.mudlet[world] != nil {
		return
	}
	for _, r := range c.pkgManager().List(world) {
		if r.Enabled && r.Lang == "lua" {
			c.pkgManager().Attach(world, mudlet.TargetFor(rt))
			return
		}
	}
}

// pastedPackage offers to install a package when the typed line is the path of a package file (a
// path dropped or pasted into the terminal). It reports whether it took the line.
func (c *Client) pastedPackage(text string) bool {
	p := strings.TrimSpace(text)
	if p == "" || strings.HasPrefix(p, "/") && strings.Count(p, "/") < 2 {
		return false
	}
	p = strings.Trim(p, `"'`)
	p = strings.ReplaceAll(p, `\ `, " ") // a terminal's drag and drop escapes spaces
	if strings.HasPrefix(p, "file://") {
		p = strings.TrimPrefix(p, "file://")
	}
	l := strings.ToLower(p)
	// (.wpk and .gnpk are taken too, so that the answer says they are retired)
	if !mpkg.IsArchiveName(l) && !mpkg.IsStdFile(l) && !strings.HasSuffix(l, ".wpk") && !strings.HasSuffix(l, ".gnpk") {
		return false
	}
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(h, p[2:])
		}
	}
	st, err := os.Stat(p)
	if err != nil || st.IsDir() {
		return false
	}
	world := ""
	if c.fg() != nil {
		world = c.fg().scriptWorld()
	}
	if world == "" {
		c.echoLine("% That is a package file (" + p + "). Open a world, then /package install " + p + " to install it there.")
		return true
	}
	c.echoLine("% That is a package file: installing it in " + world + " asks you first.")
	c.Packages().Package(world, "install \""+p+"\"")
	return true
}

// mudletLinkCells converts a Lua line to cells, making its Mudlet links (echoLink, insertLink,
// popups) clickable: each gets a link id like an MXP link's, activated through the world's layer.
func (c *Client) mudletLinkCells(world string, spans []proto.Span) []layout.Cell {
	cells := spansToCells(spans)
	i := 0
	for _, sp := range spans {
		n := len([]rune(sp.S))
		if strings.HasPrefix(sp.Link, "mudlet:") {
			id := c.mudletAddLink(world, sp.Link)
			for j := i; j < i+n && j < len(cells); j++ {
				cells[j].L = id
			}
		}
		i += n
	}
	return cells
}

func (c *Client) mudletAddLink(world, href string) uint32 {
	if c.mx.links == nil {
		c.mx.links = map[uint32]mxpLink{}
	}
	c.mx.next++
	id := c.mx.next
	c.mx.links[id] = mxpLink{mudletWorld: world, mudletHref: href}
	if id > mxpLinkMax {
		delete(c.mx.links, id-mxpLinkMax)
	}
	return id
}

// mudletActivate runs a Mudlet link through its world's layer.
func (c *Client) mudletActivate(k mxpLink) {
	if c.ls == nil {
		return
	}
	if l := c.ls.mudlet[k.mudletWorld]; l != nil {
		l.ActivateLink(k.mudletHref, 0)
		c.scheduleRender()
	}
}

// mudletLayerOptions are the parts of a world's Mudlet layer this file owns.
func (c *Client) mudletLayerOptions(world string, o *mudlet.Options) {
	o.Packages = c.pkgManager()
	o.Clipboard = c.clipboard()
	o.LayoutFile = filepath.Join(c.mudletHome(world), "window-layout.json")
	o.Limits = func() mudlet.UILimits { return mudlet.UILimitsFrom(c.WorldScriptLimits(world)) }
	o.Breach = func(what string) { c.pkgOutput(world, "% Mudlet limit: "+what) }
	o.CommandPermission = c.commandPermission(world)
	o.ReflectPermission = c.reflectPermission(world) // lua_debug_reflection=ask (scope.go)
}

// showPackageName reports whether the title of a panel of package id carries its name: by
// default only for packages nothing vouches for (not official, not signed by WaypointMU or by the
// game that sent them); %panel_package_names=always or never says otherwise.
func (c *Client) showPackageName(id string) bool {
	if id == "" || strings.HasPrefix(id, "loadjs:") {
		return false // the player's own
	}
	switch c.in.Var("panel_package_names") {
	case "always":
		return true
	case "never":
		return false
	}
	m := c.pkgManager()
	ent, found := m.Library().Entry(id)
	if found && ent.Trust == mpkg.TrustOfficial {
		return false
	}
	if _, signed, _, ok := m.DeclaredPermissions(id); ok && signed {
		return false
	}
	if !found || ent.Trust != mpkg.TrustGame {
		return true
	}
	v := ent.Newest()
	return v == nil || v.Signer == ""
}
