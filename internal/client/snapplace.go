// SPDX-License-Identifier: GPL-3.0-or-later

package client

// snapplace.go: where a widget nobody has placed goes. Each gets a box of its own while the
// screen has room for one; only then do they share boxes as tabs.

import "slices"

const (
	snapFit    = 1  // the version of this placement, kept in a saved arrangement
	snapTextW  = 80 // the columns the game text keeps when a left column is opened
	snapTopH   = 40 // the rows a screen needs before widgets go above the text
	snapStackH = 14 // the rows of a box stacked in a column
	snapStripW = 34 // the columns of a box side by side above the text
)

// place gives every offered widget a place. With no regions at all (text only) it stays out of
// sight.
func (a *snapArr) place(offered []string) {
	placed := map[string]bool{}
	for _, r := range a.Root.regions() {
		for _, t := range r.Tabs {
			placed[t] = true
		}
	}
	for id := range a.Floats {
		placed[id] = true
	}
	for _, id := range a.Closed {
		placed[id] = true
	}
	for id := range a.Parked {
		placed[id] = true
	}
	load := func(r *snapNode) int {
		n := 0
		for _, t := range r.Tabs {
			if slices.Contains(offered, t) && !slices.Contains(a.Closed, t) {
				n++
			}
		}
		return n
	}
	for _, id := range offered {
		if placed[id] || len(a.Root.regions()) == 0 || a.ownBox(id, load) {
			continue
		}
		from := a.group("right")
		if len(from) == 0 || a.cols > 0 {
			from = a.Root.regions()
		}
		var to *snapNode
		for _, r := range from {
			if to == nil || load(r) < load(to) {
				to = r
			}
		}
		if load(to) == 0 {
			to.Active = id
		}
		to.Tabs = append(to.Tabs, id)
	}
}

// ownBox puts the widget where it is alone, if there is such a place: an empty box of the right
// column, then of the left, then above the text, then one more stacked beside those.
func (a *snapArr) ownBox(id string, load func(*snapNode) int) bool {
	put := func(r *snapNode) bool {
		r.Tabs, r.Active = append(r.Tabs, id), id
		return true
	}
	for _, r := range a.group("right") {
		if load(r) == 0 {
			return put(r)
		}
	}
	if a.cols == 0 {
		return false
	}
	side := min(max(a.cols/3, 30), 46)
	left, top := a.group("left"), a.group("top")
	leftOK := len(left) > 0 && a.cols-2*side >= snapTextW
	topOK := len(top) > 0 && a.rows >= snapTopH
	busy := func(rs []*snapNode) int {
		n := 0
		for _, r := range rs {
			if load(r) > 0 {
				n++
			}
		}
		return n
	}
	if leftOK && busy(left) == 0 {
		a.openLeft()
		return put(left[0])
	}
	if topOK {
		for _, r := range top {
			if load(r) == 0 {
				return put(r)
			}
		}
	}
	switch {
	case leftOK && a.rows/(busy(left)+1) >= snapStackH:
		return a.moveTo(id, "left", -1)
	case topOK && (a.cols-2*side)/(busy(top)+1) >= snapStripW:
		return a.moveTo(id, "top", -1)
	case len(a.group("right")) > 0 && a.rows/(busy(a.group("right"))+1) >= snapStackH:
		return a.moveTo(id, "right", -1)
	}
	return false
}

// openLeft gives a left column that was never drawn the width of the right one, taken from the
// text.
func (a *snapArr) openLeft() {
	n := a.Root
	if n.Kind != "split" || n.Dir != "row" || len(n.Kids) != 3 || n.Sizes[0] >= 0.01 || n.Kids[0].leafKey() != "left" {
		return
	}
	if s := n.Sizes[2]; n.Sizes[1] > 2*s {
		n.Sizes[0], n.Sizes[1] = s, n.Sizes[1]-s
	}
}

// spread takes apart the tabs of an arrangement saved before widgets had boxes of their own, so
// that place gives them some. What the player arranges from then on is kept as it is.
func (a *snapArr) spread(offered []string) {
	if a.Fit >= snapFit {
		return
	}
	a.Fit = snapFit
	for _, r := range a.Root.regions() {
		var open []string
		for _, t := range r.Tabs {
			if slices.Contains(offered, t) && !slices.Contains(a.Closed, t) {
				open = append(open, t)
			}
		}
		if len(open) < 2 {
			continue
		}
		keep := open[0]
		if slices.Contains(open, r.Active) {
			keep = r.Active
		}
		r.Active = keep
		r.Tabs = slices.DeleteFunc(r.Tabs, func(t string) bool { return t != keep && slices.Contains(open, t) })
	}
}
