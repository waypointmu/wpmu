// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package registry

import (
	"sort"
	"strings"
)

// World is one entry of the world index: the part of the engine's world database every list
// needs. The index mirrors the engine; it is never the source of a definition.
type World struct {
	ID      string
	Name    string
	Address string // "host port" with " tls" for TLS
	Temp    bool
	Default bool // the DEFAULT world: it holds defaults, not a game
	Rev     uint64
	Info    any // the engine's own record, for callers that need more
}

// SetWorlds replaces the world index with the engine's list.
func (r *Registry[T, S]) SetWorlds(ws []World) {
	r.worlds = append(r.worlds[:0], ws...)
}

// WorldByName finds a world by name (folded) or by id.
func (r *Registry[T, S]) WorldByName(name string) (World, bool) {
	f := Fold(name)
	for _, w := range r.worlds {
		if Fold(w.Name) == f {
			return w, true
		}
	}
	return World{}, false
}

// WorldByID finds a world by its id.
func (r *Registry[T, S]) WorldByID(id string) (World, bool) {
	if id == "" {
		return World{}, false
	}
	for _, w := range r.worlds {
		if w.ID == id {
			return w, true
		}
	}
	return World{}, false
}

// WorldViewer is who asks for worlds and which kinds they get.
type WorldViewer struct {
	Temp    bool // include temp worlds (/connect host port, ad hoc)
	Paren   bool // include worlds named "(...)"
	Default bool // include DEFAULT
	Sorted  bool // by folded name (else the engine's order)
}

// Worlds enumerates the world index for a viewer. The three audiences that exist today are:
// displays (no temp, no "(...)", no DEFAULT), the world manager (no temp, no "(...)", DEFAULT
// included) and peers (everything).
func (r *Registry[T, S]) Worlds(v WorldViewer) []World {
	var out []World
	for _, w := range r.worlds {
		if w.Temp && !v.Temp {
			continue
		}
		if strings.HasPrefix(w.Name, "(") && !v.Paren {
			continue
		}
		if w.Default && !v.Default {
			continue
		}
		out = append(out, w)
	}
	if v.Sorted {
		sort.SliceStable(out, func(i, j int) bool { return Fold(out[i].Name) < Fold(out[j].Name) })
	}
	return out
}

// Standard viewers, so the audiences are named in one place.
var (
	WorldsForDisplays = WorldViewer{Sorted: true}
	WorldsForManager  = WorldViewer{Default: true, Sorted: true}
	WorldsForPeers    = WorldViewer{Temp: true, Paren: true, Default: true}
)
