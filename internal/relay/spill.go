// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// History spill: the multi-user bridge keeps only a small tail of a signed-in player's game in
// memory (maxHistory); with relay_history_spill=on the rest goes to bounded append-only segment
// files on disk, so a head that asks &history=1&from=N for an offset older than the memory tail is
// served from disk and then memory. It is OFF by default: the owner has not decided whether history
// may be written to disk on a multi-user relay, or for how long.
//
// What is written is exactly what the bridge's history already records: the game's output text
// with telnet removed. Never what the player types, never anything typed with echo off, never a
// guest's game (guests have no history at all). The byte offset of a text byte in the game's whole
// text is its sequence number, the same number a fan-out head uses in &from=N.
//
// Layout, under relay_history_dir (default <data dir>/relay-history, mode 0700), one directory per
// session named by the registry session id (never a player's name or device):
//
//	<sid>/<start offset, 16 digits>.seg   segments of about 1 MiB, named by their first offset
//	<sid>/session.json                    the durable session record (no game bytes)
//
// A segment is a 16 byte header (magic, start offset) and records of plain length, stored length,
// CRC-32 of the stored bytes, and the stored bytes. A segment that does not check is quarantined
// (renamed .bad) with a log line and the session goes on; the bytes it held are a hole that serving
// skips over, never a made up gap. The oldest segments are deleted first, per session
// (relay_history_max_bytes) and across sessions (relay_history_total_bytes).
//
// The game read path never waits for disk: text is queued in batches for a background writer; a
// full queue drops the OLDEST pending batch, not the game.
//
// Sealing: every record's bytes pass through spillSealer on write and read, with the session id and
// offset. The relay's sealer is AES-256-GCM under one key per account (historyseal.go): the files are
// ciphertext, protecting a stolen disk but not the relay operator, who holds the keys.
//
// The directory is held by one process at a time: an exclusive flock on <dir>/lock, so a second relay
// pointed at the same directory refuses to enable the spill. An exec handoff gives it up with the exec
// and the new program takes it. The data layer upload (historyup.go) sends the sealed history on.
//
// Not done here, by design: the engine session spill and the squatter ring are a later piece.

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// spillSealer transforms a record's bytes on their way to and from disk. off is the offset of the
// record's first byte in the session's text.
type spillSealer interface {
	Seal(sid string, off int64, plain []byte) ([]byte, error)
	Open(sid string, off int64, sealed []byte) ([]byte, error)
}

// noSealer is the default: the bytes go as they are.
type noSealer struct{}

func (noSealer) Seal(_ string, _ int64, p []byte) ([]byte, error) { return p, nil }
func (noSealer) Open(_ string, _ int64, p []byte) ([]byte, error) { return p, nil }

const (
	spillMagic         = "WPMUSPL1"
	spillHeaderLen     = 16
	spillRecordHeader  = 12
	spillBatchBytes    = 16 << 10
	defaultSpillSeg    = 1 << 20
	defaultSpillQueue  = 4 << 20
	spillRecordFile    = "session.json"
	spillRecordFormat  = 1
	spillSweepInterval = time.Hour
)

// Defaults for the relay_history_* variables.
const (
	DefaultHistoryMax   = 8 << 20
	DefaultHistoryTotal = 512 << 20
	DefaultHistoryDays  = 7
)

// Session record states.
const (
	recOpen     = "open"
	recAttached = "attached"
	recDetached = "detached"
	recLost     = "lost"
	recEnded    = "ended" // the game ended but its last text is not in the data layer yet (upload on)
)

// SessionRecord is the small durable record of a session. It holds no game bytes.
type SessionRecord struct {
	Format  int       `json:"format"`
	ID      string    `json:"id"`
	Owner   string    `json:"owner"` // the signed-in player
	Host    string    `json:"host"`
	Port    int       `json:"port"`
	TLS     bool      `json:"tls,omitempty"`
	World   string    `json:"world,omitempty"` // the client's &as= tag
	Since   time.Time `json:"since"`
	Last    int64     `json:"last"` // offset just past the last byte of text
	State   string    `json:"state"`
	Updated time.Time `json:"updated"`
	// Upload progress (historyup.go); all optional, the handoff format stays 1. Up is the offset
	// below which everything has gone to the data layer (or was gone from the disk); UpEnd, when
	// not 0, is the end of the one chunk that was being sent when the record was written, which is
	// sent again with exactly that range, so a retry never changes what a stored chunk covers.
	Up       int64 `json:"up,omitempty"`
	UpEnd    int64 `json:"up_end,omitempty"`
	UpDone   bool  `json:"up_done,omitempty"`   // the data layer has been told the session is closed
	LostSent bool  `json:"lost_sent,omitempty"` // the 'lost' event has been recorded
}

// LostSession is a session the relay held when it last stopped and did not carry over: a crash.
type LostSession struct {
	ID    string
	Owner string
	Host  string
	Port  int
	TLS   bool
	World string
	Since time.Time
	// Last is the offset just past the last text byte the record knew of.
	Last int64
	// LostAt is when the relay noticed; the record is kept relay_history_max_days from then.
	LostAt time.Time
}

type spillSettings struct {
	dir        string
	maxBytes   int64
	totalBytes int64
	days       int
	seg        int64 // a segment is closed once it holds this much
	queueBytes int64 // pending bytes beyond which the oldest batch is dropped
	sealer     spillSealer
}

type spillManager struct {
	evMu   sync.Mutex // one 'lost' event at a time, so none goes twice
	b      *Bridge
	set    spillSettings
	ks     *keyStore
	lock   *os.File // the exclusive lock on the directory
	lockMu sync.Mutex

	ownMu  sync.Mutex
	owners map[string]string // session id -> the signed-in player, for the sealer

	mu    sync.Mutex
	all   map[string]*sessionSpill
	lost  map[string]LostSession
	lostB map[string]int64 // bytes in a lost session's directory
	ended map[string]bool  // sessions found on disk that ended before their upload finished
	capMu sync.Mutex
	wg    sync.WaitGroup
}

func validSID(sid string) bool {
	if sid == "" || len(sid) > 64 {
		return false
	}
	for _, c := range sid {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// newSpillManager is nil unless relay_history_spill is on and the directory can be made.
func (b *Bridge) newSpillManager() *spillManager {
	c := b.cfg
	if !c.HistorySpill {
		return nil
	}
	if c.HistoryDir == "" {
		b.log.Warn("relay: relay_history_spill is on but there is no history directory; history stays in memory")
		return nil
	}
	if err := os.MkdirAll(c.HistoryDir, 0o700); err != nil {
		b.log.Warn("relay: history directory not made; history stays in memory", "dir", c.HistoryDir, "err", err)
		return nil
	}
	_ = os.Chmod(c.HistoryDir, 0o700)
	lock, err := lockHistoryDir(c.HistoryDir)
	if err != nil {
		if errors.Is(err, errHistoryLocked) {
			b.log.Error("relay: another relay process is using the history directory; the history spill is NOT enabled in this one (two processes must not share a directory)", "dir", c.HistoryDir)
		} else {
			b.log.Warn("relay: the history directory could not be locked; history stays in memory", "dir", c.HistoryDir, "err", err)
		}
		return nil
	}
	var master []byte
	if c.HistoryMasterKey != "" {
		if master, err = loadMasterKey(c.HistoryMasterKey); err != nil {
			b.log.Error("relay: the history master key could not be read; history stays in memory", "err", err)
			_ = lock.Close()
			return nil
		}
	}
	ks, err := openKeyStore(c.HistoryDir, master)
	if err != nil {
		b.log.Error("relay: the history keys could not be opened; history stays in memory", "err", err)
		if lock != nil {
			_ = lock.Close()
		}
		return nil
	}
	perSession := c.HistoryMax
	if perSession <= 0 {
		perSession = DefaultHistoryMax
	}
	total := c.HistoryTotal
	if total <= 0 {
		total = DefaultHistoryTotal
	}
	days := c.HistoryDays
	if days <= 0 {
		days = DefaultHistoryDays
	}
	seg := int64(defaultSpillSeg)
	if q := perSession / 4; q < seg {
		seg = max(q, 1)
	}
	m := &spillManager{b: b, ks: ks, lock: lock, owners: map[string]string{}, all: map[string]*sessionSpill{}, lost: map[string]LostSession{}, lostB: map[string]int64{}, ended: map[string]bool{},
		set: spillSettings{dir: c.HistoryDir, maxBytes: perSession, totalBytes: total, days: days, seg: seg, queueBytes: defaultSpillQueue}}
	m.set.sealer = gcmSealer{ks: ks, owner: m.ownerOf}
	return m
}

func (m *spillManager) ownerOf(sid string) string {
	m.ownMu.Lock()
	defer m.ownMu.Unlock()
	return m.owners[sid]
}

func (m *spillManager) setOwner(sid, owner string) {
	m.ownMu.Lock()
	m.owners[sid] = owner
	m.ownMu.Unlock()
}

func (m *spillManager) dropOwner(sid string) {
	m.ownMu.Lock()
	delete(m.owners, sid)
	m.ownMu.Unlock()
}

// release lets go of the directory's lock (the program is ending, or handing its games over).
func (m *spillManager) release() {
	m.lockMu.Lock()
	defer m.lockMu.Unlock()
	if m.lock != nil {
		_ = m.lock.Close()
		m.lock = nil
	}
}

// relock takes the lock again after a handoff that did not happen.
func (m *spillManager) relock() {
	m.lockMu.Lock()
	defer m.lockMu.Unlock()
	if m.lock != nil {
		return
	}
	f, err := lockHistoryDir(m.set.dir)
	if err != nil {
		m.b.log.Error("relay: the history directory's lock could not be taken again", "err", err)
		return
	}
	m.lock = f
}

type spillBatch struct {
	off  int64
	data []byte
}

type spillSeg struct {
	start int64
	plain int64 // text bytes held
	size  int64 // file size
	at    time.Time
}

func (g spillSeg) end() int64 { return g.start + g.plain }

// sessionSpill is one session's spill.
type sessionSpill struct {
	m   *spillManager
	sid string
	dir string

	// mu guards the queue. The game path takes it, briefly, and nothing else.
	mu          sync.Mutex
	queue       []spillBatch
	queued      int64
	next        int64 // offset just past the last byte accepted
	dropped     int64 // bytes dropped for want of disk speed
	dropWarned  bool
	rec         *SessionRecord // latest record waiting to be written
	closed      bool
	lastState   string // the state and offset the record last said (for a record written to save upload progress)
	lastLast    int64
	up          upProgress // the upload's progress, saved in the record
	wake        chan struct{}
	stop, done  chan struct{}
	writeHook   func() // tests: called before each batch is written
	offline     bool   // opened by openOffline: no writer goroutine
	recordState SessionRecord

	// ioMu guards the files. The writer holds it while writing, a reader while reading.
	ioMu     sync.Mutex
	segs     []spillSeg
	cur      *os.File
	curStart int64
	curEnd   int64
	bytes    atomic.Int64 // file bytes on disk
	oldest   atomic.Int64 // creation time of the oldest segment, unix nanos; 0 if none
}

// upProgress is what the record keeps of the upload (historyup.go). Guarded by sessionSpill.mu.
type upProgress struct {
	up, upEnd int64
	done      bool
	lostSent  bool
}

// open starts s's spill: it reads any segments already in the session's directory (a carried
// session continues the same files) and starts the writer.
func (m *spillManager) open(s *bridgeSession) *sessionSpill {
	if !validSID(s.sid) {
		return nil
	}
	m.setOwner(s.sid, s.user)
	sp := &sessionSpill{m: m, sid: s.sid, dir: filepath.Join(m.set.dir, s.sid), wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	if err := os.MkdirAll(sp.dir, 0o700); err != nil {
		m.b.log.Warn("relay: history spill not started for a session", "err", err)
		return nil
	}
	sp.load()
	if old, err := readRecordFile(sp.dir); err == nil && old.Owner == s.user { // a carried session goes on where its upload was
		sp.up = upProgress{up: old.Up, upEnd: old.UpEnd, done: old.UpDone, lostSent: old.LostSent}
	}
	sp.recordState = SessionRecord{Format: spillRecordFormat, ID: s.sid, Owner: s.user, Host: s.target.host, Port: s.target.port, TLS: s.target.tls, World: s.tag, Since: s.created.UTC()}
	m.mu.Lock()
	m.all[s.sid] = sp
	delete(m.lost, s.sid)
	delete(m.lostB, s.sid)
	m.mu.Unlock()
	go sp.run()
	sp.setRecord(recOpen, sp.diskEnd())
	return sp
}

// openOffline reads a session that is not running (a lost one, or one that ended before its upload
// finished) from its directory, for the upload. It has no writer: records are written directly.
func (m *spillManager) openOffline(sid string) *sessionSpill {
	if !validSID(sid) {
		return nil
	}
	dir := filepath.Join(m.set.dir, sid)
	rec, err := readRecordFile(dir)
	if err != nil || rec.ID != sid || rec.Owner == "" {
		return nil
	}
	m.setOwner(sid, rec.Owner)
	sp := &sessionSpill{m: m, sid: sid, dir: dir, wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}), offline: true}
	close(sp.done) // no writer to wait for
	sp.load()
	sp.recordState = *rec
	sp.recordState.State, sp.recordState.Last, sp.recordState.Updated = "", 0, time.Time{}
	sp.lastState, sp.lastLast = rec.State, rec.Last
	sp.up = upProgress{up: rec.Up, upEnd: rec.UpEnd, done: rec.UpDone, lostSent: rec.LostSent}
	sp.next = max(rec.Last, sp.diskEnd())
	return sp
}

// load reads the segments in the directory, quarantining any that do not check.
func (sp *sessionSpill) load() {
	sp.ioMu.Lock()
	defer sp.ioMu.Unlock()
	ents, _ := os.ReadDir(sp.dir)
	var segs []spillSeg
	for _, e := range ents {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".seg") {
			continue
		}
		start, err := strconv.ParseInt(strings.TrimSuffix(name, ".seg"), 10, 64)
		if err != nil || start < 0 {
			sp.quarantine(filepath.Join(sp.dir, name), "its name is not an offset")
			continue
		}
		path := filepath.Join(sp.dir, name)
		plain, err := sp.readSegment(path, start)
		if err != nil {
			sp.quarantine(path, err.Error())
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		segs = append(segs, spillSeg{start: start, plain: int64(len(plain)), size: info.Size(), at: info.ModTime()})
	}
	slices.SortFunc(segs, func(a, b spillSeg) int { return int(a.start - b.start) })
	sp.segs = segs
	sp.recount()
}

func (sp *sessionSpill) recount() {
	var n int64
	for _, g := range sp.segs {
		n += g.size
	}
	sp.bytes.Store(n)
	if len(sp.segs) > 0 {
		sp.oldest.Store(sp.segs[0].at.UnixNano())
	} else {
		sp.oldest.Store(0)
	}
}

func (sp *sessionSpill) diskEnd() int64 {
	sp.ioMu.Lock()
	defer sp.ioMu.Unlock()
	if len(sp.segs) == 0 {
		return 0
	}
	return sp.segs[len(sp.segs)-1].end()
}

// resume is for a carried session: the spill goes on from total, the memory tail being
// mem[0] at offset base. Text the disk lacks and memory has is written first.
func (sp *sessionSpill) resume(total, base int64, mem []byte) {
	end := sp.diskEnd()
	sp.mu.Lock()
	sp.next = total
	sp.mu.Unlock()
	if end < total && len(mem) > 0 {
		from := max(end, base)
		if from-base < int64(len(mem)) {
			sp.enqueue(from, mem[from-base:])
		}
	}
}

// add queues text the game sent: p is at offset off of the game's whole text. It is called under
// the session's lock, on the game's read path, and never touches the disk.
func (sp *sessionSpill) add(off int64, p []byte) {
	if len(p) == 0 {
		return
	}
	sp.mu.Lock()
	if sp.closed {
		sp.mu.Unlock()
		return
	}
	sp.next = off + int64(len(p))
	sp.enqueueLocked(off, p)
	sp.mu.Unlock()
	sp.poke()
}

func (sp *sessionSpill) enqueue(off int64, p []byte) {
	sp.mu.Lock()
	if !sp.closed {
		sp.enqueueLocked(off, p)
	}
	sp.mu.Unlock()
	sp.poke()
}

func (sp *sessionSpill) enqueueLocked(off int64, p []byte) {
	if n := len(sp.queue); n > 0 {
		last := &sp.queue[n-1]
		if last.off+int64(len(last.data)) == off && len(last.data) < spillBatchBytes {
			last.data = append(last.data, p...)
			sp.queued += int64(len(p))
			sp.trimQueueLocked()
			return
		}
	}
	sp.queue = append(sp.queue, spillBatch{off: off, data: slices.Clone(p)})
	sp.queued += int64(len(p))
	sp.trimQueueLocked()
}

// trimQueueLocked drops the oldest pending batches while the queue is over its bound.
func (sp *sessionSpill) trimQueueLocked() {
	for sp.queued > sp.m.set.queueBytes && len(sp.queue) > 1 {
		n := int64(len(sp.queue[0].data))
		sp.queue = sp.queue[1:]
		sp.queued -= n
		sp.dropped += n
		if !sp.dropWarned {
			sp.dropWarned = true
			sp.m.b.log.Warn("relay: history spill cannot keep up with the disk; dropping its oldest pending text", "session", sp.sid)
		}
	}
}

func (sp *sessionSpill) poke() {
	select {
	case sp.wake <- struct{}{}:
	default:
	}
}

// setRecord notes the session's state for the durable record; the writer saves it.
func (sp *sessionSpill) setRecord(state string, last int64) {
	sp.mu.Lock()
	if sp.closed {
		sp.mu.Unlock()
		return
	}
	sp.lastState, sp.lastLast = state, last
	r := sp.recordState
	r.State, r.Last, r.Updated = state, last, sp.m.b.now().UTC()
	sp.rec = &r
	sp.mu.Unlock()
	sp.poke()
}

// overlayUp puts the upload's current progress into a record about to be written. Records are
// completed when they are written, never when they are queued, so a late write cannot undo a newer
// one.
func (sp *sessionSpill) overlayUp(r *SessionRecord) {
	sp.mu.Lock()
	r.Up, r.UpEnd, r.UpDone, r.LostSent = sp.up.up, sp.up.upEnd, sp.up.done, sp.up.lostSent
	sp.mu.Unlock()
}

// saveNow writes the record now, with the upload's progress, and waits for it (the upload's chunk
// range is written before the chunk is sent). It reports whether the record is on disk.
func (sp *sessionSpill) saveNow() bool {
	sp.ioMu.Lock()
	defer sp.ioMu.Unlock()
	sp.mu.Lock()
	r := sp.recordState
	r.State, r.Last = sp.lastState, sp.lastLast
	if r.State == "" {
		r.State = recOpen
	}
	sp.mu.Unlock()
	r.Updated = sp.m.b.now().UTC()
	sp.overlayUp(&r)
	if err := writeRecordFile(sp.dir, &r); err != nil {
		sp.m.b.log.Warn("relay: session record not written", "session", sp.sid, "err", err)
		return false
	}
	return true
}

// nextOffset is the offset just past the last text byte the spill has accepted.
func (sp *sessionSpill) nextOffset() int64 {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	return sp.next
}

func (sp *sessionSpill) run() {
	defer close(sp.done)
	for {
		select {
		case <-sp.wake:
			sp.drain()
		case <-sp.stop:
			return
		}
	}
}

// drain writes what is queued.
func (sp *sessionSpill) drain() {
	sp.ioMu.Lock()
	sp.mu.Lock()
	batches, rec := sp.queue, sp.rec
	sp.queue, sp.queued, sp.rec = nil, 0, nil
	dropped := sp.dropped > 0
	sp.dropWarned = sp.dropWarned && dropped
	sp.mu.Unlock()
	for _, bt := range batches {
		sp.writeBatch(bt)
	}
	if rec != nil {
		sp.overlayUp(rec)
		sp.writeRecord(rec)
	}
	sp.ioMu.Unlock()
	if len(batches) > 0 {
		sp.m.enforceTotal()
	}
}

// flush writes everything queued, waiting for the disk, for at most d.
func (sp *sessionSpill) flush(d time.Duration) bool {
	ok := make(chan struct{})
	go func() { sp.drain(); close(ok) }()
	select {
	case <-ok:
		return true
	case <-time.After(d):
		return false
	}
}

func (sp *sessionSpill) writeBatch(bt spillBatch) {
	if sp.writeHook != nil {
		sp.writeHook()
	}
	for try := 0; try < 2; try++ {
		err := sp.appendBatch(bt)
		if err == nil {
			break
		}
		sp.m.b.log.Warn("relay: history spill write failed", "session", sp.sid, "err", err)
		sp.closeCur()
		if try == 0 && len(sp.segs) > 0 {
			sp.removeOldestLocked() // the disk may be full: the oldest data goes, the game never waits
		}
	}
	for sp.bytes.Load() > sp.m.set.maxBytes && len(sp.segs) > 1 {
		sp.removeOldestLocked()
	}
}

func (sp *sessionSpill) closeCur() {
	if sp.cur != nil {
		_ = sp.cur.Close()
		sp.cur = nil
	}
}

func (sp *sessionSpill) appendBatch(bt spillBatch) error {
	set := sp.m.set
	if sp.cur == nil || bt.off != sp.curEnd || sp.curEnd-sp.curStart >= set.seg {
		sp.closeCur()
		path := filepath.Join(sp.dir, fmt.Sprintf("%016d.seg", bt.off))
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			return err
		}
		hdr := make([]byte, spillHeaderLen)
		copy(hdr, spillMagic)
		binary.BigEndian.PutUint64(hdr[8:], uint64(bt.off))
		if _, err := f.Write(hdr); err != nil {
			_ = f.Close()
			return err
		}
		sp.cur, sp.curStart, sp.curEnd = f, bt.off, bt.off
		// a segment of the same name is replaced
		sp.segs = slices.DeleteFunc(sp.segs, func(g spillSeg) bool { return g.start == bt.off })
		sp.segs = append(sp.segs, spillSeg{start: bt.off, size: spillHeaderLen, at: time.Now()})
		slices.SortFunc(sp.segs, func(a, b spillSeg) int { return int(a.start - b.start) })
	}
	stored, err := set.sealer.Seal(sp.sid, bt.off, bt.data)
	if err != nil {
		return err
	}
	rec := make([]byte, spillRecordHeader+len(stored))
	binary.BigEndian.PutUint32(rec[0:], uint32(len(bt.data)))
	binary.BigEndian.PutUint32(rec[4:], uint32(len(stored)))
	binary.BigEndian.PutUint32(rec[8:], crc32.ChecksumIEEE(stored))
	copy(rec[spillRecordHeader:], stored)
	if _, err := sp.cur.Write(rec); err != nil {
		return err
	}
	sp.curEnd += int64(len(bt.data))
	for i := range sp.segs {
		if sp.segs[i].start == sp.curStart {
			sp.segs[i].plain += int64(len(bt.data))
			sp.segs[i].size += int64(len(rec))
		}
	}
	sp.recount()
	return nil
}

// removeOldestLocked deletes the oldest segment. The caller holds ioMu.
func (sp *sessionSpill) removeOldestLocked() bool {
	if len(sp.segs) == 0 {
		return false
	}
	g := sp.segs[0]
	if sp.cur != nil && g.start == sp.curStart {
		sp.closeCur()
	}
	_ = os.Remove(filepath.Join(sp.dir, fmt.Sprintf("%016d.seg", g.start)))
	sp.segs = sp.segs[1:]
	sp.recount()
	return true
}

// dropOldest is removeOldestLocked for the total cap.
func (sp *sessionSpill) dropOldest() bool {
	sp.ioMu.Lock()
	defer sp.ioMu.Unlock()
	return sp.removeOldestLocked()
}

func (sp *sessionSpill) writeRecord(r *SessionRecord) {
	if err := writeRecordFile(sp.dir, r); err != nil {
		sp.m.b.log.Warn("relay: session record not written", "session", sp.sid, "err", err)
	}
}

func writeRecordFile(dir string, r *SessionRecord) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, spillRecordFile+"."+strconv.FormatUint(rand.Uint64(), 36)+".tmp")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, spillRecordFile))
}

func readRecordFile(dir string) (*SessionRecord, error) {
	raw, err := os.ReadFile(filepath.Join(dir, spillRecordFile))
	if err != nil {
		return nil, err
	}
	var r SessionRecord
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	if r.Format != spillRecordFormat || r.ID == "" {
		return nil, errors.New("not a session record this program reads")
	}
	return &r, nil
}

// readSegment returns the text of a segment, or why it does not check.
func (sp *sessionSpill) readSegment(path string, start int64) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < spillHeaderLen || string(raw[:8]) != spillMagic {
		return nil, errors.New("not a history segment")
	}
	if int64(binary.BigEndian.Uint64(raw[8:16])) != start {
		return nil, errors.New("its header names another offset")
	}
	var out []byte
	pos := spillHeaderLen
	for pos < len(raw) {
		if len(raw)-pos < spillRecordHeader {
			return nil, errors.New("truncated")
		}
		plainLen := int(binary.BigEndian.Uint32(raw[pos:]))
		storedLen := int(binary.BigEndian.Uint32(raw[pos+4:]))
		sum := binary.BigEndian.Uint32(raw[pos+8:])
		pos += spillRecordHeader
		if storedLen < 0 || len(raw)-pos < storedLen {
			return nil, errors.New("truncated")
		}
		stored := raw[pos : pos+storedLen]
		pos += storedLen
		if crc32.ChecksumIEEE(stored) != sum {
			return nil, errors.New("checksum mismatch")
		}
		plain, err := sp.m.set.sealer.Open(sp.sid, start+int64(len(out)), stored)
		if err != nil || len(plain) != plainLen {
			return nil, errors.New("record does not open")
		}
		out = append(out, plain...)
	}
	return out, nil
}

func (sp *sessionSpill) quarantine(path, why string) {
	sp.m.b.log.Warn("relay: a history segment is damaged and was set aside", "session", sp.sid, "file", filepath.Base(path), "why", why)
	if err := os.Rename(path, path+".bad"); err != nil {
		_ = os.Remove(path)
	}
}

type spillPiece struct {
	off  int64
	data []byte
}

// read returns the text from offset from up to (not past) to, as far as it exists: the disk, then
// what is queued. If part of the range is gone (deleted, quarantined, dropped) it returns only the
// contiguous end of what exists, with the offset it starts at: no bytes are ever made up or repeated.
func (sp *sessionSpill) read(from, to int64) (data []byte, start int64) {
	if to <= from {
		return nil, from
	}
	sp.ioMu.Lock()
	defer sp.ioMu.Unlock()
	var pieces []spillPiece
	var bad []spillSeg
	for _, g := range slices.Clone(sp.segs) {
		if g.end() <= from || g.start >= to {
			continue
		}
		plain, err := sp.readSegment(filepath.Join(sp.dir, fmt.Sprintf("%016d.seg", g.start)), g.start)
		if err != nil {
			sp.quarantine(filepath.Join(sp.dir, fmt.Sprintf("%016d.seg", g.start)), err.Error())
			bad = append(bad, g)
			continue
		}
		pieces = append(pieces, spillPiece{g.start, plain})
	}
	if len(bad) > 0 {
		sp.segs = slices.DeleteFunc(sp.segs, func(g spillSeg) bool {
			for _, b := range bad {
				if b.start == g.start {
					if sp.cur != nil && g.start == sp.curStart {
						sp.closeCur()
					}
					return true
				}
			}
			return false
		})
		sp.recount()
	}
	sp.mu.Lock()
	for _, bt := range sp.queue {
		if bt.off+int64(len(bt.data)) > from && bt.off < to {
			pieces = append(pieces, spillPiece{bt.off, slices.Clone(bt.data)})
		}
	}
	sp.mu.Unlock()
	slices.SortStableFunc(pieces, func(a, b spillPiece) int { return int(a.off - b.off) })
	var out []byte
	cursor, begin := int64(-1), int64(-1)
	for _, pc := range pieces {
		pcEnd := pc.off + int64(len(pc.data))
		if cursor >= 0 && pcEnd <= cursor {
			continue // already have it
		}
		if cursor < 0 || pc.off > cursor {
			// the first piece, or a hole: what came before is not contiguous with what follows
			out, begin = nil, max(pc.off, from)
			cursor = begin
		}
		skip := cursor - pc.off
		if skip < 0 {
			skip = 0
		}
		out = append(out, pc.data[skip:]...)
		cursor = pcEnd
	}
	if begin < 0 {
		return nil, from
	}
	if int64(len(out)) > to-begin {
		out = out[:to-begin]
	}
	return out, begin
}

// destroy ends the session's spill for good and deletes its files.
func (sp *sessionSpill) destroy() {
	sp.mu.Lock()
	if sp.closed {
		sp.mu.Unlock()
		return
	}
	sp.closed = true
	sp.queue, sp.rec = nil, nil
	sp.mu.Unlock()
	close(sp.stop)
	<-sp.done
	sp.ioMu.Lock()
	sp.closeCur()
	sp.segs = nil
	sp.recount()
	sp.ioMu.Unlock()
	if err := os.RemoveAll(sp.dir); err != nil {
		sp.m.b.log.Warn("relay: a session's history was not deleted", "session", sp.sid, "err", err)
	}
	sp.m.mu.Lock()
	if sp.m.all[sp.sid] == sp {
		delete(sp.m.all, sp.sid)
	}
	delete(sp.m.ended, sp.sid)
	sp.m.mu.Unlock()
	sp.m.dropOwner(sp.sid)
	if u := sp.m.b.uploads; u != nil {
		u.forget(sp.sid)
	}
}

// end deletes a session's spill, in the background (the disk may be slow).
func (m *spillManager) end(sp *sessionSpill) {
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		sp.destroy()
	}()
}

// wait gives pending deletions a moment to finish.
func (m *spillManager) wait(d time.Duration) {
	done := make(chan struct{})
	go func() { m.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
	}
}

type capCandidate struct {
	at   int64
	live *sessionSpill
	lost string
}

// enforceTotal deletes the oldest data across sessions while the spill is over its total cap.
func (m *spillManager) enforceTotal() {
	m.capMu.Lock()
	defer m.capMu.Unlock()
	for {
		m.mu.Lock()
		var total int64
		var best *capCandidate
		for _, sp := range m.all {
			total += sp.bytes.Load()
			if at := sp.oldest.Load(); at != 0 && (best == nil || at < best.at) {
				best = &capCandidate{at: at, live: sp}
			}
		}
		for sid, n := range m.lostB {
			total += n
			if at := m.lost[sid].LostAt.UnixNano(); best == nil || at < best.at {
				best = &capCandidate{at: at, lost: sid}
			}
		}
		m.mu.Unlock()
		if total <= m.set.totalBytes || best == nil {
			return
		}
		if best.live != nil {
			if !best.live.dropOldest() {
				return
			}
			continue
		}
		m.removeLost(best.lost)
	}
}

func (m *spillManager) removeLost(sid string) {
	_ = os.RemoveAll(filepath.Join(m.set.dir, sid))
	m.mu.Lock()
	delete(m.lost, sid)
	delete(m.lostB, sid)
	delete(m.ended, sid)
	m.mu.Unlock()
	m.dropOwner(sid)
	if u := m.b.uploads; u != nil {
		u.forget(sid)
	}
}

func dirBytes(dir string) int64 {
	var n int64
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if info, err := e.Info(); err == nil && !e.IsDir() {
			n += info.Size()
		}
	}
	return n
}

// sweep finds what the directory holds that no live session owns: a session that was not carried
// over a restart becomes a lost record; lost records and orphans older than relay_history_max_days
// are deleted. It runs at start and hourly.
func (m *spillManager) sweep() {
	now := m.b.now()
	keep := time.Duration(m.set.days) * 24 * time.Hour
	ents, err := os.ReadDir(m.set.dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		sid := e.Name()
		if !e.IsDir() || !validSID(sid) {
			continue
		}
		m.mu.Lock()
		_, live := m.all[sid]
		m.mu.Unlock()
		if live {
			continue
		}
		dir := filepath.Join(m.set.dir, sid)
		rec, err := readRecordFile(dir)
		if err != nil || rec.ID != sid {
			// no usable record: an orphan, kept only for as long as its files are young
			info, ierr := e.Info()
			if ierr != nil || now.Sub(info.ModTime()) > keep {
				_ = os.RemoveAll(dir)
			}
			continue
		}
		if rec.State == recEnded {
			// the game ended but its last text had not all gone to the data layer: the upload finishes it
			if m.b.uploads == nil || now.Sub(rec.Updated) > keep {
				m.removeLost(sid)
				continue
			}
			m.mu.Lock()
			m.ended[sid] = true
			m.mu.Unlock()
			continue
		}
		if rec.State != recLost {
			rec.State, rec.Updated = recLost, now.UTC()
			if err := writeRecordFile(dir, rec); err != nil {
				m.b.log.Warn("relay: a lost session's record was not written", "session", sid, "err", err)
			}
		}
		// with the upload on, the 'lost' event follows the last chunk: it closes the data layer's copy
		if !rec.LostSent && (m.b.uploads == nil || rec.Owner == "") {
			m.announceLost(dir, rec)
		}
		if now.Sub(rec.Updated) > keep {
			m.removeLost(sid)
			continue
		}
		m.mu.Lock()
		_, known := m.lost[sid]
		ls := LostSession{ID: sid, Owner: rec.Owner, Host: rec.Host, Port: rec.Port, TLS: rec.TLS, World: rec.World, Since: rec.Since, Last: rec.Last, LostAt: rec.Updated}
		m.lost[sid] = ls
		m.lostB[sid] = dirBytes(dir)
		m.mu.Unlock()
		if !known {
			m.b.tellLost(LostNotice{Session: ls, Kept: rec.Last})
		}
	}
	// a lost session whose directory has gone is not listed
	m.mu.Lock()
	for sid := range m.lost {
		if _, err := os.Stat(filepath.Join(m.set.dir, sid)); err != nil {
			delete(m.lost, sid)
			delete(m.lostB, sid)
		}
	}
	for sid := range m.ended {
		if _, err := os.Stat(filepath.Join(m.set.dir, sid)); err != nil {
			delete(m.ended, sid)
		}
	}
	m.mu.Unlock()
	m.enforceTotal()
}

// announceLost records the 'lost' event of a session found lost at start, once: the record then says
// so (lost_sent), so no later start or sweep says it again. If no event sink is set yet (the client
// sets it after the bridge has started) or the sink fails, nothing is marked and the event is tried
// again by announcePending when a sink is set and at each sweep.
func (m *spillManager) announceLost(dir string, rec *SessionRecord) {
	m.evMu.Lock()
	defer m.evMu.Unlock()
	if cur, err := readRecordFile(dir); err == nil && cur.LostSent {
		return
	}
	if !m.b.recordOK(m.lostEvent(rec)) {
		return
	}
	rec.LostSent = true
	if err := writeRecordFile(dir, rec); err != nil {
		m.b.log.Warn("relay: a lost session's record was not written", "session", rec.ID, "err", err)
	}
}

// announcePending sends the 'lost' events that could not be sent yet (see announceLost).
func (m *spillManager) announcePending() {
	m.mu.Lock()
	var sids []string
	for sid := range m.lost {
		sids = append(sids, sid)
	}
	m.mu.Unlock()
	for _, sid := range sids {
		dir := filepath.Join(m.set.dir, sid)
		rec, err := readRecordFile(dir)
		if err != nil || rec.State != recLost || rec.LostSent || (m.b.uploads != nil && rec.Owner != "") {
			continue
		}
		m.announceLost(dir, rec)
	}
}

// lostEvent is the event for a session the relay lost.
func (m *spillManager) lostEvent(rec *SessionRecord) Event {
	return Event{Kind: "lost", Session: rec.ID, User: rec.Owner, Host: rec.Host, Port: rec.Port, TLS: rec.TLS, Offset: rec.Last,
		Seconds: int64(rec.Updated.Sub(rec.Since).Seconds()), Detail: fmt.Sprintf("the relay stopped without carrying this game; text to offset %d", rec.Last)}
}

// LostSessions are the sessions this relay lost without carrying them over (a crash), oldest first.
// Nothing here holds game text. It is empty unless relay_history_spill is on.
func (b *Bridge) LostSessions() []LostSession {
	m := b.spills
	if m == nil {
		return nil
	}
	m.mu.Lock()
	out := make([]LostSession, 0, len(m.lost))
	for _, l := range m.lost {
		out = append(out, l)
	}
	m.mu.Unlock()
	slices.SortFunc(out, func(a, b LostSession) int { return a.LostAt.Compare(b.LostAt) })
	return out
}

// startSpill runs the sweep once now and then hourly, until stop.
func (b *Bridge) startSpill(stop <-chan struct{}) {
	m := b.spills
	if m == nil {
		return
	}
	m.sweep()
	go func() {
		t := time.NewTicker(spillSweepInterval)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				m.sweep()
			}
		}
	}()
}

// noteSpillLocked tells the durable record how the session stands. The caller holds s.mu.
func (s *bridgeSession) noteSpillLocked() {
	if s.spill == nil || s.closed {
		return
	}
	state := recDetached
	if s.attachedLocked() {
		state = recAttached
	}
	s.spill.setRecord(state, s.hist.total())
}

// flushSpill writes what is queued before a restart takes the game over.
func (s *bridgeSession) flushSpill() {
	if s.spill != nil {
		if !s.spill.flush(5 * time.Second) {
			s.b.log.Warn("relay: history spill did not finish writing before the restart", "session", s.sid)
		}
	}
}

// endSpill deletes the spill of a session that ended for good. With the data layer upload on, the
// last text first goes there (historyup.go), and the spill is deleted when that is done.
func (s *bridgeSession) endSpill() {
	if s.spill == nil {
		return
	}
	if u := s.b.uploads; u != nil && u.finish(s.spill) {
		return
	}
	s.b.spills.end(s.spill)
}

// parseBytes reads a size such as 8388608, 8M or 512MiB.
func parseBytes(v string) (int64, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	mult := int64(1)
	for _, u := range []struct {
		suf string
		m   int64
	}{{"gib", 1 << 30}, {"mib", 1 << 20}, {"kib", 1 << 10}, {"g", 1 << 30}, {"m", 1 << 20}, {"k", 1 << 10}, {"b", 1}} {
		if strings.HasSuffix(v, u.suf) {
			v, mult = strings.TrimSpace(strings.TrimSuffix(v, u.suf)), u.m
			break
		}
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return 0, errors.New("not a size")
	}
	return n * mult, nil
}

// lostTail is what a returning head gets for a session the relay lost: the text the spill kept from
// the head's offset on. from is the head's offset, -1 if it did not say (then everything kept). It
// returns false when the session is not a lost one of this player's game.
func (m *spillManager) lostTail(sub, sid string, t target, from int64) (data []byte, start, end int64, ls LostSession, ok bool) {
	m.mu.Lock()
	ls, ok = m.lost[sid]
	m.mu.Unlock()
	if !ok || ls.Owner != sub || ls.Host != t.host || ls.Port != t.port || ls.TLS != t.tls {
		return nil, 0, 0, ls, false
	}
	sp := m.openOffline(sid)
	if sp == nil {
		return nil, 0, 0, ls, false
	}
	end = sp.diskEnd()
	if from < 0 {
		from = 0
	}
	if from < end {
		data, start = sp.read(from, end)
	} else {
		start = end
	}
	return data, start, end, ls, true
}
