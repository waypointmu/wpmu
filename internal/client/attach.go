// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/line"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/swp/wire"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

// /attach: this wpmu as a head of another engine (`wpmu --headless`, or any wpmu with the
// squatter on), over SWP with ext.head (waypointmu front/remote). Every session the engine holds
// shows here as a world named <world>@<host>: its text arrives from the engine's ring (with what
// was missed replayed on attach and resume), and what is typed in it goes to the engine, which
// sends it to the game. The engine keeps the sessions: /attach detach (or /detach) and quitting
// leave them running there.
//
// Security is the squatter's: the first time, a short pairing code made with /relay pair on the
// engine registers this machine's ed25519 device key (~/.wpmu/attach/device.key, 0600) and proves
// which certificate is the engine's (swp/wire, pake.go). That certificate is pinned (its
// fingerprint is kept in ~/.wpmu/attach/known_engines); an engine paired by its public name is
// verified as any web server is.

type attachState struct {
	link  *remote.Link
	local *remote.Local     // runs the attached worlds' scripts here (attachlocal.go)
	names map[string]string // the engine's session id -> local world name
	open  map[string]bool   // local world -> its session is connected (for connect events)
	gmcp  map[string]bool   // local world -> GMCP resumed for it
	// collect is where attachCommit puts a line's output while Line waits for it
	collect *[]line.Line
	target  string // host[:port] as given
	host    string // the suffix of the local world names
	state   string
	sent    []attachSent // lines sent from here whose echo the engine still owes
}

// attachRemote is a local world shown for a session held by the engine.
type attachRemote struct {
	id   string // the engine's session id
	name string // the session's world name there, as last told
	// echoOff is that the game there turned echo off (a password prompt)
	echoOff bool
}

func (c *Client) attachDir() string { return filepath.Join(wpmuHome(c.cfg.HomeDir), "attach") }

// cmdAttach is /attach [-l] host[:port] [pairing code], /attach suspend|resume|detach|status.
func (c *Client) cmdAttach(_ *tfe.Interp, args string) tfe.Value {
	f := strings.Fields(args)
	if len(f) == 0 || f[0] == "status" {
		c.attachStatus()
		return tfe.Int(1)
	}
	switch f[0] {
	case "suspend":
		return c.attachSuspend()
	case "resume":
		return c.attachResume()
	case "detach":
		if c.att == nil {
			c.out("% /attach detach: not attached")
			return tfe.Int(0)
		}
		return c.attachDetach()
	}
	insecure := false
	if f[0] == "-l" {
		insecure = true
		f = f[1:]
	}
	if len(f) == 0 || len(f) > 3 {
		c.out("% usage: /attach [-l] host[:port] [pairing code]  (or /attach suspend|resume|detach|status)")
		return tfe.Int(0)
	}
	if c.att != nil || c.attPairing {
		c.out("% /attach: already attached (/detach first)")
		return tfe.Int(0)
	}
	target := f[0]
	at, err := remote.ParseAddress(strings.Join(f, " "), 0)
	if err != nil {
		c.out("% /attach: " + err.Error())
		return tfe.Int(0)
	}
	code, host := at.Code, at.Host
	url, err := remote.URLFor(target, insecure)
	if !strings.Contains(target, "://") && at.Path != "" {
		url = "wss://" + net.JoinHostPort(at.Host, strconv.Itoa(at.Port)) + at.Path
	}
	if err != nil {
		c.out("% /attach: " + err.Error())
		return tfe.Int(0)
	}
	if insecure && !isLoopbackName(host) {
		c.out("% /attach: -l (no TLS) is only allowed to this machine")
		return tfe.Int(0)
	}
	if insecure && code != "" {
		c.out("% /attach: a pairing code needs TLS: there is no certificate for it to prove over -l")
		return tfe.Int(0)
	}
	key, err := auth.LoadOrCreateKey(filepath.Join(c.attachDir(), "device.key"))
	if err != nil {
		c.out("% /attach: device key: " + err.Error())
		return tfe.Int(0)
	}
	pin := c.knownEngines()[strings.ToLower(target)]
	caps := c.jsCaps()
	caps.Frontend = display.TUI
	st := &attachState{target: target, host: host}
	name, _ := os.Hostname()
	// the attached worlds' scripts run here, fed by the relay's stream (attachlocal.go)
	st.local = remote.NewLocal(remote.LocalConfig{Relay: host, Sink: attachSink{c: c, st: st}, Runner: attachRunner{c: c, st: st},
		Post: func(f func()) { c.Post(func(*tfe.Interp) { f(); c.afterTask() }) },
		WorldKey: func(info proto.SessionInfo) string { // the relay identity (relayworld.go)
			if info.Host == "" || info.Port <= 0 {
				return c.attachNameFor(st, info)
			}
			return mpkg.RelayWorld(info.Host, info.Port, st.host)
		}})
	cfg := remote.LinkConfig{URL: url, InsecureLoopback: insecure, Key: key, DeviceName: "wpmu on " + name, ClientName: "wpmu",
		Label: c.in.Var("client_label"), Fingerprint: pin, Display: &caps, Sink: st.local, AutoReconnect: true}
	connect := func() {
		st.link = remote.NewLink(cfg)
		st.local.SetLink(st.link)
		c.att = st
		go func(l *remote.Link) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_ = l.Connect(ctx) // the outcome arrives as a link state
		}(st.link)
	}
	if code == "" {
		connect()
		return tfe.Int(1)
	}
	c.attPairing = true
	go func() {
		p, err := wire.Pair(context.Background(), url, wire.PairOptions{Key: key, Code: code, DeviceName: cfg.DeviceName})
		c.Post(func(*tfe.Interp) {
			c.attPairing = false
			if err != nil {
				c.out("% /attach: " + err.Error())
			} else {
				c.rememberEngine(target, p.Fingerprint)
				cfg.Fingerprint = p.Fingerprint
				connect()
			}
			c.afterTask()
		})
	}()
	return tfe.Int(1)
}

// attachDetach is /detach while attached to an engine (detach.go has the other meaning): the link
// closes, the engine keeps every session running.
func (c *Client) attachDetach() tfe.Value {
	st := c.att
	c.att = nil
	go st.link.Close()
	for _, s := range c.reg().Remotes(st.target) {
		s.endReason = "detached"
		c.zombie(s)
	}
	c.out("% detached from " + st.target + ": its sessions keep running there (/attach " + st.target + " to come back)")
	return tfe.Int(1)
}

func (c *Client) attachSuspend() tfe.Value {
	st := c.att
	if st == nil {
		c.out("% /attach suspend: not attached")
		return tfe.Int(0)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		n := st.link.Suspend(ctx)
		c.Post(func(*tfe.Interp) {
			c.out(fmt.Sprintf("%% suspended: %d session(s) detached; they keep running on %s (/attach resume)", n, st.target))
		})
	}()
	return tfe.Int(1)
}

func (c *Client) attachResume() tfe.Value {
	st := c.att
	if st == nil {
		c.out("% /attach resume: not attached")
		return tfe.Int(0)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = st.link.Resume(ctx)
	}()
	return tfe.Int(1)
}

func (c *Client) attachStatus() {
	st := c.att
	if st == nil {
		c.out("% not attached to an engine (/attach host[:port] [code])")
		return
	}
	in := st.link.Info()
	l := fmt.Sprintf("%% attached to %s: %s", st.target, in.State)
	if in.Message != "" {
		l += " (" + in.Message + ")"
	}
	c.out(l, fmt.Sprintf("%%   %d session(s), role %s, fingerprint %s", len(in.Sessions), orStr(in.Role, "?"), orStr(in.Fingerprint, "none")))
}

// attachSink receives the link's messages on its goroutine and hands them to the loop.
type attachSink struct {
	c  *Client
	st *attachState
}

func (attachSink) ID() head.ID     { return "attach" }
func (attachSink) Kind() head.Kind { return head.TUI }
func (attachSink) Close(string)    {}
func (k attachSink) Deliver(b []head.Message) error {
	k.c.Post(func(*tfe.Interp) {
		k.c.attachDeliver(k.st, b)
		k.c.afterTask()
	})
	return nil
}

// attachDeliver shows what the engine sent. On the loop.
func (c *Client) attachDeliver(st *attachState, batch []head.Message) {
	if c.att != st {
		return // detached meanwhile
	}
	for _, m := range batch {
		switch p := m.Payload.(type) {
		case remote.Info:
			c.attachLinkState(st, p)
		case proto.SessionInfo:
			c.attachSession(st, p)
		case remote.Removed:
			if s := c.attachByID(st, p.Session); s != nil {
				s.endReason = "dismissed"
				c.zombie(s)
				c.reg().ClearRemote(s)
			}
		case remote.Gap:
			if s := c.attachByID(st, p.Session); s != nil {
				c.ui.AddLine(s.scr, ui.PlainCells(fmt.Sprintf("%% %d line(s) were lost while away (the engine's scrollback moved on)", p.Missed), attrDim()))
			}
		case line.Line:
			if m.Class != head.Entry {
				c.out(lineText(p)) // a note from the link itself
				continue
			}
			s := c.attachByID(st, m.Session)
			if s == nil {
				continue
			}
			if p.Origin == line.Local && !c.attachShowsEcho(st, m.Session, p.Text()) {
				continue
			}
			c.ui.AddLine(s.scr, spansToCells(protoSpans(p.Spans)))
			s.lastRecv = c.cfg.Now()
		}
	}
	c.scheduleRender()
}

func (c *Client) attachLinkState(st *attachState, in remote.Info) {
	if in.State == st.state {
		return
	}
	st.state = in.State
	switch in.State {
	case remote.StateAttached:
		if in.Fingerprint != "" {
			c.rememberEngine(st.target, in.Fingerprint)
		}
		c.out(fmt.Sprintf("%% attached to %s: %d session(s) (fingerprint %s)", st.target, len(in.Sessions), in.Fingerprint))
		for _, s := range c.reg().Remotes(st.target) {
			if s.state == tfe.SockZombie {
				s.state = tfe.SockConnected
			}
		}
	case remote.StateDetached:
		c.out("% detached from " + st.target + " (suspended): its sessions keep running there; /attach resume")
	case remote.StateUnreachable:
		c.out("% " + st.target + " is unreachable: " + in.Message)
	}
}

// attachSession creates or updates the local world for one of the engine's sessions.
func (c *Client) attachSession(st *attachState, info proto.SessionInfo) {
	s := c.attachByID(st, info.ID)
	if s == nil {
		name := c.attachNameFor(st, info)
		w := World{Name: name, Host: info.Host, Port: strconv.Itoa(info.Port), SSL: info.TLS}
		s = c.newSession(w, tfe.ConnectOptions{NoLogin: true}, c.wscreen(name))
		s.remote = &attachRemote{id: info.ID}
		if info.Host != "" && info.Port > 0 {
			s.key = mpkg.RelayWorld(info.Host, info.Port, st.host) // its scripts' world (relayworld.go)
			c.relayKeyMigrate(name, s.key)
		}
		s.restartEnd = "held by " + st.target + " (/attach): attach again after the restart"
		s.state = tfe.SockConnected
		s.connectedAt = c.cfg.Now()
		c.registerSession(s, nil) // under its name and its relay identity, as scripts and packages name the world
		if c.fg() == nil {
			c.foreground(s, true)
		}
	}
	if want := attachWorldName(info.Name, st.host); s.remote.name != "" && s.remote.name != info.Name && c.sess(want) == nil {
		// the world was renamed on the engine: the local world follows, keeping its screen
		old := s.World.Name
		if _, ok := c.in.World(old); ok {
			if _, err := c.in.RenameWorld(old, want); err != nil {
				c.worldRenamed(old, want)
			}
		} else {
			c.worldRenamed(old, want)
		}
	}
	s.remote.name = info.Name
	if off := info.RemoteEcho && info.State != proto.StateEnded; off != s.remote.echoOff {
		// the game asked for a password there: typing is hidden and not kept here either
		s.remote.echoOff = off
		c.in.SetLocalEcho(s.sockKey(), !off)
		c.scheduleRender()
	}
	if info.State == proto.StateEnded && !s.dead() {
		s.endReason = info.EndReason
		c.ui.AddLine(s.scr, ui.PlainCells("% the game connection ended on "+st.target+": "+orStr(info.EndDetail, info.EndReason), attrDim()))
		c.zombie(s)
	}
}

// attachSend is a line typed in an attached world: it goes to the engine.
func (c *Client) attachSend(s *Session, text string) error {
	if c.att == nil {
		return fmt.Errorf("not attached")
	}
	if !c.localEchoOf(s) {
		// a password prompt: the engine must not record, echo or log it
		c.att.link.SendSecret(s.remote.id, text)
		return nil
	}
	c.att.noteSent(s.remote.id, text, c.cfg.Now())
	if c.att.local != nil {
		// the user's typed line always goes; a script's only while this display has the scripts
		// focus (head.scripts auto; remote.Local drops it otherwise and says so once)
		return c.att.local.Send(s.scriptWorld(), text)
	}
	c.att.link.SendLine(s.remote.id, text)
	return nil
}

// attachClose is /dc in an attached world: the engine ends the game connection.
func (c *Client) attachClose(s *Session) {
	if st := c.att; st != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = st.link.CloseWorld(ctx, s.remote.id)
		}()
	}
}

// attachWorldName is <world>@<host> with what TF cannot quote replaced.
func attachWorldName(world, host string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '%', '$', '\\', ';', '"', '\'', '`':
			return '_'
		}
		return r
	}, world+"@"+host)
}

func isLoopbackName(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(strings.Trim(h, "[]"))
	return ip != nil && ip.IsLoopback()
}

// knownEngines are the pinned fingerprints, one "host[:port] fingerprint" per line.
func (c *Client) knownEngines() map[string]string {
	out := map[string]string{}
	f, err := os.Open(filepath.Join(c.attachDir(), "known_engines"))
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if p := strings.Fields(sc.Text()); len(p) == 2 && !strings.HasPrefix(p[0], "#") {
			out[strings.ToLower(p[0])] = p[1]
		}
	}
	return out
}

func (c *Client) rememberEngine(target, fp string) {
	k := c.knownEngines()
	if k[strings.ToLower(target)] == fp {
		return
	}
	k[strings.ToLower(target)] = fp
	if fp == "" { // paired by name: nothing is pinned
		delete(k, strings.ToLower(target))
	}
	keys := make([]string, 0, len(k))
	for t := range k {
		keys = append(keys, t)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("# engines /attach trusts: host[:port] and the SHA-256 fingerprint of its certificate\n")
	for _, t := range keys {
		b.WriteString(t + " " + k[t] + "\n")
	}
	_ = os.MkdirAll(c.attachDir(), 0o700)
	_ = os.WriteFile(filepath.Join(c.attachDir(), "known_engines"), []byte(b.String()), 0o600)
}

// protoSpans is the reverse of front/remote's SpansOf, for wpmu's cell conversion.
func protoSpans(in []line.Span) []proto.Span {
	out := make([]proto.Span, 0, len(in))
	for _, s := range in {
		p := proto.Span{S: s.Text, B: s.Attr&line.Bold != 0, Dim: s.Attr&line.Dim != 0, I: s.Attr&line.Italic != 0,
			U: s.Attr&line.Underline != 0, St: s.Attr&line.Strike != 0, Blink: s.Attr&line.Blink != 0, Rev: s.Attr&line.Reverse != 0}
		p.Fg, p.Bg = protoColor(s.Fg), protoColor(s.Bg)
		out = append(out, p)
	}
	return out
}

func protoColor(c line.Color) *proto.Color {
	switch c.Kind {
	case line.Indexed:
		x := proto.Palette(c.Index)
		return &x
	case line.RGB:
		x := proto.RGB(uint8(c.RGB>>16), uint8(c.RGB>>8), uint8(c.RGB))
		return &x
	}
	return nil
}

func lineText(l line.Line) string {
	var b strings.Builder
	for _, s := range l.Spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

func attrDim() layout.Attr { return layout.Attr{Dim: true} }
