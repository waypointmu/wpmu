// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// Upload of sealed history to the data layer (documents 37 and 39, platform migrations 020 to 025).
//
// OFF by default. relay_history_upload=on needs the disk spill (relay_history_spill=on) and a declared
// map of role "history" (a -w rest: map, see Post in rolemap.go): the relay holds no database
// credentials of its own, it makes the calls that map declares. Every relay_history_checkpoint_seconds
// (default 30), and when a session ends, each signed-in session's text above its last uploaded offset
// is sealed (historyseal.go) in chunks of up to 512 KiB and sent with the map's put call:
// api.relay_put_history(p_session, p_seq_start, p_seq_end, p_sealed, p_key_id, p_holder). The chunk
// covers the text offsets [seq_start, seq_end), end exclusive.
//
// Rules this keeps:
//   - The game's read path never waits for this: it works from the disk spill in its own goroutine,
//     and only the spill's own queue (spill.go) is on the game's path.
//   - Idempotent by (session, seq_start): the range of the chunk being sent is written to the session
//     record before the send and is sent again with exactly that range until it is stored, also after a
//     crash. A repeat answers stored=false and counts as done.
//   - Nothing is dropped silently: text that is no longer on the disk, quota refusals, stopped sessions
//     and retries are counted (UploadStats) and logged. Plain text is never sent: only chunks that open
//     as sealed, and the database refuses anything that looks like text.
//   - Refusals: 409 (the data layer's copy is closed) stops that session's upload; 403 for a guest or
//     for history not being stored stops it; 403 "no such open session" sends the connected event again
//     and retries; 413 for the quota keeps the chunk and tries again after a long wait (counted); 413 for
//     the chunk size halves the chunk; 400 stops the session. Everything else retries with exponential
//     backoff (1 s up to 5 min, with jitter).
//   - The relay's connected and resumed events reach the data layer through the events map when one is
//     declared and relay_event_log is set. Without that path the relay sends them itself through the
//     history map's event call (the connected event before the first chunk; resumed on a resume).
//   - A session that ended is uploaded to its last byte, then api.relay_close_history(p_session,
//     p_lost := false), and only then is its spill deleted. A session the relay lost (a crash) is found
//     by the sweep at the next start: its remaining text is uploaded once from the disk spill, then the
//     'lost' event (detail.offset) and relay_close_history(lost := true). The upload resumes from the
//     session record's last uploaded offset; a relay restored from a backup does not send offsets the
//     record says were sent.
//
// Keys. The account's key is made at the account's first spill and kept in keys.json (historyseal.go).
// It stays for as long as the account exists, because the data layer's copy may be read at any time
// until the data layer expires it, and is deleted when the relay learns the account has been REMOVED
// (the accounts map says there is no such account): then its local files go too. An account that is
// only disabled, expired or banned keeps its key: a reinstated player keeps the history. A session
// that ends for good never deletes the key.

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultHistoryCheckpoint is how often the unsent text of each signed-in session is uploaded.
const DefaultHistoryCheckpoint = 30 * time.Second

const (
	uploadChunkPlain  = 512 << 10
	uploadMinChunk    = 4 << 10
	uploadBackoffMin  = time.Second
	uploadBackoffMax  = 5 * time.Minute
	uploadQuotaWait   = 5 * time.Minute
	uploadLostGrace   = 2 * time.Minute // a lost session waits this long for a history map before the upload is given up
	uploadMaxPerServe = 32              // chunks per session per round; the rest waits for the next
	uploadRetryTick   = 2 * time.Second
)

// UploadStats are the upload's counters since the relay started.
type UploadStats struct {
	Chunks       int64 // chunks the data layer stored (or already had)
	Bytes        int64 // text bytes in them
	Retries      int64 // failed attempts that were retried later
	QuotaRefused int64 // 413 for the account's quota
	Stopped      int64 // sessions whose upload was stopped by a refusal
	Skipped      int64 // text bytes that were no longer on the disk when their turn came
	Closed       int64 // sessions closed in the data layer
}

type upState struct {
	stopped   string
	announced bool
	resumed   bool
	resumedAt time.Time
	lostAt    time.Time
	fails     int
	notBefore time.Time
	chunk     int
}

type uploader struct {
	b       *Bridge
	every   time.Duration
	started time.Time
	wake    chan struct{}
	runMu   sync.Mutex
	jitter  func(time.Duration) time.Duration

	mu      sync.Mutex
	st      map[string]*upState
	offline map[string]*sessionSpill
	warned  map[string]time.Time

	chunks, bytes, retries, quota, stopped, skipped, closed atomic.Int64
}

// newUploader is nil unless relay_history_upload is on and the spill is.
func (b *Bridge) newUploader() *uploader {
	if !b.cfg.HistoryUpload {
		return nil
	}
	if b.spills == nil {
		b.log.Warn("relay: relay_history_upload is on but the history spill is not running; nothing is uploaded")
		return nil
	}
	every := b.cfg.HistoryCheckpoint
	if every <= 0 {
		every = DefaultHistoryCheckpoint
	}
	return &uploader{b: b, every: every, started: time.Now(), wake: make(chan struct{}, 1), st: map[string]*upState{}, offline: map[string]*sessionSpill{}, warned: map[string]time.Time{},
		jitter: func(d time.Duration) time.Duration { return time.Duration(float64(d) * (0.75 + rand.Float64()*0.5)) }}
}

// UploadStats are the counters; zero when the upload is off.
func (b *Bridge) UploadStats() UploadStats {
	u := b.uploads
	if u == nil {
		return UploadStats{}
	}
	return UploadStats{Chunks: u.chunks.Load(), Bytes: u.bytes.Load(), Retries: u.retries.Load(), QuotaRefused: u.quota.Load(),
		Stopped: u.stopped.Load(), Skipped: u.skipped.Load(), Closed: u.closed.Load()}
}

// startUploads runs the upload until stop.
func (b *Bridge) startUploads(stop <-chan struct{}) {
	u := b.uploads
	if u == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-stop; cancel() }()
	go func() {
		checkpoint := time.NewTicker(u.every)
		retry := time.NewTicker(uploadRetryTick)
		defer checkpoint.Stop()
		defer retry.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-checkpoint.C:
				u.round(ctx, true)
			case <-retry.C:
				u.round(ctx, false)
			case <-u.wake:
				u.round(ctx, false)
			}
		}
	}()
}

func (u *uploader) kick() {
	select {
	case u.wake <- struct{}{}:
	default:
	}
}

func (u *uploader) stateOf(sid string) *upState {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.stLocked(sid)
}

func (u *uploader) stLocked(sid string) *upState {
	s := u.st[sid]
	if s == nil {
		s = &upState{chunk: uploadChunkPlain}
		u.st[sid] = s
	}
	return s
}

func (u *uploader) forget(sid string) {
	u.mu.Lock()
	delete(u.st, sid)
	delete(u.offline, sid)
	u.mu.Unlock()
}

// ownEvents: with no events map and event log the relay's events do not reach the data layer, so the
// upload sends the ones the history needs itself.
func (u *uploader) ownEvents() bool {
	return u.b.roleMap("events") == nil || u.b.cfg.EventLog == ""
}

// noteResumed: a resume counts as a reference to the data layer's copy.
func (u *uploader) noteResumed(sid string) {
	if sid == "" || !u.ownEvents() {
		return
	}
	u.mu.Lock()
	st := u.stLocked(sid)
	st.resumed, st.resumedAt = true, u.b.now()
	u.mu.Unlock()
	u.kick()
}

// finish takes over the end of a session: its last text goes to the data layer, then the spill is
// deleted. It reports false when the upload has nothing to do with the session.
func (u *uploader) finish(sp *sessionSpill) bool {
	sp.mu.Lock()
	owner, closed := sp.recordState.Owner, sp.closed
	sp.mu.Unlock()
	if owner == "" || closed || u.b.spills.ks.isGone(owner) {
		return false
	}
	sp.setRecord(recEnded, sp.nextOffset())
	go func() {
		sp.flush(5 * time.Second)
		sp.saveNow()
		u.kick()
	}()
	return true
}

// wait gives the sessions that just ended a moment to finish their upload.
func (u *uploader) wait(d time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	for ctx.Err() == nil {
		u.round(ctx, false)
		u.b.spills.mu.Lock()
		pending := false
		for _, sp := range u.b.spills.all {
			sp.mu.Lock()
			if sp.lastState == recEnded {
				pending = true
			}
			sp.mu.Unlock()
		}
		u.b.spills.mu.Unlock()
		if !pending {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// candidates are the sessions to look at: ended ones, lost ones and, at a checkpoint, live ones.
func (u *uploader) candidates(live bool) []*sessionSpill {
	m := u.b.spills
	var out []*sessionSpill
	var off []string
	m.mu.Lock()
	for _, sp := range m.all {
		sp.mu.Lock()
		ended := sp.lastState == recEnded
		sp.mu.Unlock()
		if live || ended {
			out = append(out, sp)
		}
	}
	for sid := range m.lost {
		off = append(off, sid)
	}
	for sid := range m.ended {
		off = append(off, sid)
	}
	m.mu.Unlock()
	slices.Sort(off)
	for _, sid := range off {
		u.mu.Lock()
		sp := u.offline[sid]
		u.mu.Unlock()
		if sp == nil {
			if sp = m.openOffline(sid); sp == nil {
				continue
			}
			u.mu.Lock()
			u.offline[sid] = sp
			u.mu.Unlock()
		}
		out = append(out, sp)
	}
	slices.SortFunc(out, func(a, b *sessionSpill) int { return strings.Compare(a.sid, b.sid) })
	return out
}

func (u *uploader) round(ctx context.Context, live bool) {
	u.runMu.Lock()
	defer u.runMu.Unlock()
	for _, sp := range u.candidates(live) {
		if ctx.Err() != nil {
			return
		}
		u.serve(ctx, sp)
	}
}

func (u *uploader) warnEvery(key string, every time.Duration, msg string, args ...any) {
	u.mu.Lock()
	last := u.warned[key]
	if time.Since(last) < every {
		u.mu.Unlock()
		return
	}
	u.warned[key] = time.Now()
	u.mu.Unlock()
	u.b.log.Warn(msg, args...)
}

// backoff schedules the next try of a session after a failure.
func (u *uploader) backoff(st *upState) {
	st.fails++
	d := uploadBackoffMin << min(st.fails-1, 10)
	if d > uploadBackoffMax || d <= 0 {
		d = uploadBackoffMax
	}
	st.notBefore = u.b.now().Add(u.jitter(d))
	u.retries.Add(1)
}

func (u *uploader) stop(sp *sessionSpill, st *upState, why string) {
	if st.stopped == "" {
		u.stopped.Add(1)
		u.b.log.Warn("relay: history upload stopped for a session", "session", sp.sid, "why", why)
	}
	st.stopped = why
}

type pumpResult int

const (
	pumpCaughtUp pumpResult = iota
	pumpMore                // chunks remain; the next round goes on
	pumpRetry               // a failure; the session waits (backoff set)
	pumpStopped
)

// serve does one session's share of a round.
func (u *uploader) serve(ctx context.Context, sp *sessionSpill) {
	st := u.stateOf(sp.sid)
	sp.mu.Lock()
	state, prog, owner := sp.lastState, sp.up, sp.recordState.Owner
	sp.mu.Unlock()
	ended, lost := state == recEnded, state == recLost
	if owner == "" || u.b.spills.ks.isGone(owner) {
		if ended {
			u.b.spills.end(sp)
		}
		return
	}
	if prog.done {
		if ended {
			u.b.spills.end(sp)
		}
		return
	}
	if st.stopped != "" {
		u.settle(ctx, nil, sp, st, ended, lost)
		return
	}
	if u.b.now().Before(st.notBefore) {
		return
	}
	m := u.b.roleMap("history")
	if m == nil {
		u.noMap(sp, st, ended, lost)
		return
	}
	k, err := u.b.spills.ks.get(owner, true)
	if err != nil {
		u.warnEvery("key:"+owner, time.Minute, "relay: history upload cannot get the account's key", "err", err)
		u.backoff(st)
		return
	}
	own := u.ownEvents()
	if own && !st.announced {
		if !u.sendEvent(ctx, m, u.eventFor(sp, "connected", sp.recordState.Since)) {
			u.backoff(st)
			return
		}
		st.announced = true
	}
	if own && st.resumed {
		if !u.sendEvent(ctx, m, u.eventFor(sp, "resumed", st.resumedAt)) {
			u.backoff(st)
			return
		}
		st.resumed = false
	}
	switch u.pump(ctx, m, sp, st, k) {
	case pumpCaughtUp:
		u.settle(ctx, m, sp, st, ended, lost)
	case pumpStopped:
		u.settle(ctx, nil, sp, st, ended, lost)
	}
}

func (u *uploader) eventFor(sp *sessionSpill, kind string, at time.Time) Event {
	r := sp.recordState
	return Event{Time: at.UTC(), Kind: kind, Session: sp.sid, User: r.Owner, Host: r.Host, Port: r.Port, TLS: r.TLS, Public: u.b.cfg.PublicIP}
}

// noMap: no history map is declared. A lost session waits a short while for one (the client declares
// its maps after the relay starts), then its 'lost' event is recorded as it always was and its upload
// is given up; an ended session's spill is deleted when the grace is over.
func (u *uploader) noMap(sp *sessionSpill, st *upState, ended, lost bool) {
	u.warnEvery("nomap", time.Minute, "relay: relay_history_upload is on but no history map is declared; nothing is uploaded (declare one with /relaymap history)")
	if time.Since(u.started) < uploadLostGrace {
		return
	}
	switch {
	case lost:
		sp.mu.Lock()
		sent := sp.up.lostSent
		sp.up.lostSent, sp.up.done = true, true
		sp.mu.Unlock()
		if !sent {
			rec := sp.recordState
			rec.Last = sp.lastLast
			u.b.record(u.b.spills.lostEvent(&rec))
		}
		sp.saveNow()
		u.stop(sp, st, "no history map is declared")
	case ended:
		u.stop(sp, st, "no history map is declared")
		u.b.spills.end(sp)
	}
}

// settle finishes a session whose text is all sent (or whose upload stopped): an ended one is closed
// in the data layer and its spill deleted; a lost one gets its 'lost' event and is closed as lost.
// m is nil when the upload stopped: the data layer is not called again.
func (u *uploader) settle(ctx context.Context, m *RoleMap, sp *sessionSpill, st *upState, ended, lost bool) {
	if !ended && !lost {
		return
	}
	if lost {
		sp.mu.Lock()
		sent := sp.up.lostSent
		sp.mu.Unlock()
		if !sent {
			if st.lostAt.IsZero() {
				st.lostAt = u.b.now()
			}
			rec := sp.recordState
			rec.Last = sp.lastLast
			ev := u.b.spills.lostEvent(&rec)
			ev.Time = st.lostAt.UTC()
			ok := true
			if u.ownEvents() && m != nil {
				ok = u.sendEvent(ctx, m, ev)
			} else {
				u.b.record(ev)
			}
			if !ok {
				u.backoff(st)
				return
			}
			sp.mu.Lock()
			sp.up.lostSent = true
			sp.mu.Unlock()
			sp.saveNow()
		}
	}
	if m != nil {
		status, _, err := m.Post(ctx, "close", Record{"session": sp.sid, "lost": lost})
		if err != nil || status < 200 || status > 299 {
			if err == nil && (status == 400 || status == 403 || status == 409) {
				// nothing to close, or not ours to close: done with it
			} else {
				u.backoff(st)
				return
			}
		} else {
			u.closed.Add(1)
		}
	}
	sp.mu.Lock()
	sp.up.done = true
	sp.mu.Unlock()
	if ended {
		u.b.spills.end(sp) // the data layer has it all (or will never take it): the disk copy goes
		return
	}
	sp.saveNow()
}

// sendEvent makes the history map's event call. The data layer refusing the event itself (400, 409,
// 422: it is malformed or already known) is not retried.
func (u *uploader) sendEvent(ctx context.Context, m *RoleMap, e Event) bool {
	line, _ := json.Marshal(e)
	status, _, err := m.Post(ctx, "event", u.b.eventRecord(e, line))
	if err != nil {
		return false
	}
	return status >= 200 && status < 300 || status == 400 || status == 409 || status == 422
}

// pump sends the session's unsent text, at most uploadMaxPerServe chunks.
func (u *uploader) pump(ctx context.Context, m *RoleMap, sp *sessionSpill, st *upState, k AccountKey) pumpResult {
	owner := sp.recordState.Owner
	for n := 0; n < uploadMaxPerServe; n++ {
		if ctx.Err() != nil {
			return pumpRetry
		}
		sp.mu.Lock()
		from, pend, next := sp.up.up, sp.up.upEnd, sp.next
		sp.mu.Unlock()
		var data []byte
		var end int64
		if pend > from {
			// the chunk that was being sent when the record was written: the same range again
			d, start := sp.read(from, pend)
			if start != from || int64(len(d)) != pend-from {
				u.skip(sp, from, pend)
				sp.setUp(pend, 0)
				continue
			}
			data, end = d, pend
		} else {
			if from >= next {
				return pumpCaughtUp
			}
			limit := min(next, from+int64(st.chunk))
			d, start := sp.read(from, limit)
			if len(d) == 0 {
				u.skip(sp, from, limit)
				sp.setUp(limit, 0)
				continue
			}
			if start > from {
				u.skip(sp, from, start)
				from = start
			}
			data, end = d, start+int64(len(d))
			sp.setUp(from, end)
			if !sp.saveNow() {
				u.backoff(st)
				return pumpRetry
			}
		}
		sealed, err := SealChunk(k.Key, sp.sid, from, data)
		if err != nil {
			u.warnEvery("seal:"+sp.sid, time.Minute, "relay: history chunk not sealed", "err", err)
			u.backoff(st)
			return pumpRetry
		}
		status, body, err := m.Post(ctx, "put", Record{"session": sp.sid, "seq_start": from, "seq_end": end,
			"sealed": `\x` + hex.EncodeToString(sealed), "key_id": k.ID, "holder": u.b.cfg.ID})
		if err != nil {
			u.warnEvery("net:"+sp.sid, time.Minute, "relay: history upload failed; will retry", "session", sp.sid, "err", err)
			u.backoff(st)
			return pumpRetry
		}
		msg := strings.ToLower(string(body))
		switch {
		case status >= 200 && status < 300:
			u.chunks.Add(1)
			u.bytes.Add(int64(len(data)))
			st.fails = 0
			sp.setUp(end, 0)
			sp.persistUp()
		case status == 409:
			u.stop(sp, st, "the data layer's copy is closed (409)")
			return pumpStopped
		case status == 403 && (strings.Contains(msg, "guest") || strings.Contains(msg, "not stored")):
			u.stop(sp, st, "the data layer keeps no history for this session (403)")
			return pumpStopped
		case status == 403:
			// no open session there yet: the connected event has not arrived
			st.announced = false
			if !u.ownEvents() {
				st.announced = true
			}
			u.warnEvery("403:"+sp.sid, time.Minute, "relay: the data layer does not know this session as open yet; will retry", "session", sp.sid)
			u.backoff(st)
			return pumpRetry
		case status == 413 && strings.Contains(msg, "quota"):
			u.quota.Add(1)
			st.notBefore = u.b.now().Add(uploadQuotaWait)
			u.warnEvery("quota:"+owner, time.Minute, "relay: the account's history quota is full; the chunk is kept and tried again later", "session", sp.sid, "refused", u.quota.Load())
			return pumpRetry
		case status == 413:
			if st.chunk/2 < uploadMinChunk {
				u.stop(sp, st, "the data layer refuses even the smallest chunk (413)")
				return pumpStopped
			}
			st.chunk /= 2
			sp.setUp(from, 0) // the refused chunk was not stored: a smaller one starts at the same place
		case status == 400:
			u.stop(sp, st, "the data layer refused a chunk (400)")
			return pumpStopped
		default:
			u.warnEvery("http:"+sp.sid, time.Minute, "relay: the data layer did not take a history chunk; will retry", "session", sp.sid, "status", status)
			u.backoff(st)
			return pumpRetry
		}
	}
	u.kick()
	return pumpMore
}

func (u *uploader) skip(sp *sessionSpill, from, to int64) {
	u.skipped.Add(to - from)
	u.b.log.Warn("relay: history text was no longer on the disk and is not in the data layer's copy", "session", sp.sid, "from", from, "to", to)
}

// setUp sets the uploaded offset and the end of the chunk being sent.
func (sp *sessionSpill) setUp(up, upEnd int64) {
	sp.mu.Lock()
	sp.up.up, sp.up.upEnd = up, upEnd
	sp.mu.Unlock()
}

// persistUp has the record say how far the upload got, without waiting for the disk.
func (sp *sessionSpill) persistUp() {
	if sp.offline {
		sp.saveNow()
		return
	}
	sp.mu.Lock()
	state, last := sp.lastState, sp.lastLast
	sp.mu.Unlock()
	sp.setRecord(state, last)
}

// accountEnded is the relay learning that an account has been removed: its history key is deleted
// and with it every file of its sessions (they cannot be opened any more, and the data layer's copy
// went with the account).
func (b *Bridge) accountEnded(sub string) {
	if err := b.ForgetAccountHistory(sub); err != nil {
		b.log.Warn("relay: an ended account's history key was not deleted", "err", err)
	}
}

// ForgetAccountHistory deletes an account's history key and its local history files. The account's
// copy in the data layer is not reachable from the relay: the platform deletes it with the account.
func (b *Bridge) ForgetAccountHistory(sub string) error {
	m := b.spills
	if m == nil || sub == "" {
		return nil
	}
	m.mu.Lock()
	var cand []string
	for sid, l := range m.lost {
		if l.Owner == sub {
			cand = append(cand, sid)
		}
	}
	for sid := range m.ended {
		if rec, err := readRecordFile(filepath.Join(m.set.dir, sid)); err == nil && rec.Owner == sub {
			cand = append(cand, sid)
		}
	}
	m.mu.Unlock()
	for _, sid := range cand {
		m.removeLost(sid)
	}
	return m.ks.forget(sub)
}
