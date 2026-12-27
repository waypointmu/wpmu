// SPDX-License-Identifier: GPL-3.0-or-later

package client

// snaptree.go: the player's arrangement of a world's package widgets: a tree of client-owned snap
// regions beside the game text. It is the same data model as the WaypointMU Client's
// (frontend/src/widgets/tree.ts) and is kept in the same place, the profile's "widgets" member,
// so a named layout saves and loads it. Nothing a game or a package sends changes it.

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/waypointmu/wpmu/internal/layout"
)

// snapNode is a split, a region or the game text.
type snapNode struct {
	Kind   string
	Dir    string // split: row (side by side) or col (stacked)
	Kids   []*snapNode
	Sizes  []float64
	ID     string // region
	Name   string
	Tabs   []string
	Active string
	Auto   bool
}

func (n *snapNode) MarshalJSON() ([]byte, error) {
	switch n.Kind {
	case "split":
		return json.Marshal(struct {
			Kind  string      `json:"kind"`
			Dir   string      `json:"dir"`
			Kids  []*snapNode `json:"kids"`
			Sizes []float64   `json:"sizes"`
		}{"split", n.Dir, n.Kids, n.Sizes})
	case "region":
		tabs := n.Tabs
		if tabs == nil {
			tabs = []string{}
		}
		return json.Marshal(struct {
			Kind   string   `json:"kind"`
			ID     string   `json:"id"`
			Name   string   `json:"name"`
			Tabs   []string `json:"tabs"`
			Active string   `json:"active,omitempty"`
			Auto   bool     `json:"auto,omitempty"`
		}{"region", n.ID, n.Name, tabs, n.Active, n.Auto})
	}
	return []byte(`{"kind":"text"}`), nil
}

func (n *snapNode) UnmarshalJSON(b []byte) error {
	var v struct {
		Kind   string      `json:"kind"`
		Dir    string      `json:"dir"`
		Kids   []*snapNode `json:"kids"`
		Sizes  []float64   `json:"sizes"`
		ID     string      `json:"id"`
		Name   string      `json:"name"`
		Tabs   []string    `json:"tabs"`
		Active string      `json:"active"`
		Auto   bool        `json:"auto"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*n = snapNode{v.Kind, v.Dir, v.Kids, v.Sizes, v.ID, v.Name, v.Tabs, v.Active, v.Auto}
	return nil
}

type snapBox struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// snapArr is one world's arrangement.
type snapArr struct {
	V         int                `json:"v"`
	Mode      string             `json:"mode"` // snap | free
	Locked    bool               `json:"locked"`
	Root      *snapNode          `json:"root"`
	Floats    map[string]snapBox `json:"floats"` // as fractions of the space
	Closed    []string           `json:"closed"`
	Collapsed []string           `json:"collapsed"`
	Input     string             `json:"input"` // text | full
	// Parked: widgets whose region is switched off, and the region they go back to.
	Parked map[string]string `json:"parked,omitempty"`
	// Pinned: widgets /widget lock holds in place.
	Pinned []string `json:"locks,omitempty"`
	// Look: how the player has each widget look, as the graphical client keeps it. Only "bare"
	// (no title bar) means something here; the rest is kept as it is.
	Look map[string]map[string]any `json:"look,omitempty"`
}

func textNode() *snapNode { return &snapNode{Kind: "text"} }
func regionNode(id, name string) *snapNode {
	return &snapNode{Kind: "region", ID: id, Name: name, Tabs: []string{}}
}
func splitNode(dir string, sizes []float64, kids ...*snapNode) *snapNode {
	return &snapNode{Kind: "split", Dir: dir, Sizes: sizes, Kids: kids}
}

// valid reports whether a tree read from disk can be used: known kinds, one game text.
func (n *snapNode) valid(depth int) (texts int, ok bool) {
	if n == nil || depth > 12 {
		return 0, false
	}
	switch n.Kind {
	case "text":
		return 1, true
	case "region":
		return 0, n.ID != "" && n.ID != "text"
	case "split":
		if n.Dir != "row" && n.Dir != "col" || len(n.Kids) == 0 || len(n.Kids) > 32 {
			return 0, false
		}
		for _, k := range n.Kids {
			t, kok := k.valid(depth + 1)
			if !kok {
				return 0, false
			}
			texts += t
		}
		return texts, true
	}
	return 0, false
}

func decodeSnapArr(b []byte) (*snapArr, error) {
	var a snapArr
	if err := json.Unmarshal(b, &a); err != nil {
		return nil, err
	}
	if t, ok := a.Root.valid(0); !ok || t != 1 {
		return nil, fmt.Errorf(`"root" must be a tree of split and region nodes with exactly one {"kind":"text"}`)
	}
	a.V = 1
	if a.Mode != "free" {
		a.Mode = "snap"
	}
	if a.Input != "full" {
		a.Input = "text"
	}
	if a.Floats == nil {
		a.Floats = map[string]snapBox{}
	}
	if a.Closed == nil {
		a.Closed = []string{}
	}
	if a.Collapsed == nil {
		a.Collapsed = []string{}
	}
	a.Root = a.Root.normalize()
	return &a, nil
}

func (a *snapArr) clone() *snapArr {
	b, _ := json.Marshal(a)
	out, err := decodeSnapArr(b)
	if err != nil {
		return newSnapArr(textNode())
	}
	return out
}

func newSnapArr(root *snapNode) *snapArr {
	return &snapArr{V: 1, Mode: "snap", Root: root, Floats: map[string]snapBox{}, Closed: []string{}, Collapsed: []string{}, Input: "text"}
}

func (n *snapNode) leaves() []*snapNode {
	if n.Kind != "split" {
		return []*snapNode{n}
	}
	var out []*snapNode
	for _, k := range n.Kids {
		out = append(out, k.leaves()...)
	}
	return out
}

func (n *snapNode) regions() []*snapNode {
	var out []*snapNode
	for _, l := range n.leaves() {
		if l.Kind == "region" {
			out = append(out, l)
		}
	}
	return out
}

func (n *snapNode) leafKey() string {
	if n.Kind == "text" {
		return "text"
	}
	return n.ID
}

// normalize: one-kid splits become their kid, a split inside one of the same direction joins it,
// shares sum to 1.
func (n *snapNode) normalize() *snapNode {
	if n.Kind != "split" {
		return n
	}
	var kids []*snapNode
	var sizes []float64
	for i, k := range n.Kids {
		c := k.normalize()
		s := 1 / float64(len(n.Kids))
		if i < len(n.Sizes) && n.Sizes[i] > 0 {
			s = n.Sizes[i]
		}
		if c.Kind == "split" && c.Dir == n.Dir {
			for j, g := range c.Kids {
				kids = append(kids, g)
				sizes = append(sizes, s*c.Sizes[j])
			}
		} else {
			kids = append(kids, c)
			sizes = append(sizes, s)
		}
	}
	if len(kids) == 1 {
		return kids[0]
	}
	sum := 0.0
	for _, s := range sizes {
		sum += s
	}
	for i := range sizes {
		sizes[i] /= sum
	}
	return splitNode(n.Dir, sizes, kids...)
}

// without is the tree without the leaves drop names; nil when nothing is left.
func (n *snapNode) without(drop func(*snapNode) bool) *snapNode {
	if n.Kind != "split" {
		if drop(n) {
			return nil
		}
		return n
	}
	var kids []*snapNode
	var sizes []float64
	for i, k := range n.Kids {
		if c := k.without(drop); c != nil {
			kids = append(kids, c)
			sizes = append(sizes, n.Sizes[i])
		}
	}
	if len(kids) == 0 {
		return nil
	}
	return splitNode(n.Dir, sizes, kids...).normalize()
}

func (a *snapArr) newRegion() *snapNode {
	ids, names := map[string]bool{}, map[string]bool{}
	for _, r := range a.Root.regions() {
		ids[r.ID], names[r.Name] = true, true
	}
	id, name := "", ""
	for i := 1; id == ""; i++ {
		if !ids[fmt.Sprintf("region-%d", i)] {
			id = fmt.Sprintf("region-%d", i)
		}
	}
	for i := 1; name == ""; i++ {
		if !names[fmt.Sprintf("Region %d", i)] {
			name = fmt.Sprintf("Region %d", i)
		}
	}
	return regionNode(id, name)
}

// region finds a region by id or name, ignoring case.
func (a *snapArr) region(ref string) *snapNode {
	for _, r := range a.Root.regions() {
		if strings.EqualFold(r.ID, ref) || strings.EqualFold(r.Name, ref) || strings.EqualFold(strings.ReplaceAll(r.Name, " ", "-"), ref) {
			return r
		}
	}
	return nil
}

func (a *snapArr) regionOf(widget string) *snapNode {
	for _, r := range a.Root.regions() {
		if slices.Contains(r.Tabs, widget) {
			return r
		}
	}
	return nil
}

// insertBeside puts add on one side of the leaf target, taking share of its room.
func (a *snapArr) insertBeside(target, edge string, add *snapNode, share float64) {
	dir := "col"
	if edge == "left" || edge == "right" {
		dir = "row"
	}
	first := edge == "left" || edge == "top"
	s := min(0.85, max(0.1, share))
	var walk func(n *snapNode) *snapNode
	walk = func(n *snapNode) *snapNode {
		if n.Kind == "split" {
			for i, k := range n.Kids {
				n.Kids[i] = walk(k)
			}
			return n
		}
		if n.leafKey() != target {
			return n
		}
		if first {
			return splitNode(dir, []float64{s, 1 - s}, add, n)
		}
		return splitNode(dir, []float64{1 - s, s}, n, add)
	}
	a.Root = walk(a.Root).normalize()
}

// detach takes a widget out of every region and float. An emptied Free-made region goes with it,
// except keep.
func (a *snapArr) detach(id, keep string) {
	for _, r := range a.Root.regions() {
		if i := slices.Index(r.Tabs, id); i >= 0 {
			r.Tabs = slices.Delete(r.Tabs, i, i+1)
			if r.Active == id {
				r.Active = ""
				if len(r.Tabs) > 0 {
					r.Active = r.Tabs[0]
				}
			}
		}
	}
	root := a.Root.without(func(l *snapNode) bool { return l.Kind == "region" && l.Auto && len(l.Tabs) == 0 && l.ID != keep })
	if root == nil {
		root = textNode()
	}
	a.Root = root
	delete(a.Floats, id)
	delete(a.Parked, id)
	a.Closed = slices.DeleteFunc(a.Closed, func(x string) bool { return x == id })
}

// dropInto puts a widget into a region, as its front tab.
func (a *snapArr) dropInto(id, region string) bool {
	if a.region(region) == nil {
		return false
	}
	a.detach(id, region)
	r := a.region(region)
	r.Tabs = append(r.Tabs, id)
	r.Active = id
	return true
}

// dropBeside gives the widget a new region on that side of a leaf.
func (a *snapArr) dropBeside(id, target, edge string) bool {
	a.detach(id, target)
	if !slices.ContainsFunc(a.Root.leaves(), func(l *snapNode) bool { return l.leafKey() == target }) {
		return false
	}
	add := a.newRegion()
	add.Tabs, add.Active, add.Auto = []string{id}, id, true
	share := 0.5
	if target == "text" {
		share = 0.28
	}
	a.insertBeside(target, edge, add, share)
	if r := a.region(target); r != nil && r.Auto && len(r.Tabs) == 0 {
		a.detach("", "")
	}
	return true
}

// place gives every offered widget a place: one nobody placed yet goes to the first empty
// region, else the emptiest. With no regions at all (text only) it stays out of sight.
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
			if slices.Contains(offered, t) {
				n++
			}
		}
		return n
	}
	for _, id := range offered {
		if placed[id] {
			continue
		}
		var to *snapNode
		from := a.group("right")
		if len(from) == 0 {
			from = a.Root.regions()
		}
		for _, r := range from {
			if to == nil || load(r) < load(to) {
				to = r
			}
		}
		if to == nil {
			return
		}
		if load(to) == 0 {
			to.Active = id
		}
		to.Tabs = append(to.Tabs, id)
	}
}

// ---- solving a tree into cells ----

// snapSplitter is the line between two neighbours of a split.
type snapSplitter struct {
	node *snapNode
	i, j int // the kids on either side (indexes into node.Kids)
	a, b layout.Rect
	eff  []float64 // the shares the kids were drawn with
}

type snapSolved struct {
	rects     map[string]layout.Rect // by leaf key
	splitters []snapSplitter
}

// solve lays the tree out in area. fixed gives the rows of a leaf that takes a fixed height (a
// collapsed region: 1), or -1 to leave the leaf out altogether (a region with nothing to show),
// or 0 for its share.
func (n *snapNode) solve(area layout.Rect, fixed func(*snapNode) int) snapSolved {
	out := snapSolved{rects: map[string]layout.Rect{}}
	var gone func(n *snapNode) bool
	gone = func(n *snapNode) bool {
		if n.Kind != "split" {
			return fixed(n) < 0
		}
		for _, k := range n.Kids {
			if !gone(k) {
				return false
			}
		}
		return true
	}
	var walk func(n *snapNode, r layout.Rect)
	walk = func(n *snapNode, r layout.Rect) {
		if n.Kind != "split" {
			out.rects[n.leafKey()] = r
			return
		}
		var idx []int
		sum, taken := 0.0, 0
		fx := map[int]int{}
		// a region that was empty so far has no share yet: it gets a quarter when something is in it
		sizes, others := slices.Clone(n.Sizes), 0.0
		for i, k := range n.Kids {
			if !gone(k) && sizes[i] >= 0.01 {
				others += sizes[i]
			}
		}
		for i, k := range n.Kids {
			if !gone(k) && sizes[i] < 0.01 && others > 0 {
				sizes[i] = others / 3
			}
		}
		for i, k := range n.Kids {
			if gone(k) {
				continue
			}
			idx = append(idx, i)
			if f := 0; k.Kind != "split" && n.Dir == "col" {
				if f = fixed(k); f > 0 {
					fx[i] = f
					taken += f
					continue
				}
			}
			sum += sizes[i]
		}
		total := r.W
		if n.Dir == "col" {
			total = r.H
		}
		free := max(total-taken, 0)
		at, acc, used := 0, 0.0, 0
		rects := map[int]layout.Rect{}
		for _, i := range idx {
			size, ok := fx[i]
			if !ok {
				acc += sizes[i]
				end := int(math.Round(float64(free) * acc / sum))
				size = end - used
				used = end
			}
			kr := r
			if n.Dir == "col" {
				kr.Y, kr.H = r.Y+at, size
			} else {
				kr.X, kr.W = r.X+at, size
			}
			at += size
			rects[i] = kr
			walk(n.Kids[i], kr)
		}
		prev := -1
		for _, i := range idx {
			if _, ok := fx[i]; ok {
				continue
			}
			if prev >= 0 {
				out.splitters = append(out.splitters, snapSplitter{node: n, i: prev, j: i, a: rects[prev], b: rects[i], eff: sizes})
			}
			prev = i
		}
	}
	walk(n, area)
	return out
}

// ---- the built-in arrangements ----

// snapStart is the arrangement a world has before the player changes anything: top, right and
// left are on (bottom is off), and widgets start stacked on the right. An empty region takes no room.
func snapStart(cols int) *snapArr {
	side := min(max(float64(min(max(cols/3, 30), 46))/float64(max(cols, 1)), 0.2), 0.45)
	right := splitNode("col", []float64{0.28, 0.5, 0.22}, regionNode("right-top", "Right top"), regionNode("right-middle", "Right middle"), regionNode("right-bottom", "Right bottom"))
	mid := splitNode("col", []float64{0.0001, 1}, regionNode("top", "Top"), textNode())
	return newSnapArr(splitNode("row", []float64{0.0001, 1 - side, side}, regionNode("left", "Left"), mid, right))
}

// ---- named regions: left, right, top, bottom and the player's own ----

// group are the regions a name stands for: the region called so, and for an edge the regions
// stacked along it ("right" is right-top, right-middle, right-bottom).
func (a *snapArr) group(name string) []*snapNode {
	var out []*snapNode
	n := strings.ToLower(name)
	for _, r := range a.Root.regions() {
		id := strings.ToLower(r.ID)
		if id == n || strings.HasPrefix(id, n+"-") || strings.EqualFold(r.Name, name) {
			out = append(out, r)
		}
	}
	return out
}

// regionDef is a region the player can switch on: an edge of the game text and a share of it.
type regionDef struct {
	Name string  `json:"name"`
	Edge string  `json:"edge"`
	Size float64 `json:"size"` // percent of the screen's width or height
}

var builtinRegions = []regionDef{{"left", "left", 28}, {"right", "right", 33}, {"top", "top", 30}, {"bottom", "bottom", 25}}

var snapZoneDefs = builtinRegions

func snapZone(name string) (regionDef, bool) {
	for _, d := range snapZoneDefs {
		if strings.EqualFold(d.Name, name) {
			return d, true
		}
	}
	return regionDef{}, false
}

func snapZoneOK(name string) bool { _, ok := snapZone(name); return ok }

// enable makes sure the named region is there.
func (a *snapArr) enable(d regionDef) {
	if len(a.group(d.Name)) == 0 {
		a.insertBeside("text", d.Edge, regionNode(d.Name, strings.ToUpper(d.Name[:1])+d.Name[1:]), d.Size/100)
	}
	for id, to := range a.Parked {
		if strings.EqualFold(to, d.Name) {
			delete(a.Parked, id)
			a.moveTo(id, d.Name, -1)
		}
	}
}

// disable switches a region off: what it held goes to the nearest region that is on (or out of
// sight when none is) and comes back with it.
func (a *snapArr) disable(name string) bool {
	rs := a.group(name)
	if len(rs) == 0 {
		return false
	}
	var tabs []string
	all := a.Root.regions()
	first := slices.Index(all, rs[0])
	for _, r := range rs {
		tabs = append(tabs, r.Tabs...)
	}
	var to *snapNode
	best := 1 << 30
	for i, r := range all {
		if !slices.Contains(rs, r) {
			if d := max(i-first, first-i); d < best {
				to, best = r, d
			}
		}
	}
	a.Root = a.Root.without(func(l *snapNode) bool { return slices.Contains(rs, l) })
	if a.Parked == nil {
		a.Parked = map[string]string{}
	}
	for _, t := range tabs {
		a.Parked[t] = name
		if to != nil {
			to.Tabs = append(to.Tabs, t)
		}
	}
	return true
}

// moveTo puts a widget in a named region at position at (from 0; -1: last), in a place of its own
// among the region's: an empty one, or a new one stacked with the others.
func (a *snapArr) moveTo(id, name string, at int) bool {
	d, known := snapZone(name)
	if len(a.group(name)) == 0 {
		if !known {
			return false
		}
		a.enable(d)
	}
	a.detach(id, "")
	if len(a.group(name)) == 0 {
		a.enable(d)
	}
	rs := a.group(name)
	for _, r := range rs {
		if len(r.Tabs) == 0 && (at < 0 || at == slices.Index(rs, r)) {
			r.Tabs, r.Active = []string{id}, id
			return true
		}
	}
	add := a.newRegion()
	add.ID = strings.ToLower(d.Name) + "-" + strings.TrimPrefix(add.ID, "region-")
	if !known {
		add.ID = strings.ToLower(name) + "-" + strings.TrimPrefix(a.newRegion().ID, "region-")
	}
	for i := 2; a.region(add.ID) != nil; i++ {
		add.ID = fmt.Sprintf("%s-x%d", strings.ToLower(name), i)
	}
	add.Tabs, add.Active, add.Auto = []string{id}, id, true
	along := "bottom"
	if d.Edge == "top" || d.Edge == "bottom" {
		along = "right"
	}
	target, edge := rs[len(rs)-1], along
	if at >= 0 && at < len(rs) {
		target = rs[at]
		edge = map[string]string{"bottom": "top", "right": "left"}[along]
	}
	a.insertBeside(target.ID, edge, add, 1/float64(len(rs)+1))
	return true
}

// rename gives widgets the names to has for them, everywhere the arrangement names one.
func (a *snapArr) rename(to map[string]string) {
	if len(to) == 0 {
		return
	}
	one := func(k string) string {
		if n, ok := to[k]; ok {
			return n
		}
		return k
	}
	all := func(l []string) {
		for i := range l {
			l[i] = one(l[i])
		}
	}
	for _, r := range a.Root.regions() {
		all(r.Tabs)
		r.Active = one(r.Active)
	}
	all(a.Closed)
	all(a.Collapsed)
	all(a.Pinned)
	if a.Look != nil {
		look := map[string]map[string]any{}
		for k, v := range a.Look {
			look[one(k)] = v
		}
		a.Look = look
	}
	floats := map[string]snapBox{}
	for k, v := range a.Floats {
		floats[one(k)] = v
	}
	a.Floats = floats
	if a.Parked != nil {
		parked := map[string]string{}
		for k, v := range a.Parked {
			parked[one(k)] = v
		}
		a.Parked = parked
	}
}
