// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"strings"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/lang/tf"
	"github.com/itsnotyoutoday/waypointmu/ledger"
	"github.com/itsnotyoutoday/waypointmu/swp/proto"
)

// Relays for /connect -r (waypointmu lang/tf WrapConnect; docs/design/05-forwarding.md, "Relays"):
// in wpmu the relay is the engine /attach is attached to, named by the host given to /attach.
// %connect_via names the relay a plain /connect opens new worlds on ("" or "here": this computer);
// the relay used last is kept in state.json's tui section.

type wpmuRelays struct{ c *Client }

// Names is the attached engine, by the host /attach was given.
func (r wpmuRelays) Names() []string {
	if st := r.c.att; st != nil {
		return []string{st.host}
	}
	return nil
}

func (r wpmuRelays) Default() string {
	v := strings.TrimSpace(r.c.in.Var("connect_via"))
	if strings.EqualFold(v, "here") || strings.EqualFold(v, "local") {
		return ""
	}
	return v
}

func (r wpmuRelays) Last() string {
	return ledger.Open(dataDirFor(r.c.cfg.HomeDir)).String(ledger.TUI, "connect", "last_relay")
}

// Open asks the attached engine to connect the world; the answer comes back as its session (a
// world@host here) or as a line saying why not.
func (r wpmuRelays) Open(relay string, w tf.RelayWorld) error {
	c := r.c
	st := c.att
	if st == nil {
		return errNotAttached
	}
	pw := proto.World{Name: w.Name, Ref: w.Ref, Host: w.Host, Port: w.Port, TLS: w.TLS}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		in, err := st.link.OpenWorld(ctx, pw)
		c.Post(func(*gtfparser.Interp) {
			if err != nil {
				c.out("% /connect: " + relay + ": " + err.Error())
				return
			}
			_ = ledger.Open(dataDirFor(c.cfg.HomeDir)).Set(ledger.TUI, []string{"connect", "last_relay"}, st.host)
			if c.att == st {
				c.attachSession(st, in)
				if s := st.byID[in.ID]; s != nil && !w.Bg {
					c.foreground(s, true)
				}
			}
			c.afterTask()
		})
	}()
	return nil
}

type attachErr string

func (e attachErr) Error() string { return string(e) }

const errNotAttached = attachErr("not attached to a relay (/attach host first)")
