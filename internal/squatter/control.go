// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package squatter

// Control and observing (docs/design/38-control-and-observing.md in waypointmu).
//
// The state machine is waypointmu's head/control Manager; the wire is front/remote (feature lock) and
// swp/wire (feature notices). This file is the holder's side of it:
//
//   - the Manager's Backend: the holder enforces a change by recording it (the Manager is the truth
//     about who controls; "" is the holder, whose own scripts run);
//   - the relay's own terminal is a head of kind relay, the default scripts head: it holds control only
//     when the player typed /assume at it, and the holder controls while no head does;
//   - OnLock: every change becomes a control record in the session's history (replayed to peers that
//     agreed feature notices), a pushed notice to those peers that are not attached to the session, a
//     line for the local user in TF's % style, the CONTROL hook, and the automation pause: while a
//     client controls a session the holder's game-effect scripts do not send;
//   - the timers (lease, grace, idle) run from one goroutine while the squatter is on;
//   - the lease travels through a restart (Export/ImportState); a restart makes no notice.
//
// Nothing here changes what a peer without feature lock sees. Without a control feature in use the
// holder controls every session, as it always did.

import (
	"errors"
	"sync"
	"time"

	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/head/control"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/swp/scrollback"
	"github.com/waypointmu/waypointmu/swp/wire"
)

// ControlSink is optionally implemented by the Host: the engine's side of a control change. Both are
// called on the engine goroutine, ControlPaused first.
type ControlSink interface {
	// ControlPaused says whether the holder's game-effect automation for the session is paused (a
	// client other than the holder controls it). It is called with the state as it is now, also when
	// it did not change.
	ControlPaused(session string, paused bool)
	// ControlChanged is the CONTROL hook: controller and previous are the labels script see ("me" for
	// the holder), reason one of assume, release, dropped, takeover.
	ControlChanged(session, controller, previous, reason string)
}

// Errors of the local terminal's /assume and /release.
var (
	ErrNoControl      = errors.New("control is not available here (no remote heads are served)")
	ErrAlreadyControl = errors.New("you already have control")
	ErrNothingToGive  = errors.New("nobody else holds control, nothing to release")
	ErrControlledBy   = errors.New("a client holds control, only it can release it")
)

// the relay's own terminal as a head of the lock
const localRole = head.Admin

// ControlSettings are the timers (zero fields take the defaults: lease 45 s, grace 30 s, idle 10 min).
type ControlSettings = control.Settings

// ctlState is the control feature's state.
type ctlState struct {
	mgr *control.Manager

	mu      sync.Mutex
	recent  []proto.ControlRecord      // the last records, for notices.since
	pending map[string]control.Carried // a carried lease waiting for its client to come back (restart)
	stop    chan struct{}              // closed to stop the timer goroutine; nil when it is not running
	every   time.Duration
}

const maxRecentNotices = 200

// ctlBackend is the Manager's Backend. The Manager is the truth about who controls, so the holder has
// only to refuse a change it cannot make.
type ctlBackend struct{ s *Squatter }

func (b ctlBackend) Controller(session string) string { return b.s.ctl.mgr.Controller(session) }

func (b ctlBackend) check(session string) error {
	ss := b.s.session(session)
	if ss == nil {
		return control.ErrNoSession
	}
	if ss.endedState() {
		return errors.New("the connection has ended")
	}
	return nil
}

func (b ctlBackend) Request(session string, _ control.Head, _ control.Reason) error {
	return b.check(session)
}

func (b ctlBackend) Take(session string, _ control.Head, _ control.Reason) error {
	return b.check(session)
}

// Release has nothing to refuse: control only ever returns to the holder.
func (b ctlBackend) Release(string, control.Head, control.Reason) error { return nil }

// initControl builds the Manager and wires it into the ext.head server. Called by New when the
// squatter serves ext.head.
func (s *Squatter) initControl() {
	s.ctl = &ctlState{every: time.Second}
	s.ctl.mgr = control.New(ctlBackend{s})
	s.heads.Locks = s.ctl.mgr
	// The holder hears every change by its own subscription, not through Server.OnLock: the server
	// subscribes (lockWire) only when a head welcomes, so after a restart that carried the clients
	// with their connections nothing would reach OnLock until a new head came.
	s.ctl.mgr.Subscribe(s.onLock)
	s.attachLocalHead()
}

// Control is the lock's state machine (nil when the squatter serves no ext.head).
func (s *Squatter) Control() *control.Manager {
	if s.ctl == nil {
		return nil
	}
	return s.ctl.mgr
}

// SetControlSettings sets the timers (the lease, the grace period after a controller drops, the idle
// release). Call before the squatter is on, or accept that the next sweep uses them.
func (s *Squatter) SetControlSettings(set ControlSettings, every time.Duration) {
	if s.ctl == nil {
		return
	}
	s.ctl.mgr.Settings = set
	s.ctl.mu.Lock()
	if every > 0 {
		s.ctl.every = every
	}
	s.ctl.mu.Unlock()
}

// localHeadID is the id the relay's own terminal has in the lock ("" when there is none).
func (s *Squatter) localHeadID() string {
	if s.localHead == "" || s.noLocal.Load() {
		return ""
	}
	return string(s.localHead)
}

// attachLocalHead registers (or removes) the relay's own terminal as a head of the lock.
func (s *Squatter) attachLocalHead() {
	if s.ctl == nil || s.localHead == "" {
		return
	}
	if s.noLocal.Load() {
		s.ctl.mgr.Detach(string(s.localHead))
		return
	}
	s.ctl.mgr.Attach(control.Head{ID: string(s.localHead), Role: localRole, Kind: control.ActorRelay, Account: remote.DefaultAccount})
}

// lockHead is the lock's view of a peer, as front/remote builds it.
func (s *Squatter) lockHead(p wire.Peer) control.Head {
	kind := control.ActorClient
	if s.heads.LockKind != nil {
		kind = s.heads.LockKind(p)
	}
	acct := remote.DefaultAccount
	if s.heads.Account != nil {
		acct = s.heads.Account(p)
	}
	who := wire.ClientOf(p)
	return control.Head{ID: string(remote.HeadID(p)), Role: remote.RoleOf(p), Kind: kind, Account: acct, Device: p.DeviceID(), Class: who.Kind, Name: who.Name}
}

// controlRemote says whether a client other than the holder controls the session: its game-effect
// scripts are the ones that run, the holder's are paused.
func (s *Squatter) controlRemote(session string) bool {
	if s.ctl == nil {
		return false
	}
	c := s.ctl.mgr.Controller(session)
	return c != "" && c != s.localHeadID()
}

// ControlRemote is controlRemote for the host (a session newly linked to a world asks it).
func (s *Squatter) ControlRemote(session string) bool { return s.controlRemote(session) }

// ControlView is who controls a session, for the status line and /relay who.
type ControlView struct {
	Head   string        // the controlling head's id; "" the holder
	Kind   control.Actor // client, relay or admin
	Remote bool          // a client other than the holder controls (the holder's scripts are paused)
	Local  bool          // the relay's own terminal took control by /assume
}

// ControlOf is who controls the session now.
func (s *Squatter) ControlOf(session string) ControlView {
	if s.ctl == nil {
		return ControlView{Kind: control.ActorRelay}
	}
	c := s.ctl.mgr.Controller(session)
	switch {
	case c == "":
		return ControlView{Kind: control.ActorRelay}
	case c == s.localHeadID():
		return ControlView{Head: c, Kind: control.ActorRelay, Local: true}
	}
	k := control.ActorClient
	if h, ok := s.ctl.mgr.Head(c); ok && h.Kind != "" {
		k = h.Kind
	}
	return ControlView{Head: c, Kind: k, Remote: true}
}

// LocalAssume is /assume at the relay's own terminal: it takes control of the session from the client
// that holds it. When no client holds control, the holder (its own scripts) does already.
func (s *Squatter) LocalAssume(session string) error {
	local := s.localHeadID()
	if s.ctl == nil || local == "" {
		return ErrNoControl
	}
	if cur := s.ctl.mgr.Controller(session); cur == "" || cur == local {
		return ErrAlreadyControl
	}
	return s.ctl.mgr.Take(session, local, true)
}

// LocalRelease is /release at the relay's own terminal: it lets go of control it took, which returns
// to the holder (the scripts of this wpmu run).
func (s *Squatter) LocalRelease(session string) error {
	local := s.localHeadID()
	if s.ctl == nil || local == "" {
		return ErrNoControl
	}
	switch cur := s.ctl.mgr.Controller(session); cur {
	case local:
		return s.ctl.mgr.Release(session, local)
	case "":
		return ErrNothingToGive
	}
	return ErrControlledBy
}

// ---- the timers ----

// controlStart runs the lease, grace and idle timers (the squatter is on).
func (s *Squatter) controlStart() {
	if s.ctl == nil {
		return
	}
	s.ctl.mu.Lock()
	defer s.ctl.mu.Unlock()
	if s.ctl.stop != nil {
		return
	}
	stop := make(chan struct{})
	s.ctl.stop = stop
	every := s.ctl.every
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				s.controlTick()
			}
		}
	}()
}

// controlStop ends the timers.
func (s *Squatter) controlStop() {
	if s.ctl == nil {
		return
	}
	s.ctl.mu.Lock()
	defer s.ctl.mu.Unlock()
	if s.ctl.stop != nil {
		close(s.ctl.stop)
		s.ctl.stop = nil
	}
}

// controlTick is one pass of the timers: the relay's own terminal never goes silent, then the sweep.
func (s *Squatter) controlTick() {
	if local := s.localHeadID(); local != "" {
		for session, c := range s.ctl.mgr.Export() {
			if c.Controller == local {
				s.ctl.mgr.Keepalive(local, session)
				s.ctl.mgr.Touch(session, local)
			}
		}
	}
	s.ctl.mgr.Sweep()
}

// ---- a change ----

// onLock hears every control change (on the goroutine that made it; it must not block).
func (s *Squatter) onLock(c control.Change) {
	rec := c.Record()
	if ss := s.session(c.Session); ss != nil {
		ss.mu.Lock()
		ss.appendLocked(scrollback.ControlEntry(rec))
		ss.mu.Unlock()
	}
	s.ctl.mu.Lock()
	s.ctl.recent = append(s.ctl.recent, rec)
	if n := len(s.ctl.recent); n > maxRecentNotices {
		s.ctl.recent = append([]proto.ControlRecord(nil), s.ctl.recent[n-maxRecentNotices:]...)
	}
	s.ctl.mu.Unlock()
	s.pushNotices(c, rec)
	s.controlEngine(c)
	s.controlNAWS(c)
}

// controlNAWS: when control passes to another head (assume, release, handoff, admin control, a
// dropped controller coming back to the holder) the game is sent the new controller's window size,
// best effort and through the usual debounced evaluation, which sends nothing when the width is the
// same. A change of what only admins look at (admin_view) moves nothing. TTYPE and MTTS are not
// touched: they stay as decided at connect.
func (s *Squatter) controlNAWS(c control.Change) {
	if c.Reason == control.ReasonAdminView || c.Controller == c.Previous {
		return
	}
	s.ctlUsed.Store(c.Session, true)
	s.nawsTouch(c.Session)
}

// pushNotices sends the notice a change makes to every peer that agreed feature notices and is not
// attached to the session (an attached peer has the record in its stream).
func (s *Squatter) pushNotices(c control.Change, rec proto.ControlRecord) {
	ss := s.session(c.Session)
	for _, p := range s.peerList() {
		if !wire.AgreedNotices(p) {
			continue
		}
		if ss != nil {
			ss.mu.Lock()
			_, attached := ss.attached[p.ID()]
			ss.mu.Unlock()
			if attached {
				continue
			}
		}
		id := string(remote.HeadID(p))
		k, ok := control.NoticeFor(c, id)
		if !ok {
			continue
		}
		r := rec
		r.Kind = string(k)
		p.Send(wire.NoticeMsg(r))
	}
}

// controlEngine is what a change does on the engine goroutine: the automation pause, the CONTROL
// hook, the line for the local user.
func (s *Squatter) controlEngine(c control.Change) {
	local := s.localHeadID()
	// from the holder's seat the relay's own terminal is "me"
	seat := c
	if local != "" {
		if seat.Controller == local {
			seat.Controller = ""
		}
		if seat.Previous == local {
			seat.Previous = ""
		}
	}
	kindOf := func(id string) control.Actor {
		if h, ok := s.ctl.mgr.Head(id); ok && h.Kind != "" {
			return h.Kind
		}
		return control.ActorClient
	}
	ctlLabel, prevLabel, reason := control.HookArgs(seat, "", control.Labels{}, kindOf)
	line := s.localNoticeLine(c, local)
	s.host.Post(func() {
		if sink, ok := s.host.(ControlSink); ok {
			sink.ControlPaused(c.Session, s.controlRemote(c.Session))
			if c.Reason != control.ReasonAdminView {
				sink.ControlChanged(c.Session, ctlLabel, prevLabel, reason)
			}
		}
		if line != "" {
			s.host.Notice(line)
		}
	})
}

// localNoticeLine is the line the local user gets (TF's % style, the relay's own name), "" for none.
// Nobody is told of their own act; the relay's own terminal is told of what the clients did too.
func (s *Squatter) localNoticeLine(c control.Change, local string) string {
	name := s.Config().Name
	if name == "" {
		name = "this relay"
	}
	if local != "" && c.ActorHead == local {
		return ""
	}
	who := control.Client{} // which client acted, when it was one the player named or whose kind is known
	if c.Actor == control.ActorClient {
		who = control.Client{Kind: c.ActorClass, Name: c.ActorName}
	}
	if k, ok := control.NoticeFor(c, local); ok {
		return control.TextFor(k, name, who, true)
	}
	switch {
	case c.Reason == control.ReasonAdminView || c.Controller == c.Previous:
		return ""
	case c.Controller != "" && c.Controller != local && (c.Previous == "" || c.Previous == local):
		return control.TextFor(control.NoticeMoved, name, who, true) // a client took control from the holder
	case c.Controller == "" && c.Previous != "" && c.Previous != local && c.Actor == control.ActorClient:
		return control.Text(control.NoticeReturned, name, true) // the client let go: it is back here
	}
	return ""
}

// ---- notices.since ----

// NoticesSince implements wire.NoticeBackend: the control records newer than since (unix ms).
func (b *backend) NoticesSince(_ wire.Peer, since int64, limit int) ([]proto.ControlRecord, error) {
	s := b.s
	if s.ctl == nil {
		return nil, nil
	}
	s.ctl.mu.Lock()
	defer s.ctl.mu.Unlock()
	var out []proto.ControlRecord
	for _, r := range s.ctl.recent {
		if r.Ts > since {
			out = append(out, r)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}

// ---- input from a head ----

// controlInput gates a head's typed line by the lock and renews its lease: nil when the peer is not
// a head of the lock (an old or plain peer is never blocked).
func (s *Squatter) controlInput(p wire.Peer, session string) error {
	if s.ctl == nil {
		return nil
	}
	id := string(remote.HeadID(p))
	if _, ok := s.ctl.mgr.Head(id); !ok {
		return nil
	}
	if !s.ctl.mgr.CanType(session, id) {
		return wire.Errf(remote.ErrLocked, "another client holds control of this session")
	}
	s.ctl.mgr.Touch(session, id)
	return nil
}

// ---- restart ----

// controlExport is the lease to carry through a restart (nil when nothing was ever changed).
func (s *Squatter) controlExport() map[string]control.Carried {
	if s.ctl == nil {
		return nil
	}
	out := map[string]control.Carried{}
	for session, c := range s.ctl.mgr.Export() {
		if c.Seq > 0 || c.Controller != "" {
			out[session] = c
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// controlImport restores the sequence numbers of a carried lease with the holder in control, and keeps
// a client's control waiting for the client (it is carried with its connection: controlAdopted). No
// notice is made: control did not move.
func (s *Squatter) controlImport(carried map[string]control.Carried) {
	if s.ctl == nil || len(carried) == 0 {
		return
	}
	s.ctl.mu.Lock()
	s.ctl.pending = map[string]control.Carried{}
	for session, c := range carried {
		s.ctl.mgr.Adopt(session, "", c.Seq, c.ObserversType)
		if c.Controller != "" {
			s.ctl.pending[session] = c
		}
	}
	s.ctl.mu.Unlock()
}

// controlAdopted registers a client that came through a restart with its connection as a head of the
// lock, and gives it back the control it held.
func (s *Squatter) controlAdopted(p wire.Peer) {
	if s.ctl == nil || s.heads == nil {
		return
	}
	h := s.heads.Head(p)
	if h == nil || !h.Has(remote.FeatLock) {
		return
	}
	lh := s.lockHead(p)
	s.ctl.mgr.Attach(lh)
	s.ctl.mu.Lock()
	for session, c := range s.ctl.pending {
		if c.Controller == lh.ID {
			s.ctl.mgr.Adopt(session, lh.ID, c.Seq, c.ObserversType)
			delete(s.ctl.pending, session)
			s.host.Post(func() { // its scripts run; the holder's stay paused for the session
				if sink, ok := s.host.(ControlSink); ok {
					sink.ControlPaused(session, s.controlRemote(session))
				}
			})
		}
	}
	s.ctl.mu.Unlock()
}
