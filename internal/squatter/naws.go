// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package squatter

import (
	"time"

	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/swp/wire"
)

// The terminal width the game is told (NAWS) when several clients are attached. Lines travel
// unwrapped, so every client wraps for itself; this one number is shared. squatter_naws picks it:
//
//	local   gtf's own terminal only (no extension involved)
//	active  the width of whichever attached client (a peer or the local terminal) last sent input
//	min     the smallest of all attached clients
//	max     the largest
//
// A client "attached to a session" counts for that session: the local terminal always, a peer with
// the naws feature that attached the session, has sent a width (for that session, else its last
// one) and has the operator role or better. Widths are clamped to 10..1000. A change is debounced
// (nawsDebounce()) and handed to the game once per session through Host.ApplyNAWS.

func clampCols(n int) int {
	if n < minPeerWidth {
		return minPeerWidth
	}
	if n > maxPeerWidth {
		return maxPeerWidth
	}
	return n
}

// computeNAWS is the width the game is told for a session now: the wrap width when the player set one
// (SetWrapSize), else what the policy gives.
//
// The effective width owner is whoever the rule below picks now (control first, else squatter_naws): a
// render client (a head that sends the width it wants told, ResizeReq.NAWS) that is the owner rules the
// width, its own %wrap/%wrapsize/%emulation already applied, and the relay's wrap size is not put on top;
// any other owner (the relay's terminal, a gtf peer, a head that sends only its columns) gets today's rule.
// It is evaluated on every control change, resize, input, attach and detach (nawsTouch), so the owner
// can change at any moment without a reconnect.
func (s *Squatter) computeNAWS(session string) int {
	policy := s.Config().NAWS
	s.pmu.Lock()
	defer s.pmu.Unlock()
	if w := int(s.wrapSize.Load()); w > 0 {
		if _, c := s.chooseLocked(policy, session); c != nil && c.p != nil && s.renderPeerLocked(c.p) {
			return clampCols(c.cols)
		}
		return clampCols(w)
	}
	return s.computeLocked(policy, session)
}

// renderPeerLocked says p is a render client: a plain head that has sent a width to tell the game.
func (s *Squatter) renderPeerLocked(p wire.Peer) bool {
	pi := s.peers[p.ID()]
	return pi != nil && pi.head != nil && pi.head.render
}

// SetWrapSize is the wrap width the player chose with /wrap N or /set wrapsize=N while %wrap is on, as
// TinyFugue tells its games (socket.c's NAWS): the game is told this width, for every session, in
// place of the one squatter_naws picks, whoever is attached. 0 (never set, %wrap off, or %wrapsize back
// at the width gtf follows by itself) gives the policy's width again. A change re-evaluates every
// session, debounced like any other width change, and the games that need it are told.
func (s *Squatter) SetWrapSize(n int) {
	if n < 0 {
		n = 0
	}
	if int(s.wrapSize.Swap(int64(n))) == n {
		return
	}
	s.nawsTouch()
}

type candidate struct {
	cols int
	last time.Time
	p    wire.Peer // nil: the local terminal
}

func (s *Squatter) computeLocked(policy, session string) int {
	n, _ := s.chooseLocked(policy, session)
	return n
}

// chooseLocked is the width the policy gives for a session and whose it is: the local terminal
// (nil, also when nothing else counts) or a peer.
func (s *Squatter) chooseLocked(policy, session string) (int, *candidate) {
	local := s.local.cols
	if local <= 0 {
		local = 80
	}
	if policy == NAWSLocal {
		return clampCols(local), &candidate{cols: local}
	}
	if c, ok := s.controllerChoiceLocked(session, local); ok {
		return clampCols(c.cols), &c
	}
	cands := []candidate{{local, s.local.lastInput, nil}}
	if s.noLocal.Load() {
		// headless: there is no terminal; its nominal width counts only while no display does
		// (docs/design/05-forwarding.md, "Whose size the game is told, as built")
		cands = cands[:0]
	}
	for _, pi := range s.peers {
		if rank(pi.p) < rankOperator {
			continue
		}
		if w, last, ok := s.peerWidthLocked(pi, session); ok {
			cands = append(cands, candidate{w, last, pi.p})
		}
	}
	if len(cands) == 0 {
		return clampCols(local), nil // headless with no display: nobody's
	}
	best := cands[0]
	for _, c := range cands[1:] {
		switch policy {
		case NAWSMin:
			if c.cols < best.cols {
				best = c
			}
		case NAWSMax:
			if c.cols > best.cols {
				best = c
			}
		default: // active: the latest input wins; on a tie the local terminal (first) keeps it
			if c.last.After(best.last) {
				best = c
			}
		}
	}
	return clampCols(best.cols), &best
}

// controllerChoiceLocked is the width rule once control has been used on a session (a change of
// controller was ever made): the display of whoever controls decides what the game is told, and an
// observer never changes it (docs/design/38 section 10b). The holder (no head in control) is the
// local terminal. It reports false, so that squatter_naws decides as before, when control was never
// used, when the session has no lock, when the controller is a head whose width is not known, or
// when the holder is headless. squatter_naws=local is gtf's own terminal only and is never overruled.
func (s *Squatter) controllerChoiceLocked(session string, local int) (candidate, bool) {
	if s.ctl == nil {
		return candidate{}, false
	}
	if _, used := s.ctlUsed.Load(session); !used {
		return candidate{}, false
	}
	c := s.ctl.mgr.Controller(session)
	if c == "" || c == s.localHeadID() {
		if s.noLocal.Load() {
			return candidate{}, false
		}
		return candidate{cols: local, last: s.local.lastInput}, true
	}
	for _, pi := range s.peers {
		if string(remote.HeadID(pi.p)) != c {
			continue
		}
		w, last, ok := s.peerWidthLocked(pi, session)
		if !ok {
			break
		}
		return candidate{cols: w, last: last, p: pi.p}, true
	}
	return candidate{}, false
}

// peerWidthLocked is the window width a peer has for a session and when it last typed there: a gtf peer's
// (naws feature, attached to the session), else a plain head's own record (headSize). ok=false when the
// peer has no width to give. Caller holds pmu.
func (s *Squatter) peerWidthLocked(pi *peerInfo, session string) (int, time.Time, bool) {
	if g := pi.gtf; g.has(FeatNAWS) {
		if !g.attached[session] {
			return 0, time.Time{}, false
		}
		w := g.widths[session]
		if w == 0 {
			w = g.lastWidth
		}
		return w, g.lastInput[session], w != 0
	}
	if h := pi.head; h != nil {
		w := h.widths[session]
		if w == 0 {
			w = h.lastWidth
		}
		return w, h.lastInput[session], w != 0
	}
	return 0, time.Time{}, false
}

// headSize is a plain swp peer's reported window size (guarded by Squatter.pmu).
type headSize struct {
	widths    map[string]int
	lastWidth int
	lastInput map[string]time.Time
	lim       *bucket
	render    bool // it has sent the width it wants told (ResizeReq.NAWS): its widths are those, wrap applied
}

func (pi *peerInfo) headRec() *headSize {
	if pi.head == nil {
		pi.head = &headSize{widths: map[string]int{}, lastInput: map[string]time.Time{}, lim: &bucket{rate: 5, burst: 10}}
	}
	return pi.head
}

// resizeHead records the window width a plain peer reported for a session and schedules the (debounced)
// re-evaluation. A head that only watches (viewer) is recorded too but never chosen (rank check above).
func (b *backend) resizeHead(p wire.Peer, session string, cols int) error {
	return b.resizeHeadAs(p, session, cols, false)
}

// ResizeNAWS is a render client's resize: naws is the width it wants the game told while it is in charge
// (its own %wrap rule applied), and is what the relay uses for it. A gtf peer keeps its own protocol.
func (b *backend) ResizeNAWS(p wire.Peer, session string, cols, rows, naws int) error {
	if g := b.s.gtfOf(p); g.has(FeatNAWS) {
		return b.resizeFrom(p, g, session, cols)
	}
	return b.resizeHeadAs(p, session, naws, true)
}

func (b *backend) resizeHeadAs(p wire.Peer, session string, cols int, render bool) error {
	s := b.s
	if s.session(session) == nil {
		return wire.Errf(proto.ErrNoSuchSession, "no such session")
	}
	if cols < 1 || cols > maxPeerWidth {
		return wire.Errf(proto.ErrBadRequest, "cols must be 1..1000")
	}
	s.pmu.Lock()
	pi := s.peers[p.ID()]
	if pi == nil {
		s.pmu.Unlock()
		return nil
	}
	h := pi.headRec()
	ok := h.lim.allow(time.Now())
	if ok {
		if render {
			h.render = true
		}
		h.widths[session] = cols
		h.lastWidth = cols
	}
	s.pmu.Unlock()
	if !ok {
		return wire.Errf(proto.ErrRateLimited, "too many resize messages")
	}
	s.nawsTouch(session)
	return nil
}

// noteHeadInput makes a plain peer the "active" client of a session when it types there.
func (s *Squatter) noteHeadInput(p wire.Peer, session string) {
	s.pmu.Lock()
	pi := s.peers[p.ID()]
	if pi == nil || pi.gtf.has(FeatNAWS) || pi.head == nil {
		s.pmu.Unlock()
		return
	}
	pi.head.lastInput[session] = time.Now()
	s.pmu.Unlock()
	s.nawsTouch(session)
}

// primaryHead is a session's primary head for the scripts focus (front/remote Server.Primary): the
// head whose width squatter_naws chose, the local terminal's head (Options.LocalHead) when it is
// the terminal's; "" when nobody's (the hub decides). On the engine loop.
func (s *Squatter) primaryHead(session string) head.ID {
	if !s.active.Load() || s.session(session) == nil {
		return ""
	}
	policy := s.Config().NAWS
	s.pmu.Lock()
	_, c := s.chooseLocked(policy, session)
	s.pmu.Unlock()
	switch {
	case c == nil:
		return ""
	case c.p == nil:
		if s.noLocal.Load() {
			return ""
		}
		return s.localHead
	case s.offersHead(c.p):
		return remote.HeadID(c.p) // a remote head on the hub (ext.head)
	}
	return head.ID("swp:" + cidOf(c.p)) // a registry-only head (Host.HeadJoined)
}

// sessionIDs lists the sessions (front/remote Server.Sessions).
func (s *Squatter) sessionIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.order...)
}

// scriptsChanged tells the ext.head side that a session's scripts focus may have moved (a NAWS
// choice, a session added or removed): it recomputes and sends head.scripts where it changed.
func (s *Squatter) scriptsChanged() {
	if h := s.heads; h != nil && h.Post != nil {
		h.ScriptsChanged()
	}
}

// SessionCols is the width to tell the game for a session now, and it records that value as the
// one the game has (so a later identical result sends nothing). The client calls it when a
// connection opens and when its own terminal changes; engine goroutine.
func (s *Squatter) SessionCols(session string, localCols int) int {
	if localCols > 0 {
		s.SetLocalCols(localCols)
	}
	if !s.active.Load() || session == "" {
		return localCols
	}
	n := s.computeNAWS(session)
	s.nmu.Lock()
	s.nsent[session] = n
	s.nmu.Unlock()
	return n
}

// SetNoLocal says the host has no terminal of its own (wpmu --headless): its nominal width is not
// a candidate while any display is.
func (s *Squatter) SetNoLocal(on bool) {
	s.noLocal.Store(on)
	s.attachLocalHead() // a headless relay has no terminal head in the lock
}

// SetLocalCols records the local terminal's width (no debounce, no sending: see LocalResized).
func (s *Squatter) SetLocalCols(cols int) {
	s.pmu.Lock()
	s.local.cols = cols
	s.pmu.Unlock()
}

// LocalResized is called when gtf's own terminal changed size. With squatter_naws=local it returns
// false and the client resizes the game connections itself as it always did; otherwise the squatter
// re-evaluates every session (debounced) and returns true.
func (s *Squatter) LocalResized(cols, rows int) bool {
	s.pmu.Lock()
	s.local.cols, s.local.rows = cols, rows
	s.pmu.Unlock()
	if !s.active.Load() || s.Config().NAWS == NAWSLocal {
		return false
	}
	s.nawsTouch()
	return true
}

// nawsTouch schedules a re-evaluation of the given sessions (all when none are named).
func (s *Squatter) nawsTouch(sessions ...string) {
	if !s.active.Load() || s.Config().NAWS == NAWSLocal {
		return
	}
	if len(sessions) == 0 {
		for _, ss := range s.sessionList() {
			sessions = append(sessions, ss.id)
		}
	}
	s.nmu.Lock()
	defer s.nmu.Unlock()
	for _, id := range sessions {
		if t := s.ntimers[id]; t != nil {
			t.Reset(nawsDebounce())
			continue
		}
		id := id
		s.ntimers[id] = time.AfterFunc(nawsDebounce(), func() { s.nawsFire(id) })
	}
}

func (s *Squatter) nawsFire(id string) {
	s.nmu.Lock()
	delete(s.ntimers, id)
	s.nmu.Unlock()
	if !s.active.Load() || s.session(id) == nil || s.Config().NAWS == NAWSLocal {
		return
	}
	n := s.computeNAWS(id)
	s.pmu.Lock()
	local := clampCols(s.local.cols)
	s.pmu.Unlock()
	s.nmu.Lock()
	old, known := s.nsent[id]
	if !known {
		old = local // never told otherwise: the game has gtf's own terminal width
	}
	same := old == n
	if !same {
		s.nsent[id] = n
	}
	s.nmu.Unlock()
	s.scriptsChanged() // whose width it is may change without the width changing
	if same {
		return
	}
	s.host.Post(func() { s.host.ApplyNAWS(id, n) })
	msg := map[string]any{"v": proto.Version, "t": "gtf.naws", "session": id, "cols": n, "policy": s.Config().NAWS}
	for _, p := range s.presenceTargets(FeatNAWS, 0) {
		p.Send(msg)
	}
}

// ReportedCols is the width last handed to the game for a session (0 = unknown).
func (s *Squatter) ReportedCols(session string) int {
	s.nmu.Lock()
	defer s.nmu.Unlock()
	return s.nsent[session]
}
