// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

// Event is one relay event for the audit log: a connection made, resumed, refused or ended, and
// whether the player's address was passed on. A game session has a random id, which its connected,
// resumed and disconnected events share. No event holds typed text, game output, passwords or tokens. The device is its hash, never the raw id, and the address is
// present only where an operator needs it. Stored as JSON lines, one event per line.
type Event struct {
	Time    time.Time `json:"time"`
	Kind    string    `json:"kind"` // connected, resumed, disconnected, dial_failed, lost (a game the relay held when it stopped without carrying it over), ...
	IP      string    `json:"ip,omitempty"`
	Device  string    `json:"device,omitempty"` // DeviceHash
	User    string    `json:"user,omitempty"`
	Host    string    `json:"host,omitempty"`
	Port    int       `json:"port,omitempty"`
	TLS     bool      `json:"tls,omitempty"`
	Forward string    `json:"forward,omitempty"` // off, proxy1, proxy2 or xff: how the address was passed on
	Detail  string    `json:"detail,omitempty"`
	Session string    `json:"session,omitempty"`    // the game session's random id
	Game    string    `json:"game_addr,omitempty"`  // the address that was dialed: the game's resolved IP:port
	Local   string    `json:"local_addr,omitempty"` // this end of the connection to the game
	Public  string    `json:"public_ip,omitempty"`  // connected, disconnected: the address games see this relay as, if configured
	Seconds int64     `json:"seconds,omitempty"`    // disconnected: how long the session lasted
	Reason  string    `json:"reason,omitempty"`     // disconnected: why it ended
	Offset  int64     `json:"offset,omitempty"`     // lost: the last history offset the relay had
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
func (b *Bridge) record(e Event) { b.recordOK(e) }

// recordOK is record that says whether a sink took the event.
func (b *Bridge) recordOK(e Event) bool {
	if b.uploads != nil && e.Kind == "resumed" {
		b.uploads.noteResumed(e.Session) // a resume counts as a reference to the data layer's copy
	}
	b.mu.Lock()
	sink := b.events
	b.mu.Unlock()
	if sink == nil {
		return false
	}
	e.Time = time.Now().UTC()
	if e.Kind == "connected" || e.Kind == "disconnected" {
		e.Public = b.cfg.PublicIP
	}
	if err := sink.Record(e); err != nil {
		b.log.Warn("relay: event log write failed", "kind", e.Kind, "err", err)
		return false
	}
	return true
}

// SetEventSink sends relay events to s (nil turns them off).
func (b *Bridge) SetEventSink(s EventSink) {
	b.mu.Lock()
	b.events = s
	b.mu.Unlock()
	if s != nil && b.spills != nil {
		b.spills.announcePending() // 'lost' events of a crash found at start, before the sink was set
	}
}
