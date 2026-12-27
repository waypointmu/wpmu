// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

// The whole area above the status line: the client's bar, the player's widgets, the screen, and
// the room for the player's own text (SPEC.3 3.2.13). The input line is never part of this area:
// it stays under the status line (Result.InputAt may move the two up to the text). Widgets are placed from the player's arrangement only; no
// property of a package moves or sizes them. The text keeps the size the player chose
// (textport_default, large unless set) whatever the screen, the widgets or the terminal's size:
// everything else gives way, down to one line.

import (
	"image"
	"slices"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/ui/mudart"
	"github.com/waypointmu/wpmu/internal/layout"
)

// raisedShare is the percentage of the screen's room a raised text takes.
const raisedShare = 80

// What the text keeps.
const (
	MinTextRows = 8
	MinTextCols = 40
)

// Options say how to draw a model.
type Options struct {
	W, H  int // the area
	Depth layout.Depth
	ASCII bool // the terminal does not show UTF-8
	// Textport is the player's textport_layout ("auto", "left", "right", "stacked"), Size
	// textport_default ("compact", "balanced", "large"), MaxCols textport_max_cols.
	Textport, Size string
	MaxCols        int
	Hidden         bool // the player hid the screen or widgets: one line offers them back
	// Raised: the screen's script raised the text. The text takes most of the screen's room and
	// the screen stays above it, with its controls; the player's widgets are not touched.
	Raised bool
	Step   float64 // of a transition, from 0 to 1; 1 or 0: none
	// Focused means the keyboard is on the screen; State.Focus says where.
	Focused   bool
	Developer bool // developer mode of the packages is on
	Widgets   bool // there are widgets to choose here
	OffKey    string
	// Keys are the widgets' short keys, shown in their titles; nil: not shown.
	Keys map[string]string
	// NoRoom, when set, is said in place of the names where there is no room for the screen.
	NoRoom string
	// Motion lets drawings move: their repeating animations are shown at Clock (milliseconds),
	// and Result.Animating says to draw again.
	Motion bool
	Clock  int64
	// Art reads a drawing of a package; nil or a nil result: no art.
	Art func(pkg, name string) *mudart.Doc
	// Image reads a raster picture a drawing names (a package file); nil or an error: left out.
	Image func(pkg, name string) (image.Image, error)
	// Viewscreen gives the picture a package's viewscreen shows now, for the packages that may draw
	// it, to be painted at about w x h pixels: the picture and a number that changes when it does.
	// nil, or a nil picture (none yet): the widget's fallback is shown.
	Viewscreen func(hosts []string, w, h int) (image.Image, uint64)
	State      *State
	// Carry is a widget the player is moving with the mouse: it is drawn floating where the pointer has
	// it (in the cells of this area), and the zone it came from closes up around the gap.
	Carry *Carry
	// Budget is what the frame may take; 0: Budget.
	Budget time.Duration
	// Pixels, when set, draws a screen that is art in sub-cell pixels (pix.go).
	Pixels *Pixels
}

// Carry is where a widget being dragged is drawn: its top left, in cells of Options' W x H.
type Carry struct {
	ID   string
	X, Y int
	// W and H are the box it had where it was taken (0: the usual float).
	W, H int
}

// State is what the player did to the view that is not the arrangement: it lasts as long as the
// connection.
type State struct {
	Focus  string
	Cursor map[string]int     // the chosen row of a list
	Off    map[string]int     // the first row shown of a list
	Scroll map[string]int     // the first row shown of a part of the screen
	Tab    map[string]string  // tab group -> the widget shown
	Slide  map[string]float64 // a slider being moved
	hist   map[string]*series
	cache  *artCache
	// painters are the drawings painted where characters would be drawn (painted.go).
	painters map[string]*Pixels
}

type series struct {
	rev  uint64
	vals []float64
}

// NewState returns an empty one.
func NewState() *State {
	return &State{Cursor: map[string]int{}, Off: map[string]int{}, Scroll: map[string]int{}, Tab: map[string]string{},
		Slide: map[string]float64{}, hist: map[string]*series{}}
}

func (s *State) sample(id string, v float64, rev uint64, limit int) []float64 {
	h := s.hist[id]
	if h == nil {
		if len(s.hist) >= 256 {
			return []float64{v}
		}
		h = &series{}
		s.hist[id] = h
	}
	if h.rev != rev || len(h.vals) == 0 {
		h.rev = rev
		h.vals = append(h.vals, v)
	}
	limit = max(min(limit, 500), 2)
	if len(h.vals) > limit {
		h.vals = slices.Clone(h.vals[len(h.vals)-limit:])
	}
	return h.vals
}

// Control is something the player can operate from the keyboard or the mouse.
type Control struct {
	ID     string
	Kind   string // "button", "toggle", "slider", "rows", "hit", "title", "tab", "bar"
	Label  string
	Letter string
	Rect   layout.Rect // empty: scrolled out of sight (focusing it brings it in)
	// Event is what the engine is told (Activate); zero Target: nothing of the game.
	Event gplus.Event
	// Action is something of the client's own: "screen", "picker", "view:<v>",
	// "show:<package>:<view>", "add:<widget>", "later:<widget>", "never:<widget>",
	// "title:<widget>", "tab:<group>:<widget>", "remove:<widget>" (the [x]).
	Action                string
	Rows                  []Row
	Cursor, Off           int
	Min, Max, Step, Value float64
	Disabled              bool
	Why                   string // why it is not available
}

// Result is a drawn area.
type Result struct {
	Grid *layout.Grid
	Text layout.Rect // the player's text goes here
	// Over marks cells that stay on top of the text: widgets the player floated.
	Over     []bool
	Controls []Control // in the order Tab goes through them
	// Close are the [x] of the widgets' titles: for the mouse only (the keyboard has x on a
	// title). A locked widget's is Disabled.
	Close []Control
	// Collapsed: there was no room, the screen is reduced to a line.
	Collapsed bool
	// Animating: something shown moves; draw again soon.
	Animating bool
	// Degraded: the frame's budget ran out and parts are missing.
	Degraded bool
	// InputAt, when positive, is the row of Grid before which the client shows its status line
	// and input window: directly under the text, where the screen placed a full-width textport.
	InputAt int
	// Sizes are the width and height of each widget's box as drawn (a widget in hand keeps them).
	Sizes map[string][2]int
}

type renderer struct {
	sizes map[string][2]int
	o     Options
	rev   uint64
	m     *gplus.Model
	// what the text keeps of the area: the player's chosen share, in cells
	needH, needW int
	honoured     bool // the text is where the screen placed its textport
	animating    bool
	measures     map[measureKey]measured
	budget       time.Duration
	deadline     time.Time
	work         int
	over         bool // the budget is used
	degraded     bool // and something was left out
}

func (r *renderer) focused(id string) bool { return r.o.Focused && r.o.State.Focus == id }

// Draw draws a model.
func Draw(m *gplus.Model, o Options) Result {
	if o.State == nil {
		o.State = NewState()
	}
	o.W, o.H = max(o.W, 1), max(o.H, 1)
	if o.MaxCols < 60 || o.MaxCols > 120 {
		o.MaxCols = 80
	}
	r := &renderer{o: o, rev: m.Rev, m: m, budget: o.Budget, sizes: map[string][2]int{}}
	if r.budget <= 0 {
		r.budget = Budget
	}
	r.deadline = time.Now().Add(r.budget)
	out := newCanvas(o.W, o.H, o.ASCII, layout.Attr{})
	area := layout.Rect{W: o.W, H: o.H}

	// the client's own lines: never more than leaves the text its room
	res := Result{}
	if o.Hidden {
		// the client's hide toggle: the text has all but its own line (3.2.13, rule 6)
		strip := r.bar2(o.W, 1)
		out.blit(strip, layout.Rect{W: o.W, H: 1}, 0)
		area.Y, area.H = 1, area.H-1
	} else {
		spare := max(o.H-MinTextRows, 1)
		bar := r.bar2(o.W, min(spare, 3))
		out.blit(bar, layout.Rect{Y: area.Y, W: o.W, H: bar.g.H}, 0)
		area.Y, area.H = area.Y+bar.g.H, area.H-bar.g.H
		if len(m.Notices) > 0 && area.H > MinTextRows {
			n := r.notice(o.W)
			out.blit(n, layout.Rect{Y: area.Y, W: o.W, H: n.g.H}, 0)
			area.Y, area.H = area.Y+n.g.H, area.H-n.g.H
		}
	}
	var hint *layout.Rect
	if o.Focused && area.H > 2 {
		hint = &layout.Rect{Y: o.H - 1, W: o.W, H: 1}
		area.H--
	}
	r.needH = max(int(float64(area.H)*r.portion(0.25, 0.35, 0.5)), min(MinTextRows, area.H))
	r.needW = min(area.W, max(MinTextCols, min(o.MaxCols, int(float64(area.W)*r.portion(0.38, 0.5, 0.65)))))

	var floats []*gplus.PlacedWidget
	docked := map[string][]*gplus.PlacedWidget{}
	for _, p := range m.Widgets {
		if c := o.Carry; c != nil && p.ID == c.ID {
			q := *p
			q.Zone, q.X, q.Y = gplus.ZoneFloat, float64(max(c.X-area.X, 1)), float64(max(c.Y-area.Y, 0))
			if c.W > 0 && c.H > 0 {
				q.W, q.H = float64(c.W+2), float64(c.H) // a float's frame is a cell round it
			}
			p = &q
		}
		if p.Zone == gplus.ZoneFloat {
			floats = append(floats, p)
		} else {
			docked[p.Zone] = append(docked[p.Zone], p)
		}
	}
	small := o.W < MinTextCols || area.H < MinTextRows+2
	switch {
	case o.Hidden:
		res.Text, res.Collapsed, floats = area, true, nil
	case small:
		res.Text, res.Collapsed, floats = r.summary(out, area), true, nil
	default:
		inner := r.zones(out, area, docked)
		switch m.Presentation {
		case gplus.Immersive:
			res.Text = r.immersive(out, inner)
		case gplus.Widgets:
			res.Text = inner
		default:
			res.Text = r.panels(out, inner)
		}
		if res.Text.H < min(r.needH, area.H) || res.Text.W < min(MinTextCols, area.W) {
			// something would take the text's room: the text first
			out.fill(area, ' ', layout.Attr{})
			out.ctl = slices.DeleteFunc(out.ctl, func(c Control) bool { return c.Rect.Y >= area.Y })
			res.Text, res.Collapsed = r.summary(out, area), true
		}
	}
	// a transition: the text moves to its new room in whole steps
	if o.Step > 0 && o.Step < 1 {
		if o.Raised {
			keep := int(float64(area.H) * (1 - o.Step) * 0.6)
			res.Text.Y, res.Text.H = res.Text.Y+keep, res.Text.H-keep
		} else {
			grow := int(float64(res.Text.Y-area.Y) * (1 - o.Step))
			res.Text.Y, res.Text.H = res.Text.Y-grow, res.Text.H+grow
		}
	}
	// the text's room is blank: its lines are drawn on top, and nothing may show through
	for i := range max(res.Text.W, 0) * max(res.Text.H, 0) {
		out.g.Set(res.Text.X+i%max(res.Text.W, 1), res.Text.Y+i/max(res.Text.W, 1), layout.Cell{R: ' '})
	}
	res.Over = make([]bool, o.W*o.H)
	r.floats(out, area, res.Text, floats, res.Over)
	if r.honoured && !res.Collapsed && len(floats) == 0 && res.Text.X == 0 && res.Text.W == o.W && res.Text.Y+res.Text.H < o.H {
		res.InputAt = res.Text.Y + res.Text.H
	}
	if hint != nil {
		r.hint(out, *hint)
	}
	res.Grid = out.g
	res.Animating = r.animating && !res.Collapsed
	res.Degraded = r.degraded
	for _, k := range out.ctl {
		if k.Kind == "close" {
			res.Close = append(res.Close, k)
		} else {
			res.Controls = append(res.Controls, k)
		}
	}
	res.Sizes = r.sizes
	return res
}

// ---- the client's bar ----

type item struct {
	text   string
	action string
	label  string
	on     bool
	view   bool // one of the view switch: the current one is shown pressed
}

// ViewBar is the client's line alone, with the first notice under it, for a host that lays out
// what is under it itself. Controls are in the returned grid's cells.
func ViewBar(m *gplus.Model, o Options) Result {
	if o.State == nil {
		o.State = NewState()
	}
	r := &renderer{o: o, rev: m.Rev, m: m, budget: Budget, sizes: map[string][2]int{}, deadline: time.Now().Add(Budget)}
	cv := r.bar2(max(o.W, 1), 1)
	if len(m.Notices) > 0 {
		bar, note := cv, r.notice(max(o.W, 1))
		cv = newCanvas(max(o.W, 1), bar.g.H+note.g.H, o.ASCII, layout.Attr{})
		cv.blit(bar, layout.Rect{W: cv.g.W, H: bar.g.H}, 0)
		cv.blit(note, layout.Rect{Y: bar.g.H, W: cv.g.W, H: note.g.H}, 0)
	}
	return Result{Grid: cv.g, Controls: cv.ctl}
}

// viewSwitch is "Immersive View | Widgets ▾ | Text Only", as the graphical client has it: what
// is seen now is pressed, and in the widgets view Widgets opens the list of them.
func (r *renderer) viewSwitch() []item {
	m, o := r.m, r.o
	now := m.Presentation
	if o.Hidden {
		now = gplus.TextOnly
	}
	var out []item
	for _, v := range []string{gplus.Immersive, gplus.Widgets, gplus.TextOnly} {
		if v != m.Presentation && !slices.Contains(m.Available, v) {
			continue
		}
		it := item{view: true, on: v == now}
		switch v {
		case gplus.Immersive:
			it.text, it.action, it.label = "Immersive View", "view:"+v, "show the immersive screen"
		case gplus.Widgets:
			// the mark keeps its room, so the switch does not move between views
			mark := " "
			if now == gplus.Immersive {
				mark = "" // the list has a button of its own here
			}
			if it.on && o.Widgets {
				mark = "▾"
				if o.ASCII {
					mark = "v"
				}
			}
			it.text, it.action, it.label = "Widgets "+mark, "widgets", "show or choose widgets"
			if now == gplus.Immersive {
				it.text = "Widgets"
			}
		default:
			it.text, it.action, it.label = "Text Only", "view:"+v, "show the text only"
		}
		chips := !o.ASCII && o.Depth >= layout.Depth256
		if chips {
			it.text = " " + it.text + " "
		}
		if len(out) > 0 && !chips {
			sep := "│"
			if o.ASCII {
				sep = "|"
			}
			out = append(out, item{text: sep})
		}
		out = append(out, it)
		if v == gplus.Widgets && now == gplus.Immersive {
			// beside a game's screen the list opens from here; "Widgets" changes the view
			mark := "▾"
			if o.ASCII {
				mark = "v"
			}
			if chips {
				mark = " " + mark + " "
			}
			out = append(out, item{view: true, text: mark, action: "picker", label: "choose widgets"})
		}
	}
	if len(out) > 0 {
		mark := "▾"
		if o.ASCII {
			mark = "v"
		}
		text := "Layout " + mark
		if !o.ASCII && o.Depth >= layout.Depth256 {
			text = " " + text + " "
		} else {
			sep := "│"
			if o.ASCII {
				sep = "|"
			}
			out = append(out, item{text: sep})
		}
		out = append(out, item{view: true, text: text, action: "layout", label: "arrange the panels"})
	}
	return out
}

// flowItems lays controls out on at most rows lines.
func (r *renderer) flowItems(w, rows int, items []item, a layout.Attr) *canvas {
	type at struct{ x, y, w int }
	var pos []at
	x, y := 0, 0
	for _, it := range items {
		n := min(textWidth(Clean(it.text)), w)
		if x > 0 && x+n > w {
			x, y = 0, y+1
		}
		pos = append(pos, at{x, y, n})
		x += n + 1
	}
	cv := newCanvas(w, min(y+1, rows), r.o.ASCII, a)
	for i, it := range items {
		p := pos[i]
		s := a
		if it.on {
			s.Bold, s.Underline = true, true
			if it.view {
				s.Reverse = true
			}
		}
		focus := it.action != "" && r.focused("bar:"+it.action)
		if it.view && !r.o.ASCII && r.o.Depth >= layout.Depth256 {
			// a segmented control: what is seen is filled
			tone := ChipIdle
			if it.on {
				tone = ChipOn
			}
			s = Chip(r.o.Depth, tone)
			s.Underline = focus
		} else if focus {
			s.Reverse = !s.Reverse
		}
		if p.y < cv.g.H {
			cv.text(p.x, p.y, p.w, it.text, s)
		}
		if it.action == "" {
			continue
		}
		c := Control{ID: "bar:" + it.action, Kind: "bar", Action: it.action, Label: nz(it.label, it.text)}
		if p.y < cv.g.H {
			c.Rect = layout.Rect{X: p.x, Y: p.y, W: p.w, H: 1}
		}
		cv.ctl = append(cv.ctl, c)
	}
	return cv
}

func (r *renderer) bar2(w, rows int) *canvas {
	m, o := r.m, r.o
	var items []item
	if o.Developer {
		items = append(items, item{text: "DEVELOPER MODE", on: true})
	}
	items = append(items, r.viewSwitch()...)
	if o.Hidden {
		return r.flowItems(w, rows, items, layout.Attr{})
	}
	if len(m.Nav) > 1 && m.Presentation == gplus.Immersive {
		items = append(items, item{text: "|"})
		wide, active := 0, 0
		for i, n := range m.Nav {
			wide += textWidth(Clean(n.Title)) + 1
			if n.Active {
				active = i
			}
		}
		view := func(i int, text, label string) item {
			n := m.Nav[(i+len(m.Nav))%len(m.Nav)]
			return item{text: text, action: "show:" + n.Package + ":" + n.Name, label: label}
		}
		if wide > w && len(m.Nav) > 3 {
			// too many for a line: the one before, this one, the one after
			now := view(active, Clean(m.Nav[active].Title)+" ("+itoa(active+1)+"/"+itoa(len(m.Nav))+")", m.Nav[active].Title)
			now.on = true
			items = append(items, view(active-1, "[<]", "the view before"), now, view(active+1, "[>]", "the next view"))
		} else {
			for _, n := range m.Nav {
				items = append(items, item{text: n.Title, action: "show:" + n.Package + ":" + n.Name, on: n.Active})
			}
		}
	} else if m.Place.Label != "" {
		items = append(items, item{text: "| " + m.Place.Label})
	}
	return r.flowItems(w, rows, items, layout.Attr{Dim: false})
}

// toggle is the client's one control that hides and shows the screen or the widgets.
func (r *renderer) notice(w int) *canvas {
	n := r.m.Notices[0]
	more := ""
	if len(r.m.Notices) > 1 {
		more = " (+" + itoa(len(r.m.Notices)-1) + ")"
	}
	return r.flowItems(w, 1, []item{
		{text: "New here: " + Clean(n.Name) + more},
		{text: "[add]", action: "add:" + n.ID, label: "add " + n.Name},
		{text: "[later]", action: "later:" + n.ID, label: "not now"},
		{text: "[never]", action: "never:" + n.ID, label: "never offer " + n.Name},
	}, layout.Attr{Bold: true})
}

func (r *renderer) hint(cv *canvas, at layout.Rect) {
	var cur *Control
	for i := range cv.ctl {
		if cv.ctl[i].ID == r.o.State.Focus {
			cur = &cv.ctl[i]
		}
	}
	s := "Tab: next   Esc: back to typing"
	if cur != nil {
		keys := "Enter: use"
		switch cur.Kind {
		case "rows":
			keys = "Up/Down: row   Enter: choose"
			if cur.Event.Target == "" {
				keys = "Up/Down: scroll"
			}
		case "slider":
			keys = "Left/Right: change   Enter: set"
		case "title":
			keys = "m move  s style  p pin  c fold  x remove  +/- size"
		}
		if cur.Disabled {
			keys = "not available"
		}
		s = Clean(cur.Label) + " - " + keys + "   Tab: next   Esc: type"
		if cur.Why != "" {
			s = Clean(cur.Label) + " - " + cur.Why + "   Tab: next   Esc: type"
		}
	}
	a := layout.Attr{Reverse: true}
	cv.fill(at, ' ', a)
	cv.text(at.X, at.Y, at.W, s, a)
}

// summary is the screen reduced to one line; the rest is the text's.
func (r *renderer) summary(cv *canvas, area layout.Rect) layout.Rect {
	names := r.names()
	if len(names) == 0 || area.H < 2 {
		return area
	}
	line := strings.Join(names, " | ")
	if r.o.NoRoom != "" {
		line = r.o.NoRoom
	}
	cv.text(area.X, area.Y, area.W, line, layout.Attr{Dim: true})
	area.Y, area.H = area.Y+1, area.H-1
	return area
}

// names are the titles of what is shown.
func (r *renderer) names() []string {
	m := r.m
	var names []string
	for _, s := range m.Screens {
		names = append(names, nz(s.Title, s.View))
	}
	for _, p := range m.Widgets {
		names = append(names, p.Name)
	}
	for _, p := range m.Panels {
		names = append(names, p.Title)
	}
	return names
}

// ---- a part of the screen that may be taller than its room ----

// viewport draws content of the given height into at, scrolled so that the focused control
// shows.
func (r *renderer) viewport(cv *canvas, key string, at layout.Rect, height int, fill layout.Attr, draw func(*canvas)) {
	if at.W <= 0 || at.H <= 0 {
		return
	}
	src := newCanvas(at.W, max(height, at.H), r.o.ASCII, fill)
	draw(src)
	r.scrolled(cv, key, at, src)
}

// scrolled shows src in at, from the row that keeps the focused control in sight.
func (r *renderer) scrolled(cv *canvas, key string, at layout.Rect, src *canvas) {
	off := max(min(r.o.State.Scroll[key], src.g.H-at.H), 0)
	if r.o.Focused {
		for _, c := range src.ctl {
			if c.ID != r.o.State.Focus {
				continue
			}
			if c.Rect.Y < off {
				off = c.Rect.Y
			} else if end := c.Rect.Y + min(c.Rect.H, at.H); end > off+at.H {
				off = end - at.H
			}
		}
	} else {
		off = 0
	}
	r.o.State.Scroll[key] = off
	cv.blit(src, at, off)
	if src.g.H > at.H {
		more := '↓'
		if r.o.ASCII {
			more = 'v'
		}
		if off+at.H >= src.g.H {
			more = '↑'
			if r.o.ASCII {
				more = '^'
			}
		}
		cv.put(at.X+at.W-1, at.Y+at.H-1, at.X+at.W, more, layout.Attr{Reverse: true})
	}
}

// ---- widgets ----

// box is a docked widget, or several sharing it as tabs.
type box struct {
	group   string
	widgets []*gplus.PlacedWidget
}

func boxes(zone string, list []*gplus.PlacedWidget) []box {
	var out []box
	at := map[string]int{}
	for _, p := range list {
		if p.Tab == "" {
			out = append(out, box{widgets: []*gplus.PlacedWidget{p}})
			continue
		}
		if i, ok := at[p.Tab]; ok {
			out[i].widgets = append(out[i].widgets, p)
			continue
		}
		at[p.Tab] = len(out)
		out = append(out, box{group: zone + ":" + p.Tab, widgets: []*gplus.PlacedWidget{p}})
	}
	return out
}

// shown is the widget of a box on top: the chosen tab, else the first.
func (r *renderer) shown(b box) *gplus.PlacedWidget {
	for _, p := range b.widgets {
		if p.ID == r.o.State.Tab[b.group] {
			return p
		}
	}
	return b.widgets[0]
}

func (r *renderer) widgetCtx(p *gplus.PlacedWidget) ctx {
	return ctx{s: panelled(r.style(p.Tokens)), pkg: p.Package, scope: "w:", fill: true}
}

// bar colours a title line from edge to edge in the accent colour: what is already written on it
// keeps its characters and takes an ink that reads. Cells that have a colour of their own (the
// open tab) keep it.
func bar(cv *canvas, at layout.Rect, fill layout.Color) {
	for x := at.X; x < min(at.X+at.W, cv.g.W); x++ {
		if x < 0 || at.Y < 0 || at.Y >= cv.g.H {
			continue
		}
		c := cv.g.At(x, at.Y)
		if c.A.BG.Kind == layout.Default || c.A.BG == fill {
			c.A.BG, c.A.FG, c.A.Underline = fill, inkOn(fill), false
			cv.g.Set(x, at.Y, c)
		}
	}
}

// content is what a widget shows, and the name its title says. A package that begins its content
// with a heading saying the title again (as its screens need) has it said once, in the title.
func content(p *gplus.PlacedWidget) (*gplus.Node, string) {
	if p.Content == nil || !p.TitleBar {
		return p.Content, p.Name
	}
	name := p.Name
	var without func(n *gplus.Node, depth int) (*gplus.Node, bool)
	without = func(n *gplus.Node, depth int) (*gplus.Node, bool) {
		if n.Widget != "vbox" || len(n.Children) < 2 || depth > 3 {
			return n, false
		}
		first := n.Children[0]
		kids := n.Children[1:]
		switch {
		case (first.Widget == "label" || first.Widget == "drawing" && first.Drawing != nil && len(first.Drawing.Hits) == 0 && len(first.Events) == 0):
			title, head := strings.ToLower(Clean(p.Name)), strings.ToLower(strings.TrimSpace(Clean(words(first))))
			word, _, _ := strings.Cut(title, " ")
			if head == "" || !strings.HasPrefix(head, title) && !strings.HasPrefix(title, head+" ") && head != word+"s" {
				return n, false
			}
			if rest := strings.TrimPrefix(head, title); rest != head && rest != "" {
				name = p.Name + rest // "Alert condition: yellow"
			}
		default:
			k, ok := without(first, depth+1)
			if !ok {
				return n, false
			}
			kids = append([]*gplus.Node{k}, kids...)
		}
		out := *n
		out.Children = kids
		return &out, true
	}
	n, _ := without(p.Content, 0)
	return n, name
}

// boxHeight is what a box asks for at width w.
func (r *renderer) boxHeight(b box, w int) int {
	p := r.shown(b)
	head := 0
	if p.TitleBar || len(b.widgets) > 1 {
		head = 1
	}
	if p.Collapsed {
		return max(head, 1)
	}
	if p.H > 0 {
		return max(int(p.H), 1)
	}
	body := 0
	c := r.widgetCtx(p)
	if p.Unavailable != "" {
		body, c.reason = 1, p.Unavailable
	}
	if n, _ := content(p); n != nil {
		nat, _ := r.measure(n, w, c)
		body += nat
	} else if head == 0 {
		body++
	}
	return head + body
}

// closeWidth is the cells of a title's [x].
const closeWidth = 3

// closeBox draws the client's [x] of a widget's title; no package draws or moves it.
func closeBox(cv *canvas, p *gplus.PlacedWidget, x, y int, under bool) {
	a := layout.Attr{Bold: true}
	why := ""
	if p.Locked {
		a = layout.Attr{Dim: true}
		why = p.Name + " is locked: /widget unlock " + p.ID + " first."
	}
	a.Underline = under // the title's underline runs on under its key and [x]
	cv.text(x, y, closeWidth, CloseMark(cv.ascii), a)
	id := "remove:" + p.ID
	cv.ctl = append(cv.ctl, Control{ID: id, Kind: "close", Action: id, Label: p.Name, Disabled: p.Locked, Why: why,
		Rect: layout.Rect{X: x, Y: y, W: closeWidth, H: 1}})
}

// widget draws a box into at.
func (r *renderer) widget(cv *canvas, b box, at layout.Rect) {
	p := r.shown(b)
	if at.W <= 0 || at.H <= 0 {
		return
	}
	if r.sizes != nil {
		r.sizes[p.ID] = [2]int{at.W, min(r.boxHeight(b, at.W), at.H)} // its own height, not the zone's
	}
	st := r.widgetCtx(p).s
	title := layout.Attr{Bold: true, Underline: true}
	if p.Unavailable != "" {
		title = layout.Attr{Dim: true, Underline: true}
	}
	if st.rich {
		cv.fill(at, ' ', st.base)
		title = layout.Attr{FG: inkOn(st.mark), BG: st.mark, Bold: true}
	}
	body, heading := content(p)
	if len(b.widgets) > 1 {
		x := at.X
		limits := r.tabLimits(b, at.W)
		if st.rich {
			cv.fill(layout.Rect{X: at.X, Y: at.Y, W: at.W, H: 1}, ' ', layout.Attr{})
		}
		for i, t := range b.widgets {
			s := layout.Attr{Dim: true}
			id := "tab:" + b.group + ":" + t.ID
			name := " " + Clean(t.Name) + " "
			if t == p {
				s = title
				id = "title:" + t.ID
			}
			if r.focused(id) {
				s.Reverse = true
			}
			n := min(textWidth(name), at.X+at.W-x)
			key := r.keyOf(t)
			if key != "" {
				fit := min(textWidth(name), at.X+at.W-x-len(key)-closeWidth)
				if limits != nil {
					fit = min(fit, limits[i])
				}
				if fit > 0 {
					n = fit
				} else {
					key = ""
				}
			}
			k := Control{ID: id, Kind: "tab", Action: id, Label: t.Name}
			if t == p {
				k = Control{ID: id, Kind: "title", Action: id, Label: t.Name}
			}
			if n > 0 {
				if key != "" && n > 1 && n < textWidth(name) {
					// a cut name does not run into its key
					cv.text(x, at.Y, n-1, name, s)
					cv.text(x+n-1, at.Y, 1, " ", s)
				} else {
					cv.text(x, at.Y, n, name, s)
				}
				k.Rect = layout.Rect{X: x, Y: at.Y, W: n, H: 1}
			}
			cv.ctl = append(cv.ctl, k)
			if key != "" {
				keyedClose(cv, t, key, x+n, at.Y, t == p)
				n += len(key) + closeWidth
			} else if n > 0 && x+n+closeWidth <= at.X+at.W {
				closeBox(cv, t, x+n, at.Y, t == p)
				n += closeWidth
			}
			if st.rich && t == p {
				bar(cv, layout.Rect{X: x, Y: at.Y, W: n, H: 1}, st.mark)
			}
			x += n + 1
		}
		if st.rich {
			// the bar of the tabs: the open one in the accent colour, the others on a deeper one
			bar(cv, layout.Rect{X: at.X, Y: at.Y, W: at.W, H: 1}, mix(st.mark, st.panel, 0.55))
		}
		at.Y, at.H = at.Y+1, at.H-1
	} else if p.TitleBar || p.Collapsed {
		s := title
		id := "title:" + p.ID
		if r.focused(id) {
			s.Reverse = true
		}
		name := Clean(heading)
		if p.Collapsed {
			if cv.ascii {
				name += " [+]"
			} else {
				name += " ▸"
			}
		}
		key := r.keyOf(p)
		if key != "" && at.W < len(key)+closeWidth {
			key = ""
		}
		w := at.W // what is left for the name beside the [x], and the widget's short key
		if key != "" {
			w -= len(key) + closeWidth
		} else if w > closeWidth+2 {
			w -= closeWidth
		}
		nameW := w
		if key != "" {
			nameW = max(w-1, 0)
		}
		cv.fill(layout.Rect{X: at.X, Y: at.Y, W: at.W, H: 1}, ' ', s)
		fill := st.mark
		if r.focused(id) {
			fill = layout.Color{Kind: layout.RGB, R: 255, G: 255, B: 255}
		}
		if st.rich {
			cv.fill(layout.Rect{X: at.X, Y: at.Y, W: at.W, H: 1}, ' ', layout.Attr{BG: fill})
			// a space before the name, where it fits whole with one
			in := boolInt(textWidth(name) < nameW)
			cv.text(at.X+in, at.Y, nameW-in, name, layout.Attr{FG: inkOn(fill), BG: fill, Bold: true})
		} else {
			cv.text(at.X, at.Y, nameW, name, s)
		}
		cv.ctl = append(cv.ctl, Control{ID: id, Kind: "title", Action: id, Label: p.Name, Rect: layout.Rect{X: at.X, Y: at.Y, W: w + len(key), H: 1}})
		if key != "" {
			keyedClose(cv, p, key, at.X+w, at.Y, !st.rich)
		} else if w < at.W {
			closeBox(cv, p, at.X+w, at.Y, !st.rich)
		}
		if st.rich {
			// the key and the [x] stand on the bar too
			for x := at.X + w; x < at.X+at.W && x < cv.g.W; x++ {
				k := cv.g.At(x, at.Y)
				k.A.BG, k.A.FG, k.A.Underline = fill, inkOn(fill), false
				cv.g.Set(x, at.Y, k)
			}
		}
		at.Y, at.H = at.Y+1, at.H-1
	}
	if p.Collapsed || at.H <= 0 {
		return
	}
	c := r.widgetCtx(p)
	if p.Unavailable != "" {
		c.reason = p.Unavailable
		cv.text(at.X, at.Y, at.W, "("+p.Unavailable+")", c.s.dim)
		at.Y, at.H = at.Y+1, at.H-1
	}
	if body == nil {
		if !p.TitleBar {
			cv.text(at.X, at.Y, at.W, p.Name, c.s.dim)
		}
		return
	}
	// a widget shorter than its content scrolls to what has the keyboard
	nat, least := r.measure(body, at.W, c)
	if least <= at.H {
		nat = at.H
	}
	r.viewport(cv, "w:"+p.ID, at, nat, c.s.base, func(v *canvas) {
		r.node(v, body, layout.Rect{W: at.W, H: v.g.H}, c)
	})
}

// wants is the rows a box could use beyond what it asks for: more of a list, a larger drawing.
func (r *renderer) wants(b box, w int) int {
	p := r.shown(b)
	if p.Collapsed || p.H > 0 || p.Unavailable != "" {
		return 0
	}
	c := r.widgetCtx(p)
	var more func(n *gplus.Node, depth int) int
	more = func(n *gplus.Node, depth int) int {
		if n == nil || depth > maxDepth {
			return 0
		}
		switch n.Widget {
		case "list", "table", "log":
			return max(len(rowsOf(n.Props["rows"]))-maxListNat, 0)
		case "drawing":
			if f, ok := r.frame(n.Drawing); ok {
				return max(f.aspect(w)-r.drawingHeight(n, w, c), 0)
			}
		}
		total := 0
		for _, k := range n.Children {
			if n.Widget == "vbox" {
				total += more(k, depth+1)
			} else {
				total = max(total, more(k, depth+1))
			}
		}
		return total
	}
	n, _ := content(p)
	return more(n, 0)
}

// least is the fewest rows a box does with before its zone has to scroll.
func (r *renderer) least(b box, w, asked int) int {
	p := r.shown(b)
	n, _ := content(p)
	if p.Collapsed || p.H > 0 || p.Unavailable != "" || n == nil {
		return asked
	}
	_, low := r.measure(n, w, r.widgetCtx(p))
	return min(low+boolInt(p.TitleBar || len(b.widgets) > 1), asked)
}

// spread changes the heights h of the boxes of a column, with gap rows between, to fill height:
// spare rows go to those that can use them, and the last takes the rest so that the column's
// panels reach its end; when short, lists give rows before anything has to scroll.
func (r *renderer) spread(list []box, h []int, w, height, gap int) {
	spare := height - gap*(len(list)-1)
	for _, v := range h {
		spare -= v
	}
	room := make([]int, len(list))
	total := 0
	for i, b := range list {
		if spare > 0 {
			room[i] = r.wants(b, w)
		} else {
			room[i] = h[i] - r.least(b, w, h[i])
		}
		total += room[i]
	}
	if n := min(max(spare, -spare), total); n > 0 {
		sign, left := 1, n
		if spare < 0 {
			sign = -1
		}
		for i := range list {
			k := min(n*room[i]/total, left)
			h[i], room[i], left = h[i]+sign*k, room[i]-k, left-k
		}
		for i := 0; i < len(list) && left > 0; i++ {
			k := min(room[i], left)
			h[i], left = h[i]+sign*k, left-k
		}
		spare -= sign * n
	}
	if p := r.shown(list[len(list)-1]); spare > 0 && !p.Collapsed && p.H <= 0 {
		h[len(h)-1] += spare
	}
}

// column of boxes in a side zone.
func (r *renderer) side(cv *canvas, key string, list []box, at layout.Rect) {
	h := make([]int, len(list))
	for i, b := range list {
		h[i] = r.boxHeight(b, at.W)
	}
	r.spread(list, h, at.W, at.H, 1)
	total := len(list) - 1
	for _, v := range h {
		total += v
	}
	r.viewport(cv, key, at, total, layout.Attr{}, func(v *canvas) {
		y := 0
		for i, b := range list {
			r.widget(v, b, layout.Rect{Y: y, W: at.W, H: h[i]})
			y += h[i] + 1
		}
	})
}

// row of boxes in the top or bottom zone: the player's widths, the rest shared; wrapping.
func (r *renderer) rowRects(list []box, w int) (at []layout.Rect, height int) {
	const least = 24
	per := max(min(len(list), w/least), 1)
	x, y, tall, first := 0, 0, 0, 0
	// the boxes of one row are as tall as its tallest, so that the zone is filled
	level := func(end int) {
		for j := first; j < end; j++ {
			if p := r.shown(list[j]); !p.Collapsed && p.H <= 0 {
				at[j].H = tall
			}
		}
		first = end
	}
	for i, b := range list {
		bw := 0
		if p := r.shown(b); p.W > 0 {
			bw = min(int(p.W), w)
		} else {
			bw = max((w-(per-1))/per, 1)
		}
		if x > 0 && x+bw > w {
			level(i)
			x, y, tall = 0, y+tall, 0
		}
		h := r.boxHeight(list[i], bw)
		at = append(at, layout.Rect{X: x, Y: y, W: bw, H: h})
		x, tall = x+bw+1, max(tall, h)
	}
	level(len(list))
	return at, y + tall
}

func (r *renderer) band(cv *canvas, key string, list []box, at layout.Rect) {
	rects, h := r.rowRects(list, at.W)
	r.viewport(cv, key, at, h, layout.Attr{}, func(v *canvas) {
		for i, b := range list {
			r.widget(v, b, rects[i])
		}
	})
}

// zones docks the widgets around area and returns what is left. The text's minimum comes first:
// a narrow terminal shows the side zones above and below, and a short one scrolls them.
func (r *renderer) zones(cv *canvas, area layout.Rect, docked map[string][]*gplus.PlacedWidget) layout.Rect {
	top, bottom := boxes("top", docked[gplus.ZoneTop]), boxes("bottom", docked[gplus.ZoneBottom])
	left, right := boxes("left", docked[gplus.ZoneLeft]), boxes("right", docked[gplus.ZoneRight])
	sideWidth := func(list []box) int {
		if len(list) == 0 {
			return 0
		}
		w := 0
		for _, b := range list {
			w = max(w, int(r.shown(b).W))
		}
		if w == 0 {
			w = max(min(area.W/4, 34), 22)
			if r.m.Presentation == gplus.Widgets {
				// a very wide terminal has room for larger scopes and charts beside the text
				w = max(w, min(area.W/5, 48))
			}
		}
		return w
	}
	lw, rw := sideWidth(left), sideWidth(right)
	room := area.W - r.needW
	for lw+rw+boolInt(lw > 0)+boolInt(rw > 0) > room && max(lw, rw) > 16 {
		if lw >= rw {
			lw--
		} else {
			rw--
		}
	}
	if lw > 0 && lw+boolInt(rw > 0)*(rw+1)+1 > room {
		top, left, lw = append(top, left...), nil, 0
	}
	if rw > 0 && rw+1+boolInt(lw > 0)*(lw+1) > room {
		bottom, right, rw = append(bottom, right...), nil, 0
	}
	want := func(list []box) int {
		if len(list) == 0 {
			return 0
		}
		_, h := r.rowRects(list, area.W)
		return h
	}
	th, bh := want(top), want(bottom)
	// the text's rows, and for an immersive screen some of its own
	keep := r.needH
	if r.m.Presentation == gplus.Immersive {
		keep += 4
	}
	spare := max(area.H-keep, 0)
	if th+bh+boolInt(th > 0)+boolInt(bh > 0) > spare {
		share := max(spare/max(boolInt(th > 0)+boolInt(bh > 0), 1)-1, 0)
		th, bh = min(th, max(share, spare-bh-2)), min(bh, max(share, spare-th-2))
		th, bh = max(th, 0), max(bh, 0)
	}
	line := layout.Attr{Dim: true}
	rule, up := '─', '│'
	if r.o.ASCII {
		rule, up = '-', '|'
	}
	// filled panels part themselves from the text: the gap stays, without a line in it
	if r.o.Depth >= layout.Depth256 && !r.o.ASCII {
		rule, up = ' ', ' '
	}
	if th > 0 {
		r.band(cv, "zone:top", top, layout.Rect{X: area.X, Y: area.Y, W: area.W, H: th})
		cv.fill(layout.Rect{X: area.X, Y: area.Y + th, W: area.W, H: 1}, rule, line)
		area.Y, area.H = area.Y+th+1, area.H-th-1
	}
	if bh > 0 {
		cv.fill(layout.Rect{X: area.X, Y: area.Y + area.H - bh - 1, W: area.W, H: 1}, rule, line)
		r.band(cv, "zone:bottom", bottom, layout.Rect{X: area.X, Y: area.Y + area.H - bh, W: area.W, H: bh})
		area.H -= bh + 1
	}
	if lw > 0 {
		r.side(cv, "zone:left", left, layout.Rect{X: area.X, Y: area.Y, W: lw, H: area.H})
		cv.fill(layout.Rect{X: area.X + lw, Y: area.Y, W: 1, H: area.H}, up, line)
		area.X, area.W = area.X+lw+1, area.W-lw-1
	}
	if rw > 0 {
		cv.fill(layout.Rect{X: area.X + area.W - rw - 1, Y: area.Y, W: 1, H: area.H}, up, line)
		r.side(cv, "zone:right", right, layout.Rect{X: area.X + area.W - rw, Y: area.Y, W: rw, H: area.H})
		area.W -= rw + 1
	}
	return area
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// floats draws the widgets the player floated, over everything: the player's choice, so they
// may cover text, never the input line.
func (r *renderer) floats(cv *canvas, area, text layout.Rect, list []*gplus.PlacedWidget, over []bool) {
	next := 0
	for _, b := range boxes("float", list) {
		p := r.shown(b)
		w := int(p.W)
		if w <= 0 {
			w = 30
		}
		w = max(min(w, area.W), min(8, area.W))
		h := r.boxHeight(b, max(w-2, 1)) + 2
		if p.H > 0 {
			h = int(p.H) + 2
		}
		h = max(min(h, area.H), min(3, area.H))
		x, y := area.X+int(p.X), area.Y+int(p.Y)
		if p.X == 0 && p.Y == 0 {
			x, y = text.X+text.W-w, text.Y+next
			next += h
		}
		x = max(min(x, area.X+area.W-w), area.X)
		y = max(min(y, area.Y+area.H-h), area.Y)
		at := layout.Rect{X: x, Y: y, W: w, H: h}
		cv.fill(at, ' ', layout.Attr{})
		for i := range w * h {
			cx, cy := x+i%w, y+i/w
			cv.g.Set(cx, cy, layout.Cell{R: ' '})
			if cx < r.o.W && cy < r.o.H && cx >= 0 && cy >= 0 {
				over[cy*r.o.W+cx] = true
			}
		}
		frame(cv, at, r.o.ASCII)
		r.widget(cv, b, layout.Rect{X: x + 1, Y: y + 1, W: w - 2, H: h - 2})
	}
}

func frame(cv *canvas, at layout.Rect, ascii bool) {
	if at.W < 2 || at.H < 2 {
		return
	}
	g := []rune("┌┐└┘─│")
	if ascii {
		g = []rune("++++-|")
	}
	a := layout.Attr{Dim: true}
	x1, y1 := at.X+at.W-1, at.Y+at.H-1
	for x := at.X + 1; x < x1; x++ {
		cv.put(x, at.Y, x+1, g[4], a)
		cv.put(x, y1, x+1, g[4], a)
	}
	for y := at.Y + 1; y < y1; y++ {
		cv.put(at.X, y, at.X+1, g[5], a)
		cv.put(x1, y, x1+1, g[5], a)
	}
	cv.put(at.X, at.Y, at.X+1, g[0], a)
	cv.put(x1, at.Y, x1+1, g[1], a)
	cv.put(at.X, y1, at.X+1, g[2], a)
	cv.put(x1, y1, x1+1, g[3], a)
}

// ---- the text presentation ----

func panelLines(p gplus.PanelView) []string {
	if p.Unavailable != "" {
		return []string{"(" + p.Unavailable + ")"}
	}
	var out []string
	switch d := p.Data.(type) {
	case nil:
	case map[string]any:
		for _, row := range rowsOf(d) {
			out = append(out, row.Key+": "+gplus.Text(row.Value))
		}
	case []any:
		for _, row := range rowsOf(d) {
			out = append(out, rowText(row))
		}
	default:
		out = append(out, gplus.Text(d))
	}
	return out[:min(len(out), 40)]
}

// panels is the text presentation: the text, with the panel lists beside or above it.
func (r *renderer) panels(cv *canvas, area layout.Rect) layout.Rect {
	list := r.m.Panels
	if len(list) == 0 {
		return area
	}
	if area.W >= 100 {
		w := min(area.W/4, 32)
		total := 0
		for _, p := range list {
			total += len(panelLines(p)) + 2
		}
		at := layout.Rect{X: area.X + area.W - w, Y: area.Y, W: w, H: area.H}
		r.viewport(cv, "panels", at, total, layout.Attr{}, func(v *canvas) {
			y := 0
			for _, p := range list {
				v.text(0, y, w, p.Title, layout.Attr{Bold: true, Underline: true})
				for _, line := range panelLines(p) {
					y++
					v.text(0, y, w, line, layout.Attr{Dim: p.Unavailable != ""})
				}
				y += 2
			}
		})
		area.W -= w + 1
		return area
	}
	y := area.Y
	for _, p := range list {
		if y-area.Y >= min(4, area.H-r.needH) {
			break
		}
		cv.text(area.X, y, area.W, p.Title+": "+strings.Join(panelLines(p), ", "), layout.Attr{Dim: true})
		y++
	}
	area.Y, area.H = y, area.H-(y-area.Y)
	return area
}

// ---- immersive ----

// textMode is where the text goes beside a screen that does not place it, or whose place the
// player overrides: "left", "right" or "stacked".
func (r *renderer) textMode(w int) string {
	if r.o.Raised {
		return "stacked"
	}
	switch r.o.Textport {
	case "left", "right", "stacked":
		if r.o.Textport != "stacked" && w-r.needW-1 < minColumn {
			return "stacked"
		}
		return r.o.Textport
	}
	if w < 120 || w-r.needW-1 < minColumn || r.m.Textport.Side == "stacked" {
		return "stacked"
	}
	if r.m.Textport.Side == "right" {
		return "right"
	}
	return "left"
}

// beside is where the text goes beside a screen that is a drawing or is painted: the side the
// player asked for, or, when the screen has no textport of its own, the side the desktop would
// put it on. "": the screen has the whole width.
func (r *renderer) beside(w int) string {
	switch m := r.o.Textport; m {
	case "left", "right":
	case "stacked":
		return ""
	default:
		if !r.m.Textport.Supplied || r.o.Raised {
			return ""
		}
	}
	if m := r.textMode(w); m != "stacked" {
		return m
	}
	return ""
}

func (r *renderer) portion(compact, balanced, large float64) float64 {
	switch r.o.Size {
	case "compact":
		return compact
	case "balanced":
		return balanced
	}
	return large
}

// sideColumn splits off the text's column.
func (r *renderer) sideColumn(cv *canvas, area layout.Rect, mode string) (rest, text layout.Rect) {
	w := max(min(r.needW, area.W-minColumn-1), min(MinTextCols, area.W))
	text, rest = area, area
	text.W, rest.W = w, area.W-w-1
	sep := area.X + w
	if mode == "right" {
		text.X = area.X + area.W - w
		sep = text.X - 1
	} else {
		rest.X = area.X + w + 1
	}
	up := '│'
	if r.o.ASCII {
		up = '|'
	}
	cv.fill(layout.Rect{X: sep, Y: area.Y, W: 1, H: area.H}, up, layout.Attr{Dim: true})
	return rest, text
}

func (r *renderer) screenCtx(s *gplus.Screen) ctx {
	return ctx{s: r.style(s.Tokens), pkg: s.Package, scope: "s:"}
}

func (r *renderer) immersive(cv *canvas, area layout.Rect) layout.Rect {
	screens := r.m.Screens
	if len(screens) == 0 {
		return area
	}
	if text, ok := r.pixels(cv, area); ok {
		return text
	}
	if text, ok := r.art(cv, area, screens[0]); ok {
		return text
	}
	// the player's "auto": where the screen places its textport, with the screen around it
	if m := r.o.Textport; m != "left" && m != "right" && m != "stacked" {
		if text, ok := r.placed(cv, area); ok {
			r.honoured = true
			return text
		}
	}
	// the player's own placement, or no textport to honour
	mode := r.textMode(area.W)
	if mode != "stacked" {
		rest, text := r.sideColumn(cv, area, mode)
		r.flowScreens(cv, rest)
		return text
	}
	th := min(r.needH, area.H)
	if r.o.Raised {
		th = max(th, area.H*raisedShare/100)
	}
	// what the screens ask for without the text; room they do not use is the text's
	nat := 0
	for _, s := range screens {
		n, _ := r.screenHeight(s, area.W, r.screenCtx(s))
		nat += n
	}
	th = max(th, area.H-nat)
	top := layout.Rect{X: area.X, Y: area.Y, W: area.W, H: area.H - th}
	r.flowScreens(cv, top)
	return layout.Rect{X: area.X, Y: area.Y + top.H, W: area.W, H: th}
}

func (r *renderer) screenHeight(s *gplus.Screen, w int, c ctx) (nat, least int) {
	nat, least = r.measureColumn(s.Nodes, w, 0, c)
	if s.Unavailable != "" {
		nat, least = nat+1, least+1
	}
	return nat, least
}

func (r *renderer) screen(cv *canvas, s *gplus.Screen, at layout.Rect, c ctx) {
	if s.Unavailable != "" {
		cv.text(at.X, at.Y, at.W, "("+s.Unavailable+")", c.s.dim)
		at.Y, at.H = at.Y+1, at.H-1
		c.reason = s.Unavailable
	}
	r.column(cv, s.Nodes, at, 0, c)
}

// flowScreens draws the screens, one under another, in at.
func (r *renderer) flowScreens(cv *canvas, at layout.Rect) {
	if at.H <= 0 || at.W <= 0 {
		return
	}
	screens := r.m.Screens
	nat, least := make([]int, len(screens)), make([]int, len(screens))
	total, need := 0, 0
	for i, s := range screens {
		nat[i], least[i] = r.screenHeight(s, at.W, r.screenCtx(s))
		total, need = total+nat[i], need+least[i]
	}
	height := at.H
	if need > at.H {
		height = need // scrolled to what has the keyboard
	}
	fill := r.screenCtx(screens[0]).s.base
	r.viewport(cv, "screens", at, height, fill, func(v *canvas) {
		y := 0
		for i, s := range screens {
			h := least[i]
			if i == len(screens)-1 {
				h = height - y
			} else {
				h = min(max(nat[i], least[i]), height-y)
			}
			r.screen(v, s, layout.Rect{Y: y, W: at.W, H: h}, r.screenCtx(s))
			y += h
		}
	})
}

// art draws a screen on its character art, when that fits and leaves the text its room.
func (r *renderer) art(cv *canvas, area layout.Rect, s *gplus.Screen) (layout.Rect, bool) {
	if s.Art == nil {
		return layout.Rect{}, false
	}
	room, side := area, layout.Rect{}
	if m := r.beside(area.W); m != "" {
		scratch := newCanvas(cv.g.W, cv.g.H, r.o.ASCII, layout.Attr{})
		room, side = r.sideColumn(scratch, area, m)
		// text nobody asked to have beside does not cost the screen its drawing
		if room.W < artCols && r.o.Textport != "left" && r.o.Textport != "right" {
			room, side = area, layout.Rect{}
		}
	}
	anchor, textRows := "", r.needH
	if side.W == 0 {
		anchor = r.m.Textport.Anchor
		if r.o.Raised {
			textRows = max(textRows, area.H*raisedShare/100)
		}
		if anchor == "" {
			room.H = area.H - textRows // the drawing above, the text below
		}
	}
	c := r.screenCtx(s)
	trial := newCanvas(cv.g.W, cv.g.H, r.o.ASCII, c.s.base)
	text, ok := r.drawn(trial, s, room, c, anchor, textRows)
	if !ok && anchor != "" && r.o.Raised {
		textRows = r.needH
		text, ok = r.drawn(trial, s, room, c, anchor, textRows)
	}
	if !ok {
		return layout.Rect{}, false
	}
	switch {
	case side.W > 0:
		text = side
	case anchor == "":
		used := 0
		for y := room.Y; y < room.Y+room.H; y++ {
			for x := room.X; x < room.X+room.W; x++ {
				if trial.g.At(x, y).R != ' ' || trial.g.At(x, y).A != c.s.base {
					used = y + 1 - room.Y
				}
			}
		}
		text = layout.Rect{X: area.X, Y: room.Y + used, W: area.W, H: area.H - used}
	case text.W < min(MinTextCols, area.W):
		return layout.Rect{}, false
	}
	for y := area.Y; y < area.Y+area.H; y++ {
		for x := area.X; x < area.X+area.W; x++ {
			cv.g.Set(x, y, trial.g.At(x, y))
		}
	}
	cv.ctl = append(cv.ctl, trial.ctl...)
	if side.W > 0 {
		sep := side.X - 1
		if side.X == area.X {
			sep = side.X + side.W
		}
		cv.fill(layout.Rect{X: sep, Y: area.Y, W: 1, H: area.H}, '│', layout.Attr{Dim: true})
	}
	return text, true
}
