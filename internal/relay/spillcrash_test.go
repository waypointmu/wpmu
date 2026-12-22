// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"github.com/coder/websocket"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// crashedSpill leaves a session's spill in dir the way a kill -9 does: written, flushed, never closed.
func crashedSpill(t *testing.T, dir, owner string, port int, text string) (sid string, total int64) {
	t.Helper()
	first := spillBridge(t, func(c *Config) { c.HistoryDir = dir })
	s := &bridgeSession{b: first, sid: newSessionID(), user: owner, tag: "hero", created: time.Now(), target: target{host: "127.0.0.1", port: port}}
	s.hist = &history{}
	s.spill = first.spills.open(s)
	s.hist.sink = s.spill.add
	s.say(text)
	s.spill.flush(5 * time.Second)
	s.mu.Lock()
	s.noteSpillLocked()
	s.mu.Unlock()
	s.spill.flush(5 * time.Second)
	first.spills.release()
	return s.sid, s.hist.total()
}

// The client starts the bridge and only then sets the event sink; the 'lost' event of a crash found
// at start must still reach it, exactly once, across further restarts.
func TestSpillLostEventSurvivesTheSinkComingLate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "relay-history")
	sid, _ := crashedSpill(t, dir, "alice", 4000, lines(0, 50))

	second := spillBridge(t, func(c *Config) { c.HistoryDir = dir })
	stop := make(chan struct{})
	defer close(stop)
	second.startSpill(stop) // the sweep runs here, with no sink yet (as in client/squatter.go)
	sink := &spillSink{}
	second.SetEventSink(sink)
	ev := sink.kinds("lost")
	if len(ev) != 1 || ev[0].Session != sid || ev[0].Offset == 0 {
		t.Fatalf("events after a late sink: %+v", sink.ev)
	}
	second.spills.sweep()
	second.SetEventSink(sink)
	if n := len(sink.kinds("lost")); n != 1 {
		t.Fatalf("sent %d times in one run", n)
	}
	second.spills.release()

	third := spillBridge(t, func(c *Config) { c.HistoryDir = dir })
	sink3 := &spillSink{}
	third.SetEventSink(sink3)
	third.startSpill(stop)
	third.spills.sweep()
	if n := len(sink3.kinds("lost")); n != 0 {
		t.Fatalf("a later restart sent it again (%d)", n)
	}
	if rec, err := readRecordFile(filepath.Join(dir, sid)); err != nil || rec.State != recLost || !rec.LostSent {
		t.Fatalf("record: %+v %v", rec, err)
	}
}

// With the upload on, the uploader sends the 'lost' event after the last chunk; the sweep does not.
func TestSpillLostEventNotSentBySweepWithUploadOn(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "relay-history")
	crashedSpill(t, dir, "alice", 4000, lines(0, 5))
	second := spillBridge(t, func(c *Config) { c.HistoryDir = dir })
	second.uploads = &uploader{b: second}
	sink := &spillSink{}
	second.SetEventSink(sink)
	second.spills.sweep()
	if len(sink.kinds("lost")) != 0 {
		t.Fatal("the sweep sent the lost event of a session the uploader owns")
	}
}

// A head that comes back for a lost session gets the kept tail and a lost marker, not 4404.
func TestSpillHeadResumesALostSession(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "h")
	rig, _, tok := newFanRigMod(t, func(c *Config) { c.HistorySpill, c.HistoryDir = true, dir })
	_ = rig
	rig.b.spills.release()
	text := lines(0, 200)
	sid, total := crashedSpill(t, dir, "alice", rig.port, text)
	rig.b.spills.relock()
	// the rig's bridge started before the crashed one made the account's key: a restart reads it fresh
	ks, err := openKeyStore(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	rig.b.spills.ks = ks
	rig.b.spills.set.sealer = gcmSealer{ks: ks, owner: rig.b.spills.ownerOf}
	rig.b.spills.sweep()
	if len(rig.b.LostSessions()) != 1 {
		t.Fatal("not found lost")
	}
	from := int64(len(text) - 300)
	for _, c := range []struct {
		name, q, gap string
		wantFrom     int64
		wantText     string
	}{
		{"in range", "head=1&hid=a&history=1&from=%d", "", from, text[from:]},
		{"before what was kept", "head=1&hid=a&history=1&from=0", "", 0, text},
		{"beyond what was kept", "head=1&hid=a&history=1&from=%d", "after", total + 500, ""},
	} {
		q := c.q
		if strings.Contains(q, "%d") {
			q = strings.Replace(q, "%d", strconv.FormatInt(c.wantFrom, 10), 1)
		}
		conn, _ := rig.dialFan(t, tok, fanQuery(q+"&session="+sid))
		f := startFan(conn)
		lf := f.frame(t, "lost")
		if lf["id"] != sid || lf["end"].(float64) != float64(total) {
			t.Fatalf("%s: %v", c.name, lf)
		}
		if g, _ := lf["gap"].(string); g != c.gap {
			t.Fatalf("%s: gap %q want %q (%v)", c.name, g, c.gap, lf)
		}
		if c.wantText != "" {
			f.output(t, c.wantText)
		}
		if code := f.closed(t); code != StatusLost {
			t.Fatalf("%s: closed with %d, want %d", c.name, code, StatusLost)
		}
	}
	// somebody else's session id is still gone
	rig.account("bob", "")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	opts := &websocket.DialOptions{Subprotocols: []string{"telnet"}, HTTPHeader: http.Header{"Origin": {site}}}
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(rig.relay.URL, "http")+"/telnet?host=127.0.0.1&port="+strconv.Itoa(rig.port)+"&"+fanQuery("head=1&hid=a&session="+sid), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	_ = c.Write(ctx, websocket.MessageText, []byte(`{"type":"auth","token":"`+rig.token("bob", nil)+`"}`))
	_, _, err = c.Read(ctx)
	if websocket.CloseStatus(err) != StatusGone {
		t.Fatalf("another account: %v", err)
	}
}
