// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// Control of a multi-user session: one controller at a time among a player's own windows (docs/design
// 38-control-and-observing.md, sections 2, 8, 9 and 10b). It is the single-user relay's lock model,
// the shared head/control Manager, over the bridge's fan-out heads. Everything here is off unless
// relay_control=on; with it off the fan-out behaves exactly as fanout.go says (the first full head
// controls, the next takes over when it leaves) and no lock frame is accepted.
//
// What it adds, per signed-in session (never a guest's):
//
//   - one controller; the others look. The controller's input and its telnet replies reach the
//     game, nobody else's (fanout.go already gates the bytes by s.controller; here the Manager decides
//     who that is). request, take, grant and release move it; a change is a lock.changed frame to every
//     head that speaks the lock, a control record in the session's history (kept in memory, carried
//     through a restart) and, for heads that agreed notices, the owner's notice kind;
//   - the lease: a controller must be heard from within relay_control_lease (45 s; its keepalive, its
//     activity frame or its input renew it); an attached but silent one loses control after
//     relay_control_idle (10 min); one that dropped keeps control for its device for
//     relay_control_grace (30 s). Then control returns to the holder. The multi-user holder has no
//     scripts of its own: "the holder controls" means no head does, so no telnet reply goes to the
//     game and a full head's typed lines go through the line-atomic path like a typing observer's;
//   - the old kind of window ("main") and a head that did not ask for lock frames cannot send a
//     keepalive: while one of them controls, the relay renews its lease itself;
//   - a restart carries the lease: the controller, the sequence number, the observer setting and the
//     records. The controller's lease is kept fresh for the time a restart takes (carryWindow) so that
//     a restart makes no false "your client stopped answering" notice.
//
// Wire (text frames). Announce: the auth reply carries "lock":1 when relay_control is on and the
// player is signed in. A head asks for the frames with &lock=1 on its attach, and for the notice kind
// with &notices=1 (only after it saw the announcement; a plain peer never does).
//
//	relay -> head   {"type":"lock.state","session","controller","controllerKind","you","canLock","canType",
//	                 "observersType","seq","since","graceMs","viewers","leaseMs","told"}   on attach, query, after each op
//	                {"type":"lock.changed","session","controller","previous","reason","actor","level","seq","ts",
//	                 "you","controllerKind","told","notice"}      every change ("notice" only with &notices=1)
//	                {"type":"lock.requested","from"}              to the controller: a head asked while it was held
//	                {"type":"lock.error","op","code"}             held, forbidden, not_held, no_head, not_allowed, not_observer, refused
//	                {"type":"lock.history","records":[...]}       the last control records, on attach with &history=1 and &notices=1
//	head -> relay   {"type":"lock","op":"request|take|grant|release|keepalive|query|observers","to","force","on","reason"}
//
// "told" says which display the game was told: "you" when this head opened the connection (its
// TTYPE, MTTS and NAWS are what the game has), "other" when another head did (38, section 10b). A
// change of controller does not renegotiate; when the game asks again it is the current controller
// that answers (control_caps=ask, the only mode built).

import (
	"encoding/json"
	"errors"
	"slices"
	"time"

	hd "github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/head/control"
	"github.com/waypointmu/waypointmu/swp/proto"
)

const (
	// carryWindow is how long a carried controller's lease is kept fresh while its head has not
	// come back after a restart (the handoff holds a game for at least two minutes).
	carryWindow = 2 * time.Minute
	maxLockLog  = 200
	// lockHistoryReplay is how many records a head that asks gets on attach.
	lockHistoryReplay = 50
)

// lockBackend is the Manager's Backend: the bridge decides nothing, it records what the Manager
// decided in s.controller, which the byte gate of fanout.go reads.
type lockBackend struct{ s *bridgeSession }

func (l lockBackend) Controller(string) string {
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	return l.s.controller
}

func (l lockBackend) Request(_ string, h control.Head, _ control.Reason) error {
	return l.s.setController(h.ID)
}

func (l lockBackend) Take(_ string, h control.Head, _ control.Reason) error {
	return l.s.setController(h.ID)
}

func (l lockBackend) Release(string, control.Head, control.Reason) error {
	return l.s.setController("")
}

// setController makes id (a head that is here, or "" for the holder) the one whose bytes reach the
// game. Nothing is written to the game.
func (s *bridgeSession) setController(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrNoSession
	}
	if id != "" && !s.hasHeadLocked(id) {
		return ErrNoHead
	}
	if id != "" && s.told == "" {
		s.told = id
	}
	s.takeControlLocked(id, nil)
	return nil
}

// hasHeadLocked reports whether a window with this id is attached (the old kind is "main").
func (s *bridgeSession) hasHeadLocked(id string) bool {
	if id == mainHead {
		return s.ws != nil
	}
	for _, h := range s.heads {
		if h.id == id {
			return true
		}
	}
	return false
}

// initLock makes the session's lock when the relay has control on and the session is a signed-in
// player's.
func (s *bridgeSession) initLock() {
	if s.lock != nil || !s.b.cfg.Control || s.grant == nil || s.grant.guest {
		return
	}
	m := control.New(lockBackend{s})
	b := s.b
	m.Now = func() time.Time { return b.now() }
	m.Settings = control.Settings{Lease: b.cfg.ControlLease, Grace: b.cfg.ControlGrace, Idle: b.cfg.ControlIdle}
	if m.Settings.Grace <= 0 {
		m.Settings.Grace = -1 // the Manager's zero is its default; here zero means at once
	}
	if m.Settings.Idle <= 0 {
		m.Settings.Idle = -1
	}
	no := false
	m.ObserversType = &no // one controller at a time: the others may not type unless the controller allows it
	m.Subscribe(s.onLockChange)
	m.OnRequest(func(_ string, from control.Head, to string) {
		s.sendHead(to, frame(map[string]any{"type": "lock.requested", "from": from.ID}))
	})
	s.lock = m
}

func lockRole(h *head) hd.Role {
	switch {
	case h.admin:
		return hd.Admin
	case h.observe:
		return hd.Viewer
	}
	return hd.Operator
}

func lockKind(h *head) control.Actor {
	if h.admin {
		return control.ActorAdmin
	}
	return control.ActorClient
}

// lockJoin registers a head that has just attached with the lock. A head that comes back with the
// device of a controller that dropped within the grace period takes its control again, silently.
// A session nobody controls gives control to the only full head that is there.
func (s *bridgeSession) lockJoin(h *head, history bool) {
	m := s.lock
	if m == nil {
		return
	}
	rebound := m.Attach(control.Head{ID: h.id, Role: lockRole(h), Kind: lockKind(h), Account: s.accountOf(h), Device: h.device, Class: h.kind, Name: h.label})
	if len(rebound) > 0 {
		s.mu.Lock()
		s.takeControlLocked(h.id, nil)
		s.mu.Unlock()
	} else if !h.observe && !h.admin && m.Controller(s.sid) == "" && s.onlyFullHead(h) {
		_ = m.Request(s.sid, h.id)
	}
	if h.lock {
		h.put(headItem{p: s.lockStateFrame(h), text: true}, true)
		if history && h.notices {
			s.mu.Lock()
			recs := slices.Clone(s.lockLog)
			s.mu.Unlock()
			if len(recs) > lockHistoryReplay {
				recs = recs[len(recs)-lockHistoryReplay:]
			}
			if len(recs) > 0 {
				h.put(headItem{p: frame(map[string]any{"type": "lock.history", "records": recs}), text: true}, true)
			}
		}
	}
}

func (s *bridgeSession) accountOf(h *head) string {
	if h.admin {
		return h.adminSub
	}
	if s.grant != nil {
		return s.grant.sub
	}
	return ""
}

// onlyFullHead reports whether h is the only window that can play.
func (s *bridgeSession) onlyFullHead(h *head) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	if s.ws != nil {
		n++
	}
	for _, x := range s.heads {
		if !x.observe && !x.admin {
			n++
		}
	}
	return n == 1
}

// lockLeave tells the lock a window has gone: its control stays with its device for the grace
// period, and an admin's goes at once.
func (s *bridgeSession) lockLeave(id string) {
	m := s.lock
	if m == nil {
		return
	}
	s.mu.Lock()
	admin := s.adminIDs[id]
	s.mu.Unlock()
	if admin {
		_ = m.SetView(s.sid, id, false)
	}
	m.Detach(id)
}

// lockAttachMain registers the old kind of window, which takes the session as it always did.
func (s *bridgeSession) lockAttachMain() {
	m := s.lock
	if m == nil {
		return
	}
	rebound := m.Attach(control.Head{ID: mainHead, Role: hd.Operator, Kind: control.ActorClient, Account: s.grant.sub, Device: s.device})
	if len(rebound) > 0 {
		s.mu.Lock()
		s.takeControlLocked(mainHead, nil)
		s.mu.Unlock()
		return
	}
	if err := m.Take(s.sid, mainHead, true); err != nil && !errors.Is(err, control.ErrHeld) {
		s.b.log.Debug("relay: the old kind of window could not take control", "err", err)
	}
}

// onLockChange is the Manager's subscriber: it keeps the byte gate in step with the Manager, tells
// the heads, remembers the record and, for an admin's part, tells the platform.
func (s *bridgeSession) onLockChange(c control.Change) {
	rec := c.Record()
	s.mu.Lock()
	if s.controller != c.Controller {
		if c.Controller != "" && s.told == "" {
			s.told = c.Controller
		}
		s.takeControlLocked(c.Controller, nil)
	}
	s.lockLog = append(s.lockLog, rec)
	if len(s.lockLog) > maxLockLog {
		s.lockLog = slices.Clone(s.lockLog[len(s.lockLog)-maxLockLog:])
	}
	heads := slices.Clone(s.heads)
	told := s.told
	prevAdmin := s.adminIDs[c.Previous] && c.Previous != ""
	forced := prevAdmin && s.evicting == c.Previous
	s.mu.Unlock()
	for _, h := range heads {
		if !h.lock {
			continue
		}
		h.put(headItem{p: s.lockChangedFrame(h, c, rec, told), text: true}, true)
	}
	s.notifyPlatform(c, prevAdmin, forced)
}

func (s *bridgeSession) lockChangedFrame(h *head, c control.Change, rec proto.ControlRecord, told string) []byte {
	m := map[string]any{"type": "lock.changed", "session": s.sid, "controller": c.Controller, "previous": c.Previous,
		"reason": string(c.Reason), "actor": string(c.Actor), "level": string(c.Level), "seq": c.Seq, "ts": rec.Ts,
		"you": c.Controller == h.id, "controllerKind": s.kindOf(c.Controller)}
	if told != "" {
		m["told"] = toldFor(told, h.id)
	}
	if rec.ClientKind != "" {
		m["client_kind"] = rec.ClientKind
	}
	if rec.ClientName != "" {
		m["client_name"] = rec.ClientName
	}
	if h.notices {
		if k, ok := control.NoticeFor(c, h.id); ok {
			m["notice"] = string(k)
		}
	}
	return frame(m)
}

func toldFor(told, id string) string {
	if told == id {
		return "you"
	}
	return "other"
}

// kindOf is "client", "relay" (nobody: the holder) or "admin".
func (s *bridgeSession) kindOf(id string) string {
	if id == "" {
		return string(control.ActorRelay)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adminIDs[id] {
		return string(control.ActorAdmin)
	}
	return string(control.ActorClient)
}

// sendHead queues a text frame for one head, if it speaks the lock.
func (s *bridgeSession) sendHead(id string, p []byte) {
	s.mu.Lock()
	var to *head
	for _, h := range s.heads {
		if h.id == id && h.lock {
			to = h
		}
	}
	s.mu.Unlock()
	if to != nil {
		to.put(headItem{p: p, text: true}, true)
	}
}

type lockStateOut struct {
	Type string `json:"type"`
	control.State
	LeaseMs int64  `json:"leaseMs"`
	Told    string `json:"told,omitempty"`
}

func (s *bridgeSession) lockStateFrame(h *head) []byte {
	out := lockStateOut{Type: "lock.state", LeaseMs: s.lock.LeaseMs()}
	if st := s.lock.Snapshot(h.id, s.sid); len(st) > 0 {
		out.State = st[0]
	}
	out.Kind = control.Actor(s.kindOf(out.Controller))
	s.mu.Lock()
	if s.told != "" {
		out.Told = toldFor(s.told, h.id)
	}
	s.mu.Unlock()
	return frame(out)
}

type lockMsg struct {
	Type   string `json:"type"`
	Op     string `json:"op"`
	To     string `json:"to"`
	Force  bool   `json:"force"`
	On     bool   `json:"on"`
	Reason string `json:"reason"`
}

func isLockFrame(p []byte) (lockMsg, bool) {
	var m lockMsg
	if json.Unmarshal(p, &m) != nil || m.Type != "lock" {
		return m, false
	}
	return m, true
}

func lockCode(err error) string {
	switch {
	case errors.Is(err, control.ErrHeld):
		return "held"
	case errors.Is(err, control.ErrForbidden):
		return "forbidden"
	case errors.Is(err, control.ErrNotHeld):
		return "not_held"
	case errors.Is(err, control.ErrNoSuchHead):
		return "no_head"
	case errors.Is(err, control.ErrNotObserver):
		return "not_observer"
	case errors.Is(err, control.ErrNotAllowed):
		return "not_allowed"
	}
	return "refused"
}

// lockOp carries out one lock frame of head h.
func (s *bridgeSession) lockOp(h *head, msg lockMsg) {
	m := s.lock
	var err error
	switch msg.Op {
	case "query":
	case "keepalive":
		m.Keepalive(h.id, s.sid)
		return
	case "request", "take":
		switch {
		case h.admin:
			err = s.adminControl(h, msg.Reason)
		case msg.Op == "take":
			s.evictAdminController(h)
			err = m.Take(s.sid, h.id, msg.Force)
		default:
			err = m.Request(s.sid, h.id)
		}
	case "grant":
		err = m.Grant(s.sid, h.id, msg.To)
	case "release":
		if h.admin {
			err = s.adminRelease(h, msg.Reason)
		} else {
			err = m.Release(s.sid, h.id)
		}
	case "observers":
		err = m.SetObserversType(s.sid, h.id, msg.On)
	default:
		err = errors.New("unknown op")
	}
	if err != nil {
		h.put(headItem{p: frame(map[string]string{"type": "lock.error", "op": msg.Op, "code": lockCode(err)}), text: true}, true)
	}
	h.put(headItem{p: s.lockStateFrame(h), text: true}, true)
}

// evictAdminController: the player's own head takes control while an admin holds it. The player
// may always take it back (decision 15, default: yes); the admin's hold ends as a release and is
// audited as one.
func (s *bridgeSession) evictAdminController(h *head) {
	if h.admin {
		return
	}
	cur := s.lock.Controller(s.sid)
	s.mu.Lock()
	admin := cur != "" && s.adminIDs[cur]
	s.mu.Unlock()
	if !admin {
		return
	}
	if ah := s.headByID(cur); ah != nil {
		s.auditLater(ah, "release", "taken back by the player")
	}
	s.mu.Lock()
	s.evicting = cur
	s.mu.Unlock()
	_ = s.lock.Release(s.sid, cur)
	s.mu.Lock()
	s.evicting = ""
	s.mu.Unlock()
}

func (s *bridgeSession) headByID(id string) *head {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.heads {
		if h.id == id {
			return h
		}
	}
	return nil
}

// lockMayType says whether a full head that does not control may send a line now: only while the
// holder controls (no head does) or the controller is gone and in its grace period, or when the
// controller allowed observers to type.
func (s *bridgeSession) lockMayType(h *head) bool {
	return s.lock != nil && h.lock && !h.observe && !h.admin && s.lock.CanType(s.sid, h.id)
}

// sweepLocks applies the timers to every session's lock, and renews the lease of a controller that
// cannot send a keepalive itself.
func (b *Bridge) sweepLocks() {
	b.mu.Lock()
	list := make([]*bridgeSession, 0, len(b.sessions))
	for _, s := range b.sessions {
		if s.lock != nil {
			list = append(list, s)
		}
	}
	b.mu.Unlock()
	for _, s := range list {
		s.renewExempt()
		s.lock.Sweep()
	}
}

// renewExempt keeps the lease of a controller the relay cannot hear from: the old kind of window,
// a head that did not ask for lock frames, and a carried controller whose head has not come back
// yet after a restart.
func (s *bridgeSession) renewExempt() {
	id := s.lock.Controller(s.sid)
	if id == "" {
		return
	}
	s.mu.Lock()
	renew := false
	switch {
	case id == mainHead && s.ws != nil:
		renew = true
	case !s.hasHeadLocked(id) && s.b.now().Before(s.carryUntil):
		renew = true
	default:
		for _, h := range s.heads {
			if h.id == id && !h.lock && !h.admin {
				renew = true
			}
		}
	}
	s.mu.Unlock()
	if renew {
		s.lock.Touch(s.sid, id)
	}
}

// ---- restart ----

// savedControl is the lease as a restart carries it (document 36, section 5).
type savedControl struct {
	Controller    string
	Seq           uint64
	ObserversType bool
	Told          string
	Records       []proto.ControlRecord `json:",omitempty"`
}

// lockSaveLocked is the lease to carry; the caller holds s.mu.
func (s *bridgeSession) lockSaveLocked() *savedControl {
	if s.lock == nil {
		return nil
	}
	c := s.lock.Export()[s.sid]
	out := &savedControl{Controller: c.Controller, Seq: c.Seq, ObserversType: c.ObserversType, Told: s.told}
	if c.Controller != "" && s.adminIDs[c.Controller] {
		out.Controller = "" // an admin's hold does not survive a restart: the admin comes back through the audit again
	}
	out.Records = slices.Clone(s.lockLog)
	if len(out.Records) > lockHistoryReplay {
		out.Records = out.Records[len(out.Records)-lockHistoryReplay:]
	}
	return out
}

func (s *bridgeSession) lockLoad(v *savedControl) {
	s.initLock()
	if s.lock == nil || v == nil {
		return
	}
	s.lock.Adopt(s.sid, v.Controller, v.Seq, v.ObserversType)
	s.mu.Lock()
	s.controller, s.told, s.lockLog = v.Controller, v.Told, v.Records
	if v.Controller != "" {
		s.carryUntil = s.b.now().Add(carryWindow)
	}
	s.mu.Unlock()
}
