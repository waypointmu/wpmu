// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build unix

package relay

import (
	"bytes"
	"compress/zlib"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// A compressed game stream cut anywhere, saved and read back, goes on decoding as if nothing happened.
func TestHandoffCarriesACompressedStream(t *testing.T) {
	text := strings.Repeat("The harbour bell rings twice, and the tide turns.\r\n", 400)
	var z bytes.Buffer
	z.Write([]byte{iac, sb, optMCCP2, iac, se})
	w := zlib.NewWriter(&z)
	for i := 0; i < len(text); i += 997 {
		w.Write([]byte(text[i:min(i+997, len(text))]))
		w.Flush()
	}
	wire := z.Bytes()
	for _, cut := range []int{3, 6, 40, len(wire) / 3, len(wire) / 2, len(wire) - 7} {
		s := &bridgeSession{stream: &gameStream{}}
		first, _, err := s.stream.feed(wire[:cut])
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(s.save(-1))
		if err != nil {
			t.Fatal(err)
		}
		var v savedSession
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		got, _, err := (&Bridge{}).load(v, nil).stream.feed(wire[cut:])
		if err != nil {
			t.Fatalf("cut at %d: %v", cut, err)
		}
		if string(first)+string(got) != text {
			t.Fatalf("cut at %d: %d bytes of %d came through", cut, len(first)+len(got), len(text))
		}
	}
}

func TestHandoffThatCannotStartLeavesTheRelayServing(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	if code, _ := rig.connect(site, tok, "laptop"); code != 0 {
		t.Fatal(code)
	}
	_, games := rig.list(tok)
	if err := rig.b.Handoff("/nonexistent/wpmu", ""); err == nil {
		t.Fatal("a program that is not there was handed over to")
	}
	code, c := rig.attachTo(games[0].ID, tok, "laptop", "")
	if code != 0 {
		t.Fatalf("after a failed restart: %v", code)
	}
	echoes(t, c, "still here\r\n")
}

// fdFiles is an add for HandoffSave that keeps the descriptors the way the client's restart file does.
type fdFiles struct{ files []*os.File }

func (f *fdFiles) add(name string, fd int) int {
	f.files = append(f.files, os.NewFile(uintptr(fd), name))
	return len(f.files) - 1
}

func (f *fdFiles) file(slot int) (*os.File, error) {
	if slot < 0 || slot >= len(f.files) {
		return nil, fmt.Errorf("no slot %d", slot)
	}
	return f.files[slot], nil
}

// A game saved by the client's carrier is found again, by the same id, in a second bridge; the first
// is let go of, so the game is held once (one session, one count toward the caps).
func TestHandoffSaveCarriesAGameToANewBridge(t *testing.T) {
	old := newRig(t, nil)
	old.account("alice", "")
	tok := old.token("alice", nil)
	if code, _ := old.connect(site, tok, "laptop"); code != 0 {
		t.Fatal(code)
	}
	games := old.listAtLeast(tok, 1)
	carried, ends := old.b.HandoffPlan()
	if len(carried) != 1 || len(ends) != 0 || carried[0].Kind != "tcp" {
		t.Fatalf("plan: carried %+v ends %+v", carried, ends)
	}
	var ff fdFiles
	data, _, err := old.b.HandoffSave("42", ff.add)
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckHandoffData(data); err != nil {
		t.Fatal(err)
	}
	var head struct{ Format int }
	if json.Unmarshal(data, &head) != nil || head.Format != 1 {
		t.Fatalf("the handoff format must stay 1: %s", data[:min(len(data), 60)])
	}

	fresh := newRig(t, nil)
	fresh.account("alice", "")
	n, err := fresh.b.HandoffAdopt(data, ff.file)
	if err != nil || n != 1 {
		t.Fatalf("adopt: %d %v", n, err)
	}
	if got := fresh.b.takeDoneCommand(); got != "42" {
		t.Fatalf("the command to report done: %q", got)
	}
	fresh.port = old.port // the same game
	ftok := fresh.token("alice", nil)
	if got := len(fresh.b.Sessions()); got != 1 {
		t.Fatalf("%d sessions in the new bridge, want 1", got)
	}
	code, c := fresh.attachTo(games[0].ID, ftok, "laptop", "")
	if code != 0 {
		t.Fatalf("attach after the restart: %v", code)
	}
	echoes(t, c, "carried over\r\n")
}

// An abandoned restart puts the games back: no second session, none lost, and the game still talks.
func TestHandoffSaveRollbackLeavesNoOrphans(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	if code, _ := rig.connect(site, tok, "laptop"); code != 0 {
		t.Fatal(code)
	}
	games := rig.listAtLeast(tok, 1)
	var ff fdFiles
	_, rollback, err := rig.b.HandoffSave("", ff.add)
	if err != nil {
		t.Fatal(err)
	}
	rollback()
	for _, f := range ff.files {
		f.Close() // the restart's cleanup closes what it was handed
	}
	if got := len(rig.b.Sessions()); got != 1 {
		t.Fatalf("%d sessions after a rollback, want 1", got)
	}
	code, c := rig.attachTo(games[0].ID, tok, "laptop", "")
	if code != 0 {
		t.Fatalf("after a rolled-back restart: %v", code)
	}
	echoes(t, c, "still here\r\n")
}

// A game over TLS is listed as ending, not carried, and leaves a "disconnected" record for the new program.
func TestHandoffPlanListsWhatCannotBeKept(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	if code, _ := rig.connect(site, tok, "laptop"); code != 0 {
		t.Fatal(code)
	}
	games := rig.listAtLeast(tok, 1)
	s := rig.session(t, games[0].ID)
	s.mu.Lock()
	s.target.tls = true
	s.mu.Unlock()
	carried, ends := rig.b.HandoffPlan()
	if len(carried) != 0 || len(ends) != 1 || !strings.Contains(ends[0].Reason, "TLS") {
		t.Fatalf("plan: carried %+v ends %+v", carried, ends)
	}
	var ff fdFiles
	data, rollback, err := rig.b.HandoffSave("", ff.add)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback()
	var st handoffState
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Sessions) != 0 || len(st.Dropped) != 1 || len(ff.files) != 0 {
		t.Fatalf("saved %d games, %d dropped, %d descriptors", len(st.Sessions), len(st.Dropped), len(ff.files))
	}
}

// With a restarter, the administrator's restart goes through it; one that says it cannot falls back
// to the relay's own handoff (here one that cannot start, which is how the test sees the fallback).
func TestRestartCommandGoesThroughTheHostsRestarter(t *testing.T) {
	rig := newRig(t, nil)
	var got string
	rig.b.SetRestarter(func(command string) error { got = command; return nil })
	if err := rig.b.restartWith("/nonexistent/wpmu", "7"); err != nil || got != "7" {
		t.Fatalf("restarter: %q %v", got, err)
	}
	rig.b.SetRestarter(func(string) error { return ErrRestartUnavailable })
	err := rig.b.restartWith("/nonexistent/wpmu", "8")
	if err == nil || errors.Is(err, ErrRestartUnavailable) {
		t.Fatalf("the fallback to the relay's handoff was not tried: %v", err)
	}
}

// A game the relay decompresses itself, saved by the client's carrier half way through a stream and
// adopted by a new bridge, decodes the rest to exactly the original bytes.
func TestHandoffSaveAdoptMidMCCPStreamIsExact(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	if code, _ := rig.connect(site, tok, "laptop"); code != 0 {
		t.Fatal(code)
	}
	rig.listAtLeast(tok, 1)
	text := strings.Repeat("The harbour bell rings twice, and the tide turns.\r\n", 300)
	var z bytes.Buffer
	z.Write([]byte{iac, sb, optMCCP2, iac, se})
	w := zlib.NewWriter(&z)
	for i := 0; i < len(text); i += 997 {
		w.Write([]byte(text[i:min(i+997, len(text))]))
		w.Flush()
	}
	wire := z.Bytes()
	cut := len(wire) / 2
	var s *bridgeSession
	rig.b.mu.Lock()
	for _, x := range rig.b.sessions {
		s = x
	}
	rig.b.mu.Unlock()
	first, _, err := s.stream.feed(wire[:cut])
	if err != nil {
		t.Fatal(err)
	}
	if kind, _ := s.handoffKind(); kind == "" {
		t.Fatal("a relay-decompressed game must be carried")
	}
	var ff fdFiles
	data, _, err := rig.b.HandoffSave("", ff.add)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newRig(t, nil)
	if n, err := fresh.b.HandoffAdopt(data, ff.file); err != nil || n != 1 {
		t.Fatalf("adopt %d %v", n, err)
	}
	var s2 *bridgeSession
	fresh.b.mu.Lock()
	for _, x := range fresh.b.sessions {
		s2 = x
	}
	fresh.b.mu.Unlock()
	rest, _, err := s2.stream.feed(wire[cut:])
	if err != nil {
		t.Fatal(err)
	}
	if string(first)+string(rest) != text {
		t.Fatalf("garbled: %d bytes of %d", len(first)+len(rest), len(text))
	}
}

// A game opened with mccp=1 is relay-owned like any other: the flag is ignored, so it is carried.
func TestMCCPFlagIgnoredSessionIsCarried(t *testing.T) {
	rig := newRig(t, nil)
	rig.account("alice", "")
	tok := rig.token("alice", nil)
	code, c := rig.dialQuery("host=127.0.0.1&port="+strconv.Itoa(rig.port)+"&device=laptop&mccp=1", tok)
	if code != 0 {
		t.Fatal(code)
	}
	echoes(t, c, "plain telnet\r\n")
	rig.listAtLeast(tok, 1)
	var s *bridgeSession
	rig.b.mu.Lock()
	for _, x := range rig.b.sessions {
		s = x
	}
	rig.b.mu.Unlock()
	if s.stream == nil || strings.HasSuffix(s.key, "|mccp") {
		t.Fatal("mccp=1 made a pass-through session")
	}
	carried, ends := rig.b.HandoffPlan()
	if len(carried) != 1 || len(ends) != 0 {
		t.Fatalf("plan: %+v %+v", carried, ends)
	}
	text := strings.Repeat("The harbour bell rings twice, and the tide turns.\r\n", 300)
	var z bytes.Buffer
	z.Write([]byte{iac, sb, optMCCP2, iac, se})
	w := zlib.NewWriter(&z)
	for i := 0; i < len(text); i += 997 {
		w.Write([]byte(text[i:min(i+997, len(text))]))
		w.Flush()
	}
	wire := z.Bytes()
	cut := len(wire) / 2
	first, _, err := s.stream.feed(wire[:cut])
	if err != nil {
		t.Fatal(err)
	}
	var ff fdFiles
	data, _, err := rig.b.HandoffSave("", ff.add)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newRig(t, nil)
	if n, err := fresh.b.HandoffAdopt(data, ff.file); err != nil || n != 1 {
		t.Fatalf("adopt %d %v", n, err)
	}
	var s2 *bridgeSession
	fresh.b.mu.Lock()
	for _, x := range fresh.b.sessions {
		s2 = x
	}
	fresh.b.mu.Unlock()
	rest, _, err := s2.stream.feed(wire[cut:])
	if err != nil || string(first)+string(rest) != text {
		t.Fatalf("garbled: %d of %d, %v", len(first)+len(rest), len(text), err)
	}
}
