// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// cmcp.go attaches the engine's CMCP core (waypointmu/cmcp, one per connection: handshake, scopes,
// contexts, live data, packs, commands) to wpmu: it is fed the connection's GMCP messages, writes
// through the connection, and tells wpmu what to show (a reply that failed, the text-mode notice,
// a pack question). Presentation is wpmu's: its built-in Go screens (cmcpscreen.go) or the cmcp-0.2
// extension's (cmcpjs.go), both over this one core.

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/fetch"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/pack"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/cmcp"
	"github.com/itsnotyoutoday/waypointmu/net/telnet"
)

// cmcpEnabled is the %cmcp setting (default on; "off", "0", "no" disable).
func (c *Client) cmcpEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(c.in.Var("cmcp"))) {
	case "off", "0", "no", "false":
		return false
	}
	return true
}

// cmcpEnv is the telnet environment of a new connection: it carries the CMCP switch read when GMCP
// turns on (gmcpOption then holds the gate "Cobra 2" in the GMCP layer for Core.Supports.Set).
func (c *Client) cmcpEnv() *telnet.Env {
	e := telnet.NewEnv()
	on := c.cmcpWanted.Load() // set on the client goroutine at connect: the dialer runs elsewhere
	e.Do(func(i *telnet.EnvInfo) {
		if on {
			i.Extra["cmcp"] = "1"
		}
	})
	return e
}

// cmcpConfig describes this client to the server (Cobra.Hello); a host describes its displays
// (hostdisplays.go).
func (c *Client) cmcpConfig() session.Config {
	return c.cmcpHostConfig(session.Config{
		Name: WireName, Version: Version, Kind: "tty",
		Protos:         []int{2}, // CMCP 2 only (spec 20.2): never "Cobra 1"
		CmcpWait:       c.cmcpWaitFor(),
		LevelCap:       c.cmcpLevelCap(),
		Surfaces:       []string{"screen", "panel"}, // spec 20.14.2: wpmu draws screens and cell panels, no docks or floats
		Render:         &msg.Render{Kind: "cell", FPS: 4},
		Themes:         cmcpThemeNames(),
		Theme:          c.cmcpTheme(),
		MaxBody:        65536, // the Welcome with the whole catalogue is about 20 KiB
		PackConsent:    c.consentMode(),
		ScreenCatalog:  pack.SessionCatalog, // the screen menu: the 14 built-in screens and the packages each needs
		LayerSendsGate: true,                // the GMCP layer sends Core.Hello and Core.Supports.Set
		Packs:          &msg.HelloPacks{Formats: []int{1}, Inline: true, HTTPS: true},
		Logf: func(f string, a ...any) {
			if c.in.Var("cmcp_debug") != "" {
				c.Post(func(*gtfparser.Interp) { c.echoLine("% cmcp: " + fmt.Sprintf(f, a...)) })
			}
		},
	})
}

// cmcpStore is the client-wide content cache, signer pins and consent answers (data folder cmcp/).
func (c *Client) cmcpStore() *cmcp.Store {
	if c.cmStore == nil {
		c.cmStore = cmcp.NewStore(filepath.Join(dataDir(c.cfg.HomeDir), "cmcp"))
	}
	return c.cmStore
}

// cmcpHub holds each world's current core for scripts (wpmu.cmcp.*).
func (c *Client) cmcpHub() *cmcp.Hub {
	if c.cmHub == nil {
		c.cmHub = cmcp.NewHub()
	}
	return c.cmHub
}

// cmcpNew makes the core of session s's connection.
func (c *Client) cmcpNew(s *Session) *cmcp.Session {
	core := cmcp.New(cmcp.Options{
		World: s.World.Name, Host: s.World.Host, Config: c.cmcpConfig(), Store: c.cmcpStore(), Now: c.cfg.Now,
		Send: func(pkg string, payload any) error {
			if s.conn == nil {
				return fmt.Errorf("no connection")
			}
			return s.sendProto("gmcp", pkg, payload)
		},
		Async: func(work func(context.Context) ([]byte, error), done func([]byte, error)) {
			asyncNet(c.run, work, func(b []byte, err error) { done(b, err); c.afterTask() })
		},
		Consent: c.consentMode,
		Policy:  func(a *msg.Assets) fetch.Policy { return c.fetchPolicy(s, a) },
		Wait:    c.cmcpWaitFor,
	})
	core.Listen(func(e cmcp.Event) { c.cmcpEvent(s, core, e) })
	c.cmcpHub().Set(s.World.Name, core)
	return core
}

// cmcpEvent shows what the core reports.
func (c *Client) cmcpEvent(s *Session, core *cmcp.Session, e cmcp.Event) {
	if s.cm != core {
		return // a core this connection replaced (/restart)
	}
	switch e.Kind {
	case cmcp.Note:
		c.cmcpNote(s, e.Note)
	case cmcp.Sound:
		c.cmcpSounds(s, e.Sounds)
	case cmcp.TextMode:
		c.echoTo(s.scr, "", "% CMCP: "+e.Text+".")
	case cmcp.Debug:
		c.cmcpDebug("%s", e.Text)
	case cmcp.Echo:
		c.cmcpEcho(s, e.Text)
	case cmcp.PackAccepted:
		kind := "interface pack"
		if e.Job.Ref.Kind == "theme" {
			kind = "interface theme"
		}
		c.echoTo(s.scr, "", fmt.Sprintf("%% Accepted %s %s %s from %s", kind, e.Job.Ref.ID, e.Job.Ref.Version, s.World.Host))
	case cmcp.PackAsk:
		kind := "layout pack"
		if e.Job.Ref.Kind == "theme" {
			kind = "theme pack"
		}
		c.echoTo(s.scr, "", fmt.Sprintf("%% %s offers a %s %q %s (%d KiB). Use it? /cmcp pack allow | deny   (or F5 / F6)",
			s.World.Host, kind, e.Job.Ref.ID, e.Job.Ref.Version, (e.Job.Ref.Size+1023)/1024))
	case cmcp.Changed:
		c.cmcpDirty(s)
	}
}

// cmcpOption reacts to telnet option 201 changing on session s.
func (c *Client) cmcpOption(s *Session, on bool) {
	if !c.cmcpEnabled() {
		return
	}
	if !c.cmcpActive(s.World.Name) {
		// not installed or not active here: no CMCP, the game's text only (and a hint, once)
		if on {
			c.cmcpHint(s)
		}
		return
	}
	js := c.cmcpUses(s) == "js"
	if js && c.scriptsDisabled(s.World.Name) {
		if on {
			c.echoLine("% cmcp-0.2: scripts are off for " + s.World.Name + "; CMCP stays off.")
		}
		return
	}
	if s.cm == nil {
		s.cm = c.cmcpNew(s)
	}
	if js { // the cmcp-0.2 extension draws (decisions R4, C19, C26; jsstage.go)
		if on {
			c.jsCmcpStart(s)
		} else {
			c.jsCmcpStop(s.World.Name, "gmcp off")
		}
	}
	s.cm.Option(on)
}

// cmcpReceive hands one GMCP message to the core (the generic GMCP store keeps it too).
func (c *Client) cmcpReceive(s *Session, m telnet.Message) {
	if s.cm == nil {
		return
	}
	var raw json.RawMessage
	if m.Raw != "" {
		raw = json.RawMessage(m.Raw)
	}
	s.cm.Feed(m.Name, raw)
}

// cmcpPump moves what the core produced to the game and to the player (after the screen code acted
// on the core directly).
func (c *Client) cmcpPump(s *Session) {
	if s.cm != nil {
		s.cm.Pump()
	}
}

func (c *Client) cmcpDebug(f string, a ...any) {
	if c.in.Var("cmcp_debug") != "" {
		c.echoLine("% cmcp: " + fmt.Sprintf(f, a...))
	}
}

// cmcpNote shows the notifications that need a line of text.
func (c *Client) cmcpNote(s *Session, n session.Note) {
	switch n.Kind {
	case session.NoteReply, session.NoteCmdTimeout:
		c.cmcpReply(s, n)
	case session.NoteReady:
		// one quiet line, so the player knows the keys; everything else lives behind /cmcp status
		if !s.cmScr().told && c.cmcpScreensOn() {
			s.cmScr().told = true
			c.echoTo(s.scr, "", "% CMCP: interface available. Tab: screen keys, F3: log view, F4: screen off, /cmcp status.")
		}
	case session.NoteError:
		c.cmcpDebug("server error: %s", n.Text)
	case session.NoteState, session.NoteLog:
		c.cmcpDebug("%s", n.Text)
	}
}

// cmcpLevelCap is %cmcp_level: the most wpmu draws (1 text, 2 widgets, 3 full console look; default 3, spec 20.14.9).
func (c *Client) cmcpLevelCap() int {
	if n, err := strconv.Atoi(strings.TrimSpace(c.in.Var("cmcp_level"))); err == nil && n >= 1 && n <= 3 {
		return n
	}
	return 0
}

// cmcpWaitFor is %cmcp_wait: how long a game that stays silent after GMCP came on is given to
// answer Cobra.Server before wpmu says it is staying a plain MUD client (default 3 s).
func (c *Client) cmcpWaitFor() time.Duration {
	if v := strings.TrimSpace(c.in.Var("cmcp_wait")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 {
			return time.Duration(f * float64(time.Second))
		}
	}
	return 3 * time.Second
}

// cmcpTick drives the cores' timers (resync retries, command timeouts, the cmcp_wait silence).
func (c *Client) cmcpTick() {
	for _, s := range c.order {
		if s.cm != nil {
			s.cm.Tick()
		}
	}
}

// cmcpDirty repaints when the foreground session's model changed.
func (c *Client) cmcpDirty(s *Session) {
	if s == c.fg {
		c.scheduleRender()
	}
}

// consentMode is %cmcp_pack_consent: always (default: packs and themes announced by the game's
// origin are taken; every check stays), ask (the F5/F6 question) or never.
func (c *Client) consentMode() string {
	switch v := strings.ToLower(strings.TrimSpace(c.in.Var("cmcp_pack_consent"))); v {
	case "ask", "never":
		return v
	}
	return "always"
}

// fetchPolicy is the origin policy of one connection's downloads (packs and definitions).
func (c *Client) fetchPolicy(s *Session, a *msg.Assets) fetch.Policy {
	return cmcp.DefaultPolicy(s.World.Host, a, cmcp.PolicyOptions{
		DevTLS: onVar(c.in.Var("cmcp_dev_tls")),
		// developer-only (%cmcp_dev_loopback_http, default off): an http:// origin is accepted only when it is
		// loopback, equal to one THIS connection's Welcome announced, and the game host is loopback too
		DevLoopbackHTTP: onVar(c.in.Var("cmcp_dev_loopback_http")),
		Origins:         strings.Fields(c.in.Var("cmcp_origins")),
	})
}

// cmcpClock is the poll hook (called every 250 ms from pollLoop).
func (c *Client) cmcpClock() { c.cmcpTick() }

// cmcpAfterRestore re-handshakes CMCP on the connections a /restart carried over: the new process
// has no session state, so it declares afresh (Core.Supports.Remove then Set, which a server treats
// as a new offer) and the server answers with Cobra.Server, Welcome, the console and full snapshots.
func (c *Client) cmcpAfterRestore() {
	if !c.cmcpEnabled() {
		return
	}
	for _, s := range c.order {
		if s.conn == nil || !s.open() || !s.conn.Enabled(telnet.OptGMCP, telnet.Them) || !c.cmcpActive(s.World.Name) {
			continue
		}
		c.cmcpWanted.Store(true)
		if s.cm != nil {
			s.cm.Close()
		}
		s.cm = nil
		c.cmcpOption(s, true)
		s.sendProto("gmcp", "Core.Supports.Remove", []string{"Cobra"})
		s.sendProto("gmcp", "Core.Supports.Set", c.gm.Supports(s.World.Name))
	}
}

// cmcpStatus is /cmcp status.
func (c *Client) cmcpStatus(s *Session) []string {
	if !c.cmcpEnabled() {
		return []string{"% CMCP is off (%cmcp=off)."}
	}
	if s != nil && !c.cmcpActive(s.World.Name) {
		if !c.cmcpInstalled() {
			return []string{"% CMCP is off: " + libMissingWhy(c.cfg.HomeDir, cmcpExtID) + " (/package install cmcp-0.2 installs it and turns it on here)."}
		}
		return []string{"% CMCP is off in " + s.World.Name + ": cmcp-0.2 is not active here (/package -e cmcp-0.2)."}
	}
	if s == nil || s.cm == nil {
		return []string{"% CMCP: no GMCP connection in the foreground."}
	}
	u := s.cm.UI()
	l := []string{fmt.Sprintf("%% CMCP: %s (protocol %d)", u.State, u.Proto)}
	switch {
	case s.cmcpJS && c.js != nil && c.js.cmcp[s.World.Name] != nil:
		l = append(l, "% screens: drawn by the cmcp-0.2 extension (enable_builtin_cmcp2 is off)")
	case s.cmcpJS:
		l = append(l, "% screens: the cmcp-0.2 extension is loading")
	default:
		l = append(l, "% screens: wpmu's built-in screens")
	}
	if u.Server != nil {
		l = append(l, fmt.Sprintf("%% server: %s %s %s", u.Server.Server, u.Server.Game, u.Server.Build))
	}
	if u.V2 {
		l = append(l, c.cmcpStatusV2(u)...)
	} else {
		l = append(l, "% (protocol 1 state: no longer spoken by this build)")
	}
	if u.Screen.ID != "" {
		x := u.Screen.ID
		if u.Screen.Fallback {
			x += " (showing " + u.Screen.Resolved + " until the pack is available)"
		}
		l = append(l, "% screen: "+x)
	}
	if len(u.Subs) > 0 {
		var ss []string
		for _, sub := range u.Subs {
			ss = append(ss, fmt.Sprintf("%s[%s,seq %d]", sub.Pkg, sub.Source, u.Seqs[sub.Pkg]))
		}
		sort.Strings(ss)
		l = append(l, "% subscriptions: "+strings.Join(ss, " "))
	}
	l = append(l, fmt.Sprintf("%% commands: %d allowed now, %d in the catalogue, %d pending", len(u.Commands), len(u.Catalogue), u.Pending))
	return l
}

// cmcpKeyDefs gives the keys the CMCP screen consumes a harmless TF definition, so the engine's
// undefined-key error ("The key shift_tab is undefined") never appears when no screen is up. A
// definition the player made is left alone.
func (c *Client) cmcpKeyDefs(in *gtfparser.Interp) {
	for _, k := range []string{"shift_tab", "f2", "f3", "f4", "f5", "f6"} {
		if in.Var("cmcp_nodef_"+k) == "" {
			in.Exec("/def -q key_" + k + " = /test 1")
		}
	}
}

// cmcpStatusV2 is the protocol 2 part of /cmcp status: the definition, the scopes with their
// owners, the context stack with the types and the active layout (spec 20.4).
func (c *Client) cmcpStatusV2(u *session.UI) []string {
	var l []string
	switch {
	case u.Def != nil:
		l = append(l, fmt.Sprintf("%% definition: %s %s (%s...)", u.Def.ID, u.Def.Version, short(u.Def.SHA256)))
	case u.Server != nil && u.Server.Def != nil:
		l = append(l, fmt.Sprintf("%% definition: %s %s announced, not held yet", u.Server.Def.ID, u.Server.Def.Version))
	default:
		l = append(l, "% definition: none")
	}
	if u.TextClient {
		l = append(l, "% text client: the definition was refused ("+u.TextReason+")")
	}
	var names []string
	for n := range u.Scopes {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		sv := u.Scopes[n]
		o := "nobody"
		if sv.Owner != nil {
			o = sv.Owner.ID
			if sv.Owner.Name != "" {
				o = sv.Owner.Name + " (" + sv.Owner.ID + ")"
			}
			o += fmt.Sprintf(" epoch %d", sv.Owner.Epoch)
			if sv.Owner.AI {
				o += ", AI"
			}
		}
		l = append(l, fmt.Sprintf("%% scope %s: %s", n, o))
	}
	for _, e := range slices.Backward(u.Stack2) {

		mark := " "
		if e.Active {
			mark = "*"
		}
		x := fmt.Sprintf("%% context %s %s %s priority %d layout %s surface %s", mark, e.Key, e.Type, e.Priority, e.EffectiveLayout, e.Surface)
		if e.Readonly {
			x += " read-only"
		}
		if e.Surface != "" && e.Surface != "screen" {
			x += " (pane)"
		}
		l = append(l, x)
	}
	if len(u.Stack2) == 0 {
		l = append(l, "% contexts: none")
	}
	return l
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}
