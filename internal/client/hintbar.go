// SPDX-License-Identifier: GPL-3.0-or-later

package client

// hintbar.go: the app-wide hints service (waypointmu hints; 19-window-management.md §8.4, §8.5) and
// its bar, one row directly above TF's status line. The bar is never part of TF's output and never
// touches the status line the user programs. With /visual off, or in reader mode, nothing is drawn.
//
// wpmu's auto rule: the bar appears while a panel is open or a mode is active (the ^X prefix,
// window mode, the numbers, the menu); other hints show in it while it is up, or always with
// /hints on.

import (
	"fmt"
	"strings"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/hints"
	"github.com/waypointmu/waypointmu/ledger"
	"github.com/waypointmu/waypointmu/ui/wm"
	"github.com/waypointmu/wpmu/internal/layout"
)

// wmState is the Client's window-management state.
type wmState struct {
	wfocus          string                 // the focused place: "world", "devtools" or a panel key
	resolvingFocus  bool                   // hostResolve is asking who has the focus
	lastPanel       string                 // the panel focused last (window mode's default target)
	wprof           map[string]*wm.Profile // per world: the terminal's panel profile
	hl              *hostLayer             // this frame's resolution
	surfOwn         bool                   // the host layer drew the surface this frame
	hover           hoverState             // the resize edge under the pointer
	drag            *dragState             // a mouse resize or move in progress
	gpDrag          *gpDragState           // a widget being carried between zones (gpdrag.go)
	hintSvc         *hints.Service         // the hint bar's service
	hintsAliasNoted bool                   // the /winnav hints rename note was shown
	firstUse        map[string]bool        // one-time hint contexts active now
	pointerShape    string                 // the OSC 22 pointer shape last set
	motionOn        bool                   // motion reports (1003) are on
	mouseWant       bool                   // a GMCP+ screen or Mudlet label wants mouse reports this frame
	edges           []edgeHit              // this frame's grabbable edges (wmmouse.go)
}

// hintsService returns the service, made on first use with the ledger's saved state.
func (c *Client) hintsService() *hints.Service {
	if c.hintSvc != nil {
		return c.hintSvc
	}
	led := ledger.Open(dataDirFor(c.cfg.HomeDir))
	var st hints.State
	if sec, ok := led.Get(ledger.TUI, "hints"); ok {
		if m, ok := sec.(map[string]any); ok {
			st.Mode, _ = m["mode"].(string)
			if cats, ok := m["categories"].(map[string]any); ok {
				st.Categories = map[string]bool{}
				for k, v := range cats {
					b, _ := v.(bool)
					st.Categories[k] = b
				}
			}
			if d, ok := m["dismissed"].([]any); ok {
				for _, x := range d {
					if s, ok := x.(string); ok {
						st.Dismissed = append(st.Dismissed, s)
					}
				}
			}
			if sh, ok := m["shown"].(map[string]any); ok {
				st.Shown = map[string]int{}
				for k, v := range sh {
					if f, ok := v.(float64); ok {
						st.Shown[k] = int(f)
					}
				}
			}
		}
	}
	s := hints.New(st, c.cfg.Now)
	s.Save = func(st hints.State) {
		m := map[string]any{"mode": st.Mode}
		if len(st.Categories) > 0 {
			m["categories"] = st.Categories
		}
		if len(st.Dismissed) > 0 {
			m["dismissed"] = st.Dismissed
		}
		if len(st.Shown) > 0 {
			m["shown"] = st.Shown
		}
		_ = ledger.Open(dataDirFor(c.cfg.HomeDir)).Set(ledger.TUI, []string{"hints"}, m)
	}
	_ = s.Show(hints.Hint{ID: "devtools:panel", Category: "devtools", Context: "panel:" + dtKey, Priority: 50,
		Text:  "{Tab} next tab · {Space} pause · {c} clear · {/} filter · {^X m} menu · {Esc Esc} world",
		Short: "{Tab} tab · {Space} pause · {c} clear · {/} filter · {EscEsc} world"})
	c.hintSvc = s
	return s
}

// hintMode is %hints when set in this session, else the saved mode.
func (c *Client) hintMode() string {
	switch v := strings.ToLower(strings.TrimSpace(c.in.Var("hints"))); v {
	case hints.ModeOn, hints.ModeOff, hints.ModeAuto:
		return v
	}
	return c.hintsService().Mode()
}

// hintContexts are the contexts active now.
func (c *Client) hintContexts() []string {
	var out []string
	switch f := c.focused(); f {
	case "world":
		out = append(out, "world")
	default:
		out = append(out, "panel:"+placeKey(f))
	}
	if c.wmode != nil {
		out = append(out, "winmode")
	}
	if c.badges {
		out = append(out, "numbers")
	}
	if c.ctlX {
		out = append(out, "prefix:^X")
	}
	if c.pmenu != nil {
		out = append(out, "menu")
	}
	if s := c.fg(); s != nil && s.conn == nil && !s.connectedAt.IsZero() {
		out = append(out, "session:disconnected")
	}
	if w, ok := shortcodeAt(c.in.Input().Text()); ok && w {
		out = append(out, "input:emoji")
	}
	for k, on := range c.firstUse {
		if on {
			out = append(out, "firstuse:"+k)
		}
	}
	return out
}

// shortcodeAt reports whether the input line ends in a ":word" being typed.
func shortcodeAt(text string) (bool, bool) {
	i := strings.LastIndexByte(text, ':')
	if i < 0 || i == len(text)-1 {
		return false, false
	}
	word := text[i+1:]
	if strings.ContainsAny(word, " \t:") || (i > 0 && text[i-1] != ' ') {
		return false, false
	}
	return true, true
}

// hintModeActive reports whether a window-system mode is on (the bar shows in auto for these).
func (c *Client) hintModeActive() bool {
	return c.wmode != nil || c.badges || c.ctlX || c.pmenu != nil
}

// hintBarWanted decides whether the bar takes a row this frame.
func (c *Client) hintBarWanted(panels int) bool {
	if !c.ui.Visual || c.readerMode() || c.ui.OutRows() < 8 {
		return false
	}
	mode := c.hintMode()
	if mode == hints.ModeOff {
		return false
	}
	if mode == hints.ModeAuto && panels == 0 && !c.hintModeActive() {
		return false
	}
	s := c.hintsService()
	s.SetActive(c.hintContexts()...)
	places := panels + 1
	if mode == hints.ModeOn {
		places = 99 // on: always the best hint, even the generic one
	}
	_, ok := s.Bar(places)
	return ok || c.attnNotice() != ""
}

// readerMode reports whether wpmu runs for a screen reader (no bar: linear output).
func (c *Client) readerMode() bool {
	if c.readerOn() {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(c.in.Var("wpmu_reader"))) {
	case "on", "1", "yes":
		return true
	}
	return false
}

// attnNotice is the attention notice that leads the bar: "◆ Map wants to show · ^X a".
func (c *Client) attnNotice() string {
	m := c.fgWM()
	if m == nil {
		return ""
	}
	s, ok := m.Attention().Oldest()
	if !ok {
		return ""
	}
	switch s.Level {
	case wm.AttnRequest, wm.AttnUrgent:
		return "◆ " + orStr(s.Text, s.Key) + " · {^X a}"
	}
	n := len(m.Attention().All())
	return fmt.Sprintf("● %s %d · {^X a}", s.Key, max(n, s.Count))
}

// drawHintBar draws the bar on row y: the focus, an attention notice, then the hint.
func (c *Client) drawHintBar(g *layout.Grid, over []bool, y int) {
	w := g.W
	base := layout.Attr{FG: dtDim, BG: dtBg}
	key := layout.Attr{FG: dtFocusC, BG: dtBg, Bold: true}
	if c.ui.Depth < 16 {
		base, key = layout.Attr{}, layout.Attr{Bold: true}
	}
	dtFill(g, 0, w, y, base)
	for x := 0; x < w; x++ {
		over[y*w+x] = true
	}
	x := 0
	if len(c.focusRing()) > 1 {
		x = dtPut(g, x, y, w, "▶ "+c.focusLabel()+" │ ", layout.Attr{FG: dtFg, BG: base.BG, Bold: true})
	}
	put := func(text string) {
		for _, sp := range hints.Spans(text) {
			a := base
			if sp.Key {
				a = key
			}
			x = dtPut(g, x, y, w, sp.Text, a)
		}
	}
	if n := c.attnNotice(); n != "" {
		put(n + " · ")
	}
	if h, ok := c.hintsService().Current(); ok {
		put(hints.Fit(h, max(w-x, 0)))
	}
	if d := c.drag; d != nil && d.sizeText != "" {
		x = max(w-len(d.sizeText)-1, x)
		dtPut(g, x, y, w, d.sizeText, key)
	}
	if d := c.gpDrag; d != nil && d.text != "" {
		x = max(w-len(d.text)-1, x)
		dtPut(g, x, y, w, d.text, key)
	}
}

// hintsUsed tells the service a feature was used (it dismisses that feature's one-time hint).
func (c *Client) hintsUsed(feature string) {
	if c.firstUse != nil {
		delete(c.firstUse, feature)
	}
	c.hintsService().Used(feature)
}

// firstUseOn turns on a one-time hint's context (DevTools just opened, a panel appeared).
func (c *Client) firstUseOn(feature string) {
	if c.firstUse == nil {
		c.firstUse = map[string]bool{}
	}
	c.firstUse[feature] = true
}

// /hints [on|off|auto] [category] | list | reset [category] | dismiss | show <category> <text>
// [-1 id] [-p prio]: the hint bar (19-window-management.md §7.3).
func (c *Client) cmdHints(_ *gtfparser.Interp, args string) gtfparser.Value {
	s := c.hintsService()
	f := strings.Fields(args)
	setMode := func(m string) {
		_ = s.SetMode(m)
		c.in.Exec("/set hints=" + m)
		if m != hints.ModeAuto { // the widgets' keys in their titles are hints too
			c.gpSetKeys(m == hints.ModeOn)
		}
	}
	defer c.afterTask()
	if len(f) == 0 || strings.EqualFold(f[0], "toggle") {
		if c.hintMode() == hints.ModeOff {
			setMode(hints.ModeOn)
		} else {
			setMode(hints.ModeOff)
		}
		return gtfparser.Int(1)
	}
	switch strings.ToLower(f[0]) {
	case "on", "off", "auto":
		if len(f) > 1 {
			if f[0] == "auto" {
				c.echoLine("% usage: /hints on|off <category>")
				return gtfparser.Int(0)
			}
			s.SetCategory(f[1], f[0] == "on")
			return gtfparser.Int(1)
		}
		setMode(strings.ToLower(f[0]))
	case "list":
		c.termNote(fmt.Sprintf("%% Hints: %s", c.hintMode()))
		for _, ci := range s.List() {
			st := "on "
			if !ci.On {
				st = "off"
			}
			c.termNote(fmt.Sprintf("%%   %-12s %s  %d hints, %d one-time dismissed", ci.Name, st, ci.Hints, ci.Dismissed))
		}
	case "reset":
		cat := ""
		if len(f) > 1 {
			cat = f[1]
		}
		s.Reset(cat)
		c.termNote("% Dismissed hints will show again.")
	case "dismiss":
		if !s.Dismiss("") {
			c.in.Exec("/beep")
			return gtfparser.Int(0)
		}
	case "show":
		// /hints show <category> <text> [-1 id] [-p prio]: a hint from TF, the user's own
		if len(f) < 3 {
			c.echoLine("% usage: /hints show <category> <text> [-1 id] [-p prio]")
			return gtfparser.Int(0)
		}
		h := hints.Hint{Owner: "user", Category: f[1], Context: "world"}
		var words []string
		for i := 2; i < len(f); i++ {
			switch {
			case f[i] == "-1" && i+1 < len(f):
				h.Kind, h.ID = hints.Once, f[i+1]
				i++
			case f[i] == "-p" && i+1 < len(f):
				h.Priority = atoi(f[i+1], 0)
				i++
			default:
				words = append(words, f[i])
			}
		}
		h.Text = strings.Join(words, " ")
		if h.ID == "" {
			h.ID = "tf:" + h.Category
		}
		if err := s.Show(h); err != nil {
			c.echoLine("% " + err.Error())
			return gtfparser.Int(0)
		}
	default:
		c.echoLine("% usage: /hints [on|off|auto] [category] | list | reset [category] | dismiss | show <category> <text> [-1 id] [-p prio]")
		return gtfparser.Int(0)
	}
	return gtfparser.Int(1)
}

// hintsAPI is wpmu.hints for Lua and JavaScript: show, clear, on.
func (c *Client) hintsAPI(_ string, owner, op string, h hints.Hint) (any, error) {
	s := c.hintsService()
	switch op {
	case "show":
		h.Owner = owner
		if err := s.Show(h); err != nil {
			return nil, err
		}
		c.scheduleRender()
		return true, nil
	case "clear":
		s.Clear(owner, h.ID)
		c.scheduleRender()
		return true, nil
	case "on":
		return s.Mode() != hints.ModeOff && s.CategoryOn(hints.OwnerCategory(owner)), nil
	}
	return nil, fmt.Errorf("hints: unknown operation %q", op)
}
