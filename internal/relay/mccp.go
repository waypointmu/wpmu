// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"errors"
	"slices"
	"strings"
)

// The relay owns MCCP on the game connection. A held game outlives the page that dialed it, and a
// page that joined a zlib stream halfway could never read it, so the page is given plain telnet and
// hears nothing of the compression options. A client's mccp=1 is ignored: MCCP never reaches a client.
const (
	optMCCP1 = 85
	optMCCP2 = 86
	optMCCP3 = 87
	optNAWS  = 31
	optGMCP  = 201
)

func isMCCP(opt byte) bool { return opt == optMCCP1 || opt == optMCCP2 || opt == optMCCP3 }

const (
	// inflateStep is how much compressed input is decoded at once. Deflate expands at most about
	// 1032 times, so one step yields at most about 260 KiB.
	inflateStep = 256
	// maxInflatePerRead is the most one read from the game may expand to; more is a zip bomb.
	maxInflatePerRead = 2 << 20
	// maxWholeSubneg is the longest subnegotiation kept together before it is passed on in pieces.
	maxWholeSubneg = 256 << 10
)

var (
	errBomb         = errors.New("relay: the game's compressed stream expands too far")
	errClientSubneg = errors.New("relay: the client's subnegotiation is too long")
)

// units splits a telnet stream into whole units: a run of text, a command, or a subnegotiation up
// to its IAC SE. It keeps an unfinished sequence for the next read, so what is passed on never ends
// inside one (unless a subnegotiation is longer than maxWholeSubneg).
type units struct {
	seq      []byte // the unfinished sequence, from its IAC
	state    byte   // 0 text, iac, a command awaiting its option, sb inside a subnegotiation
	sbIAC    bool
	overflow bool // the subnegotiation was too long to keep: it is passed on as it arrives
}

// next takes the first unit, or part of one, off p. text units and whole sequences come back in
// out; seq says that out is one complete IAC sequence; nil out means more input is needed.
func (u *units) next(p []byte) (out, rest []byte, seq bool) {
	if u.state == 0 {
		i := slices.Index(p, iac)
		switch {
		case i < 0:
			return p, nil, false
		case i > 0:
			return p[:i], p[i:], false
		}
	}
	for i, b := range p {
		u.seq = append(u.seq, b)
		done := false
		switch u.state {
		case 0:
			u.state = iac
		case iac:
			switch b {
			case will, wont, do, dont, sb:
				u.state, u.sbIAC = b, false
			default:
				done = true
			}
		case sb:
			if u.sbIAC && b == se {
				done = true
			} else {
				u.sbIAC = !u.sbIAC && b == iac
			}
		default:
			done = true
		}
		if done {
			out, seq = u.seq, !u.overflow
			*u = units{}
			return out, p[i+1:], seq
		}
		if len(u.seq) >= maxWholeSubneg {
			out, u.seq, u.overflow = u.seq, nil, true
			return out, p[i+1:], false
		}
	}
	return nil, nil, false
}

// option is the option a complete sequence is about.
func option(seq []byte) (cmd, opt byte, ok bool) {
	if len(seq) < 3 {
		return 0, 0, false
	}
	switch seq[1] {
	case will, wont, do, dont, sb:
		return seq[1], seq[2], true
	}
	return 0, 0, false
}

// gameStream is the game side of one held connection. It lives as long as the game connection and
// is used only by the goroutine that reads the game.
type gameStream struct {
	u      units
	z      *inflater // the MCCP2 stream being inflated, nil while the game sends plain
	agreed bool      // DO MCCP2 has been answered
}

// feed takes bytes as the game sent them and returns plain telnet for the client, without the
// compression options, and the relay's own answers for the game.
func (g *gameStream) feed(p []byte) (out, reply []byte, err error) {
	produced := 0
	for len(p) > 0 {
		if g.z != nil {
			n := min(len(p), inflateStep)
			plain, rest, done, err := g.z.feed(p[:n])
			p = p[n:]
			if produced += len(plain); produced > maxInflatePerRead {
				return out, reply, errBomb
			}
			for len(plain) > 0 {
				plain = g.unit(plain, &out, &reply, true)
			}
			if err != nil {
				return out, reply, err
			}
			if done { // the stream ended; what follows is plain until the game starts another
				g.z, g.agreed = nil, false
				p = append(rest, p...)
			}
			continue
		}
		p = g.unit(p, &out, &reply, false)
	}
	return out, reply, nil
}

func (g *gameStream) unit(p []byte, out, reply *[]byte, compressed bool) []byte {
	b, rest, seq := g.u.next(p)
	if seq {
		if cmd, opt, ok := option(b); ok && isMCCP(opt) {
			switch {
			case cmd == will && opt == optMCCP2:
				if !g.agreed {
					g.agreed = true
					*reply = append(*reply, iac, do, opt)
				}
			case cmd == will:
				*reply = append(*reply, iac, dont, opt)
			case cmd == wont && opt == optMCCP2:
				if g.agreed {
					g.agreed = false
					*reply = append(*reply, iac, dont, opt)
				}
			case cmd == do:
				*reply = append(*reply, iac, wont, opt)
			case cmd == sb && opt == optMCCP2 && len(b) == 5 && !compressed:
				g.z = newInflater()
			}
			return rest
		}
	}
	*out = append(*out, b...)
	return rest
}

// clientStream is what one attached client sends. It drops the compression options, and passes on
// only whole sequences, so the relay's answers to the game never land inside one and a page that
// goes away halfway through one leaves nothing behind.
type clientStream struct {
	u units
	// the last byte of text in what feed last returned, if there was any (see writeController)
	tail    byte
	hasTail bool
	// the last window size (NAWS subnegotiation, whole) this feed saw, nil if none
	naws []byte
}

func (c *clientStream) feed(p []byte) (out []byte, supports bool, err error) {
	c.hasTail = false
	c.naws = nil
	for len(p) > 0 {
		var b []byte
		var seq bool
		b, p, seq = c.u.next(p)
		if c.u.overflow {
			return out, supports, errClientSubneg
		}
		if seq {
			if cmd, opt, ok := option(b); ok {
				if isMCCP(opt) {
					continue
				}
				if cmd == sb && opt == optNAWS && len(b) == 9 {
					c.naws = append([]byte(nil), b...)
				}
				if cmd == sb && opt == optGMCP {
					name := gmcpName(b)
					supports = supports || name == "core.supports.set" || name == "core.supports.add"
				}
			}
		}
		if !seq && len(b) > 0 {
			c.tail, c.hasTail = b[len(b)-1], true
		}
		out = append(out, b...)
	}
	return out, supports, nil
}

// gmcpName is the message name of a complete GMCP subnegotiation, in lower case.
func gmcpName(seq []byte) string {
	if len(seq) < 5 {
		return ""
	}
	body := string(seq[3 : len(seq)-2])
	if i := strings.IndexAny(body, " \t\r\n{["); i >= 0 {
		body = body[:i]
	}
	return strings.ToLower(body)
}

// trimHeld drops the oldest held output, to three quarters of max, cutting between telnet units.
func trimHeld(buf []byte, max int) []byte {
	if len(buf) <= max {
		return buf
	}
	target := len(buf) - max*3/4
	var u units
	rest := buf
	for len(buf)-len(rest) < target {
		b, r, seq := u.next(rest)
		if b == nil && r == nil {
			return nil
		}
		if !seq && u.state == 0 && !u.overflow && (len(b) == 0 || b[0] != iac) {
			// a run of text may be cut anywhere
			if before := len(buf) - len(rest); before+len(b) >= target {
				rest = rest[target-before:]
				break
			}
		}
		rest = r
	}
	return append([]byte(nil), rest...)
}
