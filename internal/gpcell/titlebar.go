// SPDX-License-Identifier: GPL-3.0-or-later

package gpcell

import (
	"time"

	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/wpmu/internal/layout"
)

// TitleTab is one widget of a title bar.
type TitleTab struct {
	ID, Name string
	Key      string // its short key, shown beside the [x]
}

// TitleButton is one of the client's buttons at the right end of a title bar.
type TitleButton struct {
	Verb  string // what the host does when it is clicked
	Label string // as drawn, such as "[-]"
}

// TitlePart is where a part of a drawn title bar is: a tab or the title ("tab", ID the widget's),
// a button ("button", ID the verb) or a widget's [x] ("close", ID the widget's).
type TitlePart struct {
	Kind, ID string
	Rect     layout.Rect
}

// TitleBar draws the title bar of a GMCP+ widget, exactly as a placed widget's own is drawn, over
// the row at.Y of g: one name, or a tab for each widget of the box, each with its [x], and the
// client's buttons at the right. Package windows use it so both kinds of widget have one look.
func TitleBar(g *layout.Grid, at layout.Rect, tabs []TitleTab, active string, collapsed, focused bool, buttons []TitleButton, depth layout.Depth, ascii bool) []TitlePart {
	if len(tabs) == 0 || at.W <= 0 {
		return nil
	}
	st := NewState()
	o := Options{Depth: depth, ASCII: ascii, State: st, Focused: focused}
	for _, t := range tabs {
		if t.Key != "" {
			if o.Keys == nil {
				o.Keys = map[string]string{}
			}
			o.Keys[t.ID] = t.Key
		}
	}
	r := &renderer{o: o, m: &gplus.Model{}, measures: map[measureKey]measured{}}
	b := box{}
	for _, t := range tabs {
		p := &gplus.PlacedWidget{}
		p.ID, p.Name, p.TitleBar = t.ID, t.Name, true
		p.Collapsed = collapsed && len(tabs) == 1
		b.widgets = append(b.widgets, p)
	}
	if len(tabs) > 1 {
		b.group = "t"
		st.Tab["t"] = active
	}
	if focused {
		st.Focus = "title:" + active
	}
	bw := 0
	for _, k := range buttons {
		bw += textWidth(k.Label)
	}
	if at.W-bw < 8 {
		buttons, bw = nil, 0
	}
	cv := newCanvas(at.W, 1, ascii, layout.Attr{})
	r.widget(cv, b, layout.Rect{W: at.W - bw, H: 1})
	s := panelled(r.style(nil))
	a := layout.Attr{Bold: true, Underline: true}
	if focused {
		a.Reverse = true
	}
	if s.rich {
		fill := s.mark
		if focused {
			fill = layout.Color{Kind: layout.RGB, R: 255, G: 255, B: 255}
		}
		if len(tabs) > 1 {
			fill = mix(s.mark, s.panel, 0.55)
		}
		a = layout.Attr{FG: inkOn(fill), BG: fill, Bold: true}
	}
	var out []TitlePart
	for _, k := range cv.ctl {
		rc := k.Rect
		if rc.W <= 0 {
			continue
		}
		rc.X += at.X
		rc.Y = at.Y
		switch k.Kind {
		case "close":
			out = append(out, TitlePart{Kind: "close", ID: k.ID[len("remove:"):], Rect: rc})
		case "tab":
			out = append(out, TitlePart{Kind: "tab", ID: k.ID[len("tab:t:"):], Rect: rc})
		case "title":
			out = append(out, TitlePart{Kind: "tab", ID: k.ID[len("title:"):], Rect: rc})
		}
	}
	x := at.W - bw
	for _, k := range buttons {
		n := textWidth(k.Label)
		cv.text(x, 0, n, k.Label, a)
		out = append(out, TitlePart{Kind: "button", ID: k.Verb, Rect: layout.Rect{X: at.X + x, Y: at.Y, W: n, H: 1}})
		x += n
	}
	for x := 0; x < at.W && at.X+x < g.W; x++ {
		if at.Y >= 0 && at.Y < g.H && at.X+x >= 0 {
			g.Set(at.X+x, at.Y, cv.g.At(x, 0))
		}
	}
	return out
}

// WidgetBody draws what is inside one placed widget, without its title, into o.W x o.H: for a
// host that places widgets itself. Controls are in the returned grid's cells.
func WidgetBody(m *gplus.Model, id string, o Options) Result {
	if o.State == nil {
		o.State = NewState()
	}
	r := &renderer{o: o, rev: m.Rev, m: m, budget: Budget, sizes: map[string][2]int{}, measures: map[measureKey]measured{}, deadline: time.Now().Add(Budget)}
	cv := newCanvas(o.W, o.H, o.ASCII, layout.Attr{})
	for _, p := range m.Widgets {
		if p.ID != id {
			continue
		}
		q := *p
		q.TitleBar, q.Collapsed, q.Tab = false, false, ""
		r.widget(cv, box{widgets: []*gplus.PlacedWidget{&q}}, layout.Rect{W: o.W, H: o.H})
	}
	return Result{Grid: cv.g, Controls: cv.ctl}
}
