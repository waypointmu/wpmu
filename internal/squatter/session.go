// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package squatter

import (
	"encoding/json"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/swp/scrollback"
	"github.com/waypointmu/waypointmu/swp/wire"
)

// maskedEcho replaces echoed text while the game has asked for no echo (password prompts).
const maskedEcho = "********"

// maxStateKeys bounds the GMCP/MSDP snapshot.
const maxStateKeys = 1024

func nowMs() int64 { return time.Now().UnixMilli() }

// session mirrors one gtf connection: the squatter keeps its scrollback, gtf is the source of
// truth for everything else.
type session struct {
	s     *Squatter
	id    string
	store *scrollback.Store

	mu          sync.Mutex
	world       string
	ord         int    // 2.. for a further session of the same world (see SessionMeta.Ordinal)
	worldID     string // the holder's record id of the world (feature "ids"); "" when none
	temp        bool   // that record is a temp one
	host        string
	port        int
	tls         bool
	state       string
	startedAt   int64
	endedAt     int64
	endReason   string
	endDetail   string
	lastText    string
	remoteEcho  bool
	gameType    string // the holder's game type for this connection (client/gametype.go) and its source
	gameTypeSrc string
	acks        map[string]uint64
	attached    map[uint64]wire.Peer
	gmcpLatest  map[string]json.RawMessage
	msdpLatest  map[string]any
	closed      bool
}

// SessionMeta describes a connection when the squatter first hears of it.
type SessionMeta struct {
	World     string
	WorldID   string // the engine's record id of the world ("" when it keeps none)
	Temp      bool   // the world is a temp record
	Host      string
	Port      int
	TLS       bool
	StartedAt int64 // unix ms (0 = now)
	State     string
	// Ordinal is 2.. for a further session of a world that already has one (a fresh connect); it
	// shows in the session's name as "<world> (N)". 0 and 1 are the world's first session.
	Ordinal int `json:"ordinal,omitempty"`
}

func (s *Squatter) newSession(id string, m SessionMeta, ring int) (*session, error) {
	st, err := scrollback.New(scrollback.Options{RingSize: ring})
	if err != nil {
		return nil, err
	}
	if m.StartedAt == 0 {
		m.StartedAt = nowMs()
	}
	if m.State == "" {
		m.State = proto.StateConnecting
	}
	return &session{s: s, id: id, store: st, world: m.World, ord: m.Ordinal, worldID: m.WorldID, temp: m.Temp, host: m.Host, port: m.Port, tls: m.TLS, state: m.State,
		startedAt: m.StartedAt, acks: map[string]uint64{}, attached: map[uint64]wire.Peer{},
		gmcpLatest: map[string]json.RawMessage{}, msdpLatest: map[string]any{}}, nil
}

// SessionOpened registers a connection and returns its session id ("" when the squatter is off).
func (s *Squatter) SessionOpened(m SessionMeta) string {
	if !s.active.Load() {
		return ""
	}
	s.mu.Lock()
	s.serial++
	id := fmt.Sprintf("g%s-%d", strconv.FormatInt(nowMs(), 36), s.serial)
	ss, err := s.newSession(id, m, s.cfg.Scrollback)
	if err != nil {
		s.mu.Unlock()
		return ""
	}
	s.sessions[id] = ss
	s.order = append(s.order, id)
	// bound the registry: forget the oldest ended sessions first
	for len(s.order) > s.cfg.MaxSessions {
		victim := ""
		for _, oid := range s.order {
			if o := s.sessions[oid]; o != nil && o != ss && o.endedState() {
				victim = oid
				break
			}
		}
		if victim == "" {
			break
		}
		s.removeLocked(victim)
	}
	s.mu.Unlock()
	ss.mu.Lock()
	ss.broadcastLocked()
	ss.mu.Unlock()
	s.scriptsChanged()
	return id
}

func (ss *session) endedState() bool {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	return ss.state == proto.StateEnded
}

// removeLocked forgets a session (Squatter.mu held) and tells the clients.
func (s *Squatter) removeLocked(id string) {
	ss := s.sessions[id]
	delete(s.sessions, id)
	for i, o := range s.order {
		if o == id {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
	if ss != nil {
		ss.close()
		for _, p := range s.peerList() {
			p.Send(removedMsg(id))
		}
	}
}

func removedMsg(id string) map[string]any {
	return map[string]any{"v": proto.Version, "t": wire.TSessionRemoved, "session": id}
}

func (s *Squatter) session(id string) *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessions[id]
}

func (s *Squatter) sessionList() []*session {
	s.mu.Lock()
	out := make([]*session, 0, len(s.order))
	for _, id := range s.order {
		if ss := s.sessions[id]; ss != nil {
			out = append(out, ss)
		}
	}
	s.mu.Unlock()
	return out
}

// NumSessions is the number of sessions held.
func (s *Squatter) NumSessions() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sessions)
}

// SessionConnected says the connection was established.
func (s *Squatter) SessionConnected(id string) {
	if ss := s.session(id); ss != nil {
		ss.update(func() { ss.state = proto.StateConnected })
	}
}

// SessionEnded says the connection ended. reason is a proto.End* constant.
func (s *Squatter) SessionEnded(id, reason, detail string) {
	ss := s.session(id)
	if ss == nil {
		return
	}
	ss.update(func() {
		if ss.state == proto.StateEnded {
			return
		}
		ss.state, ss.endedAt, ss.endReason, ss.endDetail, ss.remoteEcho = proto.StateEnded, nowMs(), reason, detail, false
	})
}

// SetRemoteEcho says whether the game asked the client not to echo (password prompt).
func (s *Squatter) SetRemoteEcho(id string, on bool) {
	if ss := s.session(id); ss != nil {
		ss.update(func() { ss.remoteEcho = on })
	}
}

// SetGameType tells a session its connection's game type and what decided it (session.GameType's Type
// and Source; "" for none). Attached displays learn a change at once with session.state.
func (s *Squatter) SetGameType(id, typ, source string) {
	if ss := s.session(id); ss != nil {
		ss.mu.Lock()
		defer ss.mu.Unlock()
		if ss.closed || (ss.gameType == typ && ss.gameTypeSrc == source) {
			return
		}
		ss.gameType, ss.gameTypeSrc = typ, source
		ss.broadcastLocked()
	}
}

// RenameSession gives a session its world's new name (the world was renamed while connected):
// every attached display is told at once with session.state, keeping its attachment, and later
// infos, handoffs and reconnects use the new name.
func (s *Squatter) RenameSession(id, world string) {
	ss := s.session(id)
	if ss == nil {
		return
	}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.closed || ss.world == world {
		return
	}
	ss.world = world
	ss.broadcastLocked()
}

// name is what the session is called in lists: the world's name, "world (N)" for a further one.
func (ss *session) name() string {
	if ss.ord > 1 {
		return fmt.Sprintf("%s (%d)", ss.world, ss.ord)
	}
	return ss.world
}

func (ss *session) update(f func()) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.closed {
		return
	}
	type key struct {
		state, reason, detail string
		ended                 int64
		echo                  bool
	}
	k := func() key { return key{ss.state, ss.endReason, ss.endDetail, ss.endedAt, ss.remoteEcho} }
	before := k()
	f()
	if k() != before {
		ss.broadcastLocked()
	}
}

func (ss *session) infoLocked(device string) proto.SessionInfo {
	first, last := ss.store.Bounds()
	var unread uint64
	if ack := ss.acks[device]; last > ack {
		unread = last - ack
	}
	return proto.SessionInfo{ID: ss.id, Name: ss.name(), WorldID: ss.worldID, Temp: ss.temp, Host: ss.host, Port: ss.port, TLS: ss.tls, State: ss.state,
		StartedAt: ss.startedAt, FirstSeq: first, LastSeq: last, Unread: unread, Attached: len(ss.attached),
		RemoteEcho: ss.remoteEcho, EndedAt: ss.endedAt, EndReason: ss.endReason, EndDetail: ss.endDetail, LastText: ss.lastText,
		GameType: ss.gameType, GameTypeSource: ss.gameTypeSrc,
		TF: &proto.TFInfo{World: ss.world, Fg: ss.s.isLocalView(ss.id), Input: wire.ModeBoth, Automation: wire.ModeTF}}
}

// gateIDs removes the record-id fields from a session frame for a peer that did not agree feature "ids".
func gateIDs(p wire.Peer, in proto.SessionInfo) proto.SessionInfo {
	if !wire.AgreedIDs(p) {
		in.WorldID, in.Temp = "", false
	}
	return in
}

// SetSessionWorld records the world record a session is (id and temp flag) and tells the peers when it changed.
func (s *Squatter) SetSessionWorld(id, worldID string, temp bool) {
	ss := s.session(id)
	if ss == nil {
		return
	}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.closed || ss.worldID == worldID && ss.temp == temp {
		return
	}
	ss.worldID, ss.temp = worldID, temp
	ss.broadcastLocked()
}

func (ss *session) info(device string) proto.SessionInfo {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	return ss.infoLocked(device)
}

func (ss *session) broadcastLocked() {
	for _, p := range ss.s.peerList() {
		p.Send(wire.SessionMsg{V: proto.Version, T: wire.TSessionState, Session: gateIDs(p, ss.infoLocked(p.DeviceID()))})
	}
}

func (ss *session) appendLocked(e scrollback.Entry) {
	seq, err := ss.store.Append(e)
	if err != nil {
		return
	}
	switch {
	case e.Line != nil:
		e.Line.Seq = seq
	case e.Gmcp != nil:
		e.Gmcp.Seq = seq
	case e.Msdp != nil:
		e.Msdp.Seq = seq
	case e.Control != nil:
		e.Control.Seq = seq
	}
	raw, err := entryJSON(e, true)
	if err != nil {
		return
	}
	plain := raw
	if e.Line != nil && e.Line.Author != "" {
		if plain, err = entryJSON(e, false); err != nil {
			return
		}
	}
	for _, p := range ss.attached {
		if e.Control != nil { // a control record goes only to a peer that agreed feature notices
			if wire.AgreedNotices(p) {
				p.SendRaw(raw)
			}
			continue
		}
		if ss.s.peerHasFeature(p, FeatAuthor) {
			p.SendRaw(raw)
		} else {
			p.SendRaw(plain)
		}
	}
}

// entryJSON marshals a scrollback entry; without ext the gtf-only "author" member is left out, so
// a peer that did not negotiate the extension sees exactly the entries it always saw.
func entryJSON(e scrollback.Entry, ext bool) ([]byte, error) {
	if !ext && e.Line != nil && e.Line.Author != "" {
		l := *e.Line
		l.Author = ""
		e.Line = &l
	}
	return json.Marshal(e)
}

// peerHasFeature reports whether p negotiated the gtf extension with the given feature.
func (s *Squatter) peerHasFeature(p wire.Peer, f string) bool {
	s.pmu.Lock()
	defer s.pmu.Unlock()
	if pi := s.peers[p.ID()]; pi != nil {
		return pi.gtf.has(f)
	}
	return false
}

// authorOf names who sent an echoed line: "local" for gtf's own terminal or a script, else the
// device's name.
func (s *Squatter) authorOf(origin string) string {
	if origin == "" || origin == "tf" {
		return "local"
	}
	s.pmu.Lock()
	defer s.pmu.Unlock()
	for _, pi := range s.peers {
		if pi.p.DeviceID() == origin {
			return pi.p.DeviceName()
		}
	}
	return origin
}

// Line records one line shown in the session's world: kind is proto.KindGame, KindEcho or
// KindSystem; spans carry what gtf displays after its triggers and highlights ran; origin
// says who sent an echoed line ("tf" for the local user, else a device id).
func (s *Squatter) Line(id, kind string, spans []proto.Span, prompt bool, origin string) {
	if id == "" || !s.active.Load() {
		return
	}
	ss := s.session(id)
	if ss == nil {
		return
	}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.closed {
		return
	}
	if kind == proto.KindEcho && ss.remoteEcho && len(spans) > 0 {
		spans = []proto.Span{{S: maskedEcho}}
	}
	for i := range spans {
		spans[i].S = strings.ToValidUTF8(spans[i].S, "�")
	}
	l := proto.Line{V: proto.Version, T: proto.TLine, Session: ss.id, Ts: nowMs(), Kind: kind, Spans: spans, Prompt: prompt}
	if spans == nil {
		l.Spans = []proto.Span{}
	}
	if kind == proto.KindEcho {
		l.Origin = origin
		l.Author = ss.s.authorOf(origin)
	}
	if kind == proto.KindGame && !prompt {
		if t := strings.TrimSpace(plain(spans)); t != "" {
			ss.lastText = t
		}
	}
	ss.appendLocked(scrollback.LineEntry(l))
}

func plain(spans []proto.Span) string {
	var b strings.Builder
	for _, sp := range spans {
		b.WriteString(sp.S)
	}
	return b.String()
}

// Gmcp records a GMCP message from the game (data is the JSON text, "" when absent).
func (s *Squatter) Gmcp(id, pkg, data string) {
	ss := s.session(id)
	if ss == nil || !s.active.Load() {
		return
	}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.closed {
		return
	}
	raw := json.RawMessage("null")
	if d := strings.TrimSpace(strings.ToValidUTF8(data, "")); d != "" && json.Valid([]byte(d)) {
		raw = json.RawMessage(d)
	}
	pkg = strings.ToValidUTF8(pkg, "")
	if _, known := ss.gmcpLatest[pkg]; known || len(ss.gmcpLatest) < maxStateKeys {
		ss.gmcpLatest[pkg] = raw
	}
	ss.appendLocked(scrollback.GmcpEntry(proto.GmcpMsg{V: proto.Version, T: proto.TGmcp, Session: ss.id, Ts: nowMs(), Package: pkg, Data: raw}))
}

// Msdp records an MSDP variable from the game (strings, []any, map[string]any, float64, bool).
func (s *Squatter) Msdp(id, name string, value any) {
	ss := s.session(id)
	if ss == nil || !s.active.Load() {
		return
	}
	vars := map[string]any{strings.ToValidUTF8(name, "�"): sanitize(value)}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.closed {
		return
	}
	for k, v := range vars {
		if _, known := ss.msdpLatest[k]; known || len(ss.msdpLatest) < maxStateKeys {
			ss.msdpLatest[k] = v
		}
	}
	ss.appendLocked(scrollback.MsdpEntry(proto.MsdpMsg{V: proto.Version, T: proto.TMsdp, Session: ss.id, Ts: nowMs(), Vars: vars}))
}

func sanitize(x any) any {
	switch t := x.(type) {
	case string:
		return strings.ToValidUTF8(t, "�")
	case []any:
		out := make([]any, len(t))
		for i := range t {
			out[i] = sanitize(t[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[strings.ToValidUTF8(k, "�")] = sanitize(e)
		}
		return out
	}
	return x
}

func (ss *session) snapshotLocked(reqID string) wire.StateMsg {
	_, last := ss.store.Bounds()
	m := wire.StateMsg{V: proto.Version, T: wire.TState, ReqID: reqID, Session: ss.id, AsOf: last,
		Gmcp: make(map[string]json.RawMessage, len(ss.gmcpLatest)), Msdp: make(map[string]any, len(ss.msdpLatest))}
	maps.Copy(m.Gmcp, ss.gmcpLatest)
	maps.Copy(m.Msdp, ss.msdpLatest)
	return m
}

// attach follows docs/PROTOCOL.md 5.1: attached, backlog*, then live entries with no gap or duplicate.
func (ss *session) attach(p wire.Peer, req wire.AttachReq) error {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	var since uint64
	if req.Since != nil {
		since = *req.Since
	}
	max := req.MaxBacklog
	if max <= 0 {
		max = wire.DefaultBacklog
	}
	if max > wire.MaxBacklog {
		max = wire.MaxBacklog
	}
	rp, err := ss.store.Replay(since, req.Since != nil, max)
	if err != nil {
		return fmt.Errorf("replay: %w", err)
	}
	var gap *wire.Gap
	if rp.Gap != nil {
		gap = &wire.Gap{Missed: rp.Gap.Missed}
	}
	p.Send(wire.AttachedMsg{V: proto.Version, T: wire.TAttached, ReqID: req.ID, Session: ss.id, FirstSeq: rp.FirstSeq, LastSeq: rp.LastSeq,
		ReplayFrom: rp.ReplayFrom, Gap: gap})
	frame := make([]json.RawMessage, 0, wire.BacklogChunk)
	size := 0
	flush := func(done bool) {
		p.Send(wire.BacklogMsg{V: proto.Version, T: wire.TBacklog, Session: ss.id, Entries: frame, Done: done})
		frame, size = make([]json.RawMessage, 0, wire.BacklogChunk), 0
	}
	ext := ss.s.peerHasFeature(p, FeatAuthor)
	for _, e := range rp.Entries {
		raw, err := entryJSON(e, ext)
		if err != nil {
			continue
		}
		frame = append(frame, raw)
		size += len(raw)
		if len(frame) >= wire.BacklogChunk || size >= wire.BacklogChunkBytes {
			flush(false)
		}
	}
	flush(true)
	if len(ss.gmcpLatest) > 0 || len(ss.msdpLatest) > 0 {
		p.Send(ss.snapshotLocked("")) // after the backlog, before any live entry
	}
	ss.attached[p.ID()] = p
	ss.broadcastLocked()
	return nil
}

func (ss *session) detach(p wire.Peer) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if _, ok := ss.attached[p.ID()]; !ok {
		return
	}
	delete(ss.attached, p.ID())
	ss.broadcastLocked()
}

func (ss *session) ack(device string, seq uint64) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if _, last := ss.store.Bounds(); seq > last {
		seq = last
	}
	if seq > ss.acks[device] {
		ss.acks[device] = seq
	}
}

func (ss *session) close() {
	ss.mu.Lock()
	ss.closed = true
	ss.mu.Unlock()
	_ = ss.store.Close()
}
