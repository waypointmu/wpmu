// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package newenv implements NEW-ENVIRON (RFC 1572) with the MUD New-Environ Standard (MNES)
// variables: CHARSET, CLIENT_NAME, CLIENT_VERSION, MTTS and TERMINAL_TYPE. The server sends
// SEND with the names it wants (none = all) and we answer IS. IPADDRESS is never sent.
package newenv

import (
	"strconv"
	"strings"

	"github.com/itsnotyoutoday/wpmu/internal/net/proto/ttype"
	"github.com/itsnotyoutoday/wpmu/internal/net/telnet"
)

func init() { telnet.Register(func() telnet.Handler { return &H{} }) }

const (
	is, send                   = 0, 1
	varT, value, esc, uservarT = 0, 1, 2, 3
)

// Names are the variables answered to an empty SEND, in order.
var Names = []string{"CHARSET", "CLIENT_NAME", "CLIENT_VERSION", "MTTS", "TERMINAL_TYPE"}

// H is the handler.
type H struct{}

func (*H) Option() byte { return telnet.OptNewEnv }
func (*H) Name() string { return "new-environ" }
func (*H) Policy() telnet.Policy {
	return telnet.Policy{AcceptUs: true}
}
func (*H) OnNegotiate(s *telnet.Session, side telnet.Side, on bool) {}

// Values returns the MNES variables for env.
func Values(e telnet.EnvInfo) map[string]string {
	cs := e.Charset
	if cs == "" {
		cs = "ISO-8859-1"
		if e.UTF8 {
			cs = "UTF-8"
		}
	}
	term := strings.ToUpper(e.TermName)
	if term == "" {
		term = "ANSI"
	}
	return map[string]string{
		"CHARSET":        cs,
		"CLIENT_NAME":    e.ClientName,
		"CLIENT_VERSION": e.ClientVer,
		"MTTS":           strconv.Itoa(ttype.Bits(e)),
		"TERMINAL_TYPE":  term,
	}
}

type req struct {
	kind byte
	name string
}

func parse(b []byte) []req {
	var out []req
	var cur []byte
	var kind byte = 255
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case c == varT || c == uservarT:
			if kind != 255 {
				out = append(out, req{kind, string(cur)})
			}
			kind, cur = c, nil
		case c == esc && i+1 < len(b):
			i++
			cur = append(cur, b[i])
		default:
			cur = append(cur, c)
		}
	}
	if kind != 255 {
		out = append(out, req{kind, string(cur)})
	}
	return out
}

func put(out []byte, s string) []byte {
	for i := 0; i < len(s); i++ {
		if s[i] <= uservarT {
			out = append(out, esc)
		}
		out = append(out, s[i])
	}
	return out
}

// Answer builds the IS payload for a SEND payload (without the SEND byte).
func Answer(e telnet.EnvInfo, sendBody []byte) []byte {
	vals := Values(e)
	reqs := parse(sendBody)
	all := len(reqs) == 0
	out := []byte{is}
	one := func(kind byte, name string) {
		out = put(append(out, kind), name)
		if v, ok := vals[name]; ok && v != "" {
			out = put(append(out, value), v)
		}
	}
	for _, r := range reqs {
		if r.name == "" {
			if r.kind == varT {
				all = true
			}
			continue
		}
		one(r.kind, r.name) // unknown names go back without VALUE: undefined (RFC 1572)
	}
	if all {
		for _, n := range Names {
			one(varT, n)
		}
	}
	return out
}

func (*H) OnSubneg(s *telnet.Session, data []byte) bool {
	if len(data) < 1 || data[0] != send || !s.Enabled(telnet.OptNewEnv, telnet.Us) {
		return true
	}
	s.Subneg(telnet.OptNewEnv, Answer(s.Env().Snapshot(), data[1:]))
	return true
}
