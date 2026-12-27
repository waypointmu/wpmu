// SPDX-License-Identifier: GPL-3.0-or-later

package client

// widgetcmd.go is /widget and its picker: the player's arrangement of a GMCP+ game's widgets
// (SPEC.3 3.2.23). Only these and the screen's own controls change it; no package can.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/widgetset"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

const widgetUsage = `% /widget                         the picker (arrows, space)
% /widget list
% /widget keys [on|off]            short keys (a1) in the titles
% NAME may be a widget's key: /widget move a1 right
% /widget add NAME [ZONE]          ZONE: left right top bottom float, or a region of yours
%                                  (/snapregion); a game's widgets and packages' alike
% /widget move NAME ZONE [N]       N: position along the edge
% /widget float NAME [COL ROW]
% /widget size NAME COLS [ROWS]    0: wpmu chooses
% /widget style NAME STYLE
% /widget pin|unpin NAME           shown at every place
% /widget remove NAME, undo       undo: put back the last one removed
% /widget fold|unfold|lock|unlock NAME, title NAME on|off
% /widget tab NAME [WIDGET|off]     share a place with another widget, as tabs
% /widget never|offer NAME         whether to suggest it
% /widget view immersive|widgets|text
% /widget show VIEW, focus
% /widget screen                  hide or show the screen or widgets
% /widget scope place|kind         what the changes are kept for
% /widget reset [all]`

// words splits a command line; double or single quotes keep blanks.
func words(s string) []string {
	var out []string
	var b strings.Builder
	quote, in := rune(0), false
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				b.WriteRune(r)
			}
		case r == '"' || r == '\'' && !in:
			quote, in = r, true
		case r == ' ' || r == '\t':
			if in {
				out = append(out, b.String())
				b.Reset()
				in = false
			}
		default:
			b.WriteRune(r)
			in = true
		}
	}
	if in {
		out = append(out, b.String())
	}
	return out
}

// gpWidget finds a widget the player named: by id or name, else the one name starting so. A name
// of several words need not be quoted. rest are the words after it. A name or id given in full
// wins over a key, and a key (keys: id -> key) over the start of a name.
func gpWidget(list []gplus.WidgetInfo, keys map[string]string, args []string) (w gplus.WidgetInfo, rest []string, err error) {
	if len(args) == 0 {
		return w, nil, fmt.Errorf("which widget? /widget list shows them")
	}
	for n := len(args); n > 0; n-- {
		name := strings.Join(args[:n], " ")
		for _, x := range list {
			if strings.EqualFold(x.ID, name) || strings.EqualFold(x.Name, name) {
				return x, args[n:], nil
			}
		}
	}
	if id := gpKeyed(keys, args[0]); id != "" {
		for _, x := range list {
			if x.ID == id {
				return x, args[1:], nil
			}
		}
		return w, nil, fmt.Errorf("%s is %s, which is not offered here", strings.ToUpper(args[0]), id)
	}
	var found []gplus.WidgetInfo
	for _, x := range list {
		if p := strings.ToLower(args[0]); strings.HasPrefix(strings.ToLower(x.ID), p) || strings.HasPrefix(strings.ToLower(x.Name), p) {
			found = append(found, x)
		}
	}
	if len(found) == 1 {
		return found[0], args[1:], nil
	}
	if len(found) > 1 {
		var names []string
		for _, x := range found {
			names = append(names, x.ID)
		}
		return w, nil, fmt.Errorf("%q could be %s", args[0], strings.Join(names, ", "))
	}
	return w, nil, fmt.Errorf("no widget %q here; /widget list shows them", args[0])
}

func widgetLine(x gplus.WidgetInfo, key string) string {
	mark := gpcell.CheckMark(x.Chosen, false)
	extra := ""
	if x.Chosen {
		extra = "  " + x.Zone
	}
	if x.Pinned {
		extra += "  pinned"
	}
	if len(x.Styles) > 1 {
		var s []string
		for _, st := range x.Styles {
			if st.ID == x.Style {
				s = append(s, "*"+st.ID)
			} else {
				s = append(s, st.ID)
			}
		}
		extra += "  styles " + strings.Join(s, " ")
	}
	if x.NeverOffer {
		extra += "  not offered"
	}
	return gpcell.Clean(fmt.Sprintf("%-3s %s %s (%s)%s", strings.ToUpper(key), mark, x.Name, x.ID, extra))
}

// gpAdded says where an added widget shows, when it does not show now.
func (c *Client) gpAdded(s *Session, id string) {
	v := s.gpv
	v.dirty = true
	m := c.gpModel(v)
	for _, p := range m.Widgets {
		if p.ID == id {
			return
		}
	}
	c.gpSay(s.World.Name, "% Added "+id+". It shows in the widgets view (/widget view widgets), or everywhere with /widget pin "+id+".")
}

// gpRemoved is the widget the player removed last, as it was, for /widget undo.
type gpRemoved struct {
	w     gplus.PlacedWidget
	whole bool // it was on the screen: w says how it looked
	index int  // among the widgets of its zone
	place string
}

func gpPlace(m *gplus.Model) string { return m.Place.Kind + "\n" + m.Place.ID }

// gpRemove takes a widget away here (the [x], x on its title, /widget remove, the picker) and
// remembers it. say tells how to get it back.
func (c *Client) gpRemove(s *Session, id string, say bool) error {
	v := s.gpv
	v.dirty = true
	m := c.gpModel(v)
	r := &gpRemoved{index: -1, place: gpPlace(m)}
	zones := map[string]int{}
	for _, p := range m.Widgets {
		if p.ID == id {
			r.w, r.whole, r.index = *p, true, zones[p.Zone]
			break
		}
		zones[p.Zone]++
	}
	if !r.whole {
		for _, x := range v.world.Catalogue() {
			if x.ID == id && (x.Chosen || x.Pinned) {
				r.w = gplus.PlacedWidget{ID: x.ID, Name: x.Name, Zone: x.Zone, Pinned: x.Pinned}
			}
		}
	}
	if err := v.world.Remove(id); err != nil {
		return err
	}
	v.dirty = true
	if r.w.ID == "" { // it was not there
		return nil
	}
	v.removed = r
	if say {
		unpinned := ""
		if r.w.Pinned {
			unpinned = " and unpinned it"
		}
		c.gpSay(s.World.Name, "% Removed "+r.w.Name+unpinned+". /widget undo puts it back.")
	}
	return nil
}

// gpUndo puts the removed widget back as it was.
func (c *Client) gpUndo(s *Session) error {
	v := s.gpv
	r := v.removed
	if r == nil {
		return fmt.Errorf("nothing to put back")
	}
	v.dirty = true
	if m := c.gpModel(v); gpPlace(m) != r.place {
		return fmt.Errorf("%s was removed at another place; go back there, or /widget add %s", r.w.Name, r.w.ID)
	}
	w, p := v.world, r.w
	v.dirty = true
	// Move adds it, also one that was pinned here from another place
	if err := w.Move(p.ID, p.Zone, p.X, p.Y, r.index); err != nil {
		return err
	}
	v.removed = nil
	if r.whole {
		if p.W > 0 || p.H > 0 {
			if err := w.Resize(p.ID, p.W, p.H); err != nil {
				return err
			}
		}
		if len(p.Styles) > 1 {
			if err := w.SetStyle(p.ID, p.Style); err != nil {
				return err
			}
		}
		if err := w.SetOptions(p.ID, gplus.WidgetOptions{Collapsed: &p.Collapsed, TitleBar: &p.TitleBar, Locked: &p.Locked,
			Window: &p.Window, TextSize: &p.TextSize, Opacity: &p.Opacity, Tab: &p.Tab}); err != nil {
			return err
		}
	}
	if p.Pinned {
		return w.Pin(p.ID, true)
	}
	return nil
}

func (c *Client) cmdWidget(_ *gtfparser.Interp, args string) gtfparser.Value {
	fail := func(format string, a ...any) gtfparser.Value {
		c.out(gpcell.Clean("% /widget: " + fmt.Sprintf(format, a...)))
		return gtfparser.Int(0)
	}
	ok := func() gtfparser.Value {
		c.scheduleRender()
		return gtfparser.Int(1)
	}
	// definitions and switches: new, on, off, delete, and the first part of list
	handled, mine := c.userWidgetCommand(args)
	if handled {
		return ok()
	}
	argv := words(args)
	sub := ""
	if len(argv) > 0 {
		sub, argv = strings.ToLower(argv[0]), argv[1:]
	}
	if sub == "help" {
		for _, l := range widgetset.Usage {
			c.out(l)
		}
		for _, l := range strings.Split(widgetUsage, "\n") {
			c.out(l)
		}
		return gtfparser.Int(1)
	}
	if sub == "keys" {
		switch {
		case len(argv) == 0:
			c.gpSetKeys(!c.gpKeysShown())
		case len(argv) == 1 && (strings.EqualFold(argv[0], "on") || strings.EqualFold(argv[0], "off")):
			c.gpSetKeys(strings.EqualFold(argv[0], "on"))
		default:
			return fail("keys, keys on or keys off")
		}
		state := "off"
		if c.gpKeysShown() {
			state = "on"
		}
		c.out("% /widget: keys in the widgets' titles are " + state + ".")
		return ok()
	}
	if handled, res := c.snapWidgetCmd(sub, argv); handled {
		return res
	}
	s := c.fg()
	if mine > 0 && (s == nil || s.gpv == nil || len(s.gpv.world.Packages()) == 0) {
		return ok() // the list was the player's own widgets alone
	}
	if n := c.askNotice(); n != nil && s != nil && s.gpv != nil && len(s.gpv.world.Packages()) == 0 {
		return fail("answer the question above the input line first: the screens are waiting for it.")
	}
	if s == nil || s.gpv == nil || len(s.gpv.world.Packages()) == 0 {
		return fail("this world's game has no GMCP+ screens or widgets.")
	}
	v := s.gpv
	w := v.world
	v.dirty = true
	list := w.Catalogue()
	switch sub {
	case "", "pick", "picker":
		if c.readerAlt("widget") {
			return ok()
		}
		if len(list) == 0 && len(c.gpOwnWidgets()) == 0 {
			return fail("no widgets are offered here.")
		}
		c.gpOpenPicker(s)
		return ok()
	case "list", "ls":
		m := c.gpModel(v)
		place := m.Place.Label
		if place == "" {
			place = strings.TrimSuffix(m.Place.Kind+":"+m.Place.ID, ":")
		}
		developer := ""
		if c.gpDeveloper() {
			developer = "; package developer mode is ON"
		}
		c.out(gpcell.Clean(fmt.Sprintf("%% Widgets at %s (view: %s, of %s)%s", orText(place, "no place"), m.Presentation, strings.Join(m.Available, " "), developer)))
		group := ""
		keys := c.gpWidgetKeys(s)
		for _, x := range list {
			if x.Group != group {
				group = x.Group
				c.out(gpcell.Clean("%  " + group))
			}
			c.out("%    " + widgetLine(x, keys[x.ID]))
		}
		return gtfparser.Int(int64(len(list)))
	case "view":
		if len(argv) != 1 {
			return fail("view immersive, widgets or text")
		}
		if err := w.SetView(strings.ToLower(argv[0])); err != nil {
			return fail("%v", err)
		}
		v.off = false
		if m := w.Model(); m.Presentation != m.Chosen {
			c.out("% /widget: " + m.Chosen + " is not offered here; showing " + m.Presentation + ".")
		}
		v.dirty = true
		return ok()
	case "show":
		if len(argv) != 1 {
			return fail("show VIEW")
		}
		for _, n := range c.gpModel(v).Nav {
			if strings.EqualFold(n.Name, argv[0]) || strings.EqualFold(n.Title, argv[0]) {
				if err := w.ShowView(n.Package, "", n.Name); err != nil {
					return fail("%v", err)
				}
				v.dirty = true
				return ok()
			}
		}
		var names []string
		for _, n := range c.gpModel(v).Nav {
			names = append(names, n.Name)
		}
		return fail("views here: %s", strings.Join(names, " "))
	case "undo":
		if err := c.gpUndo(s); err != nil {
			return fail("%s", strings.TrimPrefix(err.Error(), "gplus: "))
		}
		v.dirty = true
		return ok()
	case "screen":
		c.gpScreenToggle(s)
		return ok()
	case "focus":
		c.gpEnterFocus(s)
		return ok()
	case "scope":
		if len(argv) != 1 || argv[0] != "place" && argv[0] != "kind" {
			return fail("scope place (this place only) or kind (every place of its kind)")
		}
		w.EditKind(argv[0] == "kind")
		c.out("% /widget: changes are now kept for this " + argv[0] + ".")
		return ok()
	case "reset":
		var err error
		if len(argv) == 1 && argv[0] == "all" {
			err = w.ResetAll()
		} else if len(argv) == 0 {
			err = w.Reset()
		} else {
			return fail("reset, or reset all")
		}
		if err != nil {
			return fail("%v", err)
		}
		v.off = false
		return ok()
	}

	known := map[string]bool{"add": true, "remove": true, "move": true, "float": true, "size": true, "style": true,
		"pin": true, "unpin": true, "fold": true, "unfold": true, "lock": true, "unlock": true, "title": true,
		"tab": true, "never": true, "offer": true, "later": true}
	if !known[sub] {
		return fail("unknown: %s (/widget help)", sub)
	}
	// what is arranged may include widgets of other places
	for _, p := range c.gpModel(v).Widgets {
		found := false
		for _, x := range list {
			found = found || x.ID == p.ID
		}
		if !found {
			list = append(list, gplus.WidgetInfo{ID: p.ID, Name: p.Name, Zone: p.Zone, Styles: p.Styles, Style: p.Style, Chosen: true, Pinned: p.Pinned})
		}
	}
	x, rest, err := gpWidget(list, c.gpWidgetKeys(s), argv)
	if err != nil {
		return fail("%v", err)
	}
	number := func(s string) (float64, bool) {
		n, err := strconv.Atoi(s)
		return float64(n), err == nil && n >= 0 && n <= 10000
	}
	on, off := true, false
	switch sub {
	case "add":
		if len(rest) > 1 {
			return fail("add NAME [ZONE]")
		}
		err = w.Choose(x.ID)
		if err == nil && len(rest) == 1 {
			err = w.Move(x.ID, strings.ToLower(rest[0]), 0, 0, -1)
		}
		if err == nil {
			c.gpAdded(s, x.ID)
		}
	case "remove":
		err = c.gpRemove(s, x.ID, true)
	case "move":
		if len(rest) < 1 || len(rest) > 2 {
			return fail("move NAME ZONE [POSITION]")
		}
		at := -1
		if len(rest) == 2 {
			n, good := number(rest[1])
			if !good {
				return fail("not a position: %s", rest[1])
			}
			at = max(int(n)-1, 0)
		}
		err = w.Move(x.ID, strings.ToLower(rest[0]), 0, 0, at)
	case "float":
		col, row := 0.0, 0.0
		if len(rest) == 2 {
			var a, b bool
			col, a = number(rest[0])
			row, b = number(rest[1])
			if !a || !b {
				return fail("float NAME [COL ROW]")
			}
		} else if len(rest) != 0 {
			return fail("float NAME [COL ROW]")
		}
		err = w.Move(x.ID, gplus.ZoneFloat, col, row, -1)
	case "size":
		if len(rest) < 1 || len(rest) > 2 {
			return fail("size NAME COLS [ROWS]")
		}
		width, good := number(rest[0])
		height := 0.0
		if len(rest) == 2 {
			var b bool
			height, b = number(rest[1])
			good = good && b
		}
		if !good {
			return fail("size NAME COLS [ROWS]")
		}
		err = w.Resize(x.ID, width, height)
	case "style":
		if len(rest) != 1 {
			var s []string
			for _, st := range x.Styles {
				s = append(s, st.ID)
			}
			return fail("style NAME STYLE; %s has: %s", x.Name, strings.Join(s, " "))
		}
		style := rest[0]
		for _, st := range x.Styles {
			if strings.EqualFold(st.Name, style) || strings.EqualFold(st.ID, style) {
				style = st.ID
			}
		}
		err = w.SetStyle(x.ID, style)
	case "pin":
		err = w.Pin(x.ID, len(rest) == 0 || rest[0] != "off")
	case "unpin":
		err = w.Pin(x.ID, false)
	case "fold":
		err = w.SetOptions(x.ID, gplus.WidgetOptions{Collapsed: &on})
	case "unfold":
		err = w.SetOptions(x.ID, gplus.WidgetOptions{Collapsed: &off})
	case "lock":
		err = w.SetOptions(x.ID, gplus.WidgetOptions{Locked: &on})
	case "unlock":
		err = w.SetOptions(x.ID, gplus.WidgetOptions{Locked: &off})
	case "title":
		if len(rest) != 1 || rest[0] != "on" && rest[0] != "off" {
			return fail("title NAME on|off")
		}
		bar := rest[0] == "on"
		err = w.SetOptions(x.ID, gplus.WidgetOptions{TitleBar: &bar})
	case "tab":
		group := strings.Join(rest, " ")
		err = w.SetOptions(x.ID, gplus.WidgetOptions{Tab: &group})
	case "never":
		err = w.NeverOffer(x.ID, true)
	case "offer":
		err = w.NeverOffer(x.ID, false)
	case "later":
		w.Dismiss(x.ID)
	}
	if err != nil {
		return fail("%s", strings.TrimPrefix(err.Error(), "gplus: "))
	}
	v.dirty = true
	return ok()
}

// ---- the picker ----

// It lists the game's widgets and, under a rule, the player's own (userwidgets.go).
type gpPicker struct {
	s     *Session
	sel   int
	off   int
	typed string      // the start of a key being typed
	at    layout.Rect // where it was drawn
	rows  []int       // the entry on each of its rows under the title, -1 for none
}

// gpOwnWidgets are the player's own widgets as the graphical client's picker lists them: what
// can be switched here.
func (c *Client) gpOwnWidgets() []widgetset.Status {
	list, err := c.userWidgets().List(c.jsWorld())
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(list, func(w widgetset.Status) bool { return w.Missing != "" && !w.Enabled })
}

// gpOwnClosed are the panels of a widget of the player's that the arrangement holds closed.
func (c *Client) gpOwnClosed(w widgetset.Status) []string {
	if c.snap.arr == nil {
		return nil
	}
	var out []string
	for _, x := range c.snap.widgets {
		if x.pkg && slices.Contains(c.snap.arr.Closed, x.key) &&
			(w.Package != "" && x.origin == w.Package || w.Script != "" && x.origin == "" && strings.EqualFold(x.title, w.Title())) {
			out = append(out, x.key)
		}
	}
	return out
}

// gpOwnSwitch turns a widget of the player's on or off in this world; one that is on but closed
// comes back.
func (c *Client) gpOwnSwitch(w widgetset.Status) error {
	closed := c.gpOwnClosed(w)
	var err error
	switch {
	case !w.Enabled:
		_, err = c.userWidgets().On(c.jsWorld(), w.ID, false)
	case len(closed) == 0:
		_, err = c.userWidgets().Off(c.jsWorld(), w.ID, false)
		return err
	}
	for _, key := range closed {
		c.snapDo("show", key)
	}
	return err
}

func (c *Client) gpOpenPicker(s *Session) {
	c.gp.picker = &gpPicker{s: s}
	if s.gpv != nil {
		s.gpv.focus = false
	}
	c.scheduleRender()
}

func (c *Client) gpClosePicker() {
	c.gp.picker = nil
	c.ui.Overlay = nil
	c.scheduleRender()
}

const pickerHelp = "space on/off  left/right zone  s style  p pin  v view  a1 jump  Esc"

// gpDrawPicker puts the open picker over the screen.
func (c *Client) gpDrawPicker() {
	p := c.gp.picker
	if p == nil || p.s != c.fg() || p.s.gpv == nil {
		return
	}
	list, own := p.s.gpv.world.Catalogue(), c.gpOwnWidgets()
	n := len(list) + len(own)
	if n == 0 {
		c.gpClosePicker()
		return
	}
	p.sel = max(min(p.sel, n-1), 0)
	type line struct {
		text string
		item int
	}
	var lines []line
	group, at := "", 0
	keys := c.gpWidgetKeys(p.s)
	for i, x := range list {
		if x.Group != group {
			group = x.Group
			lines = append(lines, line{group, -1})
		}
		if i == p.sel {
			at = len(lines)
		}
		lines = append(lines, line{" " + widgetLine(x, keys[x.ID]), i})
	}
	if len(list) > 0 && len(own) > 0 {
		rule := "─"
		if c.asciiOnly() {
			rule = "-"
		}
		lines = append(lines, line{strings.Repeat(rule, 72), -1})
	}
	for i, x := range own {
		if len(list)+i == p.sel {
			at = len(lines)
		}
		mark := gpcell.CheckMark(x.Enabled && len(c.gpOwnClosed(x)) == 0, c.asciiOnly())
		lines = append(lines, line{fmt.Sprintf("     %s %s", mark, x.Title()), len(list) + i})
	}
	w := max(min(c.ui.W-2, 72), 10)
	h := max(min(len(lines)+3, c.ui.OutRows()), 4)
	rows := h - 2
	p.off = max(min(p.off, at, len(lines)-rows), 0, min(at-rows+1, len(lines)-rows))
	g := layout.NewGrid(w, h)
	side := '│'
	if c.asciiOnly() {
		side = '|'
	}
	put := func(y int, s string, a layout.Attr) {
		cells := ui.PlainCells(gpcell.Clean(s), a)
		for x := 0; x < w; x++ {
			cl := layout.Cell{R: ' ', A: a}
			switch {
			case x == 0 || x == w-1:
				cl = layout.Cell{R: side}
			case x-1 < len(cells) && x < w-1:
				cl = cells[x-1]
			}
			g.Set(x, y, cl)
		}
	}
	put(0, " Widgets here", gpcell.Chip(c.ui.Depth, gpcell.ChipFront))
	cur := 1
	p.rows = p.rows[:0]
	for i := 0; i < rows; i++ {
		l := line{item: -1}
		if p.off+i < len(lines) {
			l = lines[p.off+i]
		}
		a := layout.Attr{}
		switch {
		case l.item < 0:
			a.Bold = true
		case l.item == p.sel:
			a = gpcell.Chip(c.ui.Depth, gpcell.ChipOn)
			cur = i + 1
		}
		put(i+1, l.text, a)
		p.rows = append(p.rows, l.item)
	}
	put(h-1, pickerHelp, layout.Attr{Dim: true})
	p.at = layout.Rect{X: max((c.ui.W-w)/2, 0), Y: max((c.ui.OutRows()-h)/2, 0), W: w, H: h}
	c.ui.Overlay = &ui.Overlay{X: p.at.X, Y: p.at.Y, Grid: g, CurX: 1, CurY: cur}
}

// gpPickerMouse: a click switches an entry, the wheel moves, a click outside closes.
func (c *Client) gpPickerMouse(b, x, y int) {
	p := c.gp.picker
	switch {
	case b&64 != 0:
		p.sel = max(p.sel+b&3*2-1, 0)
		c.scheduleRender()
	case b&(3|32) != 0:
	case !inRect(p.at, x, y):
		c.gpClosePicker()
	default:
		if i := y - p.at.Y - 1; i >= 0 && i < len(p.rows) && p.rows[i] >= 0 {
			p.sel = p.rows[i]
			c.gpPickerKeys(" ")
		}
	}
}

// gpPickerKeys takes every key while the picker is open.
func (c *Client) gpPickerKeys(raw string) bool {
	p := c.gp.picker
	if p == nil {
		return false
	}
	if p.s != c.fg() || p.s.gpv == nil {
		c.gpClosePicker()
		return false
	}
	s, w := p.s, p.s.gpv.world
	list, own := w.Catalogue(), c.gpOwnWidgets()
	n := len(list) + len(own)
	if n == 0 {
		c.gpClosePicker()
		return true
	}
	p.sel = max(min(p.sel, n-1), 0)
	var x gplus.WidgetInfo // the game's entry under the cursor, none on the player's own
	if p.sel < len(list) {
		x = list[p.sel]
	}
	var err error
	name := gpKeyNames[raw]
	if c.gpPickerJump(p, list, raw) {
		c.scheduleRender()
		return true
	}
	switch {
	case name == "esc" || name == "enter" || raw == "q" || raw == "\x07":
		c.gpClosePicker()
		return true
	case name == "up":
		p.sel = max(p.sel-1, 0)
	case name == "down":
		p.sel = min(p.sel+1, n-1)
	case name == "space" && p.sel >= len(list):
		err = c.gpOwnSwitch(own[p.sel-len(list)])
	case raw == "v":
		m := w.Model()
		err = w.SetView(nextOf(m.Available, m.Presentation))
	case p.sel >= len(list): // the rest is about a game's widget
	case name == "space":
		if x.Chosen {
			err = c.gpRemove(s, x.ID, false)
		} else {
			err = w.Choose(x.ID)
		}
	case name == "left" || name == "right":
		zone := x.Zone
		i := 0
		for j, z := range gpZones {
			if z == zone {
				i = j
			}
		}
		d := 1
		if name == "left" {
			d = len(gpZones) - 1
		}
		err = w.Move(x.ID, gpZones[(i+d)%len(gpZones)], 0, 0, -1)
	case raw == "s":
		var ids []string
		for _, st := range x.Styles {
			ids = append(ids, st.ID)
		}
		if len(ids) > 0 {
			err = w.SetStyle(x.ID, nextOf(ids, x.Style))
		}
	case raw == "p":
		err = w.Pin(x.ID, !x.Pinned)
	}
	c.gpError(s, err)
	s.gpv.dirty = true
	c.scheduleRender()
	return true
}

func orText(s, or string) string {
	if s == "" {
		return or
	}
	return s
}
