// SPDX-License-Identifier: GPL-3.0-or-later

package client

// snapcmd.go: /snapregion, and /widget for every arranged widget, whichever source it comes from.
// /widget moves and changes widgets; /snapregion is only about the regions they can be in.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu/internal/layout"
)

const snapUsage = `% /snapregion                      the regions, on or off, and what is in them
% /snapregion on NAME...           switch regions on:   /snapregion on left right top
% /snapregion off NAME...          switch them off; their widgets move to the nearest one that is
%                                  on, and come back when the region does
% /snapregion size NAME PERCENT    how much of the screen the region takes
% /snapregion add NAME EDGE [PERCENT]   a region of your own; EDGE: left right top bottom
% /snapregion remove NAME          take a region of your own away
% /snapregion edit                 draw and size regions on the screen (also ^X g, or the Layout button)
% /snapregion snap|free            drop into regions, or on any side of any widget
% /snapregion lock|unlock          nothing moves by the mouse while locked
% /snapregion input text|full      the input line under the game text, or across the bottom
% /snapregion reset                this world's arrangement as it was at the start
% Built in: left right top (on), bottom (off). A region with nothing in it takes no room.
% A region's name is a place for /widget: /widget move map top. No mouse is needed for any of it.
% Arrangements are kept per world, so a .tfrc can choose them:
%   /def -hCONNECT -w"mygame" mylayout = /snapregion on bottom%; /widget move chat bottom
% Your own regions are in ~/.wpmu/snapregions.json, which you can edit by hand:
%   {"regions": [{"name": "party", "edge": "left", "size": 25}]}`

type regionFile struct {
	Regions []regionDef `json:"regions"`
}

func (c *Client) snapRegionsPath() string {
	return filepath.Join(wpmuHome(c.cfg.HomeDir), "snapregions.json")
}

// snapLoadZones reads the player's own regions beside the built-in ones.
func (c *Client) snapLoadZones() error {
	defs := slices.Clone(builtinRegions)
	b, err := os.ReadFile(c.snapRegionsPath())
	if err != nil {
		snapZoneDefs = defs
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var f regionFile
	if err := json.Unmarshal(b, &f); err != nil {
		snapZoneDefs = defs
		return fmt.Errorf("%s: %v", c.snapRegionsPath(), err)
	}
	for _, d := range f.Regions {
		if _, ok := dockArg(d.Edge); !ok || !snapNameOK(d.Name) {
			continue
		}
		if d.Size <= 0 || d.Size > 90 {
			d.Size = 25
		}
		if i := slices.IndexFunc(defs, func(x regionDef) bool { return strings.EqualFold(x.Name, d.Name) }); i >= 0 {
			defs[i] = d
		} else {
			defs = append(defs, d)
		}
	}
	snapZoneDefs = defs
	return nil
}

func snapNameOK(s string) bool {
	if s == "" || len(s) > 40 || strings.EqualFold(s, "text") || strings.EqualFold(s, "float") {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_')
	})
}

func (c *Client) snapSaveZones() error {
	var f regionFile
	for _, d := range snapZoneDefs {
		if !slices.Contains(builtinRegions, d) {
			f.Regions = append(f.Regions, d)
		}
	}
	b, _ := json.MarshalIndent(f, "", "  ")
	p := c.snapRegionsPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return os.WriteFile(p, append(b, '\n'), 0o600)
}

// snapReady looks at the foreground world's widgets as they are now, for a command.
func (c *Client) snapReady() {
	if c.fg == nil {
		return
	}
	if w := c.fg.scriptWorld(); c.snap.world != w {
		c.snap = snapState{world: w}
	}
	c.snap.widgets = c.snapCollect()
	if c.snap.area.W == 0 {
		c.snap.area = layout.Rect{W: max(c.ui.W, 80), H: max(c.ui.OutRows(), 24)}
	}
}

func (c *Client) cmdSnapRegion(_ *gtfparser.Interp, args string) gtfparser.Value {
	fail := func(format string, a ...any) gtfparser.Value {
		c.out("% /snapregion: " + fmt.Sprintf(format, a...))
		return gtfparser.Int(0)
	}
	if err := c.snapLoadZones(); err != nil {
		c.out("% /snapregion: " + err.Error())
	}
	if c.fg == nil {
		return fail("connect to a world first: regions are kept per world.")
	}
	c.snapReady()
	argv := strings.Fields(args)
	sub := "list"
	if len(argv) > 0 {
		sub, argv = strings.ToLower(argv[0]), argv[1:]
	}
	a := c.snapStored()
	if a == nil {
		a = snapStart(max(c.ui.W, 100))
	}
	c.snapPlace(a)
	done := func() gtfparser.Value {
		c.snapSave(a)
		return gtfparser.Int(1)
	}
	switch sub {
	case "help":
		for _, l := range strings.Split(snapUsage, "\n") {
			c.out(l)
		}
		return gtfparser.Int(1)
	case "list", "ls":
		for _, d := range snapZoneDefs {
			state, in := "off", []string{}
			for _, r := range a.group(d.Name) {
				state = "on"
				for _, t := range r.Tabs {
					if w, ok := c.snapWidget(t); ok && !slices.Contains(a.Closed, t) {
						in = append(in, w.title)
					}
				}
			}
			c.out(fmt.Sprintf("%%  %-10s %-3s  %-6s %3.0f%%  %s", d.Name, state, d.Edge, d.Size, strings.Join(in, ", ")))
		}
		lock := ""
		if a.Locked {
			lock = ", locked"
		}
		c.out("% " + a.Mode + lock + ", input " + a.Input + ". /snapregion help")
		return gtfparser.Int(1)
	case "on", "off":
		if len(argv) == 0 {
			return fail("%s NAME...; /snapregion list shows them", sub)
		}
		for _, n := range argv {
			d, ok := snapZone(n)
			if !ok {
				return fail("no region %q; /snapregion list shows them", n)
			}
			if sub == "on" {
				a.enable(d)
			} else {
				a.disable(d.Name)
			}
		}
		return done()
	case "size":
		if len(argv) != 2 {
			return fail("size NAME PERCENT")
		}
		p, err := strconv.ParseFloat(strings.TrimSuffix(argv[1], "%"), 64)
		if err != nil || p < 5 || p > 90 {
			return fail("a size is 5 to 90 percent")
		}
		rs := a.group(argv[0])
		if len(rs) == 0 {
			return fail("%s is not on", argv[0])
		}
		if !a.sizeGroup(rs, p/100) {
			return fail("%s cannot be sized here", argv[0])
		}
		return done()
	case "add":
		if len(argv) < 2 || len(argv) > 3 || !snapNameOK(argv[0]) {
			return fail("add NAME EDGE [PERCENT]; a name is letters and digits, EDGE is left right top bottom")
		}
		edge, ok := dockArg(strings.ToLower(argv[1]))
		if !ok {
			return fail("EDGE is left, right, top or bottom")
		}
		if _, have := snapZone(argv[0]); have {
			return fail("there is a region %q already", argv[0])
		}
		d := regionDef{Name: strings.ToLower(argv[0]), Edge: edge, Size: 25}
		if len(argv) == 3 {
			if p, err := strconv.ParseFloat(strings.TrimSuffix(argv[2], "%"), 64); err == nil && p >= 5 && p <= 90 {
				d.Size = p
			}
		}
		snapZoneDefs = append(snapZoneDefs, d)
		if err := c.snapSaveZones(); err != nil {
			return fail("%v", err)
		}
		a.enable(d)
		return done()
	case "remove", "delete":
		if len(argv) != 1 {
			return fail("remove NAME")
		}
		i := slices.IndexFunc(snapZoneDefs, func(d regionDef) bool { return strings.EqualFold(d.Name, argv[0]) })
		if i < 0 {
			return fail("no region %q", argv[0])
		}
		if i < len(builtinRegions) {
			return fail("%s is built in; /snapregion off %s switches it off", argv[0], argv[0])
		}
		a.disable(snapZoneDefs[i].Name)
		snapZoneDefs = slices.Delete(snapZoneDefs, i, i+1)
		if err := c.snapSaveZones(); err != nil {
			return fail("%v", err)
		}
		return done()
	case "edit":
		if !c.snapEditOpen() {
			return fail("the editor needs the full screen display (/visual on)")
		}
		return gtfparser.Int(1)
	case "snap", "free":
		a.Mode = sub
		return done()
	case "lock", "unlock":
		a.Locked = sub == "lock"
		return done()
	case "input":
		if len(argv) != 1 || argv[0] != "text" && argv[0] != "full" {
			return fail("input text, or input full")
		}
		a.Input = argv[0]
		return done()
	case "reset":
		c.snap.undo = append(c.snap.undo, slices.Clone(c.hostProfile().Widgets))
		c.hostProfile().Widgets = nil
		c.saveWorldProfile()
		c.afterTask()
		return gtfparser.Int(1)
	}
	return fail("unknown: %s (/snapregion help)", sub)
}

// sizeGroup gives the regions rs together the share p of the split they are in.
func (a *snapArr) sizeGroup(rs []*snapNode, p float64) bool {
	holds := func(n *snapNode) int {
		k := 0
		for _, l := range n.leaves() {
			if slices.Contains(rs, l) {
				k++
			}
		}
		return k
	}
	var walk func(n *snapNode) bool
	walk = func(n *snapNode) bool {
		if n.Kind != "split" {
			return false
		}
		for i, k := range n.Kids {
			if holds(k) == len(rs) && len(k.leaves()) == len(rs) {
				rest := 0.0
				for j, s := range n.Sizes {
					if j != i {
						rest += s
					}
				}
				for j := range n.Sizes {
					if j != i && rest > 0 {
						n.Sizes[j] *= (1 - p) / rest
					}
				}
				n.Sizes[i] = p
				return true
			}
			if holds(k) == len(rs) {
				return walk(k)
			}
		}
		return false
	}
	return walk(a.Root)
}

// snapFind finds the widget a player named: a short key, a title or id, or the start of one. A
// name of several words need not be quoted; rest are the words after it.
func (c *Client) snapFind(args []string) (snapWidget, []string, bool) {
	for n := len(args); n > 0; n-- {
		if w, ok := c.snapRef(strings.Join(args[:n], " ")); ok {
			return w, args[n:], true
		}
	}
	if len(args) == 0 {
		return snapWidget{}, nil, false
	}
	if c.fg != nil && c.fg.gpv != nil {
		if id := gpKeyed(c.gpWidgetKeys(c.fg), args[0]); id != "" {
			if w, ok := c.snapWidget(id); ok {
				return w, args[1:], true
			}
		}
	}
	var found []snapWidget
	for _, w := range c.snap.widgets {
		if strings.HasPrefix(strings.ToLower(w.title), strings.ToLower(args[0])) {
			found = append(found, w)
		}
	}
	if len(found) == 1 {
		return found[0], args[1:], true
	}
	return snapWidget{}, nil, false
}

// snapWidgetCmd is /widget for an arranged widget. handled is false when the command is not about
// one (a GMCP+ game's views, styles and picker stay with that code).
func (c *Client) snapWidgetCmd(sub string, argv []string) (handled bool, v gtfparser.Value) {
	if c.fg == nil || !c.ui.Visual {
		return false, v
	}
	if err := c.snapLoadZones(); err != nil {
		c.out("% /widget: " + err.Error())
	}
	c.snapReady()
	if len(c.snap.widgets) == 0 && len(c.snap.undo) == 0 {
		return false, v
	}
	fail := func(format string, a ...any) (bool, gtfparser.Value) {
		c.out("% /widget: " + fmt.Sprintf(format, a...))
		return true, gtfparser.Int(0)
	}
	ok := func() (bool, gtfparser.Value) {
		c.afterTask()
		return true, gtfparser.Int(1)
	}
	hasGP := c.fg.gpv != nil && len(c.fg.gpv.world.Packages()) > 0
	switch sub {
	case "undo":
		n := len(c.snap.undo)
		if n == 0 {
			if hasGP {
				return false, v
			}
			return fail("nothing to put back")
		}
		last := c.snap.undo[n-1]
		c.snap.undo = c.snap.undo[:n-1]
		if last == nil && hasGP {
			if err := c.gpUndo(c.fg); err != nil {
				return fail("%s", strings.TrimPrefix(err.Error(), "gplus: "))
			}
			c.fg.gpv.dirty = true
			return ok()
		}
		c.hostProfile().Widgets = last
		c.saveWorldProfile()
		return ok()
	case "list", "ls":
		a := c.snapNow()
		for _, w := range c.snap.widgets {
			if _, gp := w.src.(gpWidgets); gp {
				continue
			}
			where := "not shown"
			if _, fl := a.Floats[w.key]; fl {
				where = "float"
			}
			if r := a.regionOf(w.key); r != nil {
				where = r.ID
			}
			if slices.Contains(a.Closed, w.key) {
				where = "removed"
			}
			extra := ""
			if slices.Contains(a.Collapsed, w.key) {
				extra += "  folded"
			}
			if slices.Contains(a.Pinned, w.key) {
				extra += "  locked"
			}
			c.out(fmt.Sprintf("%%    [x] %s  %s%s", w.title, where, extra))
		}
		if hasGP {
			return false, v // and the game's list
		}
		return ok()
	case "reset":
		c.snap.undo = append(c.snap.undo, slices.Clone(c.hostProfile().Widgets))
		c.hostProfile().Widgets = nil
		c.saveWorldProfile()
		if hasGP {
			return false, v
		}
		return ok()
	case "add", "remove", "move", "float", "size", "fold", "unfold", "lock", "unlock", "tab":
	default:
		return false, v
	}
	w, rest, found := c.snapFind(argv)
	if !found {
		if hasGP {
			return false, v
		}
		return fail("no widget %q here; /widget list shows them", strings.Join(argv, " "))
	}
	a := c.snapNow()
	num := func(s string) (int, bool) {
		n, err := strconv.Atoi(s)
		return n, err == nil && n >= 0 && n <= 10000
	}
	switch sub {
	case "remove":
		c.snapDo("close", w.key)
		return ok()
	case "add", "move":
		if sub == "move" && len(rest) < 1 || len(rest) > 2 {
			return fail("move NAME ZONE [POSITION]")
		}
		if len(rest) == 0 {
			c.snapDo("show", w.key)
			return ok()
		}
		zone := strings.ToLower(rest[0])
		at := -1
		if len(rest) == 2 {
			n, good := num(rest[1])
			if !good {
				return fail("not a position: %s", rest[1])
			}
			at = max(n-1, 0)
		}
		if zone == "float" {
			if _, fl := a.Floats[w.key]; !fl {
				c.snapFloat(a, w.key)
			}
		} else if !a.moveTo(w.key, zone, at) {
			return fail("no region %q; /snapregion list shows them", zone)
		}
	case "float":
		if _, fl := a.Floats[w.key]; !fl {
			c.snapFloat(a, w.key)
		}
		if len(rest) == 2 {
			x, g1 := num(rest[0])
			y, g2 := num(rest[1])
			if !g1 || !g2 {
				return fail("float NAME [COL ROW]")
			}
			b := a.Floats[w.key]
			b.X, b.Y = float64(x)/float64(c.snap.area.W), float64(y)/float64(c.snap.area.H)
			a.Floats[w.key] = b
		}
	case "size":
		if len(rest) < 1 || len(rest) > 2 {
			return fail("size NAME COLS [ROWS]")
		}
		cols, good := num(rest[0])
		rows := 0
		if len(rest) == 2 {
			var g2 bool
			rows, g2 = num(rest[1])
			good = good && g2
		}
		if !good {
			return fail("size NAME COLS [ROWS]")
		}
		if b, fl := a.Floats[w.key]; fl {
			if cols > 0 {
				b.W = float64(cols) / float64(c.snap.area.W)
			}
			if rows > 0 {
				b.H = float64(rows) / float64(c.snap.area.H)
			}
			a.Floats[w.key] = b
			break
		}
		r := a.regionOf(w.key)
		if r == nil {
			return fail("%s is not on the screen", w.title)
		}
		rc := c.snap.solved.rects[r.ID]
		text := c.snap.solved.rects["text"]
		if cols > 0 && rc.W > 0 {
			d := cols - rc.W
			if rc.X > text.X {
				d = -d
			}
			if !c.snapResize(a, r.ID, d, 0) {
				return fail("%s has no border to move for that", w.title)
			}
		}
		if rows > 0 && rc.H > 0 {
			c.snap.solved = a.Root.solve(c.snap.area, func(*snapNode) int { return 0 })
			d := rows - rc.H
			if !c.snapResize(a, r.ID, 0, d) {
				return fail("%s has no border to move for that", w.title)
			}
		}
	case "fold":
		if !slices.Contains(a.Collapsed, w.key) {
			a.Collapsed = append(a.Collapsed, w.key)
		}
	case "unfold":
		a.Collapsed = slices.DeleteFunc(a.Collapsed, func(k string) bool { return k == w.key })
	case "lock":
		if !slices.Contains(a.Pinned, w.key) {
			a.Pinned = append(a.Pinned, w.key)
		}
	case "unlock":
		a.Pinned = slices.DeleteFunc(a.Pinned, func(k string) bool { return k == w.key })
	case "tab":
		switch {
		case len(rest) == 0 || len(rest) == 1 && strings.EqualFold(rest[0], "off"):
			// out of its group, into a place of its own
			zone := "right"
			for _, d := range snapZoneDefs {
				if r := a.regionOf(w.key); r != nil && slices.Contains(a.group(d.Name), r) {
					zone = d.Name
				}
			}
			a.moveTo(w.key, zone, -1)
		default:
			var to *snapNode
			if o, _, ok := c.snapFind(rest); ok {
				to = a.regionOf(o.key)
			} else if rs := a.group(strings.Join(rest, " ")); len(rs) > 0 {
				to = rs[0]
			}
			if to == nil {
				return fail("tab NAME WIDGET: the widget to share a place with, or a region, or off")
			}
			a.dropInto(w.key, to.ID)
		}
	}
	if sub == "move" || sub == "add" || sub == "float" || sub == "tab" {
		c.snapMoved(a, w.key)
	}
	undo := len(c.snap.undo)
	c.snapSave(a)
	if sub == "lock" || sub == "unlock" {
		c.snap.undo = c.snap.undo[:min(undo, len(c.snap.undo))] // nothing moved: nothing to undo
	}
	return ok()
}
