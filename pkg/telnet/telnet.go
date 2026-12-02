// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package telnet makes gtf's connection stack (internal/net) usable from
// other programs: a MU* connection over TCP or TLS with telnet option
// negotiation, IAC escaping, charset handling, MCCP2, prompts, and the GMCP,
// MSDP and MSSP protocols. Everything here is an alias of the internal
// package, so gtf and its users run the same code.
//
// A program chooses which options it speaks by passing Options.Handlers:
// Handlers("naws", "charset") for a plain client, adding GMCP("Core 1", ...)
// for one that speaks GMCP. Any option without a handler is refused, so a
// server offering GMCP to a plain client is told WONT/DONT. A program can
// also supply its own Handler (for example its own TERMINAL-TYPE answers).
package telnet

import (
	gnet "github.com/itsnotyoutoday/gtf/internal/net"
	"github.com/itsnotyoutoday/gtf/internal/net/proto/gmcp"
	itel "github.com/itsnotyoutoday/gtf/internal/net/telnet"
)

// The connection and its events.
type (
	Conn         = gnet.Conn
	Options      = gnet.Options
	Transport    = gnet.Transport
	TCP          = gnet.TCP
	TLS          = gnet.TLS
	Event        = gnet.Event
	Text         = gnet.Text
	Prompt       = gnet.Prompt
	Subneg       = gnet.Subneg
	OptionChange = gnet.OptionChange
	Message      = gnet.Message
	Closed       = gnet.Closed
)

// Writing option handlers.
type (
	Handler = itel.Handler
	Session = itel.Session
	Policy  = itel.Policy
	Side    = itel.Side
	Env     = itel.Env
	EnvInfo = itel.EnvInfo
)

// Dial connects over t and starts the telnet machine; NewConn wraps an
// already-open stream. Events arrive on Conn.Events(); the last is Closed.
var (
	Dial    = gnet.Dial
	NewConn = gnet.NewConn
	NewEnv  = itel.NewEnv
)

var ErrClosed = gnet.ErrClosed

// Sides of an option and the option numbers.
const (
	Them = itel.Them
	Us   = itel.Us

	OptBinary  = itel.OptBinary
	OptEcho    = itel.OptEcho
	OptSGA     = itel.OptSGA
	OptTType   = itel.OptTType
	OptEOR     = itel.OptEOR
	OptNAWS    = itel.OptNAWS
	OptNewEnv  = itel.OptNewEnv
	OptCharset = itel.OptCharset
	OptMSDP    = itel.OptMSDP
	OptMSSP    = itel.OptMSSP
	OptMXP     = itel.OptMXP
	OptGMCP    = itel.OptGMCP
)

// Handlers returns gtf's built-in option handlers with the given names
// (as their Name() reports them): "naws", "charset", "eor", "sga", "echo",
// "mccp2", "ttype", "newenv", "gmcp", "msdp", "mssp". Unknown names are
// skipped. With no names it returns none.
func Handlers(names ...string) []Handler {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	var out []Handler
	for _, h := range itel.NewHandlers() {
		if want[h.Name()] {
			out = append(out, h)
		}
	}
	return out
}

// HandlerNames lists the names of every built-in handler.
func HandlerNames() []string {
	var out []string
	for _, h := range itel.NewHandlers() {
		out = append(out, h.Name())
	}
	return out
}

// GMCP returns a GMCP handler that announces exactly the given packages in
// Core.Supports.Set (e.g. "Core 1", "NPC 1") instead of gtf's defaults.
func GMCP(supports ...string) Handler {
	h := gmcp.New()
	h.Supports = append([]string(nil), supports...)
	return h
}
