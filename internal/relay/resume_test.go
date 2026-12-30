// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func gmcpSeq(body string) string { return "\xff\xfa\xc9" + body + "\xff\xf0" }

func histOf(parts ...string) *bridgeSession {
	s := &bridgeSession{hist: &history{}}
	for _, p := range parts {
		s.hist.feed([]byte(p))
	}
	return s
}

func TestReplayFromPutsTheMessagesBack(t *testing.T) {
	a, b := gmcpSeq(`Comm.Channel.Text {"text":"a"}`), gmcpSeq(`Comm.Channel.Text {"text":"b"}`)
	s := histOf("one\r\n", a, "tw", "o\r\n"+b+"three\r\n", "HP>\xff\xf9")

	data, f := s.replayFromLocked(nil, -1, -1, 0)
	want := "one\r\n" + a + "two\r\n" + b + "three\r\nHP>\xff\xf9"
	if string(data) != want || f.Gap || f.From != 0 || f.OOB != 3 || f.To != s.hist.total() || f.Bytes != len(data) {
		t.Fatalf("whole: %q %+v", data, f)
	}
	// a client that stopped after "one" and the first message
	data, f = s.replayFromLocked(nil, -1, 5, 1)
	if string(data) != "two\r\n"+b+"three\r\nHP>\xff\xf9" || f.Gap {
		t.Fatalf("from 5: %q %+v", data, f)
	}
	// up to date: nothing
	data, f = s.replayFromLocked(nil, -1, s.hist.total(), 3)
	if len(data) != 0 || f.Gap {
		t.Fatalf("up to date: %q %+v", data, f)
	}
	// the counts a client keeps agree with the relay's
	text, oob := streamCount([]byte(want))
	if text != s.hist.total() || oob != 3 {
		t.Fatalf("count %d %d", text, oob)
	}
}

func TestReplayFromSaysWhatItCannotGive(t *testing.T) {
	s := histOf()
	line := strings.Repeat("x", 99) + "\n"
	for range 5000 {
		s.hist.feed([]byte(line))
	}
	if s.hist.base == 0 {
		t.Fatal("history was not cut")
	}
	data, f := s.replayFromLocked(nil, -1, 100, 0)
	if !f.Gap || f.From != s.hist.base || int64(len(data)) != s.hist.total()-s.hist.base {
		t.Fatalf("cut: %+v", f)
	}
	// the spill has it
	pre := []byte(strings.Repeat(line, 5000))[:s.hist.base]
	data, f = s.replayFromLocked(pre, 0, 100, 0)
	if f.Gap || f.From != 100 || int64(len(data)) != s.hist.total()-100 || string(data) != strings.Repeat(line, 5000)[100:] {
		t.Fatalf("spill: %+v %d", f, len(data))
	}
	// messages dropped from the log are a gap too
	big := gmcpSeq("x " + strings.Repeat("y", 20000))
	for range 12 {
		s.hist.feed([]byte(big))
	}
	if _, f = s.replayFromLocked(nil, -1, s.hist.total(), 1); !f.Gap {
		t.Fatalf("dropped messages not said: %+v", f)
	}
	// a count the relay does not know (it restarted without them)
	if _, f = s.replayFromLocked(nil, -1, s.hist.total(), 99); !f.Gap {
		t.Fatalf("unknown count not said: %+v", f)
	}
}

// wsFrame is one message of the relay: text frames as they are, binary ones marked "b:".
func wsFrame(t *testing.T, c *websocket.Conn) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	typ, p, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if typ == websocket.MessageBinary {
		return "b:" + string(p)
	}
	return string(p)
}

func TestResumeFromAPositionIsMarked(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	_, a := rig.connect(site, tok, "laptop")
	echoes(t, a, "one\r\n")
	a.CloseNow()
	id := rig.listAtLeast(tok, 1)[0].ID
	s := rig.session(t, id)
	waitDetached(t, s)
	s.send([]byte("two\r\nthree\r\n"))

	// the client had seen "one": it is told what follows is old, and where it stands
	_, b := rig.attachTo(id, tok, "laptop", "&resume=1&from=5&oob=0")
	var f resumeFrame
	if err := json.Unmarshal([]byte(wsFrame(t, b)), &f); err != nil {
		t.Fatal(err)
	}
	want := resumeFrame{Type: "replay", Kind: "history", Bytes: 12, From: 5, To: 17}
	if f != want {
		t.Fatalf("mark %+v, want %+v", f, want)
	}
	if got := wsFrame(t, b); got != "b:two\r\nthree\r\n" {
		t.Fatalf("replay %q", got)
	}
	// what was lost on the way to a dead socket is asked for again: the relay still has it
	b.CloseNow()
	waitDetached(t, s)
	_, c := rig.attachTo(id, tok, "laptop", "&resume=1&from=10&oob=0")
	_ = wsFrame(t, c)
	if got := wsFrame(t, c); got != "b:three\r\n" {
		t.Fatalf("replay %q", got)
	}
	// a client that does not ask gets no frame of ours
	c.CloseNow()
	waitDetached(t, s)
	s.send([]byte("four\r\n"))
	_, d := rig.attachTo(id, tok, "laptop", "&from=0")
	if got := wsFrame(t, d); got != "b:four\r\n" {
		t.Fatalf("old client got %q", got)
	}
}

// A device joining with no position has missed nothing it knew of, however much has been dropped.
func TestNoGapForAClientWithNoPosition(t *testing.T) {
	s := histOf()
	for range 12 {
		s.hist.feed([]byte(gmcpSeq("x " + strings.Repeat("y", 20000))))
		s.hist.feed([]byte("line\r\n"))
	}
	if s.hist.oob.first() == 1 {
		t.Fatal("the message log was not trimmed")
	}
	data, f := s.replayFromLocked(nil, -1, -1, 0)
	if f.Gap {
		t.Fatalf("a gap for a new device: %+v", f)
	}
	if _, n := streamCount(data); n != int64(len(s.hist.oob.items)) {
		t.Fatalf("%d messages of %d kept", n, len(s.hist.oob.items))
	}
}

// One message too long to keep leaves the others, and is a gap only to who had not seen it.
func TestALongMessageDoesNotEmptyTheLog(t *testing.T) {
	a, b := gmcpSeq(`A {}`), gmcpSeq(`B {}`)
	s := histOf("one\r\n", a, gmcpSeq("x "+strings.Repeat("y", maxOOBItem)), "two\r\n", b)
	data, f := s.replayFromLocked(nil, -1, 0, 0)
	if want := "one\r\n" + a + "two\r\n" + b; string(data) != want || !f.Gap || f.OOB != 3 {
		t.Fatalf("%q %+v", data, f)
	}
	if data, f = s.replayFromLocked(nil, -1, 5, 2); f.Gap || string(data) != "two\r\n"+b {
		t.Fatalf("seen already: %q %+v", data, f)
	}
	if _, f = s.replayFromLocked(nil, -1, -1, 0); f.Gap {
		t.Fatalf("new device: %+v", f)
	}
}

// A long replay goes out in pieces that add up to what the frame said.
func TestALongReplayIsSentInPieces(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	_, a := rig.connect(site, tok, "laptop")
	echoes(t, a, "one\r\n")
	a.CloseNow()
	id := rig.listAtLeast(tok, 1)[0].ID
	s := rig.session(t, id)
	waitDetached(t, s)
	long := strings.Repeat(strings.Repeat("z", 99)+"\n", 2000)
	s.send([]byte(long))

	_, b := rig.attachTo(id, tok, "laptop", "&resume=1&from=5&oob=0")
	b.SetReadLimit(1 << 20)
	var f resumeFrame
	if err := json.Unmarshal([]byte(wsFrame(t, b)), &f); err != nil || f.Bytes != len(long) {
		t.Fatalf("%+v %v", f, err)
	}
	var got strings.Builder
	frames := 0
	for got.Len() < f.Bytes {
		part := strings.TrimPrefix(wsFrame(t, b), "b:")
		if len(part) > replayChunk {
			t.Fatalf("a frame of %d bytes", len(part))
		}
		got.WriteString(part)
		frames++
	}
	if got.String() != long || frames < 4 {
		t.Fatalf("%d frames, %d bytes", frames, got.Len())
	}
}
