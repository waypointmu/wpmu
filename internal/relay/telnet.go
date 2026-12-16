// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import "slices"

// Telnet command bytes.
const (
	iac  = 255
	dont = 254
	do   = 253
	wont = 252
	will = 251
	sb   = 250
	se   = 240
)

// negotiation follows which telnet options the game has turned on. A game offers an option once,
// to the client that was there; a client that attaches later (a reloaded page) knows nothing of
// it, and would never turn on GMCP again. So the offers are repeated to it.
type negotiation struct {
	state byte              // 0 text, iac, a command byte awaiting its option, sb inside a subnegotiation
	sbIAC bool              // an IAC was seen inside the subnegotiation
	will  map[byte]bool     // options the game says it does (IAC WILL)
	ask   map[byte]bool     // options the game asks the client to do (IAC DO)
	sub   []byte            // the subnegotiation being read, from its option, up to maxStateMessage
	gmcp  map[string][]byte // the last message of each stateful GMCP name, as a whole sequence
}

// stateMessages are the GMCP messages that each say how something is now, so the last one is all a
// new client needs. Messages that are events or changes to earlier ones must not be repeated.
var stateMessages = map[string]bool{
	"char.name": true, "char.vitals": true, "char.status": true, "char.statusvars": true,
	"char.stats": true, "char.maxstats": true, "char.base": true, "char.worth": true,
	"room.info": true, "group": true,
}

const maxStateMessage = 16 << 10

// stateReplay is the remembered GMCP state messages, in a fixed order.
func (n *negotiation) stateReplay() []byte {
	if !n.will[201] {
		return nil
	}
	names := make([]string, 0, len(n.gmcp))
	for name := range n.gmcp {
		names = append(names, name)
	}
	slices.Sort(names)
	var out []byte
	for _, name := range names {
		out = append(out, n.gmcp[name]...)
	}
	return out
}

// feed reads the game's bytes. A sequence may be split across reads.
func (n *negotiation) feed(p []byte) {
	for _, b := range p {
		switch n.state {
		case 0:
			if b == iac {
				n.state = iac
			}
		case iac:
			switch b {
			case will, wont, do, dont, sb:
				n.state, n.sbIAC, n.sub = b, false, n.sub[:0]
			default: // IAC IAC, or a command with no option
				n.state = 0
			}
		case sb:
			if len(n.sub) <= maxStateMessage {
				n.sub = append(n.sub, b)
			}
			switch {
			case n.sbIAC && b == se:
				n.state = 0
				if len(n.sub) > 2 && len(n.sub) <= maxStateMessage && n.sub[0] == 201 {
					seq := append([]byte{iac, sb}, n.sub...)
					if name := gmcpName(seq); stateMessages[name] {
						if n.gmcp == nil {
							n.gmcp = map[string][]byte{}
						}
						n.gmcp[name] = seq
					}
				}
			default:
				n.sbIAC = !n.sbIAC && b == iac
			}
		default:
			n.set(n.state, b)
			n.state = 0
		}
	}
}

func (n *negotiation) set(cmd, opt byte) {
	if n.will == nil {
		n.will, n.ask = map[byte]bool{}, map[byte]bool{}
	}
	switch cmd {
	case will:
		n.will[opt] = true
	case wont:
		delete(n.will, opt)
		if opt == 201 {
			n.gmcp = nil
		}
	case do:
		n.ask[opt] = true
	case dont:
		delete(n.ask, opt)
	}
}

// replay is the offers still standing, in a fixed order.
func (n *negotiation) replay() []byte {
	var out []byte
	for _, set := range []struct {
		cmd  byte
		opts map[byte]bool
	}{{do, n.ask}, {will, n.will}} {
		opts := make([]byte, 0, len(set.opts))
		for o := range set.opts {
			opts = append(opts, o)
		}
		slices.Sort(opts)
		for _, o := range opts {
			out = append(out, iac, set.cmd, o)
		}
	}
	return out
}
