// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

// Event is one relay event for the audit log: a connection made, resumed or refused, and whether
// the player's address was passed on. The device is its hash, never the raw id, and the address is
// present only where an operator needs it. Stored as JSON lines, one event per line.
type Event struct {
	Time    time.Time `json:"time"`
	Kind    string    `json:"kind"` // connected, resumed, dial_failed
	IP      string    `json:"ip,omitempty"`
	Device  string    `json:"device,omitempty"` // DeviceHash
	User    string    `json:"user,omitempty"`
	Host    string    `json:"host,omitempty"`
	Port    int       `json:"port,omitempty"`
	TLS     bool      `json:"tls,omitempty"`
	Forward string    `json:"forward,omitempty"` // off, proxy1, proxy2 or xff: how the address was passed on
	Detail  string    `json:"detail,omitempty"`
}

// EventSink receives relay events. The file sink below is the first; a database sink for user
// administration and logs implements the same method.
type EventSink interface {
	Record(e Event) error
}

// jsonlSink appends events to a file, created 0600 because the log holds player addresses.
type jsonlSink struct {
	mu  sync.Mutex
	f   *os.File
	enc *json.Encoder
}

// OpenEventLog opens (or creates) the JSON-lines event log at path.
func OpenEventLog(path string) (EventSink, error) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &jsonlSink{f: f, enc: json.NewEncoder(f)}, nil
}

func (s *jsonlSink) Record(e Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enc.Encode(e)
}

// Close flushes nothing extra (writes are unbuffered) and releases the file.
func (s *jsonlSink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.f.Close()
}

// record sends an event to the sink, if one is set. A failed write is logged, never dropped silently.
func (b *Bridge) record(e Event) {
	b.mu.Lock()
	sink := b.events
	b.mu.Unlock()
	if sink == nil {
		return
	}
	e.Time = time.Now().UTC()
	if err := sink.Record(e); err != nil {
		b.log.Warn("relay: event log write failed", "kind", e.Kind, "err", err)
	}
}

// SetEventSink sends relay events to s (nil turns them off).
func (b *Bridge) SetEventSink(s EventSink) {
	b.mu.Lock()
	b.events = s
	b.mu.Unlock()
}
