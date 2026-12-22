// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package squatter

import (
	"strings"

	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/swp/wire"
)

// reconnect is ext.head's session.reconnect (waypointmu front/remote, feature session): a display
// asks to connect an ended session's world again, as /connect of that world would here. A world
// still defined here is connected by name (its login runs); otherwise (a temporary world, such as
// "/connect host port" made) its address is, as a new world. The answer is the new session.
func (b *backend) reconnect(p wire.Peer, session string) (proto.SessionInfo, error) {
	if err := need(p, rankOperator, "reconnecting"); err != nil {
		return proto.SessionInfo{}, err
	}
	ss := b.s.session(session)
	if ss == nil {
		return proto.SessionInfo{}, wire.Errf(proto.ErrNoSuchSession, "no such session")
	}
	ss.mu.Lock()
	world, host, port, tls, ended, ord := ss.world, ss.host, ss.port, ss.tls, ss.state == proto.StateEnded, ss.ord
	ss.mu.Unlock()
	if !ended {
		return proto.SessionInfo{}, wire.Errf(proto.ErrBadRequest, world+" is still connected")
	}
	var id string
	var err error
	if e := b.hostDo(func() {
		t := ConnectTarget{Host: host, Port: port, TLS: tls}
		for _, w := range b.s.host.Worlds() {
			if strings.EqualFold(w.Name, world) && !w.Temp {
				t = ConnectTarget{Ref: w.Name}
				break
			}
		}
		if t.Ref == "" && !strings.HasPrefix(world, "(unnamed") {
			t.Name = world
		}
		t.Fresh = ord > 1 // a further session of its world comes back as one, beside the first
		id, err = b.s.host.Connect(t)
	}); e != nil {
		return proto.SessionInfo{}, e
	}
	if err != nil {
		return proto.SessionInfo{}, wire.Errf(proto.ErrBadRequest, err.Error())
	}
	ns := b.s.session(id)
	if ns == nil {
		return proto.SessionInfo{}, wire.Errf(proto.ErrInternal, "wpmu opened the connection but did not report it")
	}
	return gateIDs(p, ns.info(p.DeviceID())), nil
}
