// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package registry

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

// Kind is what kind of session a record is.
type Kind uint8

const (
	// KindEngine is a session of this wpmu: the engine parses its lines and it has a screen.
	KindEngine Kind = iota
	// KindAttached is a session of another engine this wpmu is a head of (/attach).
	KindAttached
	// KindPipe is a session of the multi-user bridge: it forwards bytes, has no screen, and is
	// read-only here. No script can foreground, send to or disconnect it.
	KindPipe
)

func (k Kind) String() string {
	switch k {
	case KindAttached:
		return "attached"
	case KindPipe:
		return "pipe"
	}
	return "engine"
}

// SockName is the name a session of world with ordinal ord goes by: the world's own name for the
// first, "world#N" for the others (the engine's name#N addressing and its per-socket state key).
func SockName(world string, ord int) string {
	if ord > 1 {
		return fmt.Sprintf("%s#%d", world, ord)
	}
	return world
}

// DefaultLabel is a session's label when nothing else was set: "world (N)" for the Nth session.
func DefaultLabel(world string, ord int) string {
	if ord > 1 {
		return fmt.Sprintf("%s (%d)", world, ord)
	}
	return world
}

// Fold is the one case-folding function for names: the engine looks worlds up with it.
func Fold(s string) string { return strings.ToLower(s) }

// Rec is one session.
type Rec[T comparable] struct {
	ID      string // immutable, minted here, never a name
	WorldID string // the world record's id; "" with Bare, or while the engine has not minted ids
	Bare    bool   // explicitly no world record (an attached world, a quick connect)
	Name    string // the session's name: the TF world name, or "world#N" for the Nth session of a world (SockName)
	World   string // the world record's name ("" = Name): several sessions may share one record
	Ordinal int    // 1 for the first session of a world, 2.. for the others (0 = not numbered: one session per world)
	Label   string // what lists show ("" = the world's name; "world (N)" for an Ordinal above 1)
	Address string // host:port, with " tls" appended for TLS
	Kind    Kind
	SquatID string // the squatter's session id ("" when none)
	Key     string // the script key ("host:port @relay") of an attached session
	Owner   string // pipe rows: who owns the session
	Holder  string // pipe rows and attached sessions: which holder keeps it
	Remote  string // attached sessions: the holder's own session id
	State   string // pipe rows: the state text; engine rows are read through Funcs.State
	Since   time.Time
	Obj     T // the client's session object (zero for pipe rows)

	dead bool // removed from the registry
}

// Funcs are the parts of the client's session object the registry reads.
type Funcs[T any] struct {
	// State names the session's state ("connected", "dead", ...); nil leaves it empty.
	State func(T) string
	// Ended says the session is dead (its socket is gone); nil means never.
	Ended func(T) bool
}

// Registry owns the sessions, their screens, the foreground, the world index and the stores.
// It is used from one goroutine (the client's loop), like the maps it replaces.
type Registry[T comparable, S any] struct {
	Funcs Funcs[T]

	recs    []*Rec[T] // creation order
	byID    map[string]*Rec[T]
	byObj   map[T]*Rec[T]
	byName  map[string]*Rec[T] // exact name
	byFold  map[string]*Rec[T] // folded name
	byKey   map[string]*Rec[T] // script key (the attach alias)
	bySquat map[string]*Rec[T]
	byRem   map[string]*Rec[T] // holder + "\x00" + the holder's session id
	fg      T
	screens map[string]S
	pipes   []*Rec[T]

	worlds []World
	stores []Store
	mint   uint64
	epoch  int64
}

var seq atomic.Uint64

// New makes an empty registry.
func New[T comparable, S any]() *Registry[T, S] {
	return &Registry[T, S]{
		byID: map[string]*Rec[T]{}, byObj: map[T]*Rec[T]{}, byName: map[string]*Rec[T]{},
		byFold: map[string]*Rec[T]{}, byKey: map[string]*Rec[T]{}, bySquat: map[string]*Rec[T]{}, byRem: map[string]*Rec[T]{},
		screens: map[string]S{}, epoch: time.Now().UnixNano(),
	}
}

func (r *Registry[T, S]) newID() string {
	r.mint++
	return fmt.Sprintf("s%x-%d", r.epoch&0xffffff, seq.Add(1))
}

func (r *Registry[T, S]) index(rec *Rec[T]) {
	r.byID[rec.ID] = rec
	if rec.Kind == KindPipe {
		return
	}
	var zero T
	if rec.Obj != zero {
		r.byObj[rec.Obj] = rec
	}
	if rec.Name != "" {
		r.byName[rec.Name] = rec
		r.byFold[Fold(rec.Name)] = rec
	}
	if rec.Key != "" {
		r.byKey[rec.Key] = rec
	}
	if rec.SquatID != "" {
		r.bySquat[rec.SquatID] = rec
	}
	if rec.Remote != "" {
		r.byRem[remKey(rec.Holder, rec.Remote)] = rec
	}
}

func remKey(holder, id string) string { return holder + "\x00" + id }

func (r *Registry[T, S]) unindex(rec *Rec[T]) {
	delete(r.byID, rec.ID)
	delete(r.byObj, rec.Obj)
	if r.byName[rec.Name] == rec {
		delete(r.byName, rec.Name)
	}
	if r.byFold[Fold(rec.Name)] == rec {
		delete(r.byFold, Fold(rec.Name))
	}
	if rec.Key != "" && r.byKey[rec.Key] == rec {
		delete(r.byKey, rec.Key)
	}
	if rec.SquatID != "" && r.bySquat[rec.SquatID] == rec {
		delete(r.bySquat, rec.SquatID)
	}
	if rec.Remote != "" && r.byRem[remKey(rec.Holder, rec.Remote)] == rec {
		delete(r.byRem, remKey(rec.Holder, rec.Remote))
	}
}

// Add registers a session at the end of the creation order and returns its record. The id is
// minted here whatever rec.ID held.
func (r *Registry[T, S]) Add(rec *Rec[T]) *Rec[T] {
	rec.ID = r.newID()
	if rec.Since.IsZero() {
		rec.Since = time.Now()
	}
	r.recs = append(r.recs, rec)
	r.index(rec)
	return rec
}

// Replace puts rec where old was in the creation order (a dead socket recycled by a new connect:
// same place in the list) and, when old was the foreground, makes rec the foreground.
func (r *Registry[T, S]) Replace(old T, rec *Rec[T]) *Rec[T] {
	o := r.byObj[old]
	if o == nil {
		return r.Add(rec)
	}
	rec.ID = r.newID()
	if rec.Since.IsZero() {
		rec.Since = time.Now()
	}
	for i, x := range r.recs {
		if x == o {
			r.recs[i] = rec
		}
	}
	r.unindex(o)
	o.dead = true
	r.index(rec)
	if r.fg == old {
		r.fg = rec.Obj
	}
	return rec
}

// Remove takes a session out of every index (its screen stays: see DropScreen).
func (r *Registry[T, S]) Remove(obj T) {
	rec := r.byObj[obj]
	if rec == nil {
		return
	}
	for i, x := range r.recs {
		if x == rec {
			r.recs = append(r.recs[:i], r.recs[i+1:]...)
			break
		}
	}
	r.unindex(rec)
	rec.dead = true
	if r.fg == obj {
		var zero T
		r.fg = zero
	}
}

// Rename gives the session called old the name now. It reports the record, or nil when no
// session is called old. Only the name index moves: the script key, the ids and the order stay.
func (r *Registry[T, S]) Rename(old, now string) *Rec[T] {
	rec := r.byName[old]
	if rec == nil {
		rec = r.byFold[Fold(old)]
	}
	if rec == nil {
		return nil
	}
	if r.byName[rec.Name] == rec {
		delete(r.byName, rec.Name)
	}
	if r.byFold[Fold(rec.Name)] == rec {
		delete(r.byFold, Fold(rec.Name))
	}
	rec.Name = now
	r.byName[now] = rec
	r.byFold[Fold(now)] = rec
	return rec
}

// WorldOf is the world record name of a record (World, or Name when it has none).
func (rec *Rec[T]) WorldOf() string {
	if rec.World != "" {
		return rec.World
	}
	return rec.Name
}

// WorldSessions are the engine sessions of the world record called world, in creation order.
func (r *Registry[T, S]) WorldSessions(world string) []*Rec[T] {
	var out []*Rec[T]
	for _, rec := range r.recs {
		if rec.Kind == KindEngine && Fold(rec.WorldOf()) == Fold(world) {
			out = append(out, rec)
		}
	}
	return out
}

// NextOrdinal is the smallest ordinal (from 1) that no session of the world uses.
func (r *Registry[T, S]) NextOrdinal(world string) int {
	used := map[int]bool{}
	for _, rec := range r.WorldSessions(world) {
		o := rec.Ordinal
		if o < 1 {
			o = 1
		}
		used[o] = true
	}
	n := 1
	for used[n] {
		n++
	}
	return n
}

// RenameWorldSessions renames the world record of every session of old: each session's name
// follows (SockName), and a default label with it. It returns the records, in creation order.
func (r *Registry[T, S]) RenameWorldSessions(old, now string) []*Rec[T] {
	recs := r.WorldSessions(old)
	for _, rec := range recs {
		ord := rec.Ordinal
		if r.byName[rec.Name] == rec {
			delete(r.byName, rec.Name)
		}
		if r.byFold[Fold(rec.Name)] == rec {
			delete(r.byFold, Fold(rec.Name))
		}
		defLabel := rec.Label == "" || rec.Label == DefaultLabel(rec.WorldOf(), ord)
		rec.World = now
		rec.Name = SockName(now, ord)
		if defLabel && rec.Label != "" {
			rec.Label = DefaultLabel(now, ord)
		}
		r.byName[rec.Name] = rec
		r.byFold[Fold(rec.Name)] = rec
	}
	return recs
}

// SetSquat records the squatter's id for the session (and "" to forget it).
func (r *Registry[T, S]) SetSquat(obj T, id string) {
	rec := r.byObj[obj]
	if rec == nil {
		return
	}
	if rec.SquatID != "" && r.bySquat[rec.SquatID] == rec {
		delete(r.bySquat, rec.SquatID)
	}
	rec.SquatID = id
	if id != "" {
		r.bySquat[id] = rec
	}
}

// ByRemote looks up an attached session by its holder and the holder's own session id.
func (r *Registry[T, S]) ByRemote(holder, id string) *Rec[T] { return r.byRem[remKey(holder, id)] }

// Remotes are the attached sessions of one holder, in creation order.
func (r *Registry[T, S]) Remotes(holder string) []T {
	var out []T
	for _, rec := range r.recs {
		if rec.Remote != "" && rec.Holder == holder {
			out = append(out, rec.Obj)
		}
	}
	return out
}

// ClearRemote forgets a session's remote id (the holder ended it and told us).
func (r *Registry[T, S]) ClearRemote(obj T) {
	if rec := r.byObj[obj]; rec != nil && rec.Remote != "" {
		if r.byRem[remKey(rec.Holder, rec.Remote)] == rec {
			delete(r.byRem, remKey(rec.Holder, rec.Remote))
		}
		rec.Remote = ""
	}
}

// SetKey records the script key of an attached session.
func (r *Registry[T, S]) SetKey(obj T, key string) {
	rec := r.byObj[obj]
	if rec == nil {
		return
	}
	if rec.Key != "" && r.byKey[rec.Key] == rec {
		delete(r.byKey, rec.Key)
	}
	rec.Key = key
	if key != "" {
		r.byKey[key] = rec
	}
}

// SetWorld records the session's world record id.
func (r *Registry[T, S]) SetWorld(obj T, id string, bare bool) {
	if rec := r.byObj[obj]; rec != nil {
		rec.WorldID, rec.Bare = id, bare
	}
}

// SetAddress records the session's address text.
func (r *Registry[T, S]) SetAddress(obj T, addr string) {
	if rec := r.byObj[obj]; rec != nil {
		rec.Address = addr
	}
}

// ---- lookups ----

// Of returns the record of a session object (nil when it is not registered).
func (r *Registry[T, S]) Of(obj T) *Rec[T] { return r.byObj[obj] }

// ByID looks a session up by its immutable id.
func (r *Registry[T, S]) ByID(id string) *Rec[T] { return r.byID[id] }

// BySquat looks a session up by the squatter's id.
func (r *Registry[T, S]) BySquat(id string) *Rec[T] {
	if id == "" {
		return nil
	}
	return r.bySquat[id]
}

// ByKey looks a session up by its script key.
func (r *Registry[T, S]) ByKey(key string) *Rec[T] { return r.byKey[key] }

// ByName looks a session up by name: exactly, then as a script key, then folded. This is the
// lookup the old name map served, with the engine's case rule added in this one place.
func (r *Registry[T, S]) ByName(name string) *Rec[T] {
	if rec := r.byName[name]; rec != nil {
		return rec
	}
	if rec := r.byKey[name]; rec != nil {
		return rec
	}
	if name == "" {
		return nil
	}
	return r.byFold[Fold(name)]
}

// Resolve finds a session by anything a caller may hold: a name, a script key, the registry id or
// the squatter's id. A name wins over an id of the same text.
func (r *Registry[T, S]) Resolve(x string) *Rec[T] {
	if rec := r.ByName(x); rec != nil {
		return rec
	}
	if rec := r.byID[x]; rec != nil && rec.Kind != KindPipe {
		return rec
	}
	return r.BySquat(x)
}

// Get returns the session object for a name, or the zero value.
func (r *Registry[T, S]) Get(name string) T {
	var zero T
	if rec := r.ByName(name); rec != nil {
		return rec.Obj
	}
	return zero
}

// Len is the number of engine and attached sessions.
func (r *Registry[T, S]) Len() int { return len(r.recs) }

// Order is the sessions in creation order (a copy: a loop may remove while it walks).
func (r *Registry[T, S]) Order() []T {
	out := make([]T, len(r.recs))
	for i, x := range r.recs {
		out[i] = x.Obj
	}
	return out
}

// Recs is the session records in creation order (a copy).
func (r *Registry[T, S]) Recs() []*Rec[T] { return append([]*Rec[T](nil), r.recs...) }

// Fg is the foreground session (the zero value when none).
func (r *Registry[T, S]) Fg() T { return r.fg }

// SetFg makes obj the foreground session (the zero value: none).
func (r *Registry[T, S]) SetFg(obj T) { r.fg = obj }

// ---- screens ----

// Screen is the screen of a world (zero when it has none).
func (r *Registry[T, S]) Screen(name string) S { return r.screens[name] }

// HasScreen says whether a world has a screen.
func (r *Registry[T, S]) HasScreen(name string) bool { _, ok := r.screens[name]; return ok }

// SetScreen records a world's screen.
func (r *Registry[T, S]) SetScreen(name string, s S) { r.screens[name] = s }

// DropScreen forgets a world's screen.
func (r *Registry[T, S]) DropScreen(name string) { delete(r.screens, name) }

// MoveScreen re-keys a screen (a rename) and reports whether there was one.
func (r *Registry[T, S]) MoveScreen(old, now string) (S, bool) {
	s, ok := r.screens[old]
	if ok {
		delete(r.screens, old)
		r.screens[now] = s
	}
	return s, ok
}

// ScreenNames is the names that have a screen (unordered).
func (r *Registry[T, S]) ScreenNames() []string {
	out := make([]string, 0, len(r.screens))
	for n := range r.screens {
		out = append(out, n)
	}
	return out
}

// ---- pipes ----

// SyncPipes replaces the read-only pipe rows (the multi-user bridge's sessions) with rows. Pipe
// rows have no object, no screen and no name index: they exist so the doctor and List show them.
func (r *Registry[T, S]) SyncPipes(rows []Rec[T]) {
	for _, p := range r.pipes {
		delete(r.byID, p.ID)
	}
	r.pipes = r.pipes[:0]
	for i := range rows {
		p := rows[i]
		p.Kind = KindPipe
		var zero T
		p.Obj = zero
		if p.ID == "" {
			p.ID = r.newID()
		}
		r.pipes = append(r.pipes, &p)
		r.byID[p.ID] = &p
	}
}

// ---- viewing ----

// Audience says who is asking, so every list reads the registry through one door.
type Audience uint8

const (
	// Sockets is /listsockets, nactive(), /fg and the other socket commands: engine and attached
	// sessions, in creation order. Pipe rows are never sockets.
	Sockets Audience = iota
	// Widgets is the user widgets' world list: one entry per session, by script key.
	Widgets
	// Control is remote control (a paired display typing commands).
	Control
	// Peers is a display's session list.
	Peers
	// Doctor is /relay doctor and /registry: everything, pipe rows included.
	Doctor
)

// Viewer is who asks and what they may see.
type Viewer struct {
	Audience Audience
	Pipes    bool   // include pipe rows (the doctor does)
	Owner    string // when set, pipe rows of other owners are left out
	Live     bool   // leave out ended sessions
}

// Sessions enumerates the sessions a viewer may see: engine and attached ones in creation order,
// then pipe rows when the viewer asks for them.
func (r *Registry[T, S]) Sessions(v Viewer) []*Rec[T] {
	if v.Audience == Doctor {
		v.Pipes = true
	}
	var out []*Rec[T]
	for _, rec := range r.recs {
		if v.Live && r.Funcs.Ended != nil && r.Funcs.Ended(rec.Obj) {
			continue
		}
		out = append(out, rec)
	}
	if v.Pipes {
		for _, p := range r.pipes {
			if v.Owner != "" && p.Owner != "" && p.Owner != v.Owner {
				continue
			}
			out = append(out, p)
		}
	}
	return out
}

// StateOf is the state text of a record: its own for a pipe row, the client's for the rest.
func (r *Registry[T, S]) StateOf(rec *Rec[T]) string {
	if rec.Kind != KindPipe && r.Funcs.State != nil {
		return r.Funcs.State(rec.Obj)
	}
	return rec.State
}

// ScriptNames is the names scripts and widgets know the sessions by: the script key when a
// session has one, else its name; each session once, in creation order.
func (r *Registry[T, S]) ScriptNames(v Viewer) []string {
	var out []string
	for _, rec := range r.Sessions(v) {
		if rec.Kind == KindPipe {
			continue
		}
		n := rec.Name
		if rec.Key != "" {
			n = rec.Key
		}
		out = append(out, n)
	}
	return out
}
