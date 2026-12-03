// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// gmcprecord.go: a debugging recorder. With $WPMU_GMCP_RECORD set to a file name, every GMCP message
// received from or sent to a game, and every text line received, is appended to that file as one
// JSON object per line (ndjson). testdata/cmcp holds sessions recorded this way, replayed by the
// CMCP parity test.

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

// RecordEntry is one line of a recording.
type RecordEntry struct {
	T     int64  `json:"t"`              // milliseconds since the recording started
	World string `json:"world"`          // the world it belongs to
	Dir   string `json:"dir"`            // "in" (from the game), "out" (to the game)
	Kind  string `json:"kind"`           // "gmcp" or "text"
	Pkg   string `json:"pkg,omitempty"`  // the GMCP package
	Data  string `json:"data,omitempty"` // the GMCP body (JSON text) or the text line
}

type gmcpRecorder struct {
	mu    sync.Mutex
	f     *os.File
	enc   *json.Encoder
	start time.Time
}

var recorder = sync.OnceValue(func() *gmcpRecorder {
	name := os.Getenv("WPMU_GMCP_RECORD")
	if name == "" {
		return nil
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil
	}
	return &gmcpRecorder{f: f, enc: json.NewEncoder(f), start: time.Now()}
})

// record appends one entry when $WPMU_GMCP_RECORD is set; it is cheap when it is not.
func record(world, dir, kind, pkg, data string) {
	r := recorder()
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_ = r.enc.Encode(RecordEntry{T: time.Since(r.start).Milliseconds(), World: world, Dir: dir, Kind: kind, Pkg: pkg, Data: data})
}

// recordOut records a GMCP message about to be sent.
func recordOut(world, pkg string, value any) {
	if recorder() == nil {
		return
	}
	var data string
	switch v := value.(type) {
	case nil:
	case string:
		data = v
	case json.RawMessage:
		data = string(v)
	case []byte:
		data = string(v)
	default:
		b, _ := json.Marshal(v)
		data = string(b)
	}
	record(world, "out", "gmcp", pkg, data)
}
