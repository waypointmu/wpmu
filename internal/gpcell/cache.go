// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

// What drawing costs is kept, and bounded. A drawing is composed once for each thing it shows
// (the same state of the same art is the same frame, whatever model it came in), a layout
// measures a part once, and each frame has a budget: past it, drawings give way to their names
// and controls, and past twice it nothing more is laid out. No package can stop the client from
// taking the player's typing.

import (
	"hash/maphash"
	"time"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/mudart"
)

const (
	// Budget is what one frame may take when Options.Budget does not say.
	Budget = 150 * time.Millisecond
	// maxWork bounds the parts one frame lays out, whatever the clock says.
	maxWork = 60000
	// cachedFrames is the size of one of the two generations of kept drawings.
	cachedFrames = 192
)

type frameKey struct {
	doc    *mudart.Doc
	state  uint64
	pixels bool
}

type kept struct {
	cells artFrame
	pix   pixFrame
	ok    bool
	pics  map[picKey]*picture
}

type picKey struct{ cols, rows, ghosts int }

// docInfo is what is read from a drawing once.
type docInfo struct {
	round   bool
	repeats map[string]bool
	load    []string
	slow    int // frames of it that took longer than half the budget
}

// artCache lasts as long as the connection (State).
type artCache struct {
	now, old map[frameKey]*kept
	docs     map[*mudart.Doc]*docInfo
	// hashes of the states of the drawings of model
	model  *gplus.Model
	hashes map[*gplus.Drawing]uint64
}

var hashSeed = maphash.MakeSeed()

func (s *State) art(m *gplus.Model) *artCache {
	c := s.cache
	if c == nil {
		c = &artCache{now: map[frameKey]*kept{}, docs: map[*mudart.Doc]*docInfo{}, hashes: map[*gplus.Drawing]uint64{}}
		s.cache = c
	}
	if c.model != m {
		c.model = m
		clear(c.hashes)
	}
	return c
}

func (c *artCache) get(k frameKey) *kept {
	if v := c.now[k]; v != nil {
		return v
	}
	v := c.old[k]
	if v != nil {
		c.put(k, v)
	}
	return v
}

func (c *artCache) put(k frameKey, v *kept) {
	if len(c.now) >= cachedFrames {
		c.old, c.now = c.now, make(map[frameKey]*kept, cachedFrames)
	}
	c.now[k] = v
}

func (c *artCache) info(doc *mudart.Doc) *docInfo {
	d := c.docs[doc]
	if d == nil {
		if len(c.docs) >= 1024 {
			clear(c.docs)
		}
		d = &docInfo{round: doc.Round(), repeats: map[string]bool{}}
		for _, a := range doc.Info().Animations {
			if a.Repeat && a.Duration > 0 {
				d.repeats[a.ID] = true
				if a.Start == "load" {
					d.load = append(d.load, a.ID)
				}
			}
		}
		c.docs[doc] = d
	}
	return d
}

// state is a hash of what a drawing is asked to show, apart from the clock.
func (c *artCache) state(d *gplus.Drawing) uint64 {
	if h, ok := c.hashes[d]; ok {
		return h
	}
	s := &d.State
	h := uint64(14695981039346656037)
	for _, v := range []any{s.Parts, s.Rows, s.Hits, s.States, s.Animations, s.Define, s.Place, s.Animates} { // Ease is a function, the same for all
		h = (h ^ hashValue(v, 0)) * 1099511628211
	}
	c.hashes[d] = h
	return h
}

func hashValue(v any, depth int) uint64 {
	if depth > 16 {
		return 1
	}
	switch x := v.(type) {
	case nil:
		return 2
	case string:
		return maphash.String(hashSeed, x)
	case bool:
		if x {
			return 3
		}
		return 4
	case float64:
		return maphash.Comparable(hashSeed, x)
	case int:
		return maphash.Comparable(hashSeed, x)
	case []any:
		h := uint64(5)
		for _, e := range x {
			h = (h ^ hashValue(e, depth+1)) * 1099511628211
		}
		return h
	case map[string]any:
		h := uint64(6)
		for k, e := range x { // in any order
			h += maphash.Comparable(hashSeed, [2]uint64{maphash.String(hashSeed, k), hashValue(e, depth+1)})
		}
		return h
	}
	// not a kind a screen's data has: never the same twice
	return uint64(time.Now().UnixNano())
}

// picture is compose, once for each size of a kept frame.
func (k *kept) picture(g mudart.CellGrid, view []float64, ghosts int) *picture {
	key := picKey{g.Cols, g.Rows, ghosts}
	p, ok := k.pics[key]
	if !ok {
		p = compose(g, view, ghosts)
		if k.pics == nil {
			k.pics = map[picKey]*picture{}
		}
		k.pics[key] = p
	}
	return p
}

// ---- the budget ----

// late reports that the frame has used its budget: what can be left out is.
func (r *renderer) late() bool {
	if !r.over && !r.deadline.IsZero() && time.Now().After(r.deadline) {
		r.over = true
	}
	return r.over
}

// spent counts one part laid out and reports that no more may be.
func (r *renderer) spent() bool {
	r.work++
	if r.work > maxWork || r.work%64 == 0 && !r.deadline.IsZero() && time.Since(r.deadline) > r.budget {
		r.over, r.degraded = true, true
		return true
	}
	return false
}

// ---- measuring ----

type measureKey struct {
	n                    *gplus.Node
	w, textH, textW      int
	minCol               int
	across, fill, floors bool
	compact, painted     bool
	reason               string
}

type measured struct{ nat, least int }

func keyOfMeasure(n *gplus.Node, w int, c ctx, floors bool) measureKey {
	return measureKey{n, w, c.textH, c.textW, c.minCol, c.across, c.fill, floors, c.compact, c.painted, c.reason}
}

func (r *renderer) remember(k measureKey, m measured) {
	if r.measures == nil {
		r.measures = map[measureKey]measured{}
	}
	r.measures[k] = m
}

// ---- the state the player changed ----

// Fingerprint changes when what the player did to the view does.
func (s *State) Fingerprint() uint64 {
	h := maphash.String(hashSeed, s.Focus)
	for k, v := range s.Cursor {
		h += maphash.Comparable(hashSeed, [3]string{"c", k, itoa(v)})
	}
	for k, v := range s.Off {
		h += maphash.Comparable(hashSeed, [3]string{"o", k, itoa(v)})
	}
	for k, v := range s.Scroll {
		h += maphash.Comparable(hashSeed, [3]string{"s", k, itoa(v)})
	}
	for k, v := range s.Tab {
		h += maphash.Comparable(hashSeed, [3]string{"t", k, v})
	}
	for k, v := range s.Slide {
		h += maphash.Comparable(hashSeed, [3]string{"l", k, number(v)})
	}
	return h
}
