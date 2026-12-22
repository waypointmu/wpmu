// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build unix

package relay

// Saving a session for the next program (restart.go) exists only where the program can replace itself in place.

import (
	"encoding/json"
	"testing"
)

func TestFanoutSavedSessionCarriesNoHeads(t *testing.T) {
	rig, g, tok := newFanRig(t)
	a, o, sid := twoHeads(t, rig, g, tok, "observe=1&hid=o")
	_, _ = a, o
	g.say(t, "x\r\n")
	a.output(t, "x")
	s := rig.session(t, sid)
	v := s.save(0)
	if v.Heads != 0 || !v.HasHist {
		t.Fatalf("%+v", v)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var back savedSession
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.HistBase != 0 || string(back.Hist) != "x\r\n" {
		t.Fatalf("%+v", back)
	}
}
