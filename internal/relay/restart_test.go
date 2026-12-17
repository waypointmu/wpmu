// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build unix

package relay

import (
	"bytes"
	"compress/zlib"
	"encoding/json"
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
