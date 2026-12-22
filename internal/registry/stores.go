// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package registry

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

func sprintf(f string, a ...any) string { return fmt.Sprintf(f, a...) }

// Store is one per-world store: something keyed by world name. A store registers once, here, with
// what to do when a world is renamed and when it goes away, so neither can miss it.
type Store struct {
	Name string
	// Keys lists the world names the store holds state for (nil: the store cannot say).
	Keys func() []string
	// Rename moves the store's state from old to now. It may return an error to report.
	Rename func(old, now string) error
	// Drop forgets the store's state for a world that went away.
	Drop func(name string)
	// Quarantine marks a store whose keys may legitimately name no world (a saved layout of a
	// world that is not defined any more): /registry verify leaves it alone.
	Quarantine bool
}

// RegisterStore adds a per-world store. A store registered twice under one name replaces the first.
func (r *Registry[T, S]) RegisterStore(s Store) {
	for i := range r.stores {
		if r.stores[i].Name == s.Name {
			r.stores[i] = s
			return
		}
	}
	r.stores = append(r.stores, s)
}

// Stores lists the registered stores by name.
func (r *Registry[T, S]) Stores() []Store {
	out := append([]Store(nil), r.stores...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// StoreError is one store's failure to rename.
type StoreError struct {
	Store string
	Err   error
}

// RenameWorld runs every store's rename, in registration order, and returns what failed.
func (r *Registry[T, S]) RenameWorld(old, now string) []StoreError {
	var errs []StoreError
	for _, s := range r.stores {
		if s.Rename == nil {
			continue
		}
		if err := s.Rename(old, now); err != nil {
			errs = append(errs, StoreError{s.Name, err})
		}
	}
	return errs
}

// DropWorld runs every store's drop for a world that went away.
func (r *Registry[T, S]) DropWorld(name string) {
	for _, s := range r.stores {
		if s.Drop != nil {
			s.Drop(name)
		}
	}
}

// Problems checks the registry against itself and the world index, read-only. It returns one
// line per problem and none when everything agrees.
func (r *Registry[T, S]) Problems() []string {
	var out []string
	add := func(f string, a ...any) { out = append(out, sprintf(f, a...)) }
	seen := map[string]*Rec[T]{}
	for _, rec := range r.recs {
		if rec.dead {
			add("session %s is marked removed but listed", rec.Name)
		}
		if rec.ID == "" {
			add("session %s has no id", rec.Name)
		}
		if r.byID[rec.ID] != rec {
			add("session %s: the id %s does not resolve to its record", rec.Name, rec.ID)
		}
		if prev := seen[Fold(rec.Name)]; prev != nil {
			add("two sessions fold to one name: %s and %s", prev.Name, rec.Name)
		}
		seen[Fold(rec.Name)] = rec
		if r.ByName(rec.Name) != rec {
			add("session %s does not resolve by its own name", rec.Name)
		}
		if rec.Key != "" && r.byKey[rec.Key] != rec {
			add("session %s: the script key %q resolves to another record", rec.Name, rec.Key)
		}
		if rec.SquatID != "" && r.bySquat[rec.SquatID] != rec {
			add("session %s: the squatter id %s resolves to another record", rec.Name, rec.SquatID)
		}
		if rec.Kind == KindEngine && !rec.Bare {
			if rec.WorldID == "" {
				if _, ok := r.WorldByName(rec.WorldOf()); !ok {
					add("session %s has no world record and is not marked bare", rec.Name)
				}
			} else if _, ok := r.WorldByID(rec.WorldID); !ok {
				add("session %s names world id %s, which is not in the world index", rec.Name, rec.WorldID)
			}
		}
	}
	// several sessions may share one world record: ordinals are unique per world, a session's name
	// follows its ordinal, and no id is held by two records
	ids := map[string]*Rec[T]{}
	ords := map[string]*Rec[T]{}
	for _, rec := range r.recs {
		if prev := ids[rec.ID]; prev != nil && rec.ID != "" {
			add("sessions %s and %s hold the same id %s", prev.Name, rec.Name, rec.ID)
		}
		ids[rec.ID] = rec
		if rec.Kind != KindEngine || rec.Bare {
			continue
		}
		if rec.Ordinal < 0 {
			add("session %s has the ordinal %d", rec.Name, rec.Ordinal)
		}
		ord := rec.Ordinal
		if ord < 1 {
			ord = 1
		}
		if want := SockName(rec.WorldOf(), ord); rec.Name != want {
			add("session %s: with ordinal %d of world %s its name should be %s", rec.Name, ord, rec.WorldOf(), want)
		}
		key := Fold(rec.WorldOf()) + "\x00" + sprintf("%d", ord)
		if prev := ords[key]; prev != nil {
			add("sessions %s and %s of one world share the ordinal %d", prev.Name, rec.Name, ord)
		}
		ords[key] = rec
	}
	folds := map[string]string{}
	for _, w := range r.worlds {
		if p, ok := folds[Fold(w.Name)]; ok {
			add("two worlds fold to one name: %s and %s", p, w.Name)
		}
		folds[Fold(w.Name)] = w.Name
	}
	for _, st := range r.stores {
		if st.Keys == nil || st.Quarantine {
			continue
		}
		keys := st.Keys()
		sort.Strings(keys)
		for _, k := range keys {
			if k == "" {
				continue
			}
			if _, ok := r.WorldByName(k); ok {
				continue
			}
			if i := strings.LastIndexByte(k, '#'); i > 0 { // a per-socket key: name#N
				if _, err := strconv.Atoi(k[i+1:]); err == nil {
					if _, ok := r.WorldByName(k[:i]); ok {
						continue
					}
				}
			}
			if rec := r.ByName(k); rec != nil && rec.Kind != KindEngine {
				continue // an attached session's own name and script key
			}
			add("store %s holds state for %q, which is not a world", st.Name, k)
		}
	}
	return out
}
