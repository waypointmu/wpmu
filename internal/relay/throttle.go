// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Failed sign-ins allowed from one address within the window before more are refused.
const (
	maxAuthFailures = 10
	authWindow      = 5 * time.Minute
)

// throttle counts failed sign-ins (player and administrator) by client address.
type throttle struct {
	mu    sync.Mutex
	now   func() time.Time // swapped in tests
	fails map[string][]time.Time
}

func (t *throttle) clock() time.Time {
	if t.now != nil {
		return t.now()
	}
	return time.Now()
}

func (t *throttle) recent(ip string) []time.Time {
	cut := t.clock().Add(-authWindow)
	list := t.fails[ip]
	for len(list) > 0 && !list[0].After(cut) {
		list = list[1:]
	}
	if len(list) == 0 {
		delete(t.fails, ip)
	} else {
		t.fails[ip] = list
	}
	return list
}

// refuse answers 429 and reports true when the address has failed too often.
func (t *throttle) refuse(w http.ResponseWriter, ip string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	list := t.recent(ip)
	if len(list) < maxAuthFailures {
		return false
	}
	wait := int(list[0].Add(authWindow).Sub(t.clock()).Seconds()) + 1
	w.Header().Set("Retry-After", strconv.Itoa(wait))
	http.Error(w, "too many failed sign-ins; try again later", http.StatusTooManyRequests)
	return true
}

// failed records one wrong password from the address.
func (t *throttle) failed(ip string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.fails == nil {
		t.fails = map[string][]time.Time{}
	}
	for other := range t.fails {
		t.recent(other) // drop what has aged out, so the map stays small
	}
	t.fails[ip] = append(t.recent(ip), t.clock())
}
