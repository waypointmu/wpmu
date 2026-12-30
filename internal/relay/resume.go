// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"net/url"
	"strconv"
)

// Resume from a position, for a client that asks with &resume=1 (the old kind of window). A client
// that does not ask gets exactly what it always got.
//
// Before the bytes a client has not seen, or has seen already and is sent again, the relay says so
// in a text frame, so that nothing in them is taken for something that is happening now:
//
//	{"type":"replay","kind":"history","bytes":N,"from":F,"to":T,"oob":K,"gap":false}
//	{"type":"replay","kind":"state","bytes":N}
//
// The next N bytes of binary frames are the replay. "history" is sent once per attach, even with
// N 0: it says where the stream that follows stands. T is the offset, in the game's text without
// its telnet commands (history.text), of the first byte after the replay, and K the number of the
// last out-of-band message in or before it; the client counts both on from there and gives them back
// as &from= and &oob= on its next attach. T is -1 where the relay keeps no history (a guest). "gap"
// says that something between the client's position and T could not be given. "state" marks the
// remembered GMCP state (replayState).
//
// history.text has no telnet in it, so the GMCP and MSDP messages (and GA/EOR prompt marks) are
// kept beside it, each with the text offset it came at, and put back between the lines.

const (
	maxOOBBytes = 128 << 10
	maxOOBItems = 4096
	maxOOBItem  = 32 << 10

	optMSDPByte = 69
	cmdGA       = 249
	cmdEOR      = 239
)

// oobItem is one out-of-band message of the game's stream: its whole telnet sequence.
type oobItem struct {
	At   int64 // the text offset it came at
	Data []byte
}

// oobLog is the recent out-of-band messages of a game, numbered from 1 in the order they came.
type oobLog struct {
	items []oobItem
	size  int
	seq   int64  // the number of the last message
	cur   []byte // the subnegotiation being read
}

// first is the number of the oldest message still kept (seq+1 when none is).
func (l *oobLog) first() int64 { return l.seq - int64(len(l.items)) + 1 }

func (l *oobLog) add(at int64, data []byte) {
	l.seq++
	l.items = append(l.items, oobItem{At: at, Data: data})
	l.size += len(data)
	n := 0
	for n < len(l.items) && (l.size > maxOOBBytes || len(l.items)-n > maxOOBItems) {
		l.size -= len(l.items[n].Data)
		n++
	}
	if n > 0 {
		l.items = append([]oobItem(nil), l.items[n:]...)
	}
}

// sub collects a byte of a subnegotiation; done says IAC SE has just ended it.
func (l *oobLog) sub(c byte, done bool, at int64) {
	if len(l.cur) == 0 {
		return
	}
	if len(l.cur) > maxOOBItem {
		if done {
			// too long to keep, and still counted, as the client counts it: an empty item holds
			// its number, and the others stay
			if l.cur[2] == optGMCPByte || l.cur[2] == optMSDPByte {
				l.add(at, nil)
			}
			l.cur = nil
		}
		return
	}
	l.cur = append(l.cur, c)
	if !done {
		return
	}
	if len(l.cur) > 4 && (l.cur[2] == optGMCPByte || l.cur[2] == optMSDPByte) {
		l.add(at, l.cur)
	}
	l.cur = nil
}

const optGMCPByte = 201

// streamCount is how much of each kind of position p holds: its text bytes and its messages.
func streamCount(p []byte) (text, oob int64) {
	h := &history{}
	h.feed(p)
	return h.total(), h.oob.seq
}

// resumeQuery is what a client's address says about resuming.
func resumeQuery(q url.Values) (resume bool, from, oob int64) {
	from = -1
	if q.Get("resume") != "1" {
		return false, from, 0
	}
	if v, err := strconv.ParseInt(q.Get("from"), 10, 64); err == nil && v >= 0 {
		from = v
		oob, _ = strconv.ParseInt(q.Get("oob"), 10, 64)
	}
	return true, from, oob
}

// resumeFrame is the "replay" frame of kind history.
type resumeFrame struct {
	Type  string `json:"type"`
	Kind  string `json:"kind"`
	Bytes int    `json:"bytes"`
	From  int64  `json:"from"`
	To    int64  `json:"to"`
	OOB   int64  `json:"oob"`
	Gap   bool   `json:"gap,omitempty"`
}

// replayFromLocked is what a client that has seen the text up to from and the messages up to k has
// not: the text after from with the later messages in their places. pre and preStart are text the
// spill holds from before the memory tail (preStart -1: none). s.mu is held.
func (s *bridgeSession) replayFromLocked(pre []byte, preStart, from, k int64) ([]byte, resumeFrame) {
	h := s.hist
	end := h.total()
	out := resumeFrame{Type: "replay", Kind: "history", To: end, OOB: h.oob.seq}
	// a client with no position has seen none of it: it is given what there is, and nothing it was
	// counting on is missing
	fresh := from < 0
	if fresh {
		from, k = h.base, h.oob.first()-1
	}
	if from > end {
		from = end
	}
	var older []byte
	if from < h.base {
		if preStart >= 0 && preStart <= h.base && preStart+int64(len(pre)) >= h.base {
			at := max(from, preStart)
			older = pre[at-preStart : h.base-preStart]
			out.Gap = at > from
			from = at
		} else {
			from, out.Gap = h.base, true
		}
	}
	out.From = from
	if k < 0 || k > h.oob.seq {
		// a count from before the relay knew it (a restart): what it kept since is all there is
		k, out.Gap = 0, true
	}
	if !fresh && k+1 < h.oob.first() {
		out.Gap = true
	}

	// the text, from "from" to end, is older then h.text's tail
	var data []byte
	at := from
	upTo := func(x int64) {
		x = min(max(x, at), end)
		if at < h.base {
			n := min(x, h.base)
			data = append(data, older[at-(h.base-int64(len(older))):n-(h.base-int64(len(older)))]...)
			at = n
		}
		if x > at {
			data = append(data, h.text[at-h.base:x-h.base]...)
			at = x
		}
	}
	for i, m := range h.oob.items {
		if h.oob.first()+int64(i) <= k {
			continue
		}
		if len(m.Data) == 0 { // one that was too long to keep
			out.Gap = out.Gap || !fresh
			continue
		}
		upTo(m.At)
		data = append(data, m.Data...)
	}
	upTo(end)
	out.Bytes = len(data)
	return data, out
}
