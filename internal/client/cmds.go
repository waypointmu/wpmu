// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/wpmu/internal/layout"
)

type (
	cmdf = func(*gtfparser.Interp, string) gtfparser.Value
	fnf  = func(*gtfparser.Interp, []gtfparser.Value) (gtfparser.Value, error)
)

// install registers the gtf-only commands and functions. Everything that is
// part of tf itself (connections, history, limits, status, keys, ...) is the
// engine's; only panels/layouts and the protocol-data functions are added
// here, through the engine's public registration points.
func (c *Client) install() {
	in := c.in
	for n, f := range map[string]cmdf{"panel": c.cmdPanel, "snapregion": c.cmdSnapRegion, "snapregions": c.cmdSnapRegion, "layout": c.cmdLayout, "canvas": c.cmdCanvas, "sprite": c.cmdSprite, "update": c.cmdUpdate, "fetch_libs": c.cmdFetchLibs, "paths": c.cmdPaths, "override": c.cmdOverride, "version": c.cmdVersion, "restart": c.cmdRestart, "reboot": c.cmdReboot,
		"relay": c.cmdSquatter, "scrollback": c.cmdScrollback, "attach": c.cmdAttach, "detach": c.cmdDetach, "worldset": c.cmdWorldset,
		"lua": c.cmdLua, "loadlua": c.cmdLoadLua, "lua_reload": c.cmdLuaReload, "scripts": c.cmdScripts, "js": c.cmdJS, "loadjs": c.cmdLoadJS,
		"emoji": c.cmdEmoji, "speech": c.cmdSpeech, "devtools": c.cmdDevtools, "developertools": c.cmdDevtools, "emojitype": c.cmdEmojitype, "winnav": c.cmdWinnav, "hints": c.cmdHints, "copy": c.cmdCopy,
		"command": c.cmdCommandOne, "commands": c.cmdCommands, "widget": c.cmdWidget, "widgets": c.cmdWidget, "inputsize": c.cmdInputsize} {
		in.RegisterCommand(n, f)
	}
	in.RegisterCommand("bugreport", c.cmdBugreport) // bugreport.go
	in.RegisterCommand("remote", c.cmdRemote)       // remotectl.go
	c.installPackageCommands()                      // relayworld.go: /package names attached worlds by relay identity
	c.installGameType()                             // gametype.go: /gametype, gametype(), gametype_info()
	c.installConnectDisplay()                       // worlddlg.go: /connect takes a display name
	c.installAddworld()                             // addworld.go: /addworld with per-world settings
	c.installRelayMaps()                            // relaymaps.go: /relaymap and relay_count/relay_field
	c.installWorldDialogs()                         // worlddlg.go: wpmu_dialog() and wpmu_typed() (cairn-worlds.tf)
	in.RegisterCommand("diaglog", c.cmdDiaglog)     // diaglog.go
	c.installReader()                               // reader.go: /status /last /room /vitals /bar
	c.installRecall()                               // recallattrs.go: /recall keeps the lines' attributes
	tf.WrapConnect(in, wpmuRelays{c})               // /connect -r and -L (relays.go)
	in.RegisterCommand("relayadmin", c.cmdRelayAdmin)
	in.RegisterCommand("assume", c.cmdAssume)     // control.go: take control of a shared session (typed only)
	in.RegisterCommand("release", c.cmdRelease)   // control.go: give it back
	in.RegisterCommand("registry", c.cmdRegistry) // registrycmd.go
	funcs := map[string]fnf{
		// gmcp()/msdp() keep real tf's meaning (send); the readers are new names.
		"gmcp": c.fnGmcpSend, "msdp": c.fnMsdpSend,
		"gmcp_get": c.fnGmcpGet, "gmcp_json": c.fnGmcpJSON, "gmcp_has": c.fnGmcpHas,
		"msdp_get": c.fnMsdpGet, "mssp_get": c.fnMsspGet,
		"gmcp_send": c.fnGmcpSend2, "msdp_send": c.fnMsdpSend2,
		// the terminal size, so a script can size a canvas to the screen
		"term_width": func(*gtfparser.Interp, []gtfparser.Value) (gtfparser.Value, error) {
			return gtfparser.Int(int64(c.ui.W)), nil
		},
		"term_height": func(*gtfparser.Interp, []gtfparser.Value) (gtfparser.Value, error) {
			return gtfparser.Int(int64(c.ui.H)), nil
		},
		// the world definitions file the WORLDFILE macro names ("" when none is defined), "~" expanded: lets a script decide what to do with it
		"worldfile": func(in *gtfparser.Interp, _ []gtfparser.Value) (gtfparser.Value, error) {
			p, _ := in.WorldFile()
			return gtfparser.Str(p), nil
		},
	}
	for n, f := range funcs {
		in.RegisterFunction(n, f)
	}
}

// /version prints our version and our own copyright line. (The engine's /version mirrors real tf and
// names TinyFugue's author; credit to him is in the startup banner, /help copyright and the README.)
// The two lines keep the shape the tf library's /ver parses: "% <version>." then "% Copyright ...".
func (c *Client) cmdVersion(in *gtfparser.Interp, args string) gtfparser.Value {
	in.Host.Echo("% " + versionDetail() + ".")
	in.Host.Echo("% Copyright (C) " + Year + " " + Holder + ".")
	// after the two lines the library's /ver parses
	if v := coreVersion(); v != "" {
		in.Host.Echo("% Engine: waypointmu " + v + ", gtfparser " + EngineVersion() + ".")
	}
	return gtfparser.Int(1)
}

func arg(a []gtfparser.Value, i int) string {
	if i < len(a) {
		return a[i].String()
	}
	return ""
}

func b2i(b bool) gtfparser.Value {
	if b {
		return gtfparser.Int(1)
	}
	return gtfparser.Int(0)
}

func (c *Client) sessionOf(world string) *Session { return c.pick(world) }

// gmcp("Package json" [, world]) sends, as in real tf.
func (c *Client) fnGmcpSend(_ *gtfparser.Interp, a []gtfparser.Value) (gtfparser.Value, error) {
	s := c.sessionOf(arg(a, 1))
	if s == nil || s.conn == nil {
		return gtfparser.Int(0), nil
	}
	name, js := splitFirstWord(arg(a, 0))
	return b2i(s.sendProto("gmcp", name, js) == nil), nil
}

// msdp("VAR=value" [, world]) sends, as in real tf (simple "VAR=val" or
// "VAR={ a b }" forms).
func (c *Client) fnMsdpSend(_ *gtfparser.Interp, a []gtfparser.Value) (gtfparser.Value, error) {
	s := c.sessionOf(arg(a, 1))
	if s == nil || s.conn == nil {
		return gtfparser.Int(0), nil
	}
	txt := arg(a, 0)
	name, val, _ := strings.Cut(txt, "=")
	var v any = strings.TrimSpace(val)
	if t := strings.TrimSpace(val); strings.HasPrefix(t, "{") && strings.HasSuffix(t, "}") {
		var list []any
		for w := range strings.FieldsSeq(t[1 : len(t)-1]) {
			list = append(list, w)
		}
		v = list
	}
	return b2i(s.sendProto("msdp", strings.TrimSpace(name), v) == nil), nil
}

func splitFirstWord(s string) (string, string) {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i], strings.TrimSpace(s[i+1:])
	}
	return s, ""
}

func (c *Client) fnGmcpSend2(in *gtfparser.Interp, a []gtfparser.Value) (gtfparser.Value, error) {
	s := c.sessionOf(arg(a, 2))
	if s == nil || s.conn == nil {
		return gtfparser.Int(0), nil
	}
	var v any
	if len(a) > 1 && a[1].String() != "" {
		v = a[1].String()
	}
	return b2i(s.sendProto("gmcp", arg(a, 0), v) == nil), nil
}

func (c *Client) fnMsdpSend2(in *gtfparser.Interp, a []gtfparser.Value) (gtfparser.Value, error) {
	s := c.sessionOf("")
	if s == nil || s.conn == nil {
		return gtfparser.Int(0), nil
	}
	var v any
	if len(a) == 2 {
		v = a[1].String()
	} else if len(a) > 2 {
		var l []any
		for _, x := range a[1:] {
			l = append(l, x.String())
		}
		v = l
	}
	return b2i(s.sendProto("msdp", arg(a, 0), v) == nil), nil
}

func (c *Client) lookupData(scheme string, a []gtfparser.Value) (any, bool) {
	s := c.sessionOf(arg(a, 1))
	if s == nil {
		return nil, false
	}
	return s.store.Resolve(scheme + ":" + arg(a, 0))
}

func (c *Client) fnGmcpGet(_ *gtfparser.Interp, a []gtfparser.Value) (gtfparser.Value, error) {
	v, _ := c.lookupData("gmcp", a)
	return gtfparser.Str(layout.ToString(v)), nil
}
func (c *Client) fnGmcpHas(_ *gtfparser.Interp, a []gtfparser.Value) (gtfparser.Value, error) {
	_, ok := c.lookupData("gmcp", a)
	return b2i(ok), nil
}
func (c *Client) fnGmcpJSON(_ *gtfparser.Interp, a []gtfparser.Value) (gtfparser.Value, error) {
	s := c.sessionOf(arg(a, 1))
	if s == nil {
		return gtfparser.Str(""), nil
	}
	return gtfparser.Str(s.store.JSON("gmcp:" + arg(a, 0))), nil
}
func (c *Client) fnMsdpGet(_ *gtfparser.Interp, a []gtfparser.Value) (gtfparser.Value, error) {
	v, _ := c.lookupData("msdp", a)
	return gtfparser.Str(flatten(v)), nil
}
func (c *Client) fnMsspGet(_ *gtfparser.Interp, a []gtfparser.Value) (gtfparser.Value, error) {
	v, _ := c.lookupData("mssp", a)
	return gtfparser.Str(flatten(v)), nil
}
