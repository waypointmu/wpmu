// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// spillBridge is a bridge with the spill on, in a temp directory, with small limits.
func spillBridge(t *testing.T, mod func(*Config)) *Bridge {
	t.Helper()
	cfg := DefaultConfig()
	cfg.HistorySpill, cfg.HistoryDir = true, filepath.Join(t.TempDir(), "relay-history")
	if mod != nil {
		mod(&cfg)
	}
	b := NewBridge(cfg, nil)
	if b.spills == nil {
		t.Fatal("the spill did not start")
	}
	return b
}

// spillSession is a signed-in session with a history that spills, without a game behind it.
func spillSession(t *testing.T, b *Bridge) *bridgeSession {
	t.Helper()
	s := &bridgeSession{b: b, sid: newSessionID(), user: "alice", tag: "hero", created: time.Now(), target: target{host: "game.example", port: 4000}}
	s.hist = &history{}
	s.spill = b.spills.open(s)
	if s.spill == nil {
		t.Fatal("no spill for the session")
	}
	s.hist.sink = s.spill.add
	return s
}

func (s *bridgeSession) say(p string) {
	s.mu.Lock()
	s.hist.feed([]byte(p))
	s.mu.Unlock()
}

// lines makes n numbered lines, so any byte's position can be told from its neighbours.
func lines(from, n int) string {
	var sb strings.Builder
	for i := from; i < from+n; i++ {
		fmt.Fprintf(&sb, "line %06d of the game's output\r\n", i)
	}
	return sb.String()
}

func segFiles(t *testing.T, dir string) []string {
	t.Helper()
	m, _ := filepath.Glob(filepath.Join(dir, "*.seg"))
	return m
}

func TestSpillIsOffByDefault(t *testing.T) {
	cfg, _ := ConfigFromVarsMap(map[string]string{})
	if cfg.HistorySpill {
		t.Fatal("the spill is on by default")
	}
	if cfg.HistoryMax != 8<<20 || cfg.HistoryTotal != 512<<20 || cfg.HistoryDays != 7 || !strings.HasSuffix(cfg.HistoryDir, filepath.Join(".wpmu", "relay-history")) {
		t.Fatalf("defaults: %+v", cfg)
	}
	dir := filepath.Join(t.TempDir(), "never")
	cfg.HistoryDir = dir
	if b := NewBridge(cfg, nil); b.spills != nil {
		t.Fatal("a bridge with the spill off has a spill")
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("the directory was made with the spill off")
	}
	on, warn := ConfigFromVarsMap(map[string]string{VarHistorySpill: "on", VarHistoryMax: "2M", VarHistoryTotal: "64MiB", VarHistoryDays: "3", VarHistoryDir: "/x/h"})
	if len(warn) > 0 || !on.HistorySpill || on.HistoryMax != 2<<20 || on.HistoryTotal != 64<<20 || on.HistoryDays != 3 || on.HistoryDir != "/x/h" {
		t.Fatalf("%+v %v", on, warn)
	}
}

func TestSpillSessionWithoutAGuestOrWithTheSpillOffHasNone(t *testing.T) {
	// a bridge with the spill off never gives a session one, and a guest has no history to spill
	rig := newRig(t, nil)
	rig.account("alice", "")
	if code, _ := rig.connect(site, rig.token("alice", nil), "laptop"); code != 0 {
		t.Fatal(code)
	}
	rig.b.mu.Lock()
	defer rig.b.mu.Unlock()
	for _, s := range rig.b.sessions {
		if s.spill != nil {
			t.Fatal("a session spills with the spill off")
		}
	}
}

func TestSpillReadsBackExactlyAcrossSegments(t *testing.T) {
	b := spillBridge(t, nil)
	b.spills.set.seg = 4 << 10
	s := spillSession(t, b)
	want := lines(0, 3000)
	for i := 0; i < len(want); i += 700 {
		s.say(want[i:min(i+700, len(want))])
		s.spill.flush(5 * time.Second)
	}
	if !s.spill.flush(5 * time.Second) {
		t.Fatal("flush")
	}
	if n := len(segFiles(t, s.spill.dir)); n < 10 {
		t.Fatalf("%d segments", n)
	}
	got, start := s.spill.read(0, int64(len(want)))
	if start != 0 || string(got) != want {
		t.Fatalf("start %d, %d bytes, want the %d bytes of the stream", start, len(got), len(want))
	}
	got, start = s.spill.read(1234, 50001)
	if start != 1234 || string(got) != want[1234:50001] {
		t.Fatalf("a middle range is wrong (start %d, %d bytes)", start, len(got))
	}
	st := mustJSON(t, filepath.Join(s.spill.dir, spillRecordFile))
	if strings.Contains(st, "line 0") || !strings.Contains(st, `"owner":"alice"`) || !strings.Contains(st, `"world":"hero"`) {
		t.Fatalf("the record: %s", st)
	}
}

func mustJSON(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestSpillBlockedDiskDropsTheOldestBatchNotTheGame(t *testing.T) {
	b := spillBridge(t, nil)
	b.spills.set.queueBytes = 64 << 10
	s := spillSession(t, b)
	release := make(chan struct{})
	var once sync.Once
	entered := make(chan struct{})
	s.spill.writeHook = func() { once.Do(func() { close(entered); <-release }) }
	want := lines(0, 6000) // ~ 200 KiB, over the queue bound
	// The writer takes whatever is queued when it wakes. If it wakes late it takes the whole queue and blocks with none left,
	// and the count of batches below reads 0: so the first text goes in alone, and the rest only once the writer is stuck on it.
	s.say(want[:512])
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the writer never took the first batch")
	}
	done := make(chan struct{})
	go func() {
		for i := 512; i < len(want); i += 512 {
			s.say(want[i:min(i+512, len(want))])
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the game's read path waited for the disk")
	}
	s.spill.mu.Lock()
	queued, dropped, batches := s.spill.queued, s.spill.dropped, len(s.spill.queue)
	s.spill.mu.Unlock()
	if dropped == 0 || queued > 64<<10+spillBatchBytes+512 {
		t.Fatalf("queued %d dropped %d", queued, dropped)
	}
	if batches < 2 {
		t.Fatalf("%d batches: text was not batched", batches)
	}
	close(release)
	if !s.spill.flush(5 * time.Second) {
		t.Fatal("flush")
	}
	got, start := s.spill.read(0, int64(len(want)))
	if start == 0 || !bytes.Equal(got, []byte(want[start:])) || start+int64(len(got)) != int64(len(want)) {
		t.Fatalf("after the drop: start %d, %d bytes: not an exact suffix of the stream", start, len(got))
	}
	if int64(len(want))-start < 32<<10 {
		t.Fatalf("only the last %d bytes kept", int64(len(want))-start)
	}
}

func TestSpillPerSessionCapDeletesTheOldestAndKeepsOffsets(t *testing.T) {
	b := spillBridge(t, func(c *Config) { c.HistoryMax = 40 << 10 })
	b.spills.set.seg = 8 << 10
	s := spillSession(t, b)
	want := lines(0, 6000)
	for i := 0; i < len(want); i += 1000 {
		s.say(want[i:min(i+1000, len(want))])
		s.spill.flush(5 * time.Second)
	}
	if got := s.spill.bytes.Load(); got > 40<<10 {
		t.Fatalf("%d bytes on disk over a cap of %d", got, 40<<10)
	}
	got, start := s.spill.read(0, int64(len(want)))
	if start == 0 {
		t.Fatal("nothing was deleted")
	}
	if string(got) != want[start:] {
		t.Fatalf("after deletion the offsets moved: start %d", start)
	}
	if len(want)-int(start) < 20<<10 {
		t.Fatalf("kept only %d", len(want)-int(start))
	}
	// asking from before the oldest retained byte gives what exists
	if g2, s2 := s.spill.read(10, int64(len(want))); s2 != start || string(g2) != want[start:] {
		t.Fatalf("from before the floor: %d", s2)
	}
}

func TestSpillTotalCapDeletesOldestAcrossSessions(t *testing.T) {
	b := spillBridge(t, func(c *Config) { c.HistoryMax = 1 << 20; c.HistoryTotal = 60 << 10 })
	b.spills.set.seg = 8 << 10
	a, c := spillSession(t, b), spillSession(t, b)
	text := lines(0, 1500)
	for i := 0; i < len(text); i += 1000 {
		a.say(text[i:min(i+1000, len(text))])
		a.spill.flush(5 * time.Second)
	}
	time.Sleep(20 * time.Millisecond)
	for i := 0; i < len(text); i += 1000 {
		c.say(text[i:min(i+1000, len(text))])
		c.spill.flush(5 * time.Second)
	}
	total := a.spill.bytes.Load() + c.spill.bytes.Load()
	if total > 60<<10 {
		t.Fatalf("%d bytes across sessions over a cap of %d", total, 60<<10)
	}
	_, sa := a.spill.read(0, int64(len(text)))
	_, sc := c.spill.read(0, int64(len(text)))
	if sa == 0 {
		t.Fatal("the older session lost nothing")
	}
	if sa < sc && sc != 0 {
		t.Fatalf("the newer session lost more (%d) than the older (%d)", sc, sa)
	}
}

func TestSpillQuarantinesACorruptOrTruncatedSegment(t *testing.T) {
	b := spillBridge(t, nil)
	b.spills.set.seg = 4 << 10
	s := spillSession(t, b)
	want := lines(0, 1000)
	for i := 0; i < len(want); i += 500 {
		s.say(want[i:min(i+500, len(want))])
		s.spill.flush(5 * time.Second) // one record per say: sealed records are slower to write, so batches would grow
	}
	s.spill.flush(5 * time.Second)
	files := segFiles(t, s.spill.dir)
	if len(files) < 6 {
		t.Fatalf("%d segments", len(files))
	}
	// flip a byte in one, cut another short
	raw, _ := os.ReadFile(files[2])
	raw[len(raw)/2] ^= 0xff
	os.WriteFile(files[2], raw, 0o600)
	raw, _ = os.ReadFile(files[4])
	os.WriteFile(files[4], raw[:len(raw)-3], 0o600)
	got, start := s.spill.read(0, int64(len(want)))
	bad, _ := filepath.Glob(filepath.Join(s.spill.dir, "*.bad"))
	if len(bad) != 2 {
		t.Fatalf("%d quarantined: %v", len(bad), bad)
	}
	if string(got) != want[start:] || start == 0 {
		t.Fatalf("what is served after a quarantine must be an exact tail (start %d)", start)
	}
	// the session goes on, and a later read does not trip on the same files again
	more := lines(5000, 10)
	s.say(more)
	s.spill.flush(5 * time.Second)
	got, start = s.spill.read(0, s.hist.total())
	if !strings.HasSuffix(string(got), more) || start == 0 {
		t.Fatalf("the session did not go on after a quarantine")
	}
}

func TestSpillStartupQuarantinesAndKeepsTheRest(t *testing.T) {
	b := spillBridge(t, nil)
	b.spills.set.seg = 4 << 10
	s := spillSession(t, b)
	want := lines(0, 600)
	for i := 0; i < len(want); i += 500 {
		s.say(want[i:min(i+500, len(want))])
		s.spill.flush(5 * time.Second) // one record per say: sealed records are slower to write, so batches would grow
	}
	s.spill.flush(5 * time.Second)
	files := segFiles(t, s.spill.dir)
	os.WriteFile(files[1], []byte("garbage"), 0o600)
	again := &sessionSpill{m: b.spills, sid: s.sid, dir: s.spill.dir}
	again.load()
	if len(again.segs) != len(files)-1 {
		t.Fatalf("%d segments after load, from %d", len(again.segs), len(files))
	}
	if _, err := os.Stat(files[1] + ".bad"); err != nil {
		t.Fatal("not quarantined")
	}
}

func TestSpillLifecycleDeletesWhenTheGameEnds(t *testing.T) {
	rig := newFanRigSpill(t)
	rig.hold(t)
	sp := rig.s.spill
	rig.g.say(t, "something\r\n")
	waitFor(t, func() bool { return rig.total() == 11 })
	sp.flush(5 * time.Second)
	if _, err := os.Stat(sp.dir); err != nil {
		t.Fatal(err)
	}
	rig.s.close("game closed")
	waitFor(t, func() bool { _, err := os.Stat(sp.dir); return err != nil })
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for range 500 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out")
}

func TestSpillOrphanSweepKeepsYoungAndDeletesOld(t *testing.T) {
	b := spillBridge(t, nil)
	dir := b.spills.set.dir
	mk := func(name string, age time.Duration) string {
		p := filepath.Join(dir, name)
		os.MkdirAll(p, 0o700)
		os.WriteFile(filepath.Join(p, "0000000000000000.seg"), []byte("x"), 0o600)
		when := time.Now().Add(-age)
		os.Chtimes(p, when, when)
		return p
	}
	old := mk("aaaa", 8*24*time.Hour)
	young := mk("bbbb", 2*24*time.Hour)
	b.spills.sweep()
	if _, err := os.Stat(old); err == nil {
		t.Fatal("an orphan older than relay_history_max_days is kept")
	}
	if _, err := os.Stat(young); err != nil {
		t.Fatal("a young orphan was deleted")
	}
}

type spillSink struct {
	mu sync.Mutex
	ev []Event
}

func (m *spillSink) Record(e Event) error {
	m.mu.Lock()
	m.ev = append(m.ev, e)
	m.mu.Unlock()
	return nil
}
func (m *spillSink) kinds(kind string) []Event {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Event
	for _, e := range m.ev {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func TestSpillLostRecordsAfterACrash(t *testing.T) {
	first := spillBridge(t, nil)
	dir := first.cfg.HistoryDir
	s := spillSession(t, first)
	s.say(lines(0, 100))
	s.spill.flush(5 * time.Second)
	s.mu.Lock()
	s.noteSpillLocked()
	s.mu.Unlock()
	s.spill.flush(5 * time.Second)
	// the process dies here: nothing is closed, nothing is deleted (its lock goes with it)
	first.spills.release()

	cfg := first.cfg
	second := NewBridge(cfg, nil)
	sink := &spillSink{}
	second.SetEventSink(sink)
	if len(second.LostSessions()) != 0 {
		t.Fatal("listed before the sweep")
	}
	stop := make(chan struct{})
	defer close(stop)
	second.startSpill(stop)
	lost := second.LostSessions()
	if len(lost) != 1 || lost[0].ID != s.sid || lost[0].Owner != "alice" || lost[0].Host != "game.example" || lost[0].World != "hero" || lost[0].Last != s.hist.total() {
		t.Fatalf("lost: %+v", lost)
	}
	ev := sink.kinds("lost")
	if len(ev) != 1 || ev[0].Session != s.sid || ev[0].User != "alice" {
		t.Fatalf("events: %+v", sink.ev)
	}
	// kept for relay_history_max_days, with its text
	if len(segFiles(t, filepath.Join(dir, s.sid))) == 0 {
		t.Fatal("a lost session's history was not kept")
	}
	second.spills.sweep()
	if len(sink.kinds("lost")) != 1 {
		t.Fatal("a lost session is reported once")
	}
	// and then it goes
	second.now = func() time.Time { return time.Now().Add(8 * 24 * time.Hour) }
	second.spills.sweep()
	if len(second.LostSessions()) != 0 {
		t.Fatal("a lost record outlived relay_history_max_days")
	}
	if _, err := os.Stat(filepath.Join(dir, s.sid)); err == nil {
		t.Fatal("its files outlived relay_history_max_days")
	}
}

// the record holds no game text
func TestSpillRecordHoldsNoGameBytes(t *testing.T) {
	b := spillBridge(t, nil)
	s := spillSession(t, b)
	s.say("the secret plot twist\r\n")
	s.spill.flush(5 * time.Second)
	if raw := mustJSON(t, filepath.Join(s.spill.dir, spillRecordFile)); strings.Contains(raw, "twist") {
		t.Fatalf("game text in the record: %s", raw)
	}
}

type xorSealer struct{}

func (xorSealer) Seal(_ string, off int64, p []byte) ([]byte, error) { return xor(p, off), nil }
func (xorSealer) Open(_ string, off int64, p []byte) ([]byte, error) { return xor(p, off), nil }
func xor(p []byte, off int64) []byte {
	out := make([]byte, len(p))
	for i := range p {
		out[i] = p[i] ^ byte(off+int64(i)) ^ 0x5a
	}
	return out
}

// the sealer seam: a sealer plugged in is used both ways, and the files then hold no plain text
func TestSpillSealerSeam(t *testing.T) {
	b := spillBridge(t, nil)
	b.spills.set.sealer = xorSealer{}
	s := spillSession(t, b)
	want := lines(0, 200)
	s.say(want)
	s.spill.flush(5 * time.Second)
	got, _ := s.spill.read(0, int64(len(want)))
	if string(got) != want {
		t.Fatal("the sealer did not round-trip")
	}
	for _, f := range segFiles(t, s.spill.dir) {
		if raw, _ := os.ReadFile(f); bytes.Contains(raw, []byte("of the game")) {
			t.Fatal("plain text in a sealed segment")
		}
	}
}

// ---- through the bridge: serving, exclusions, restart ----

type spillRig struct {
	*platformRig
	g   *fanGame
	tok string
	s   *bridgeSession
	sid string
}

func newFanRigSpill(t *testing.T) *spillRig {
	t.Helper()
	rig, g, tok := newFanRigMod(t, func(c *Config) {
		c.HistorySpill, c.HistoryDir = true, filepath.Join(t.TempDir(), "h")
	})
	t.Cleanup(rig.b.Shutdown) // ends the sessions and waits for their spills' deletion, before the temp directory goes
	return &spillRig{platformRig: rig, g: g, tok: tok}
}

// hold opens the game and leaves it held, for the tests that look at the session itself.
func (r *spillRig) hold(t *testing.T) {
	t.Helper()
	a, _ := r.dialFan(t, r.tok, fanQuery("head=1&hid=a"))
	f := startFan(a)
	<-r.g.up
	r.sid = f.frame(t, "session")["id"].(string)
	f.frame(t, "head")
	r.s = r.b.sessionByID(r.sid)
	if r.s == nil || r.s.spill == nil {
		t.Fatal("no spill on the session")
	}
}

func (r *spillRig) total() int64 {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	return r.s.hist.total()
}

func TestSpillServesAHeadAcrossTheDiskMemoryBoundaryExactly(t *testing.T) {
	r := newFanRigSpill(t)
	r.b.spills.set.seg = 16 << 10
	r.hold(t)
	var all strings.Builder
	for i := 0; i < 12000; i += 500 { // ~ 400 KiB: more than the memory tail keeps
		chunk := lines(i, 500)
		all.WriteString(chunk)
		r.g.say(t, chunk)
		waitFor(t, func() bool { return r.total() == int64(all.Len()) })
	}
	stream := all.String()
	r.s.mu.Lock()
	base := r.s.hist.base
	r.s.mu.Unlock()
	if base == 0 {
		t.Fatal("memory never cut: the test proves nothing")
	}
	r.s.spill.flush(5 * time.Second)
	for _, from := range []int64{0, 777, base - 1, base, base + 5} {
		c, _ := r.dialFan(t, r.tok, fanQuery(fmt.Sprintf("session=%s&observe=1&from=%d&hid=h%d", r.sid, from, from)))
		c.SetReadLimit(4 << 20)
		f := startFan(c)
		fr := f.frame(t, "head")
		_ = fr
		var got []byte
		for {
			p := f.quiet()
			if p == "" {
				break
			}
			got = append(got, p...)
		}
		if string(got) != stream[from:] {
			t.Fatalf("from %d: got %d bytes, want %d exact (diff at %d)", from, len(got), len(stream)-int(from), firstDiff(string(got), stream[from:]))
		}
	}
	// the game goes on and a head that was behind gets the new text once
	r.g.say(t, "after\r\n")
	c, _ := r.dialFan(t, r.tok, fanQuery(fmt.Sprintf("session=%s&observe=1&from=%d&hid=z", r.sid, int64(len(stream))-10)))
	f := startFan(c)
	f.frame(t, "head")
	if got := f.quiet(); got != stream[len(stream)-10:]+"after\r\n" {
		t.Fatalf("%q", got)
	}
}

func firstDiff(a, b string) int {
	for i := 0; i < min(len(a), len(b)); i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}

func TestSpillNeverHoldsInputOrAGuestsGame(t *testing.T) {
	r := newFanRigSpill(t)
	r.hold(t)
	// what the player types goes to the game, and not to the history
	conn, _ := r.dialFan(t, r.tok, fanQuery("head=1&session="+r.sid+"&hid=b"))
	f := startFan(conn)
	f.frame(t, "head")
	f.send(t, "my password is hunter2\r\n")
	r.g.say(t, "Password: ")
	waitFor(t, func() bool { return r.total() == 10 })
	r.s.spill.flush(5 * time.Second)
	got, _ := r.s.spill.read(0, 100)
	if string(got) != "Password: " {
		t.Fatalf("the spill holds %q", got)
	}
	// a guest has no history and so no spill
	code, _, pass := r.guest(site, "human", "g1")
	_ = code
	_ = pass
	r.b.mu.Lock()
	for _, s := range r.b.sessions {
		if s.grant != nil && s.grant.guest && (s.spill != nil || s.hist != nil) {
			t.Fatal("a guest's game is spilled")
		}
	}
	r.b.mu.Unlock()
	var entries []os.DirEntry
	all, _ := os.ReadDir(r.b.spills.set.dir)
	for _, e := range all {
		if e.IsDir() {
			entries = append(entries, e)
		}
	}
	if len(entries) != 1 {
		t.Fatalf("%d spill directories, want only the player's", len(entries))
	}
}
func init() { historyLockWait = 300 * time.Millisecond }
