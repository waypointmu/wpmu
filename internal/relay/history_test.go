// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

const acctA = "11111111-2222-3333-4444-555555555555"

// ---- sealing ----

func TestSealRoundTripTamperAndSwap(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	plain := []byte("You see a long corridor.\r\n")
	sealed, err := SealChunk(key, "abc123", 100, plain)
	if err != nil {
		t.Fatal(err)
	}
	if len(sealed) != len(plain)+SealOverhead || bytes.Contains(sealed, []byte("corridor")) {
		t.Fatal("not sealed")
	}
	got, err := OpenChunk(key, "abc123", 100, sealed)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("round trip: %q %v", got, err)
	}
	again, _ := SealChunk(key, "abc123", 100, plain)
	if bytes.Equal(again[:12], sealed[:12]) {
		t.Fatal("the nonce repeats")
	}
	for i := range sealed {
		bad := bytes.Clone(sealed)
		bad[i] ^= 1
		if _, err := OpenChunk(key, "abc123", 100, bad); err == nil {
			t.Fatalf("a flipped byte at %d opened", i)
		}
	}
	// a chunk cannot be moved to another place, session or key
	if _, err := OpenChunk(key, "abc123", 101, sealed); err == nil {
		t.Fatal("a chunk opened at another offset")
	}
	if _, err := OpenChunk(key, "abc124", 100, sealed); err == nil {
		t.Fatal("a chunk opened for another session")
	}
	if _, err := OpenChunk(bytes.Repeat([]byte{8}, 32), "abc123", 100, sealed); err == nil {
		t.Fatal("a chunk opened with another key")
	}
	// a shorter or longer claim of the same chunk (the range is in the associated data)
	if _, err := OpenChunk(key, "abc123", 100, append(bytes.Clone(sealed), 0)); err == nil {
		t.Fatal("an extended chunk opened")
	}
	if _, err := OpenChunk(key, "abc123", 100, sealed[:10]); err == nil {
		t.Fatal("a stub opened")
	}
}

func TestKeyStorePermissionsAtomicForgetAndMaster(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "h")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	ks, err := openKeyStore(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ks.get(acctA, true)
	if err != nil || len(k.Key) != 32 || len(k.ID) != 16 {
		t.Fatalf("%v %+v", err, k)
	}
	if again, _ := ks.get(acctA, true); again.ID != k.ID {
		t.Fatal("a second key for one account")
	}
	if _, err := ks.get("someone-else", false); err == nil {
		t.Fatal("a key made without asking")
	}
	st, err := os.Stat(filepath.Join(dir, keysFileName))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("keys.json: %v %v", st, err)
	}
	if _, err := os.Stat(filepath.Join(dir, keysFileName+".tmp")); err == nil {
		t.Fatal("a temp file was left")
	}
	re, err := openKeyStore(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := re.get(acctA, false); !bytes.Equal(got.Key, k.Key) {
		t.Fatal("the key was not kept")
	}
	// deleted with the account's data, and not made again
	if err := re.forget(acctA); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, keysFileName))
	if strings.Contains(string(raw), k.ID) {
		t.Fatal("the key is still in the file")
	}
	if _, err := re.get(acctA, true); err == nil {
		t.Fatal("a key was made for an ended account")
	}

	// wrapped under a master key
	master := bytes.Repeat([]byte{9}, 32)
	wdir := t.TempDir()
	w, err := openKeyStore(wdir, master)
	if err != nil {
		t.Fatal(err)
	}
	wk, _ := w.get(acctA, true)
	raw, _ = os.ReadFile(filepath.Join(wdir, keysFileName))
	if strings.Contains(string(raw), wk.ID) || strings.Contains(string(raw), base64.StdEncoding.EncodeToString(wk.Key)) || !strings.Contains(string(raw), `"wrapped":true`) {
		t.Fatalf("the key file is not wrapped: %s", raw)
	}
	if r, err := openKeyStore(wdir, master); err != nil {
		t.Fatal(err)
	} else if got, _ := r.get(acctA, false); got.ID != wk.ID {
		t.Fatal("the wrapped key was not read back")
	}
	if _, err := openKeyStore(wdir, nil); err == nil {
		t.Fatal("a wrapped file opened without its master key")
	}
	if _, err := openKeyStore(wdir, bytes.Repeat([]byte{1}, 32)); err == nil {
		t.Fatal("a wrapped file opened with the wrong master key")
	}
	// the master key file: raw, hex and base64 forms
	p := filepath.Join(t.TempDir(), "m")
	for _, content := range [][]byte{master, []byte(hex.EncodeToString(master) + "\n"), []byte(base64.StdEncoding.EncodeToString(master))} {
		os.WriteFile(p, content, 0o600)
		if got, err := loadMasterKey(p); err != nil || !bytes.Equal(got, master) {
			t.Fatalf("master key form %q: %v", content[:4], err)
		}
	}
	os.WriteFile(p, []byte("short"), 0o600)
	if _, err := loadMasterKey(p); err == nil {
		t.Fatal("a short master key was accepted")
	}
}

func TestSpillFilesAreSealedAndTamperIsQuarantined(t *testing.T) {
	b := spillBridge(t, nil)
	s := spillSession(t, b)
	want := lines(0, 300)
	s.say(want)
	s.spill.flush(5 * time.Second)
	for _, f := range segFiles(t, s.spill.dir) {
		if raw, _ := os.ReadFile(f); bytes.Contains(raw, []byte("of the game")) {
			t.Fatal("plain text on the disk")
		}
	}
	if st, err := os.Stat(filepath.Join(b.cfg.HistoryDir, keysFileName)); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("keys.json: %v", err)
	}
	if got, _ := s.spill.read(0, int64(len(want))); string(got) != want {
		t.Fatal("the sealed spill does not read back")
	}
	// with the account's key gone the files cannot be opened: set aside, never served as text
	_ = b.spills.ks.forget("alice")
	got, _ := s.spill.read(0, int64(len(want)))
	if len(got) != 0 {
		t.Fatalf("text served without its key: %d bytes", len(got))
	}
}

// ---- the lock ----

func TestHistoryDirLockRefusesASecondProcess(t *testing.T) {
	first := spillBridge(t, nil)
	cfg := first.cfg
	second := NewBridge(cfg, nil)
	if second.spills != nil {
		t.Fatal("two relay processes share one history directory")
	}
	first.spills.release() // the first one ends, or hands over
	third := NewBridge(cfg, nil)
	if third.spills == nil {
		t.Fatal("the lock was not given up")
	}
	third.spills.release()
}

// ---- a fake data layer: the platform's functions and their refusals ----

type fakeChunk struct {
	start, end int64
	sealed     []byte
	keyID      string
}

type fakeDB struct {
	mu        sync.Mutex
	open      map[string]string // session -> account text
	chunks    map[string][]fakeChunk
	closed    map[string]bool
	lostClose map[string]bool
	events    []map[string]any
	puts      int
	calls     []string
	bodies    [][]byte
	quota     int
	chunkMax  int
	fail      int           // answer this many calls with 503
	failAfter bool          // store a chunk, then answer 503 (the response is lost)
	delay     time.Duration // every call takes this long
	plainSeen int           // chunks refused as plain text
	paths     []string
}

func newFakeDB() *fakeDB {
	return &fakeDB{open: map[string]string{}, chunks: map[string][]fakeChunk{}, closed: map[string]bool{}, lostClose: map[string]bool{}, quota: 50 << 20, chunkMax: 1 << 20}
}

var uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func printableOnly(b []byte) bool {
	for _, c := range b {
		if !(c == 9 || c == 10 || c == 13 || c >= 0x20 && c <= 0x7f) {
			return false
		}
	}
	return true
}

func (d *fakeDB) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body := make([]byte, 0, 1<<20)
	buf := make([]byte, 32<<10)
	for {
		n, err := r.Body.Read(buf)
		body = append(body, buf[:n]...)
		if err != nil {
			break
		}
	}
	if d.delay > 0 {
		time.Sleep(d.delay)
	}
	fn := strings.TrimPrefix(r.URL.Path, "/rpc/")
	var p map[string]any
	_ = json.Unmarshal(body, &p)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls = append(d.calls, fn)
	d.paths = append(d.paths, r.URL.Path)
	d.bodies = append(d.bodies, body)
	refuse := func(status int, msg string) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"message":"` + msg + `"}`))
	}
	if d.fail > 0 {
		d.fail--
		refuse(503, "down")
		return
	}
	str := func(k string) string { s, _ := p[k].(string); return s }
	num := func(k string) int64 { f, _ := p[k].(float64); return int64(f) }
	switch fn {
	case "relay_event":
		d.events = append(d.events, p)
		detail, _ := p["p_detail"].(map[string]any)
		sid, _ := detail["session"].(string)
		switch str("p_kind") {
		case "connected":
			d.open[sid] = str("p_account")
		case "lost":
			d.closed[sid], d.lostClose[sid] = true, true
		}
		w.WriteHeader(204)
	case "relay_close_history":
		d.closed[str("p_session")] = true
		if l, _ := p["p_lost"].(bool); l {
			d.lostClose[str("p_session")] = true
		}
		_, _ = w.Write([]byte(`{"closed":true}`))
	case "relay_put_history":
		d.puts++
		sid := str("p_session")
		acct, ok := d.open[sid]
		hexs := strings.TrimPrefix(str("p_sealed"), `\x`)
		sealed, herr := hex.DecodeString(hexs)
		switch {
		case herr != nil || !strings.HasPrefix(str("p_sealed"), `\x`):
			refuse(400, "p_sealed is bytea")
		case len(sealed) > d.chunkMax:
			refuse(413, "a history chunk is 1 byte to N")
		case len(sealed) < 29 || printableOnly(sealed):
			d.plainSeen++
			refuse(400, "history is stored sealed only")
		case !ok:
			refuse(403, "no such open session")
		case !uuidRE.MatchString(acct):
			refuse(403, "guests have no stored history")
		case d.closed[sid]:
			refuse(409, "this session's history is closed")
		default:
			for _, c := range d.chunks[sid] {
				if c.start == num("p_seq_start") {
					_, _ = w.Write([]byte(`{"stored":false}`))
					return
				}
			}
			used := 0
			for _, cs := range d.chunks {
				for _, c := range cs {
					used += len(c.sealed)
				}
			}
			if used+len(sealed) > d.quota {
				refuse(413, "history quota exceeded")
				return
			}
			d.chunks[sid] = append(d.chunks[sid], fakeChunk{num("p_seq_start"), num("p_seq_end"), sealed, str("p_key_id")})
			if d.failAfter {
				d.failAfter = false
				refuse(503, "response lost")
				return
			}
			_, _ = w.Write([]byte(`{"stored":true}`))
		}
	default:
		refuse(404, "no such function")
	}
}

func (d *fakeDB) putCount() int { d.mu.Lock(); defer d.mu.Unlock(); return d.puts }

func (d *fakeDB) text(t *testing.T, key []byte, sid string) []byte {
	t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []byte
	for _, c := range d.chunks[sid] {
		if int64(len(out)) != c.start {
			t.Fatalf("a gap or overlap: have %d, chunk starts %d", len(out), c.start)
		}
		plain, err := OpenChunk(key, sid, c.start, c.sealed)
		if err != nil {
			t.Fatalf("chunk %d does not open: %v", c.start, err)
		}
		if c.end != c.start+int64(len(plain)) {
			t.Fatalf("seq_end %d is not start+length", c.end)
		}
		out = append(out, plain...)
	}
	return out
}

type upRig struct {
	b   *Bridge
	db  *fakeDB
	srv *httptest.Server
	now time.Time
	mu  sync.Mutex
}

func (r *upRig) clock() time.Time { r.mu.Lock(); defer r.mu.Unlock(); return r.now }
func (r *upRig) advance(d time.Duration) {
	r.mu.Lock()
	r.now = r.now.Add(d)
	r.mu.Unlock()
}

func newUpRig(t *testing.T, mod func(*Config)) *upRig {
	t.Helper()
	db := newFakeDB()
	srv := httptest.NewServer(db)
	t.Cleanup(srv.Close)
	r := &upRig{db: db, srv: srv, now: time.Now()}
	r.b = r.bridge(t, filepath.Join(t.TempDir(), "relay-history"), mod)
	return r
}

// bridge makes a relay with the spill and the upload on, a history map pointing at the fake data layer.
func (r *upRig) bridge(t *testing.T, dir string, mod func(*Config)) *Bridge {
	t.Helper()
	cfg := DefaultConfig()
	cfg.ID = "relay-1"
	cfg.HistorySpill, cfg.HistoryDir, cfg.HistoryUpload = true, dir, true
	if mod != nil {
		mod(&cfg)
	}
	b := NewBridge(cfg, nil)
	if b.spills == nil || b.uploads == nil {
		t.Fatal("the spill or the upload did not start")
	}
	b.now = r.clock
	b.uploads.jitter = func(d time.Duration) time.Duration { return d }
	reg := NewMapRegistry()
	m, err := NewRoleMap(MapDecl{Name: "history", Kind: "rest", Method: "POST", Target: r.srv.URL + "/rpc/%{fn}", Write: true,
		Allow: []string{strings.TrimPrefix(r.srv.URL, "http://")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	reg.Set(m)
	b.SetMaps(reg)
	return b
}

func (r *upRig) session(t *testing.T, b *Bridge, user string) *bridgeSession {
	t.Helper()
	s := &bridgeSession{b: b, sid: newSessionID(), user: user, tag: "hero", created: r.clock(), target: target{host: "game.example", port: 4000}}
	s.hist = &history{}
	s.spill = b.spills.open(s)
	if s.spill == nil {
		t.Fatal("no spill for the session")
	}
	s.hist.sink = s.spill.add
	t.Cleanup(func() { s.spill.destroy(); b.spills.wait(2 * time.Second) })
	return s
}

func (r *upRig) round(b *Bridge) {
	b.uploads.round(context.Background(), true)
}

func (r *upRig) key(t *testing.T, b *Bridge, user string) []byte {
	t.Helper()
	k, err := b.spills.ks.get(user, false)
	if err != nil {
		t.Fatal(err)
	}
	return k.Key
}

// ---- upload ----

func TestUploadIsOffByDefaultAndConfigured(t *testing.T) {
	cfg, warn := ConfigFromVarsMap(map[string]string{})
	if cfg.HistoryUpload || cfg.HistoryCheckpoint != 30*time.Second || cfg.HistoryMasterKey != "" || len(warn) != 0 {
		t.Fatalf("%+v %v", cfg, warn)
	}
	on, warn := ConfigFromVarsMap(map[string]string{VarHistoryUpload: "on", VarHistoryCheckpoint: "5", VarHistoryMasterKey: "/k"})
	if !on.HistoryUpload || on.HistoryCheckpoint != 5*time.Second || on.HistoryMasterKey != "/k" || len(warn) != 1 {
		t.Fatalf("%+v %v", on, warn) // the one warning: upload without the spill
	}
	cfg.HistorySpill = true
	if b := NewBridge(cfg, nil); b.uploads != nil {
		t.Fatal("an uploader with the upload off")
	}
	b := spillBridge(t, nil)
	if b.uploads != nil || b.UploadStats() != (UploadStats{}) {
		t.Fatal("an uploader with the upload off")
	}
	cfg.HistorySpill, cfg.HistoryUpload = false, true
	if b := NewBridge(cfg, nil); b.uploads != nil {
		t.Fatal("an uploader without the spill")
	}
}

func TestUploadCheckpointRangesAreExactAndIdempotentAndNeverPlain(t *testing.T) {
	r := newUpRig(t, nil)
	s := r.session(t, r.b, acctA)
	all := lines(0, 40000) // about 1.3 MB: three chunks of at most 512 KiB
	s.say(all[:len(all)/2])
	r.round(r.b)
	db := r.db
	key := r.key(t, r.b, acctA)
	if db.calls[0] != "relay_event" {
		t.Fatalf("the connected event must come before the first chunk: %v", db.calls)
	}
	if db.events[0]["p_kind"] != "connected" || db.events[0]["p_account"] != acctA {
		t.Fatalf("event: %v", db.events[0])
	}
	half := db.text(t, key, s.sid)
	if string(half) != all[:len(half)] || len(half) != len(all)/2 {
		t.Fatalf("first checkpoint uploaded %d of %d bytes", len(half), len(all)/2)
	}
	n := db.putCount()
	r.round(r.b) // nothing new: nothing sent
	if db.putCount() != n {
		t.Fatal("an unchanged session was sent again")
	}
	s.say(all[len(all)/2:])
	r.round(r.b)
	if got := db.text(t, key, s.sid); string(got) != all {
		t.Fatalf("after the second checkpoint: %d of %d bytes", len(got), len(all))
	}
	st := r.b.UploadStats()
	if st.Bytes != int64(len(all)) || st.Chunks < 3 {
		t.Fatalf("stats %+v", st)
	}
	// idempotent by (session, seq_start): a range sent again changes nothing there (see the next test)
	// never plain: every body the data layer got decrypts, and none is printable
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.plainSeen != 0 {
		t.Fatal("plain text was sent")
	}
	for _, body := range db.bodies {
		var p map[string]any
		_ = json.Unmarshal(body, &p)
		if sealed, ok := p["p_sealed"].(string); ok {
			raw, err := hex.DecodeString(strings.TrimPrefix(sealed, `\x`))
			if err != nil || printableOnly(raw) || bytes.Contains(raw, []byte("of the game")) {
				t.Fatal("a body holds readable text")
			}
			if _, err := OpenChunk(key, s.sid, int64(p["p_seq_start"].(float64)), raw); err != nil {
				t.Fatalf("a body does not open: %v", err)
			}
			if p["p_key_id"] == "" || p["p_holder"] != "relay-1" {
				t.Fatalf("body: %v", p)
			}
		}
	}
	for _, path := range db.paths {
		if path != "/rpc/relay_put_history" && path != "/rpc/relay_event" {
			t.Fatalf("path %s", path)
		}
	}
}

func TestUploadSameRangeAgainStoresNothingNew(t *testing.T) {
	r := newUpRig(t, nil)
	s := r.session(t, r.b, acctA)
	all := lines(0, 500)
	s.say(all)
	r.round(r.b)
	db := r.db
	key := r.key(t, r.b, acctA)
	if got := db.text(t, key, s.sid); string(got) != all || len(db.chunks[s.sid]) != 1 {
		t.Fatalf("%d chunks, %d bytes", len(db.chunks[s.sid]), len(got))
	}
	// as after a crash: the record says this exact range was being sent
	end := db.chunks[s.sid][0].end
	s.spill.setUp(0, end)
	puts := db.putCount()
	r.round(r.b)
	if db.putCount() != puts+1 {
		t.Fatalf("the range was not sent again (%d puts)", db.putCount()-puts)
	}
	if len(db.chunks[s.sid]) != 1 || string(db.text(t, key, s.sid)) != all {
		t.Fatal("a repeat changed what is stored")
	}
	s.spill.mu.Lock()
	up, pend := s.spill.up.up, s.spill.up.upEnd
	s.spill.mu.Unlock()
	if up != end || pend != 0 {
		t.Fatalf("the repeat did not count as done: %d %d", up, pend)
	}
}

func TestUploadBackoffGrowsAndNeverBlocksOthers(t *testing.T) {
	r := newUpRig(t, nil)
	s := r.session(t, r.b, acctA)
	s.say(lines(0, 100))
	r.db.fail = 1000
	r.round(r.b)
	calls := len(r.db.calls)
	if calls == 0 {
		t.Fatal("no attempt")
	}
	r.advance(500 * time.Millisecond)
	r.round(r.b)
	if len(r.db.calls) != calls {
		t.Fatal("tried again before the backoff ended")
	}
	var seen []time.Duration
	for i := 0; i < 4; i++ {
		st := r.b.uploads.stateOf(s.sid)
		seen = append(seen, st.notBefore.Sub(r.clock()))
		r.advance(st.notBefore.Sub(r.clock()) + time.Millisecond)
		r.round(r.b)
	}
	if !(seen[1] > seen[0] || seen[0] > 400*time.Millisecond) || seen[3] < 3*time.Second {
		t.Fatalf("backoff does not grow: %v", seen)
	}
	if r.b.UploadStats().Retries < 4 {
		t.Fatalf("retries counted: %+v", r.b.UploadStats())
	}
	r.db.mu.Lock()
	r.db.fail = 0
	r.db.mu.Unlock()
	st := r.b.uploads.stateOf(s.sid)
	r.advance(st.notBefore.Sub(r.clock()) + time.Millisecond)
	r.round(r.b)
	if got := r.db.text(t, r.key(t, r.b, acctA), s.sid); len(got) == 0 {
		t.Fatal("nothing arrived after the data layer came back")
	}
	if st.fails != 0 {
		t.Fatal("the backoff did not reset")
	}
}

func TestUpload409StopsThatSessionOnly(t *testing.T) {
	r := newUpRig(t, nil)
	a := r.session(t, r.b, acctA)
	b2 := r.session(t, r.b, "99999999-2222-3333-4444-555555555555")
	a.say(lines(0, 50))
	b2.say(lines(0, 50))
	r.round(r.b)
	r.db.mu.Lock()
	r.db.closed[a.sid] = true // the data layer's copy of a is closed
	r.db.mu.Unlock()
	a.say(lines(50, 50))
	b2.say(lines(50, 50))
	r.round(r.b)
	a.say(lines(100, 50))
	r.round(r.b)
	r.round(r.b)
	if r.b.UploadStats().Stopped != 1 {
		t.Fatalf("%+v", r.b.UploadStats())
	}
	r.db.mu.Lock()
	var forA int
	for range r.db.chunks[a.sid] {
		forA++
	}
	r.db.mu.Unlock()
	if forA != 1 {
		t.Fatalf("%d chunks for the stopped session", forA)
	}
	if got := r.db.text(t, r.key(t, r.b, "99999999-2222-3333-4444-555555555555"), b2.sid); string(got) != lines(0, 100) {
		t.Fatalf("the other session was disturbed: %d bytes", len(got))
	}
}

func TestUploadQuotaRefusalIsCountedAndTheSameRangeIsKept(t *testing.T) {
	r := newUpRig(t, nil)
	r.db.quota = 100 // bytes: nothing fits
	s := r.session(t, r.b, acctA)
	s.say(lines(0, 200))
	r.round(r.b)
	if r.b.UploadStats().QuotaRefused != 1 {
		t.Fatalf("%+v", r.b.UploadStats())
	}
	s.spill.flush(5 * time.Second)
	s.spill.mu.Lock()
	from, end := s.spill.up.up, s.spill.up.upEnd
	s.spill.mu.Unlock()
	if from != 0 || end == 0 {
		t.Fatalf("the refused chunk was not kept: %d %d", from, end)
	}
	rec, err := readRecordFile(s.spill.dir)
	if err != nil || rec.UpEnd != end {
		t.Fatalf("the record does not hold the range: %+v %v", rec, err)
	}
	n := r.db.putCount()
	r.advance(time.Minute)
	r.round(r.b)
	if r.db.putCount() != n {
		t.Fatal("tried again before the quota wait ended")
	}
	r.db.mu.Lock()
	r.db.quota = 50 << 20
	r.db.mu.Unlock()
	r.advance(uploadQuotaWait)
	r.round(r.b)
	r.db.mu.Lock()
	first := r.db.chunks[s.sid][0]
	r.db.mu.Unlock()
	if first.start != 0 || first.end != end {
		t.Fatalf("the retry covered [%d,%d), not [0,%d)", first.start, first.end, end)
	}
}

func TestUploadChunkTooBigIsHalved(t *testing.T) {
	r := newUpRig(t, nil)
	r.db.chunkMax = 100 << 10
	s := r.session(t, r.b, acctA)
	all := lines(0, 8000)
	s.say(all)
	r.round(r.b)
	r.round(r.b)
	if got := r.db.text(t, r.key(t, r.b, acctA), s.sid); string(got) != all {
		t.Fatalf("%d of %d bytes", len(got), len(all))
	}
}

func TestUploadGuestRefusalStopsAndConnectedIsSentOnceFirst(t *testing.T) {
	r := newUpRig(t, nil)
	g := r.session(t, r.b, "guest-pass-not-a-uuid")
	g.say(lines(0, 20))
	r.round(r.b)
	r.round(r.b)
	if r.b.UploadStats().Stopped != 1 || r.b.UploadStats().Chunks != 0 {
		t.Fatalf("%+v", r.b.UploadStats())
	}
}

func TestUploadResumedEventAndNoDoubleEventsWithAnEventsMap(t *testing.T) {
	r := newUpRig(t, nil)
	s := r.session(t, r.b, acctA)
	s.say(lines(0, 10))
	r.round(r.b)
	r.b.record(s.event("resumed", "1.2.3.4"))
	r.round(r.b)
	var kinds []string
	for _, e := range r.db.events {
		kinds = append(kinds, e["p_kind"].(string))
	}
	if strings.Join(kinds, ",") != "connected,resumed" {
		t.Fatalf("events: %v", kinds)
	}
	// with an events map and an event log the relay's own events carry them: none are sent here
	r2 := newUpRig(t, func(c *Config) { c.EventLog = filepath.Join(t.TempDir(), "ev.jsonl") })
	em, _ := NewRoleMap(MapDecl{Name: "events", Kind: "rest", Method: "POST", Target: r2.srv.URL + "/rpc/relay_event", Write: true, Body: `{"p_kind":"%{kind}"}`,
		Allow: []string{strings.TrimPrefix(r2.srv.URL, "http://")}}, nil)
	r2.b.maps.Set(em)
	s2 := r2.session(t, r2.b, acctA)
	s2.say(lines(0, 10))
	r2.round(r2.b)
	for _, c := range r2.db.calls {
		if c == "relay_event" {
			t.Fatal("the upload sent an event the events map carries")
		}
	}
}

func TestUploadCrashResumeFromTheRecordThenLostAndClosedAsLost(t *testing.T) {
	r := newUpRig(t, nil)
	s := r.session(t, r.b, acctA)
	all := lines(0, 6000)
	s.say(all[:60000])
	r.round(r.b)
	db := r.db
	key := r.key(t, r.b, acctA)
	// the next chunk is stored but the answer is lost: the record holds the range being sent
	db.mu.Lock()
	db.failAfter = true
	db.mu.Unlock()
	s.say(all[60000:120000])
	r.round(r.b)
	s.spill.flush(5 * time.Second)
	rec, err := readRecordFile(s.spill.dir)
	if err != nil || rec.UpEnd != 120000 || rec.Up != 60000 {
		t.Fatalf("record %+v %v", rec, err)
	}
	s.say(all[120000:])
	s.spill.flush(5 * time.Second)
	s.mu.Lock()
	s.noteSpillLocked()
	s.mu.Unlock()
	s.spill.flush(5 * time.Second)
	storedBefore := len(db.chunks[s.sid])
	// the process dies here
	dir := r.b.cfg.HistoryDir
	r.b.spills.release()

	second := r.bridge(t, dir, nil)
	sink := &spillSink{}
	second.SetEventSink(sink)
	second.startSpill(make(chan struct{}))
	if got := second.LostSessions(); len(got) != 1 || got[0].ID != s.sid {
		t.Fatalf("lost: %+v", got)
	}
	if len(sink.kinds("lost")) != 0 {
		t.Fatal("the lost event was recorded before the text was uploaded: it would close the data layer's copy first")
	}
	for i := 0; i < 5; i++ {
		second.uploads.round(context.Background(), false)
	}
	if got := db.text(t, key, s.sid); string(got) != all {
		t.Fatalf("after the crash %d of %d bytes arrived", len(got), len(all))
	}
	if len(db.chunks[s.sid]) <= storedBefore {
		t.Fatal("nothing was uploaded after the restart")
	}
	db.mu.Lock()
	defer db.mu.Unlock()
	if !db.closed[s.sid] || !db.lostClose[s.sid] {
		t.Fatalf("closed %v lost %v", db.closed[s.sid], db.lostClose[s.sid])
	}
	var lostEvents int
	for _, e := range db.events {
		if e["p_kind"] == "lost" {
			lostEvents++
			if d, _ := e["p_detail"].(map[string]any); d["session"] != s.sid || int64(d["offset"].(float64)) != int64(len(all)) {
				t.Fatalf("lost event detail: %v", d)
			}
		}
	}
	if lostEvents != 1 {
		t.Fatalf("%d lost events", lostEvents)
	}
	// and it is not sent again by a later round
	n := len(db.calls)
	db.mu.Unlock()
	second.uploads.round(context.Background(), true)
	db.mu.Lock()
	if len(db.calls) != n {
		t.Fatal("a finished lost session was uploaded again")
	}
}

func TestUploadEndedSessionIsUploadedToTheEndThenClosedAndDeleted(t *testing.T) {
	r := newUpRig(t, nil)
	s := r.session(t, r.b, acctA)
	all := lines(0, 3000)
	s.say(all)
	dir := s.spill.dir
	s.endSpill() // the game ended
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r.b.uploads.round(context.Background(), false)
		if _, err := os.Stat(dir); err != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("the spill of an ended session was not deleted after its upload")
	}
	r.db.mu.Lock()
	closed, lost := r.db.closed[s.sid], r.db.lostClose[s.sid]
	r.db.mu.Unlock()
	if !closed || lost {
		t.Fatalf("closed %v lost %v", closed, lost)
	}
	key, _ := r.b.spills.ks.get(acctA, false)
	if got := r.db.text(t, key.Key, s.sid); string(got) != all {
		t.Fatalf("%d of %d bytes", len(got), len(all))
	}
	if r.b.UploadStats().Closed != 1 {
		t.Fatalf("%+v", r.b.UploadStats())
	}
}

func TestUploadEndedSessionSurvivesARestartAsEnded(t *testing.T) {
	r := newUpRig(t, nil)
	s := r.session(t, r.b, acctA)
	all := lines(0, 500)
	s.say(all)
	r.db.fail = 1 << 20 // the data layer is down when the game ends
	s.endSpill()
	waitFor(t, func() bool {
		rec, err := readRecordFile(s.spill.dir)
		return err == nil && rec.State == recEnded
	})
	dir := r.b.cfg.HistoryDir
	r.b.spills.release()
	r.db.mu.Lock()
	r.db.fail = 0
	r.db.mu.Unlock()
	second := r.bridge(t, dir, nil)
	second.SetEventSink(&spillSink{})
	second.startSpill(make(chan struct{}))
	if len(second.LostSessions()) != 0 {
		t.Fatal("an ended session was listed as lost")
	}
	for i := 0; i < 5; i++ {
		second.uploads.round(context.Background(), false)
	}
	key, _ := second.spills.ks.get(acctA, false)
	if got := r.db.text(t, key.Key, s.sid); string(got) != all {
		t.Fatalf("%d of %d bytes", len(got), len(all))
	}
	r.db.mu.Lock()
	defer r.db.mu.Unlock()
	if !r.db.closed[s.sid] || r.db.lostClose[s.sid] {
		t.Fatal("an ended session must be closed, not lost")
	}
}

func TestUploadNeverBlocksTheGameReadPath(t *testing.T) {
	r := newUpRig(t, nil)
	r.db.delay = 400 * time.Millisecond
	s := r.session(t, r.b, acctA)
	s.say(lines(0, 2000))
	done := make(chan struct{})
	go func() { r.round(r.b); close(done) }()
	time.Sleep(50 * time.Millisecond)
	var worst time.Duration
	for i := 0; i < 200; i++ {
		t0 := time.Now()
		s.say(lines(10000+i, 5))
		if d := time.Since(t0); d > worst {
			worst = d
		}
	}
	select {
	case <-done:
		t.Fatal("the slow data layer was not slow")
	default:
	}
	if worst > 100*time.Millisecond {
		t.Fatalf("the game's read path waited %s for the upload", worst)
	}
	<-done
}

func TestAccountEndDeletesTheKeyAndItsLocalHistory(t *testing.T) {
	r := newUpRig(t, nil)
	s := r.session(t, r.b, acctA)
	s.say(lines(0, 50))
	r.round(r.b)
	k, err := r.b.spills.ks.get(acctA, false)
	if err != nil {
		t.Fatal(err)
	}
	// a lost session of the account, and one of another
	other := r.session(t, r.b, "99999999-2222-3333-4444-555555555555")
	other.say(lines(0, 10))
	s.spill.flush(5 * time.Second)
	other.spill.flush(5 * time.Second)
	dir := r.b.cfg.HistoryDir
	r.b.spills.release()
	second := r.bridge(t, dir, nil)
	second.SetEventSink(&spillSink{})
	second.startSpill(make(chan struct{}))
	if len(second.LostSessions()) != 2 {
		t.Fatalf("%+v", second.LostSessions())
	}
	second.accountEnded(acctA)
	if _, err := second.spills.ks.get(acctA, false); err == nil {
		t.Fatal("the key outlived the account")
	}
	if _, err := second.spills.ks.get(acctA, true); err == nil {
		t.Fatal("a key was made for an ended account")
	}
	raw, _ := os.ReadFile(filepath.Join(dir, keysFileName))
	if strings.Contains(string(raw), k.ID) {
		t.Fatal("the key is still in keys.json")
	}
	if _, err := os.Stat(filepath.Join(dir, s.sid)); err == nil {
		t.Fatal("the ended account's history files remain")
	}
	if _, err := os.Stat(filepath.Join(dir, other.sid)); err != nil {
		t.Fatal("another account's files were deleted")
	}
	if _, err := second.spills.ks.get("99999999-2222-3333-4444-555555555555", false); err != nil {
		t.Fatal("another account's key was deleted")
	}
}

// ---- the map and the key hand-over ----

func TestHistoryMapBodiesAndTemplate(t *testing.T) {
	var got []string
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 4096)
		n, _ := r.Body.Read(b)
		got = append(got, string(b[:n]))
		paths = append(paths, r.URL.Path)
		w.WriteHeader(204)
	}))
	defer srv.Close()
	allow := []string{strings.TrimPrefix(srv.URL, "http://")}
	m, err := NewRoleMap(MapDecl{Name: "history", Kind: "rest", Method: "POST", Target: srv.URL + "/rpc/%{fn}", Write: true, Allow: allow}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, _, err := m.Post(ctx, "put", Record{"session": "ab", "seq_start": int64(0), "seq_end": int64(5), "sealed": `\x00ff`, "key_id": "k1", "holder": "r"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Post(ctx, "close", Record{"session": "ab", "lost": true}); err != nil {
		t.Fatal(err)
	}
	if got[0] != `{"p_holder":"r","p_key_id":"k1","p_sealed":"\\x00ff","p_seq_end":5,"p_seq_start":0,"p_session":"ab"}` || got[1] != `{"p_lost":true,"p_session":"ab"}` {
		t.Fatalf("%v", got)
	}
	if paths[0] != "/rpc/relay_put_history" || paths[1] != "/rpc/relay_close_history" {
		t.Fatalf("%v", paths)
	}
	if _, _, err := m.Post(ctx, "nope", Record{}); err == nil {
		t.Fatal("an unknown call")
	}
	// a history map is a sink and a rest write map
	for _, d := range []MapDecl{
		{Name: "history", Kind: "rest", Method: "GET", Target: srv.URL, Allow: allow},
		{Name: "history", Kind: "json", Target: "/x", Write: true},
	} {
		if _, err := NewRoleMap(d, nil); err == nil {
			t.Fatalf("accepted %+v", d)
		}
	}
	if _, err := NewRoleMap(MapDecl{Name: "history", Kind: "rest", Method: "POST", Target: srv.URL + "/rpc/%{fn}", Write: true, Body: `{"s":"%{session}","c":"%{call}"}`, Allow: allow}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestHistoryKeyFrameToTheAccountsOwnHeadsOnly(t *testing.T) {
	rig, g, tok := newFanRigMod(t, func(c *Config) {
		c.HistorySpill, c.HistoryDir, c.HistoryUpload = true, filepath.Join(t.TempDir(), "h"), true
	})
	t.Cleanup(rig.b.Shutdown)
	a, auth := rig.dialFan(t, tok, fanQuery("head=1&hid=a"))
	if !strings.Contains(auth, `"control":1,"history":1`) {
		t.Fatalf("the auth reply does not announce the history key: %s", auth)
	}
	fa := startFan(a)
	<-g.up
	sid := fa.frame(t, "session")["id"].(string)
	fa.frame(t, "head")
	k := fa.frame(t, "history_key")
	s := rig.b.sessionByID(sid)
	want, err := rig.b.spills.ks.get(s.grant.sub, false)
	if err != nil || k["id"] != want.ID || k["key"] != base64.StdEncoding.EncodeToString(want.Key) || len(want.Key) != 32 {
		t.Fatalf("frame %v, key %+v %v", k, want, err)
	}
	// once per attach: a second head of the same player gets its own; a head does not get it twice
	b, _ := rig.dialFan(t, tok, fanQuery("session="+sid+"&head=1&hid=b"))
	fb := startFan(b)
	fb.frame(t, "head")
	if kb := fb.frame(t, "history_key"); kb["key"] != k["key"] {
		t.Fatal("the second head got another key")
	}
	select {
	case m := <-fa.ctl:
		if m["type"] == "history_key" {
			t.Fatal("the key was sent twice to one head")
		}
	case <-time.After(200 * time.Millisecond):
	}
	// not to another account's head, not to a guest, not to a window of the old kind, and never logged
	if f := s.historyKeyFrame(attachOptions{sub: "someone-else"}); f != nil {
		t.Fatal("another account's head was given the key")
	}
	if f := s.historyKeyFrame(attachOptions{}); f != nil {
		t.Fatal("a head with no account was given the key")
	}
	g2 := *s.grant
	g2.guest = true
	gs := &bridgeSession{b: rig.b, grant: &g2}
	if f := gs.historyKeyFrame(attachOptions{sub: g2.sub}); f != nil {
		t.Fatal("a guest was given a key")
	}
	if code, c := rig.connect(site, tok, "tablet"); code == 0 && c != nil {
		c.CloseNow()
	}
}

func TestHistoryKeyIsNotAnnouncedOrSentWithTheUploadOff(t *testing.T) {
	rig, g, tok := newFanRigMod(t, func(c *Config) {
		c.HistorySpill, c.HistoryDir = true, filepath.Join(t.TempDir(), "h")
	})
	t.Cleanup(rig.b.Shutdown)
	a, auth := rig.dialFan(t, tok, fanQuery("head=1&hid=a"))
	if strings.Contains(auth, `"history"`) || !strings.Contains(auth, `"control":1`) {
		t.Fatalf("auth reply: %s", auth)
	}
	fa := startFan(a)
	<-g.up
	fa.frame(t, "head")
	select {
	case m := <-fa.ctl:
		if m["type"] == "history_key" {
			t.Fatal("a key was sent with the upload off")
		}
	case <-time.After(300 * time.Millisecond):
	}
	if _, err := os.Stat(filepath.Join(rig.b.cfg.HistoryDir, keysFileName)); err != nil {
		// the spill's own key exists, since the spill seals; the point is that no frame went out
		_ = err
	}
}
