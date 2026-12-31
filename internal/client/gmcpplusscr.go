// SPDX-License-Identifier: GPL-3.0-or-later

package client

// gmcpplusscr.go shows the foreground world's GMCP+ presentation (internal/gpcell) around the
// game text and operates it: the keyboard (SPEC.3 3.2.7 and 3.2.13) and the mouse. The input line
// stays under the status line and always takes typing; where a screen places a full-width textport
// both sit directly under the text, with the rest of the screen below. The screen has the keyboard
// only after the focus key, and gives it back on Esc or on any key that is not its own.

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

// transitionTime is how long the text takes to move, in four whole-cell steps; a screen may say
// otherwise for its own (<transition ref="textport">). Typing and output go on meanwhile.
const transitionTime = 200 * time.Millisecond

// frameTime is between two frames of a moving drawing: about eight a second.
const frameTime = 125 * time.Millisecond

// gpMove starts a transition.
func (c *Client) gpMove(v *gpView, d time.Duration) {
	v.anim, v.animFor = time.Time{}, 0
	if c.gpMotion() && d > 0 {
		v.anim, v.animFor = c.cfg.Now(), min(d, 2*time.Second)
	}
}

// gpShows reports whether a model has anything of its own to draw.
func gpShows(m *gplus.Model) bool {
	if len(m.Screens)+len(m.Widgets)+len(m.Notices) > 0 || m.Presentation == gplus.Widgets {
		return true
	}
	if m.Presentation != gplus.TextOnly {
		return false
	}
	// the text presentation chosen where something else is offered, or panels with something in them
	return len(m.Available) > 1 ||
		slices.ContainsFunc(m.Panels, func(p gplus.PanelView) bool { return p.Data != nil || p.Unavailable != "" })
}

// gpModel is the current model of a view.
func (c *Client) gpModel(v *gpView) *gplus.Model {
	if v.model == nil || v.dirty {
		v.dirty = false
		v.model = v.world.Model()
	}
	return v.model
}

// gpArea is what the docked panels (DevTools, /panel) and the hint bar leave of the output window:
// the screen is laid out in it. beside says that panels take part of the window.
func (c *Client) gpArea() (area layout.Rect, beside bool) {
	area = layout.Rect{W: c.ui.W, H: c.ui.OutRows()}
	if area.W < 20 || area.H < 5 {
		return area, false // the host layer draws nothing here
	}
	hl := c.hostLayout()
	if len(hl.panels) == 0 && !hl.bar {
		return area, false
	}
	return rectOf(hl.res.Centre), len(hl.panels) > 0
}

// gpShift puts a screen drawn for area where area is on a w x h output window, controls and all.
func gpShift(res *gpcell.Result, area layout.Rect, w, h int, beside bool) {
	g, over := layout.NewGrid(w, h), make([]bool, w*h)
	for y := 0; y < res.Grid.H && area.Y+y < h; y++ {
		for x := 0; x < res.Grid.W && area.X+x < w; x++ {
			g.Set(area.X+x, area.Y+y, res.Grid.At(x, y))
			if len(res.Over) == res.Grid.W*res.Grid.H {
				over[(area.Y+y)*w+area.X+x] = res.Over[y*res.Grid.W+x]
			}
		}
	}
	res.Grid, res.Over = g, over
	res.Text.X, res.Text.Y = res.Text.X+area.X, res.Text.Y+area.Y
	for _, list := range [][]gpcell.Control{res.Controls, res.Close} {
		for i := range list {
			if r := &list[i].Rect; r.W > 0 && r.H > 0 {
				r.X, r.Y = r.X+area.X, r.Y+area.Y
			}
		}
	}
	// the input line moves up under the text only where nothing is beside the screen
	if beside || area.X != 0 || area.Y != 0 || area.W != w {
		res.InputAt = 0
	}
}

// gpSyncSurface draws the presentation (from syncUI).
func (c *Client) gpSyncSurface() {
	c.gp.active = false
	c.imm = immState{}
	c.gpSettings()
	s := c.fg()
	if p := c.gp.picker; p != nil && p.s != s {
		c.gpClosePicker()
	}
	if s == nil || s.gpv == nil {
		return
	}
	v := s.gpv
	if c.ui.Surf != nil || !c.ui.Visual {
		return
	}
	area, beside := c.gpArea()
	if area.W != c.gp.cols {
		c.gp.cols = area.W // a layout that asks for a width is chosen for the room there is
		c.gpSettings()
	}
	m := c.gpModel(v)
	if !gpShows(m) || area.H < 4 || area.W < 10 {
		v.focus = false
		return
	}
	if !beside && c.gpArranged(s) {
		v.focus = false
		return // widgets on their own are arranged with every other widget (snapui.go)
	}
	if on := m.Textport.Expanded; on != v.raised {
		v.raised = on
		d, move := transitionTime, m.Textport.Expand
		if !on {
			move = m.Textport.Shrink
		}
		if move != nil {
			d = time.Duration(move.MS) * time.Millisecond
		}
		c.gpMove(v, d)
	}
	step := 0.0
	if !v.anim.IsZero() {
		part := max(v.animFor/4, time.Millisecond)
		n := int(c.cfg.Now().Sub(v.anim)/part) + 1
		if n < 4 {
			step = float64(n) / 4
			time.AfterFunc(part, c.scheduleRender)
		} else {
			v.anim = time.Time{}
		}
	}
	// a moving drawing gets a new time when its next frame is due; in between, whatever else
	// redraws the client (typing above all) shows the frame that is drawn already
	now := c.cfg.Now()
	watched := c.watched()
	due := v.result.Animating && watched && !now.Before(v.next)
	if due || v.clock == 0 {
		v.clock = now.UnixMilli()
	}
	if m.Presentation == gplus.TextOnly {
		// the text and the switch alone: no lists of the game's data, no offers of widgets
		bare := *m
		bare.Panels, bare.Notices = nil, nil
		m = &bare
	}
	var imm []immWidget
	if m.Presentation == gplus.Immersive && len(m.Screens) > 0 && !v.off {
		imm = c.immWidgets()
	}
	col := immRoom(imm, area.W)
	area.W -= col
	cols, _ := strconv.Atoi(c.gpVar("gmcpplus_textport_cols"))
	noRoom := ""
	if beside {
		noRoom = "No room for the screen beside the open panels: close or shrink them."
	}
	pixels := c.gpPixels(v)
	viewscreen := c.gpViewscreen(s, v)
	o := gpcell.Options{W: area.W, H: area.H, NoRoom: noRoom, Depth: c.ui.Depth, ASCII: c.asciiOnly(),
		Textport: c.gpVar("gmcpplus_textport"), Size: c.gpVar("gmcpplus_textport_size"), MaxCols: cols,
		Hidden: v.off && m.Presentation != gplus.TextOnly, Raised: m.Textport.Expanded && !v.off, Step: step, Focused: v.focus, Developer: c.gpDeveloper(),
		Widgets: len(v.world.Catalogue()) > 0,
		OffKey:  c.gpKeySetting("gmcpplus_key_screen", "F4"), Art: v.drawing, Image: v.image, Viewscreen: viewscreen, Carry: c.gpCarry(s, area), State: v.state, Pixels: pixels,
		Motion: c.gpMotion(), Clock: v.clock}
	if c.gpKeysShown() {
		o.Keys = c.gpWidgetKeys(s)
	}
	res, took := v.last, time.Duration(0)
	window := fmt.Sprint(c.ui.W, c.ui.OutRows())
	if key := window + gpDrawKey(m, o, area, beside, v); key != v.key {
		start := time.Now()
		res = gpcell.Draw(m, o)
		if v.focus && gpIndex(res.Controls, v.state.Focus) < 0 {
			// what had the keyboard is gone: the control now in its place takes it
			if len(res.Controls) == 0 {
				v.focus = false
			} else {
				i := max(gpIndex(v.result.Controls, v.state.Focus), 0)
				v.state.Focus = res.Controls[min(i, len(res.Controls)-1)].ID
			}
			o.Focused = v.focus
			res = gpcell.Draw(m, o)
		}
		took = time.Since(start)
		if col > 0 || area != (layout.Rect{W: c.ui.W, H: c.ui.OutRows()}) {
			gpShift(&res, area, c.ui.W, c.ui.OutRows(), beside)
		}
		v.last, v.took = res, took
		v.key = window + gpDrawKey(m, o, area, beside, v) // drawing may have scrolled something
		if res.Degraded {
			// what was left out may fit another frame, from what is kept now; a few tries, then
			// the screen stays as it is until something changes
			if v.retries < 3 {
				v.retries++
				v.key = ""
				time.AfterFunc(frameTime, c.scheduleRender)
			}
			if !v.slow {
				v.slow = true
				c.gpSay(v.world.Name(), "% GMCP+: this screen takes too long to draw, so parts of it may be missing. /set gmcpplus_motion=off or /set gmcpplus_pixels=off may help.")
			}
		}
	}
	// what is drawn over the screen writes on its grid: it gets a copy
	grid := *res.Grid
	grid.Cells = slices.Clone(res.Grid.Cells)
	res.Grid, res.Over = &grid, slices.Clone(res.Over)
	v.result = res
	c.immDraw(imm, area, col, res.Grid, res.Over)
	// moving drawings: one frame at a time, only while what is drawn here moves, and never more
	// than a fifth of the time spent drawing them. The terminal writes only the cells that
	// changed; the input line is not redrawn for it.
	// (and only while somebody can see it: watched.go)
	if res.Animating {
		c.tmuxWatch()
	}
	if res.Animating && watched && !now.Before(v.next) {
		wait := min(max(frameTime, 4*v.took), 2*time.Second)
		v.next = now.Add(wait)
		time.AfterFunc(wait, c.scheduleRender)
	}
	c.ui.Surf = &ui.Surface{Grid: res.Grid, Text: res.Text, Over: res.Over, InputAt: res.InputAt}
	c.gp.active = true
	c.mouseWant = true
}

// gpDrawKey says everything a drawn screen depends on.
func gpDrawKey(m *gplus.Model, o gpcell.Options, area layout.Rect, beside bool, v *gpView) string {
	pix := ""
	if p := o.Pixels; p != nil {
		pix = fmt.Sprint(p.Tier, p.FontInk, p.CellAspect)
	}
	clock := int64(0)
	if v.last.Animating {
		clock = o.Clock
	}
	return fmt.Sprintf("%p %d %+v %t %d %d %t %s %q %s %t %t %t %g %t %t %t %q %t %d %x %s %v %s %+v", m, m.Rev, area, beside, o.Depth, o.MaxCols,
		o.ASCII, o.Textport, o.Size, o.NoRoom, o.Hidden, o.Raised, o.Focused, o.Step, o.Developer, o.Widgets, o.Motion, o.OffKey,
		o.Keys != nil, clock, v.state.Fingerprint(), pix, o.Keys, v.vs.stamp(), o.Carry)
}

func gpIndex(list []gpcell.Control, id string) int {
	return slices.IndexFunc(list, func(k gpcell.Control) bool { return k.ID == id })
}

// gpMouseRegions makes the drawn controls clickable (after the host layer, which owns the mouse
// regions of a frame).
func (c *Client) gpMouseRegions() {
	if !c.gp.active || c.dtv != nil && c.dtv.zoom || c.fg() == nil || c.fg().gpv == nil || c.gp.picker != nil {
		return
	}
	s, v := c.fg(), c.fg().gpv
	// below the host layer's regions: a panel floating over the screen takes its own clicks
	n := len(c.hits)
	defer func() { c.hits = append(slices.Clone(c.hits[n:]), c.hits[:n]...) }()
	for _, k := range v.result.Close {
		if k.Rect.W > 0 && k.Rect.H > 0 {
			c.hits = append(c.hits, hitRegion{r: k.Rect, click: func() { c.gpActivate(s, k) }})
		}
	}
	for _, k := range v.result.Controls {
		if k.Rect.W <= 0 || k.Rect.H <= 0 {
			continue
		}
		if k.Kind != "rows" {
			c.hits = append(c.hits, hitRegion{r: k.Rect, click: func() { c.gpActivate(s, k) }})
			continue
		}
		for y := 0; y < k.Rect.H && k.Off+y < len(k.Rows); y++ {
			row := k.Off + y
			c.hits = append(c.hits, hitRegion{r: layout.Rect{X: k.Rect.X, Y: k.Rect.Y + y, W: k.Rect.W, H: 1},
				click: func() {
					v.state.Cursor[k.ID] = row
					k.Cursor = row
					c.gpActivate(s, k)
				},
				wheel: func(dir int) {
					v.focus, v.state.Focus = true, k.ID
					v.state.Cursor[k.ID] = max(min(k.Cursor+dir*wheelLines, len(k.Rows)-1), 0)
					c.scheduleRender()
				}})
		}
	}
}

var gpKeyNames = map[string]string{
	"\t": "tab", "\x1b[Z": "btab", "\r": "enter", "\n": "enter", " ": "space", "\x1b": "esc",
	"\x1b[A": "up", "\x1bOA": "up", "\x1b[B": "down", "\x1bOB": "down",
	"\x1b[C": "right", "\x1bOC": "right", "\x1b[D": "left", "\x1bOD": "left",
	"\x1bOP": "f1", "\x1b[11~": "f1", "\x1bOQ": "f2", "\x1b[12~": "f2", "\x1bOR": "f3", "\x1b[13~": "f3",
	"\x1bOS": "f4", "\x1b[14~": "f4", "\x1b[15~": "f5", "\x1b[17~": "f6", "\x1b[18~": "f7",
	"\x1b[19~": "f8", "\x1b[20~": "f9", "\x1b[21~": "f10", "\x1b[23~": "f11", "\x1b[24~": "f12",
}

// gpKeySetting is a key setting as written: F1 to F12, Tab, or ^X for a control key.
func (c *Client) gpKeySetting(name, def string) string {
	if v := strings.TrimSpace(c.in.Var(name)); v != "" {
		return v
	}
	return def
}

func gpKeyIs(raw, setting string) bool {
	if len(setting) == 2 && setting[0] == '^' {
		return raw == string(rune(unicode.ToUpper(rune(setting[1]))&0x1f))
	}
	return gpKeyNames[raw] != "" && gpKeyNames[raw] == strings.ToLower(setting)
}

// gpFirstKey is the length of the first key of what a read gave: a terminal may deliver several
// keys at once.
func gpFirstKey(s string) int {
	if s == "" {
		return 0
	}
	if s[0] != 0x1b {
		_, n := utf8.DecodeRuneInString(s)
		return n
	}
	if len(s) > 2 && (s[1] == '[' || s[1] == 'O') {
		for i := 2; i < len(s); i++ {
			if s[i] >= 0x40 && s[i] <= 0x7e {
				return i + 1
			}
		}
	}
	if len(s) == 1 || s[1] == 0x1b {
		return 1
	}
	_, n := utf8.DecodeRuneInString(s[1:]) // Alt and a key
	return 1 + n
}

// gpKeys gives the screen the keys that are its own and returns the rest.
func (c *Client) gpKeys(s string) string {
	for s != "" {
		n := gpFirstKey(s)
		if !c.gpKey(s[:n]) {
			return s
		}
		s = s[n:]
		if s != "" {
			c.Render() // the next key acts on what this one made of the screen
		}
	}
	return ""
}

// gpKey offers one key to the screen; true means it was taken.
func (c *Client) gpKey(raw string) bool {
	s := c.fg()
	if s == nil || s.gpv == nil {
		return false
	}
	v := s.gpv
	if !c.gp.active {
		return c.gpViewKey(s, raw) // widgets arranged by the client: only its view switch is here
	}
	if gpKeyIs(raw, c.gpKeySetting("gmcpplus_key_screen", "F4")) && c.gpModel(v).Presentation != gplus.TextOnly {
		c.gpScreenToggle(s)
		return true
	}
	if !v.focus {
		key := c.gpKeySetting("gmcpplus_key_focus", "Tab")
		// Tab enters the screen only from an empty input line with no output waiting
		if !gpKeyIs(raw, key) || strings.EqualFold(key, "tab") && (c.in.Input().Text() != "" || s.scr.Paused) {
			return false
		}
		c.gpEnterFocus(s)
		return true
	}
	list := v.result.Controls
	i := gpIndex(list, v.state.Focus)
	if i < 0 {
		v.focus = false
		c.scheduleRender()
		return false
	}
	k := list[i]
	move := func(d int) {
		v.state.Focus = list[(i+d+len(list))%len(list)].ID
	}
	defer c.scheduleRender()
	switch gpKeyNames[raw] {
	case "tab":
		move(1)
	case "btab":
		move(-1)
	case "esc":
		v.focus = false
	case "up", "down":
		d := 1
		if gpKeyNames[raw] == "up" {
			d = -1
		}
		if k.Kind == "rows" && (d < 0 && k.Cursor > 0 || d > 0 && k.Cursor < len(k.Rows)-1) {
			v.state.Cursor[k.ID] = k.Cursor + d
		} else {
			move(d)
		}
	case "left", "right":
		d := 1
		if gpKeyNames[raw] == "left" {
			d = -1
		}
		if k.Kind == "slider" {
			v.state.Slide[k.ID] = math.Max(k.Min, math.Min(k.Value+float64(d)*k.Step, k.Max))
		} else {
			move(d)
		}
	case "enter", "space":
		c.gpActivate(s, k)
	case "":
		r, n := utf8.DecodeRuneInString(raw)
		if n == len(raw) && unicode.IsPrint(r) {
			if k.Kind == "title" && c.gpTitleKey(s, k, r) {
				return true
			}
			for _, o := range list {
				if o.Letter != "" && strings.EqualFold(o.Letter, raw) {
					v.state.Focus = o.ID
					c.gpActivate(s, o)
					return true
				}
			}
		}
		v.focus = false // anything else is typing
		return false
	default:
		v.focus = false
		return false
	}
	return true
}

func (c *Client) gpEnterFocus(s *Session) {
	v := s.gpv
	if len(v.result.Controls) == 0 {
		return
	}
	v.focus = true
	if gpIndex(v.result.Controls, v.state.Focus) < 0 {
		// the screen's own controls before the bar's
		v.state.Focus = v.result.Controls[0].ID
		for _, k := range v.result.Controls {
			if k.Kind != "bar" {
				v.state.Focus = k.ID
				break
			}
		}
	}
	c.scheduleRender()
}

// gpScreenToggle hides the screen or the widgets, or shows them again as they were.
func (c *Client) gpScreenToggle(s *Session) {
	v := s.gpv
	v.off, v.focus = !v.off, false
	c.scheduleRender()
}

// gpError shows why something the player did could not be done.
func (c *Client) gpError(s *Session, err error) {
	if err == nil {
		return
	}
	text := err.Error()
	if errors.Is(err, gplus.ErrUnavailable) {
		text = strings.TrimPrefix(text, gplus.ErrUnavailable.Error()+": ")
	}
	c.gpSay(s.World.Name, "% "+strings.TrimPrefix(text, "gplus: "))
}

// gpActivate does what a control does.
func (c *Client) gpActivate(s *Session, k gpcell.Control) {
	v := s.gpv
	if v == nil {
		return
	}
	defer c.scheduleRender()
	if k.Action != "" && !(k.Kind == "close" && k.Disabled) {
		c.gpAction(s, k.Action)
		return
	}
	if k.Disabled {
		if k.Why != "" {
			c.gpSay(s.World.Name, "% "+k.Why)
		}
		return
	}
	ev := k.Event
	if ev.Target == "" {
		return
	}
	switch k.Kind {
	case "rows":
		if k.Cursor < 0 || k.Cursor >= len(k.Rows) {
			return
		}
		ev.Key, ev.Value = k.Rows[k.Cursor].Key, k.Rows[k.Cursor].Value
	case "slider":
		if x, ok := v.state.Slide[k.ID]; ok {
			ev.Value = x
			delete(v.state.Slide, k.ID)
		}
	}
	c.gpError(s, v.world.Activate(ev))
}

// gpAction is a control of the client's own.
func (c *Client) gpAction(s *Session, action string) {
	v := s.gpv
	verb, arg, _ := strings.Cut(action, ":")
	switch verb {
	case "screen":
		c.gpScreenToggle(s)
	case "picker":
		c.gpOpenPicker(s)
	case "layout":
		c.gpOpenLayoutMenu(s)
	case "view":
		v.off = false
		c.gpError(s, v.world.SetView(arg))
	case "widgets":
		if !v.off && c.gpModel(v).Presentation == gplus.Widgets {
			c.gpOpenPicker(s) // it closes itself when there is nothing to list
			break
		}
		v.off = false
		c.gpError(s, v.world.SetView(gplus.Widgets))
	case "show":
		if i := strings.LastIndex(arg, ":"); i > 0 {
			c.gpError(s, v.world.ShowView(arg[:i], "", arg[i+1:]))
		}
	case "add":
		if err := v.world.Choose(arg); err != nil {
			c.gpError(s, err)
		} else {
			c.gpAdded(s, arg)
		}
	case "later":
		v.world.Dismiss(arg)
	case "never":
		c.gpError(s, v.world.NeverOffer(arg, true))
	case "remove":
		c.gpError(s, c.gpRemove(s, arg, true))
		v.focus = false // the next space or Enter typed must not remove the next one
	case "title":
		for _, p := range c.gpModel(v).Widgets {
			if p.ID == arg {
				on := !p.Collapsed
				c.gpError(s, v.world.SetOptions(arg, gplus.WidgetOptions{Collapsed: &on}))
			}
		}
	case "tab":
		// tab:<zone>:<group>:<widget>
		i := strings.LastIndex(arg, ":")
		if i > 0 {
			v.state.Tab[arg[:i]] = arg[i+1:]
			v.state.Focus = "title:" + arg[i+1:]
		}
	}
	v.dirty = true
}

var gpZones = []string{gplus.ZoneLeft, gplus.ZoneRight, gplus.ZoneTop, gplus.ZoneBottom, gplus.ZoneFloat}

func nextOf(list []string, now string) string {
	return list[(slices.Index(list, now)+1)%len(list)]
}

// gpTitleKey arranges the widget whose title has the keyboard.
func (c *Client) gpTitleKey(s *Session, k gpcell.Control, r rune) bool {
	v := s.gpv
	id := strings.TrimPrefix(k.Action, "title:")
	var p *gplus.PlacedWidget
	for _, w := range c.gpModel(v).Widgets {
		if w.ID == id {
			p = w
		}
	}
	if p == nil {
		return false
	}
	var err error
	switch r {
	case 'm':
		err = v.world.Move(id, nextOf(gpZones, p.Zone), 0, 0, -1)
	case 's':
		var ids []string
		for _, st := range p.Styles {
			ids = append(ids, st.ID)
		}
		if len(ids) > 0 {
			err = v.world.SetStyle(id, nextOf(ids, p.Style))
		}
	case 'p':
		err = v.world.Pin(id, !p.Pinned)
	case 'c':
		c.gpAction(s, "title:"+id)
	case 'x':
		if p.Locked {
			c.gpSay(s.World.Name, "% "+p.Name+" is locked: /widget unlock "+p.ID+" first.")
			return true
		}
		err = c.gpRemove(s, id, true)
		v.focus = false // as with its [x]
	case '+', '=', '-':
		d := 2.0
		if r == '-' {
			d = -2
		}
		w, h := p.W, p.H
		if p.Zone == gplus.ZoneTop || p.Zone == gplus.ZoneBottom {
			if h == 0 {
				h = 4
			}
			h = math.Max(h+d/2, 1)
		} else {
			if w == 0 {
				w = float64(max(k.Rect.W, 16))
			}
			w = math.Max(w+d, 8)
		}
		err = v.world.Resize(id, w, h)
	default:
		return false
	}
	c.gpError(s, err)
	v.dirty = true
	return true
}
