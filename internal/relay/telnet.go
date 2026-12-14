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
	state byte          // 0 text, iac, a command byte awaiting its option, sb inside a subnegotiation
	sbIAC bool          // an IAC was seen inside the subnegotiation
	will  map[byte]bool // options the game says it does (IAC WILL)
	ask   map[byte]bool // options the game asks the client to do (IAC DO)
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
				n.state, n.sbIAC = b, false
			default: // IAC IAC, or a command with no option
				n.state = 0
			}
		case sb:
			switch {
			case n.sbIAC && b == se:
				n.state = 0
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
