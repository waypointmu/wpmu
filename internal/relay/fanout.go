// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// Bridge fan-out: several WebSockets ("heads") on one game session.
//
// A head attaches in the new mode only when it asks for it with &observe=1 (a look-only head) or
// &head=1 (a further full head), together with &session=<id> to name the game, and only a relay
// that announced "control":1 in its auth reply takes it. Everything else is the old single attach:
// the newest window takes the session and the one before it is closed with 4001. That old window
// is the head "main"; a new window of the old kind takes control, as it takes the session.
//
// Rules, from documents 36 and 38:
//   - every head receives the game's output, already plain telnet, through its own bounded queue;
//     a head that cannot keep up is closed alone, with StatusHeadSlow, and never holds the game
//     or the others back;
//   - exactly one head controls the session, at most. The first full head is the controller by
//     default; observers never are. Only the controller's input and its telnet replies reach the
//     game. Another head's IAC bytes are dropped; its text is refused, except that a typing
//     observer (&observe=1&type=1) has its input held per head and sent a complete line at a time,
//     never in the middle of a line of the controller's;
//   - a change of controller writes nothing to the game, so no telnet option is renegotiated;
//   - heads of one session count once against the per-user, per-device and per-IP limits (they
//     are one game); only the controller's activity and a typing observer's lines keep a player
//     from being idle, and only a full head keeps a session from being held.
//
// Frames. Relay to head (text): {"type":"head","id","offset","controller","you","observe"} first,
// {"type":"control","controller","you"} when the controller changes, {"type":"heads","heads":[..]}
// as the answer to {"type":"heads"}, {"type":"refused","reason"} when input was not taken.
// With relay_history_upload the auth reply also says "history":1 and each head of the session's own
// player is sent once, after its head frame, {"type":"history_key","id","key"} (historyKeyFrame): the
// account's history key, base64, for the client to keep in its encrypted synced area.
// Head to relay (text): {"type":"heads"}, plus the "active" and token frames every signed-in
// client sends. Any other text frame from a head signs it out with 4401, as before. Output is
// binary frames.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/waypointmu/waypointmu/head/control"
)

// controlAnnounce is what the auth reply says when the relay takes the frames above.
const controlAnnounce = `,"control":1`

// historyAnnounce follows it when the relay sends the account's history key to its own heads.
const historyAnnounce = `,"history":1`

// lockAnnounce is added when relay_control is on: the relay takes the lock frames of lock.go.
const lockAnnounce = `,"lock":1`

const (
	// mainHead is the id of the window of the old kind.
	mainHead = "main"
	// StatusHeadSlow closes a head that could not keep up with the game's output.
	StatusHeadSlow = websocket.StatusCode(4411)

	maxHeads       = 8       // heads on one session
	headQueueItems = 256     // frames waiting for one head
	headQueueBytes = 1 << 20 // bytes waiting for one head (a history replay is not counted)
	maxObserverRaw = 16 << 10
	maxGatePending = 64 << 10
	maxMarks       = 32
)

var (
	ErrNoSession = errors.New("relay: no such session")
	ErrNoHead    = errors.New("relay: no such head")
	ErrObserver  = errors.New("relay: an observer cannot control a session")
)

// headMode is what a client asked for with its query.
type headMode struct {
	on, observe, typing, history bool
	lock, notices                bool // &lock=1, &notices=1: the lock frames of lock.go (only when the relay announced them)
	hid                          string
	kind, label                  string // &kind= (the client's class: control.ClientKinds) and &label= (the name its player gave it), cleaned; for the control notices
	from                         int64  // history offset the head has seen up to; -1: not said
}

func headModeOf(q url.Values, g *grant) headMode {
	m := headMode{from: -1}
	if g == nil || g.guest {
		return m
	}
	m.observe = q.Get("observe") == "1"
	m.on = m.observe || q.Get("head") == "1"
	if !m.on {
		return m
	}
	m.typing = m.observe && q.Get("type") == "1"
	m.history = q.Get("history") == "1"
	m.lock = q.Get("lock") == "1"
	m.notices = q.Get("notices") == "1"
	if v, err := strconv.ParseInt(q.Get("from"), 10, 64); err == nil && v >= 0 {
		m.from = v
	}
	if id := q.Get("hid"); validHeadID(id) {
		m.hid = id
	}
	m.kind, m.label = control.CleanKind(q.Get("kind")), control.CleanName(q.Get("label"))
	return m
}

func validHeadID(id string) bool {
	if id == "" || len(id) > 32 || id == mainHead {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

type headItem struct {
	p    []byte
	text bool
	end  int64 // history offset reached once this has been written
}

// head is one WebSocket of the new mode.
type head struct {
	s       *bridgeSession
	id      string
	conn    *websocket.Conn
	observe bool
	typing  bool
	lock    bool   // speaks the lock frames (lock.go)
	notices bool   // gets the notice kind in lock.changed
	device  string // the device it came from, for rebinding after a drop
	kind    string // the client's class, from &kind= (control.ClientKinds), "" when it did not say
	label   string // the name its player gave it, from &label=; never a host name
	// admin heads (adminview.go): a mirror of another account's session, never a player's window
	admin    bool
	adminSub string
	tokMu    sync.Mutex
	token    string // the admin's current sign-in, for the audit map
	reason   string // why the admin looks, as audited
	notedAt  time.Time
	done     chan struct{} // the handler waits on it
	stop     chan struct{}
	gone     sync.Once

	q         chan headItem
	queued    atomic.Int64
	delivered atomic.Int64 // history offset written so far

	stale bool // under s.mu: owed the game's GMCP state when it says what it supports

	// only the goroutine that reads the head touches these
	cs    clientStream
	line  []byte
	noted bool
}

// finish ends the head's goroutines and releases the handler.
func (h *head) finish() {
	h.gone.Do(func() {
		close(h.stop)
		close(h.done)
	})
}

// put queues one frame. It is false when the head is behind: the caller drops it. A forced frame
// (small, about the head itself) is queued unless the queue is entirely full.
func (h *head) put(it headItem, force bool) bool {
	n := int64(len(it.p))
	if !force && h.queued.Load()+n > headQueueBytes {
		return false
	}
	select {
	case h.q <- it:
		h.queued.Add(n)
		return true
	default:
		return false
	}
}

// run writes what is queued, the only writer to the socket.
func (h *head) run() {
	for {
		select {
		case <-h.stop:
			return
		case it := <-h.q:
			h.queued.Add(-int64(len(it.p)))
			var err error
			if it.text {
				err = writeText(h.conn, it.p)
			} else {
				err = write(h.conn, it.p)
			}
			if err != nil {
				h.s.dropHead(h, websocket.StatusGoingAway, "write failed")
				return
			}
			if it.end > 0 {
				h.delivered.Store(it.end)
			}
		}
	}
}

func frame(v any) []byte {
	p, _ := json.Marshal(v)
	return p
}

type headFrame struct {
	Type       string `json:"type"`
	ID         string `json:"id"`
	Offset     int64  `json:"offset"`
	Controller string `json:"controller"`
	You        bool   `json:"you"`
	Observe    bool   `json:"observe"`
}

// attachedLocked reports whether a window that can play is attached: the old kind or a full head.
func (s *bridgeSession) attachedLocked() bool {
	if s.ws != nil {
		return true
	}
	for _, h := range s.heads {
		if !h.observe {
			return true
		}
	}
	return false
}

func (s *bridgeSession) isController(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.controller == id
}

// takeControlLocked gives control to id and tells the heads, when it changed.
func (s *bridgeSession) takeControlLocked(id string, skip *head) {
	if s.controller == id {
		return
	}
	s.controller = id
	s.gateReset.Store(true)
	s.broadcastControlLocked(skip)
	s.resendNAWSLocked(id)
}

// noteNAWS remembers the window size a head sent (a controller's goes to the game as it is sent; an
// observer's is only kept, never sent).
func (s *bridgeSession) noteNAWS(id string, seq []byte) {
	if seq == nil {
		return
	}
	s.mu.Lock()
	if s.nawsOf == nil {
		s.nawsOf = map[string][]byte{}
	}
	s.nawsOf[id] = seq
	s.mu.Unlock()
}

// resendNAWSLocked tells the game the new controller's window size when control moved to a head that
// is here and has sent one, and the game asked for it (DO NAWS). Best effort and off this goroutine:
// writing to the game must not wait under s.mu. TTYPE, MTTS and the rest stay as decided at connect;
// observers never get here (they are not controllers).
func (s *bridgeSession) resendNAWSLocked(id string) {
	if id == "" || !s.neg.ask[optNAWS] {
		return
	}
	seq := s.nawsOf[id]
	if seq == nil || !s.hasHeadLocked(id) {
		return
	}
	go func() {
		s.gwmu.Lock()
		defer s.gwmu.Unlock()
		if s.game != nil {
			_, _ = s.game.Write(seq)
		}
	}()
}

func (s *bridgeSession) broadcastControlLocked(skip *head) {
	for _, h := range s.heads {
		if h != skip {
			h.put(headItem{p: frame(map[string]any{"type": "control", "controller": s.controller, "you": h.id == s.controller}), text: true}, true)
		}
	}
}

// reassignLocked picks a new controller when the one with id has gone: the old kind of window if
// there is one, else the first full head. Nothing is sent to the game.
func (s *bridgeSession) reassignLocked(gone string) {
	if s.controller != gone || s.lock != nil { // with the lock, the Manager returns control (grace, then the holder)
		return
	}
	next := ""
	if s.ws != nil && gone != mainHead {
		next = mainHead
	} else {
		for _, h := range s.heads {
			if !h.observe && h.id != gone {
				next = h.id
				break
			}
		}
	}
	s.controller = next
	s.gateReset.Store(true)
	s.broadcastControlLocked(nil)
	s.resendNAWSLocked(next)
}

// takeHeadsLocked removes every head, for a session that ends or is carried to a new program.
func (s *bridgeSession) takeHeadsLocked() []*head {
	hs := s.heads
	s.heads, s.controller = nil, ""
	s.gateReset.Store(true)
	return hs
}

func closeHeads(hs []*head, code websocket.StatusCode, reason string) {
	for _, h := range hs {
		h.finish()
		go h.conn.Close(code, clip(reason, 120))
	}
}

// settleLocked is what a session does when no window that can play is attached any more: hold
// it, or end it if it is not to be held. It releases s.mu.
func (s *bridgeSession) settleLocked(leaving bool) {
	if s.hold > 0 {
		hold := s.hold
		if leaving && (s.grant == nil || !s.grant.keep) {
			hold = min(hold, s.b.leaveGrace)
		}
		if s.timer != nil {
			s.timer.Stop()
		}
		s.timer = time.AfterFunc(hold, s.expire)
		s.mu.Unlock()
		s.restartIdle()
		return
	}
	s.mu.Unlock()
	s.restartIdle()
	if s.hold < 0 {
		return // kept until it ends or an administrator closes it
	}
	s.close("browser closed")
}

// restartIdle counts a signed-in player's idle limit from when their window left, so their games are
// kept for that long after they go, however long they had been quiet before.
func (s *bridgeSession) restartIdle() {
	if s.grant != nil && !s.grant.guest {
		s.b.active(s.grant.sub)
	}
}

// removeHeadLocked takes h out of the list; it reports whether it was there.
func (s *bridgeSession) removeHeadLocked(h *head) bool {
	for i, x := range s.heads {
		if x == h {
			s.heads = append(s.heads[:i:i], s.heads[i+1:]...)
			if s.hist != nil {
				if s.marks == nil {
					s.marks = map[string]int64{}
				}
				if len(s.marks) >= maxMarks {
					for k := range s.marks {
						delete(s.marks, k)
						break
					}
				}
				s.marks[h.id] = h.delivered.Load()
			}
			s.noteSpillLocked()
			return true
		}
	}
	return false
}

// headGone is a head that has left. Closing normally while it was the last window that can play is
// the player disconnecting, as for the old kind of window.
func (s *bridgeSession) headGone(h *head, leaving, normal bool) {
	s.mu.Lock()
	if !s.removeHeadLocked(h) {
		s.mu.Unlock()
		return
	}
	defer s.headLeft(h)
	s.reassignLocked(h.id)
	last := !h.observe && !s.closed && !s.attachedLocked()
	if last && normal {
		s.mu.Unlock()
		h.finish()
		_ = h.conn.CloseNow()
		s.close("closed by the player")
		return
	}
	if last {
		s.settleLocked(leaving)
	} else {
		s.mu.Unlock()
	}
	h.finish()
	_ = h.conn.CloseNow()
}

// dropHead closes a head the relay is done with, for a reason the client can read from the code.
func (s *bridgeSession) dropHead(h *head, code websocket.StatusCode, reason string) {
	s.mu.Lock()
	if !s.removeHeadLocked(h) {
		s.mu.Unlock()
		return
	}
	defer s.headLeft(h)
	s.reassignLocked(h.id)
	if last := !h.observe && !s.closed && !s.attachedLocked(); last {
		s.settleLocked(false)
	} else {
		s.mu.Unlock()
	}
	h.finish()
	go h.conn.Close(code, clip(reason, 120))
}

// attachAny attaches in the mode the client asked for. extra says the session already had a
// window, so this one is not a new game against any limit.
func (s *bridgeSession) attachAny(conn *websocket.Conn, done chan struct{}, o attachOptions, m headMode) (res attachResult, extra bool) {
	if !m.on {
		return s.attachWith(conn, done, o), false
	}
	return s.attachHead(conn, done, o, m)
}

func newHeadID() string { return "h" + newSessionID()[:8] }

func (s *bridgeSession) attachHead(conn *websocket.Conn, done chan struct{}, o attachOptions, m headMode) (attachResult, bool) {
	id := m.hid
	if id == "" {
		id = newHeadID()
	}
	h := &head{s: s, id: id, conn: conn, observe: m.observe, typing: m.typing, done: done, stop: make(chan struct{}),
		q: make(chan headItem, headQueueItems), lock: m.lock && s.lock != nil, notices: m.notices && s.lock != nil, device: o.device, kind: m.kind, label: m.label}
	pre, preStart := s.diskBefore(id, m)
	keyFrame := s.historyKeyFrame(o) // made before the lock: the first key of an account is written to disk
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return attachEnded, false
	}
	var old *head
	for _, x := range s.heads {
		if x.id == id {
			old = x
		}
	}
	if old == nil && s.playerHeadsLocked() >= maxHeads {
		s.mu.Unlock()
		return attachFull, false
	}
	extra := s.ws != nil || len(s.heads) > 0
	if old != nil {
		s.heads = slicesDelete(s.heads, old)
	}
	if o.ip != "" && !m.observe {
		s.ip = o.ip
	}
	if !m.observe {
		s.last = time.Now()
		if s.timer != nil {
			s.timer.Stop()
			s.timer = nil
		}
	}

	// what the head is given first: the telnet state, then what it has not seen
	var first []byte
	if s.served {
		first = s.neg.replay()
		h.stale = s.stream != nil
	}
	var end int64
	if s.hist != nil {
		end = s.hist.total()
		from, have := m.from, m.from >= 0
		if !have {
			from, have = s.marks[id]
		}
		switch {
		case have:
			if from > end || from < s.hist.base {
				if from <= end && preStart >= 0 && preStart <= s.hist.base && preStart+int64(len(pre)) >= s.hist.base {
					// older than the memory tail, and the disk has it: disk, then memory, no overlap
					first = append(first, pre[:s.hist.base-preStart]...)
				}
				from = s.hist.base // ahead of us, or cut: what memory has follows
			}
			first = append(first, s.hist.text[from-s.hist.base:]...)
		case m.history:
			first = append(first, s.hist.text...)
		case !m.observe:
			first = append(first, s.buf...)
		}
	} else if !m.observe {
		first = append(first, s.buf...)
	}
	if !m.observe {
		s.buf = nil
	}
	s.served = true
	h.delivered.Store(end)

	s.heads = append(s.heads, h)
	if s.lock != nil {
		// the lock decides who controls (lock.go): a window joins it below
	} else if !m.observe && s.controller == "" {
		s.takeControlLocked(id, h)
	} else if old != nil && s.controller == id {
		s.broadcastControlLocked(h)
	}
	if o.announce {
		h.put(headItem{p: []byte(`{"type":"session","id":"` + s.sid + `"}`), text: true}, true)
	}
	h.put(headItem{p: frame(headFrame{Type: "head", ID: id, Offset: end, Controller: s.controller, You: s.controller == id, Observe: m.observe}), text: true}, true)
	if keyFrame != nil {
		h.put(headItem{p: keyFrame, text: true}, true)
	}
	if len(first) > 0 {
		h.put(headItem{p: first, end: end}, true)
	}
	s.mu.Unlock()

	if old != nil {
		old.finish()
		go old.conn.Close(statusTakenOver, "opened in another window")
	}
	go h.run()
	s.lockJoin(h, m.history)
	go s.readHead(h)
	return attached, extra
}

// historyKeyFrame is {"type":"history_key","id":"<key id>","key":"<base64>"}: the key the account's
// history is sealed with, for the account's own client to keep in its encrypted synced area and read
// the data layer's copy with after the relay is gone. It goes once per attach, only to a head of the
// session's own player, never to a guest, an observer of another account or anyone when the upload is
// off, and it is never logged. nil when it is not to be sent.
func (s *bridgeSession) historyKeyFrame(o attachOptions) []byte {
	u := s.b.uploads
	if u == nil || s.grant == nil || s.grant.guest || o.sub == "" || o.sub != s.grant.sub {
		return nil
	}
	k, err := s.b.spills.ks.get(s.grant.sub, true)
	if err != nil {
		s.b.log.Warn("relay: the history key could not be made, so it was not given to the player's client", "err", err)
		return nil
	}
	return frame(map[string]any{"type": "history_key", "id": k.ID, "key": base64.StdEncoding.EncodeToString(k.Key)})
}

// playerHeadsLocked counts the windows of the player: an admin's mirror is not one.
func (s *bridgeSession) playerHeadsLocked() int {
	n := 0
	for _, h := range s.heads {
		if !h.admin {
			n++
		}
	}
	return n
}

func slicesDelete(hs []*head, x *head) []*head {
	out := make([]*head, 0, len(hs))
	for _, h := range hs {
		if h != x {
			out = append(out, h)
		}
	}
	return out
}

// fanOutLocked gives p, which the game has just sent, to every head. It returns the heads that are
// too far behind; the caller drops them once s.mu is free. end is the history offset after p.
func (s *bridgeSession) fanOutLocked(p []byte, end int64) (slow []*head) {
	for _, h := range s.heads {
		if !h.put(headItem{p: p, end: end}, false) {
			slow = append(slow, h)
		}
	}
	return slow
}

// readHead is readClient for a head of the new mode.
func (s *bridgeSession) readHead(h *head) {
	h.conn.SetReadLimit(maxClientMessage)
	for {
		typ, p, err := h.conn.Read(context.Background())
		if err == nil && typ == websocket.MessageText {
			switch {
			case isActivity(p):
				if s.isController(h.id) {
					if !h.admin {
						s.b.active(s.grant.sub) // an admin's typing is not the player's activity
					}
					if s.lock != nil {
						s.lock.Touch(s.sid, h.id)
					}
				}
				continue
			case s.lockFrame(h, p):
				continue
			case isHeadsQuery(p):
				h.put(headItem{p: s.headsFrame(), text: true}, true)
				continue
			case s.refreshToken(h.conn, p):
				continue
			}
			s.headGone(h, false, false) // refreshToken signed it out
			return
		}
		if err == nil {
			err = s.headInput(h, p)
		}
		if err == nil {
			continue
		}
		normal := websocket.CloseStatus(err) == websocket.StatusNormalClosure
		leaving := websocket.CloseStatus(err) == websocket.StatusGoingAway
		s.headGone(h, leaving, normal)
		return
	}
}

// lockFrame handles a lock frame of a head that asked for them; false for any other frame.
func (s *bridgeSession) lockFrame(h *head, p []byte) bool {
	if s.lock == nil || !h.lock {
		return false
	}
	msg, ok := isLockFrame(p)
	if !ok {
		return false
	}
	s.lockOp(h, msg)
	return true
}

func isHeadsQuery(p []byte) bool {
	var m struct{ Type string }
	return json.Unmarshal(p, &m) == nil && m.Type == "heads"
}

// headInput handles the bytes a head sends. A non-nil error ends the head.
func (s *bridgeSession) headInput(h *head, p []byte) error {
	if s.isController(h.id) {
		out, supports, err := h.cs.feed(p)
		if err == nil {
			s.noteNAWS(h.id, h.cs.naws)
		}
		if err == nil && len(out) > 0 {
			err = s.writeController(out, h.cs.tail, h.cs.hasTail)
			if s.lock != nil {
				s.lock.Touch(s.sid, h.id)
			}
		}
		if err == nil && supports {
			s.stateFor(h)
		}
		return err
	}
	out, supports, err := h.cs.feed(p) // it is read for its sequences even so, and dropped
	if err != nil {
		return err
	}
	s.noteNAWS(h.id, h.cs.naws)
	if supports {
		s.stateFor(h)
	}
	if !h.typing && !s.lockMayType(h) {
		switch {
		case h.admin:
			h.refuse("view_only")
		case h.observe || s.lock == nil:
			h.refuse("observer")
		default:
			h.refuseLock("not_controller")
		}
		return nil
	}
	text, err := h.cs.textOnly(out)
	if err != nil {
		return err
	}
	h.line = append(h.line, text...)
	cut := lastIndexByte(h.line, '\n')
	if cut < 0 {
		if len(h.line) > maxObserverRaw {
			h.line = nil
			h.refuse("line_too_long")
		}
		return nil
	}
	lines := append([]byte(nil), h.line[:cut+1]...)
	h.line = append(h.line[:0], h.line[cut+1:]...)
	s.b.active(s.grant.sub)
	return s.writeObserved(lines)
}

func lastIndexByte(p []byte, c byte) int {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == c {
			return i
		}
	}
	return -1
}

func (h *head) refuse(reason string) {
	if h.noted {
		return
	}
	h.noted = true
	h.put(headItem{p: frame(map[string]string{"type": "refused", "reason": reason}), text: true}, true)
}

// refuseLock is refuse for a window that is not in control: said again after a second, since it
// may have asked again, and the controller may have changed.
func (h *head) refuseLock(reason string) {
	if time.Since(h.notedAt) < time.Second {
		return
	}
	h.notedAt = time.Now()
	h.put(headItem{p: frame(map[string]string{"type": "refused", "reason": reason}), text: true}, true)
}

// stateFor gives a head the game's GMCP state once, when it says which packages it supports.
func (s *bridgeSession) stateFor(h *head) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h.stale {
		h.stale = false
		if p := s.neg.stateReplay(); len(p) > 0 {
			h.put(headItem{p: p}, true)
		}
	}
}

// textOnly keeps the text a client sends and drops its telnet commands.
func (c *clientStream) textOnly(p []byte) ([]byte, error) {
	var out []byte
	for len(p) > 0 {
		var b []byte
		var seq bool
		b, p, seq = c.u.next(p)
		if c.u.overflow {
			return out, errClientSubneg
		}
		if !seq && b != nil {
			out = append(out, b...)
		}
	}
	return out, nil
}

// writeController sends the controller's bytes to the game. tail is the last byte of text in p
// (hasTail false when p was telnet commands only): the controller is in the middle of a line until
// it sends a line end, and a typing observer's lines wait for that.
func (s *bridgeSession) writeController(p []byte, tail byte, hasTail bool) error {
	s.gwmu.Lock()
	defer s.gwmu.Unlock()
	s.resetGateLocked()
	if _, err := s.game.Write(p); err != nil {
		return err
	}
	if hasTail {
		s.ctlMid = tail != '\n' && tail != '\r'
	}
	return s.flushPendingLocked()
}

// writeObserved sends a typing observer's whole lines to the game, after the controller's line
// if it is in the middle of one.
func (s *bridgeSession) writeObserved(lines []byte) error {
	s.gwmu.Lock()
	defer s.gwmu.Unlock()
	s.resetGateLocked()
	if s.ctlMid {
		if len(s.pending)+len(lines) <= maxGatePending {
			s.pending = append(s.pending, lines...)
		}
		return nil
	}
	_, err := s.game.Write(append(s.pending, lines...))
	s.pending = nil
	return err
}

func (s *bridgeSession) resetGateLocked() {
	if s.gateReset.Swap(false) {
		s.ctlMid = false // another head's half line is not going to be finished
	}
}

func (s *bridgeSession) flushPendingLocked() error {
	if s.ctlMid || len(s.pending) == 0 {
		return nil
	}
	p := s.pending
	s.pending = nil
	_, err := s.game.Write(p)
	return err
}

func (s *bridgeSession) headsFrame() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	type one struct {
		ID         string `json:"id"`
		Observe    bool   `json:"observe"`
		Typing     bool   `json:"typing"`
		Controller bool   `json:"controller"`
	}
	list := []one{}
	for _, x := range s.headListLocked() {
		if x.Admin {
			continue // an admin's mirror is not the player's window
		}
		list = append(list, one{x.ID, x.Observe, x.Typing, x.Controller})
	}
	return frame(map[string]any{"type": "heads", "heads": list})
}

// HeadInfo is one window attached to a session.
type HeadInfo struct {
	ID         string
	Observe    bool // look only
	Typing     bool // an observer that may type, a line at a time
	Controller bool
	Legacy     bool // the old kind of window: no new frames
	Admin      bool // an admin's mirror of the session (adminview.go): not shown to the player
}

func (s *bridgeSession) headListLocked() []HeadInfo {
	var out []HeadInfo
	if s.ws != nil {
		out = append(out, HeadInfo{ID: mainHead, Controller: s.controller == mainHead, Legacy: true})
	}
	for _, h := range s.heads {
		out = append(out, HeadInfo{ID: h.id, Observe: h.observe, Typing: h.typing, Controller: s.controller == h.id, Admin: h.admin})
	}
	return out
}

func (b *Bridge) sessionByID(sid string) *bridgeSession {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, s := range b.sessions {
		if s.sid == sid {
			return s
		}
	}
	return nil
}

// Heads lists the windows attached to the session with the given id, oldest first (the old kind
// of window first); nil if there is no such session.
func (b *Bridge) Heads(sid string) []HeadInfo {
	s := b.sessionByID(sid)
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.headListLocked()
}

// SetController makes the head with id headID the one in control of the session. Heads of the new
// mode are told with a "control" frame. Nothing is written to the game.
func (b *Bridge) SetController(sid, headID string) error {
	s := b.sessionByID(sid)
	if s == nil {
		return ErrNoSession
	}
	if s.lock != nil { // through the lock, so that the change is recorded and told
		s.mu.Lock()
		gone, observer := s.closed, false
		for _, h := range s.heads {
			if h.id == headID {
				observer = h.observe
			}
		}
		s.mu.Unlock()
		switch {
		case gone:
			return ErrNoSession
		case observer:
			return ErrObserver
		}
		if err := s.lock.Take(s.sid, headID, true); err != nil {
			if errors.Is(err, control.ErrNoSuchHead) {
				return ErrNoHead
			}
			return err
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrNoSession
	}
	if headID == mainHead && s.ws != nil {
		s.takeControlLocked(mainHead, nil)
		return nil
	}
	for _, h := range s.heads {
		if h.id == headID {
			if h.observe {
				return ErrObserver
			}
			s.takeControlLocked(headID, nil)
			return nil
		}
	}
	return ErrNoHead
}

// hasWindow reports whether a window of either kind is attached.
func (s *bridgeSession) hasWindow() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ws != nil || len(s.heads) > 0
}

// addressFits reports whether ip, already counted, is within the per-address limit.
func (b *Bridge) addressFits(ip string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	max := b.maxPerIP.Load()
	return max <= 0 || int64(b.perIP[ip]) <= max
}

// headable finds the game a head of the new mode asks to join: the player's own, by id. It takes
// no limit: the head is not a new game.
func (b *Bridge) headable(g *grant, id string, t target) (*bridgeSession, *refusal) {
	if g.guest {
		return nil, gameEnded
	}
	b.mu.Lock()
	var s *bridgeSession
	for _, x := range b.sessions {
		if x.sid == id && x.resumableBy(g.sub) && x.target == t {
			s = x
			break
		}
	}
	b.mu.Unlock()
	if s == nil {
		return nil, gameEnded
	}
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return nil, gameEnded
	}
	return s, nil
}

// diskBefore reads, before the session's lock is taken (the disk must never hold up the game), the
// text a head asking from an offset older than the memory tail needs from the spill. It returns the
// text and the offset it starts at, or start -1 when the head needs none. If the memory tail has
// moved on past what was read by the time the lock is held, the head is served from memory as it
// was before the spill existed.
func (s *bridgeSession) diskBefore(id string, m headMode) (data []byte, start int64) {
	if s.spill == nil {
		return nil, -1
	}
	s.mu.Lock()
	from, have := m.from, m.from >= 0
	if !have {
		from, have = s.marks[id]
	}
	base, total := s.hist.base, s.hist.total()
	s.mu.Unlock()
	if !have || from < 0 || from >= base || from > total {
		return nil, -1
	}
	data, start = s.spill.read(from, total)
	return data, start
}
