// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/ledger"
	"github.com/waypointmu/waypointmu/ui/wm"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

// Panel focus (waypointmu docs/design/19-window-management.md, section 2): the world's input and
// every focusable panel form one ring, built from the window manager's resolution of the panels
// wpmu draws (wmhost.go). The keys (Ctrl-O, the Ctrl-X family) are ordinary TF bindings to /winnav
// in cairn-tf's cairn-kbbind.tf; Go has the same defaults for when TF binds nothing (focuskeys.go).

// focusRing lists the places in order: the world first, then the panels in reading order.
func (c *Client) focusRing() []string {
	ring := []string{"world"}
	if !c.ui.Visual {
		if c.dtv != nil {
			ring = append(ring, "devtools")
		}
		return ring
	}
	for _, k := range c.hostLayout().order {
		ring = append(ring, placeName(k))
	}
	for _, p := range c.snapRing() {
		ring = append(ring, p.Key)
	}
	return ring
}

// ringPlaces is the ring with boxes and cycle flags, for next/prev and the arrows.
func (c *Client) ringPlaces() []wm.RingPlace {
	hl := c.hostLayout()
	out := wm.Ring(hl.res)
	for i := range out {
		out[i].Key = placeName(out[i].Key)
	}
	return append(out, c.snapRing()...)
}

// focused is the place that has focus.
func (c *Client) focused() string {
	if c.dtFocus && c.dtv != nil {
		return "devtools" // DevTools' own code (a click, /devtools -f) sets dtFocus directly
	}
	if c.wfocus == "" || c.wfocus == "world" || c.wfocus == "devtools" && !c.dtFocus {
		return "world"
	}
	if c.wfocus == "devtools" {
		if c.dtv != nil {
			return "devtools"
		}
		return "world"
	}
	if k := c.snapFocused(); k != "" {
		return k // before the host layout, whose resolution asks who has the focus
	}
	if c.resolvingFocus {
		return c.wfocus // asked by the layout's own resolution: resolving it again would not end
	}
	if _, ok := c.hostLayout().panels[placeKey(c.wfocus)]; ok {
		return c.wfocus
	}
	return "world"
}

// setFocus records the focus (no checks).
func (c *Client) setFocus(name string) {
	c.wfocus = name
	c.dtFocus = name == "devtools"
	if name != "world" {
		c.lastPanel = placeKey(name)
		c.hintsUsed(strings.TrimPrefix(name, "client/"))
		c.clearAttn(placeKey(name))
	}
}

// panelFocus moves the focus to a place of the ring.
func (c *Client) panelFocus(target string) bool {
	switch target {
	case "world":
	case "devtools":
		if c.dtv == nil {
			return false
		}
	default:
		if !containsStr(c.focusRing(), target) {
			return false
		}
	}
	from := c.focused()
	c.setFocus(target)
	c.badges = false
	if from != target {
		c.firePanelHook("PANEL_FOCUS", placeKey(target), placeKey(from))
	}
	c.afterTask()
	return true
}

// firePanelHook raises one of the window system's TF hooks (19-window-management.md section 7.5;
// /help hooks has them):
//
//	PANEL_FOCUS     <panel> <previous>   focus moved; "world" is the world's own input
//	PANEL_OPEN      <panel> <by>         opened or shown; by is user or script
//	PANEL_CLOSE     <panel> <by>         closed or hidden; by is user or script
//	PANEL_ATTENTION <panel> <level>      activity, request or urgent
//
// A panel is named by its key (DevTools is client/devtools, a /panel is user/panel:<name>, a
// world's panel is its engine key).
func (c *Client) firePanelHook(hook string, args ...string) {
	if c.in == nil {
		return
	}
	c.in.FireHookArgs(hook, args...)
}

// wmPanelHook turns a world window manager's panel event into its TF hook. The event can come from
// a script's call, so the hook runs later on the engine goroutine.
func (c *Client) wmPanelHook(e wm.Event) {
	if e.Kind != "panel" || e.Key == "" {
		return
	}
	by := "script"
	if e.ByUser {
		by = "user"
	}
	var hook, arg string
	switch e.Detail {
	case "open", "show":
		hook, arg = "PANEL_OPEN", by
	case "close", "hide":
		hook, arg = "PANEL_CLOSE", by
	case "attention":
		hook, arg = "PANEL_ATTENTION", orStr(e.Level, wm.AttnActivity)
	default:
		return
	}
	key := e.Key
	c.Post(func(*gtfparser.Interp) { c.firePanelHook(hook, key, arg) })
}

// focusLabel is the focus as the status line shows it: "World w", "DevTools › Network".
func (c *Client) focusLabel() string {
	if c.focused() == "devtools" {
		return c.dtv.focusText()
	}
	if f := c.focused(); f != "world" {
		return c.panelTitle(f)
	}
	if c.fg() != nil {
		return "World " + c.fg().World.Name
	}
	return "World"
}

// panelTitle is a place's title: "World mygame", "DevTools", a gtf panel's title.
func (c *Client) panelTitle(p string) string {
	switch p {
	case "devtools":
		return "DevTools"
	case "world":
		if c.fg() != nil {
			return "World " + c.fg().World.Name
		}
		return "World"
	}
	if hl := c.hl; hl != nil {
		if hp, ok := hl.panels[placeKey(p)]; ok {
			return hp.title
		}
	}
	if w, ok := c.snapWidget(p); ok {
		return w.title
	}
	return strings.TrimPrefix(p, "user/panel:")
}

// panelByRef finds a place by number or badge letter (1 = the world), key, name or title. Places
// that are open but not in the ring (display-only panels) are found by key, name or title too.
func (c *Client) panelByRef(ref string) (string, bool) {
	ring := c.focusRing()
	rp := make([]wm.RingPlace, len(ring))
	for i, p := range ring {
		rp[i] = wm.RingPlace{Key: p}
	}
	if k, ok := wm.ByBadge(rp, ref); ok && len(ref) <= 2 {
		return k, true
	}
	if k, ok := c.displayBadge(ref); ok && len(ref) <= 2 {
		return k, true
	}
	cands := append([]string(nil), ring...)
	if hl := c.hl; hl != nil {
		for k := range hl.panels {
			if !containsStr(cands, placeName(k)) {
				cands = append(cands, placeName(k))
			}
		}
	}
	for _, p := range cands {
		if strings.EqualFold(ref, p) || strings.EqualFold(ref, c.panelTitle(p)) || strings.EqualFold("user/panel:"+ref, p) ||
			strings.EqualFold(placeKey(ref), placeKey(p)) {
			return p, true
		}
	}
	return "", false
}

const winnavUsage = "% usage: /winnav next|prev|left|right|up|down|goto <n|name>|world|open <panel> [-f]|close [panel]|hide [panel]|show <panel>|numbers|focus [on|off|toggle]|zoom|mode [panel]|menu [panel]|dock <edge> [panel]|float [panel]|tab <with>|untab|tab next|prev|resize <+n|-n|N%|N> [panel]|reset [panel]|attention|set <panel> cycle=on|off|list|keys|layout save|load|list|delete|reset|export|import ..."

// /winnav: move between and arrange panels (19-window-management.md, section 7.1). The panel keys
// call it; every subcommand returns true or false (and beeps on false).
func (c *Client) cmdWinnav(_ *gtfparser.Interp, args string) gtfparser.Value {
	verb, rest, _ := strings.Cut(strings.TrimSpace(args), " ")
	verb, rest = strings.ToLower(verb), strings.TrimSpace(rest)
	if handled, ok := c.snapWinnav(verb, rest); handled {
		if !ok {
			return gtfparser.Int(0)
		}
		return gtfparser.Int(1)
	}
	ok := true
	// target is the panel named in rest (or the focused one; for arranging, DevTools when the world
	// has the focus and it is open, as before)
	target := func(ref string) string {
		if ref == "" {
			if f := c.focused(); f != "world" {
				return f
			}
			if verb != "close" && verb != "hide" && c.dtv != nil {
				return "devtools"
			}
			return ""
		}
		if p, found := c.panelByRef(ref); found {
			return p
		}
		return ""
	}
	switch verb {
	case "next", "prev", "previous":
		d := 1
		if verb != "next" {
			d = -1
		}
		ok = c.panelFocus(wm.Step(c.ringPlaces(), c.focused(), d))
	case "world":
		ok = c.panelFocus("world")
	case "right", "left", "up", "down":
		k, found := wm.Toward(c.ringPlaces(), c.focused(), verb)
		ok = found && c.panelFocus(k)
	case "goto":
		if strings.EqualFold(rest, "devtools") && c.dtv == nil && c.ui.Visual && !c.cfg.Headless {
			c.devtoolsOpen(dtConsole, true) // open and focus in one step
			break
		}
		if p, found := c.panelByRef(rest); found && c.showHidden(p) {
			ok = c.panelFocus(p)
		} else {
			ok = false
		}
	case "open":
		ref, f := strings.CutSuffix(rest, " -f")
		ref = strings.TrimSpace(ref)
		if strings.EqualFold(ref, "devtools") {
			if c.dtv == nil && c.ui.Visual && !c.cfg.Headless {
				c.devtoolsOpen(dtConsole, f)
			} else if f {
				c.panelFocus("devtools")
			}
			break
		}
		p, found := c.panelByRef(ref)
		if !found {
			p = c.hiddenByRef(ref)
		}
		ok = p != "" && c.showHidden(p)
		if ok && f {
			ok = c.panelFocus(p)
		}
	case "close":
		p := target(rest)
		switch p {
		case "devtools":
			c.devtoolsClose()
		case "", "world":
			ok = false // the world's own pane never closes
		default:
			ok = c.hidePanel(p) // a world panel is hidden, never destroyed
		}
	case "hide":
		p := target(rest)
		if p == "devtools" {
			c.devtoolsClose()
		} else {
			ok = p != "" && p != "world" && c.hidePanel(p)
		}
	case "show":
		p := c.hiddenByRef(rest)
		ok = p != "" && c.showHidden(p)
	case "numbers", "hints": // hints: the old name
		if verb == "hints" && !c.hintsAliasNoted {
			c.hintsAliasNoted = true
			c.echoLine("% /winnav hints is now /winnav numbers (/hints is the hint bar).")
		}
		c.showBadges()
	case "focus":
		on := !c.focusMode()
		switch strings.ToLower(rest) {
		case "on":
			on = true
		case "off":
			on = false
		case "", "toggle":
		default:
			c.echoLine("% usage: /winnav focus [on|off|toggle]")
			return gtfparser.Int(0)
		}
		c.in.Exec("/set focus_mode=" + onOff(on))
		_ = ledger.Open(dataDirFor(c.cfg.HomeDir)).Set(ledger.TUI, []string{"focus_mode"}, on)
		c.afterTask()
	case "resize":
		size, ref, _ := strings.Cut(rest, " ")
		ok = c.resizePanelRef(strings.TrimSpace(ref), size)
	case "dock":
		edge, ref, _ := strings.Cut(rest, " ")
		d, good := dockArg(edge)
		p := target(strings.TrimSpace(ref))
		switch {
		case !good || p == "" || p == "world":
			ok = false
		case p == "devtools":
			c.dtLay.Dock, c.dtLay.Size = d, 0
			saveDevtoolsLayout(c.cfg.HomeDir, c.dtLay)
		default:
			c.hostProfile().DockTo(placeKey(p), d, wm.Depth{})
			c.saveWorldProfile()
		}
		c.afterTask()
	case "float":
		p := target(rest)
		switch p {
		case "", "world":
			ok = false
		case "devtools":
			c.dtLay.Dock = "float"
			saveDevtoolsLayout(c.cfg.HomeDir, c.dtLay)
		default:
			c.hostProfile().FloatAt(placeKey(p), wm.Rect{X: 0.25, Y: 0.25, W: 0.5, H: 0.5}, wm.Rect{})
			c.saveWorldProfile()
		}
		c.afterTask()
	case "tab":
		ok = c.tabCmd(rest)
	case "untab":
		p := target(rest)
		ok = p != "" && p != "devtools" && c.hostProfile().Untab(placeKey(p))
		if ok {
			c.saveWorldProfile()
		}
		c.afterTask()
	case "reset":
		p := target(rest)
		switch p {
		case "", "world":
			ok = false
		case "devtools":
			c.dtLay = dtLayout{}
			saveDevtoolsLayout(c.cfg.HomeDir, c.dtLay)
		default:
			pr := c.hostProfile()
			pr.Remove(placeKey(p))
			delete(pr.Panels, placeKey(p))
			c.saveWorldProfile()
		}
		c.afterTask()
	case "mode":
		ok = c.enterWindowMode(rest)
	case "menu":
		if c.readerAlt("menu") {
			break
		}
		ok = c.openPanelMenu(rest)
	case "zoom":
		if c.dtv == nil {
			ok = false
		} else {
			c.dtv.zoom = !c.dtv.zoom
			c.afterTask()
		}
	case "attention":
		ok = c.gotoAttention()
	case "set":
		ok = c.winnavSet(rest)
	case "layout":
		ok = c.layoutCmd(rest)
	case "list":
		c.winnavList()
	case "keys":
		// the bindings that run /winnav: cairn-tf's (cairn-kbbind.tf) and any of the user's
		n := 0
		for _, b := range c.in.Bindings() {
			if strings.Contains(b.Macro.Body, "/winnav") {
				c.echoLine(fmt.Sprintf("%% %-10s %s", gtfparser.AsciiToPrint(b.Seq), strings.TrimSpace(b.Macro.Body)))
				n++
			}
		}
		if n == 0 {
			c.termNote(cairnMissingNote)
		}
	default:
		c.echoLine(winnavUsage)
		return gtfparser.Int(0)
	}
	if !ok {
		c.in.Exec("/beep")
	}
	return gtfparser.Bool(ok)
}

// winnavList prints the places: number, key, title, state (* focused, h hidden, p pending,
// • attention).
func (c *Client) winnavList() {
	ring := c.focusRing()
	for i, p := range ring {
		mark := " "
		if p == c.focused() {
			mark = "*"
		}
		title := c.panelTitle(p)
		if c.attnOn(placeKey(p)) {
			title += " •"
		}
		c.echoLine(fmt.Sprintf("%% %s %s  %-9s %s", mark, wm.Badge(i), p, title))
	}
	if hl := c.hl; hl != nil {
		for k, pl := range hl.res.Places {
			if containsStr(ring, placeName(k)) {
				continue
			}
			st := "  "
			switch {
			case pl.Hidden && pl.Reason == "user":
				st = "h "
			case pl.Hidden:
				st = "- "
			}
			c.echoLine(fmt.Sprintf("%% %s -  %-24s %s (%s)", st, placeName(k), c.panelTitle(placeName(k)), orStr(pl.Reason, "display only")))
		}
	}
	if m := c.fgWM(); m != nil {
		for _, pi := range m.Panels("engine", tuiHead) {
			if pi.Key == wm.WorldKey {
				continue
			}
			st := "  "
			switch pi.State {
			case wm.StateHidden:
				st = "h "
			case wm.StatePending:
				st = "p "
			}
			if pi.Attention != "" {
				st = st[:1] + "•"
			}
			c.echoLine(fmt.Sprintf("%% %s -  %-24s %s (%s)", st, pi.Key, pi.Title, pi.State))
		}
	}
}

// fgWM is the foreground world's window manager, when it has one (scripts' and games' windows).
func (c *Client) fgWM() *wm.WM {
	if c.fg() == nil || c.js == nil {
		return nil
	}
	return c.js.wms[c.fg().scriptWorld()]
}

func (c *Client) fgName() string {
	if c.fg() != nil {
		return c.fg().World.Name
	}
	return ""
}

// hidePanel hides a world panel for the user (pinned in the profile; 19 §3.3).
func (c *Client) hidePanel(p string) bool {
	key := placeKey(p)
	if _, ok := c.hostLayout().panels[key]; ok {
		pp := c.hostProfile().Prefs(key)
		pp.Hidden, pp.HiddenByUser = true, true
		c.saveWorldProfile()
		if c.focused() == p {
			c.setFocus("world")
		}
		c.firePanelHook("PANEL_CLOSE", key, "user")
		c.afterTask()
		return true
	}
	if m := c.fgWM(); m != nil && m.UserPlace(tuiHead, key, "hide", nil) == nil {
		c.afterTask()
		return true
	}
	return false
}

// hiddenByRef finds a hidden or pending panel by key, name or title.
func (c *Client) hiddenByRef(ref string) string {
	if ref == "" {
		return ""
	}
	for k, pp := range c.hostProfile().Panels {
		if pp.Hidden && (strings.EqualFold(k, ref) || strings.EqualFold(k, "user/panel:"+ref)) {
			return placeName(k)
		}
	}
	if m := c.fgWM(); m != nil {
		for _, pi := range m.Panels("engine", tuiHead) {
			if pi.State != wm.StateShown && (strings.EqualFold(pi.Key, ref) || strings.EqualFold(pi.ID, ref) || strings.EqualFold(pi.Title, ref)) {
				return pi.Key
			}
		}
	}
	if p, ok := c.panelByRef(ref); ok {
		return p
	}
	return ""
}

// showHidden shows a hidden or pending panel (the user's choice: it also accepts an "ask" one).
func (c *Client) showHidden(p string) bool {
	key := placeKey(p)
	prof := c.hostProfile()
	if pp := prof.Panels[key]; pp != nil && pp.Hidden {
		pp.Hidden, pp.HiddenByUser = false, false
		c.saveWorldProfile()
		c.firePanelHook("PANEL_OPEN", key, "user")
		c.afterTask()
		return true
	}
	if m := c.fgWM(); m != nil {
		for _, pi := range m.Panels("engine", tuiHead) {
			if pi.Key == key && pi.State != wm.StateShown {
				err := m.UserPlace(tuiHead, key, "show", nil)
				c.afterTask()
				return err == nil
			}
		}
	}
	return true // shown already
}

// tabCmd is /winnav tab <with> [panel] | tab next | tab prev.
func (c *Client) tabCmd(rest string) bool {
	arg, ref, _ := strings.Cut(rest, " ")
	switch strings.ToLower(arg) {
	case "next", "prev":
		p := placeKey(c.focused())
		pl := c.hostLayout().res.Places[p]
		if pl == nil || len(pl.Tabs) < 2 {
			return false
		}
		i := 0
		for j, k := range pl.Tabs {
			if k == p {
				i = j
			}
		}
		d := 1
		if strings.EqualFold(arg, "prev") {
			d = len(pl.Tabs) - 1
		}
		next := pl.Tabs[(i+d)%len(pl.Tabs)]
		c.ensureProfiled(p)
		c.hostProfile().ShowTab(next)
		c.saveWorldProfile()
		c.setFocus(placeName(next))
		c.afterTask()
		return true
	}
	with, found := c.panelByRef(arg)
	src := c.focused()
	if strings.TrimSpace(ref) != "" {
		src, _ = c.panelByRef(strings.TrimSpace(ref))
	}
	if !found || src == "" || src == "world" || src == "devtools" || with == "devtools" || with == "world" {
		return false
	}
	c.ensureProfiled(placeKey(with))
	if !c.hostProfile().TabWith(placeKey(src), placeKey(with)) {
		return false
	}
	c.saveWorldProfile()
	c.afterTask()
	return true
}

// winnavSet is /winnav set <panel> cycle=on|off focus=input|keys|none.
func (c *Client) winnavSet(rest string) bool {
	f := strings.Fields(rest)
	if len(f) < 2 {
		return false
	}
	p, found := c.panelByRef(f[0])
	if !found || p == "world" {
		return false
	}
	pp := c.hostProfile().Prefs(placeKey(p))
	for _, kv := range f[1:] {
		k, v, _ := strings.Cut(kv, "=")
		switch strings.ToLower(k) {
		case "cycle":
			b := v == "on" || v == "1" || v == "yes" || v == "true"
			pp.Cycle = &b
		case "focus":
			switch wm.FocusKind(v) {
			case wm.FocusInput, wm.FocusKeys, wm.FocusNone:
				pp.Focus = wm.FocusKind(v)
			default:
				return false
			}
		default:
			return false
		}
	}
	c.saveWorldProfile()
	c.afterTask()
	return true
}

// resizePanelRef is /winnav resize <size> [panel].
func (c *Client) resizePanelRef(ref, size string) bool {
	p := c.focused()
	if ref != "" {
		var ok bool
		if p, ok = c.panelByRef(ref); !ok {
			return false
		}
	}
	if p == "world" && c.dtv != nil {
		p = "devtools" // as before: the panel beside the world
	}
	if p == "devtools" {
		return c.resizePanel(size)
	}
	key := placeKey(p)
	hl := c.hostLayout()
	pl := hl.res.Places[key]
	if pl == nil || pl.Float || pl.Hidden {
		return false
	}
	whole := hl.w
	if pl.Edge == "top" || pl.Edge == "bottom" {
		whole = hl.h
	}
	cur := int(hl.res.Depths[pl.Edge])
	n, ok := sizeArg(size, cur, whole)
	if !ok {
		return false
	}
	c.ensureProfiled(key)
	c.hostProfile().SetDepth(pl.Edge, wm.Depth{Frac: float64(n) / float64(whole), Cells: float64(n)})
	c.saveWorldProfile()
	c.afterTask()
	return true
}

// sizeArg reads +n, -n, N% or N against a current size and the whole.
func sizeArg(arg string, cur, whole int) (int, bool) {
	arg = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(arg), "cols"))
	switch {
	case strings.HasSuffix(arg, "%"):
		pc := atoi(strings.TrimSuffix(arg, "%"), -1)
		if pc < 0 {
			return 0, false
		}
		return whole * pc / 100, true
	case strings.HasPrefix(arg, "+") || strings.HasPrefix(arg, "-"):
		d := atoi(strings.TrimPrefix(arg, "+"), 1<<30)
		if d == 1<<30 {
			return 0, false
		}
		return cur + d, true
	}
	n := atoi(arg, -1)
	return n, n >= 0
}

// ---- attention (19 §3.4) ----

// attnOn reports whether a panel has unseen activity or a request.
func (c *Client) attnOn(key string) bool {
	if m := c.fgWM(); m != nil {
		if _, ok := m.Attention().Get(key); ok {
			return true
		}
	}
	return false
}

func (c *Client) clearAttn(key string) {
	if m := c.fgWM(); m != nil {
		m.Attention().Clear(key)
	}
}

// gotoAttention is ^X a: the oldest flagged panel, shown if hidden, focused when it can be.
func (c *Client) gotoAttention() bool {
	m := c.fgWM()
	if m == nil {
		return false
	}
	s, ok := m.Attention().Oldest()
	if !ok {
		return false
	}
	_ = m.UserPlace(tuiHead, s.Key, "show", nil)
	m.Attention().Clear(s.Key)
	if containsStr(c.focusRing(), placeName(s.Key)) {
		c.panelFocus(placeName(s.Key))
	}
	c.afterTask()
	return true
}

// ---- profiles (19 §6) ----

// layoutsPath is a world's panel-layouts file.
func (c *Client) layoutsPath(world string) string {
	return wm.LayoutPath(dataDirFor(c.cfg.HomeDir), orStr(world, "_none"))
}

// activeProfile is the world's active profile name (state.json tui.worlds.<world>.profile).
func (c *Client) activeProfile(world string) string {
	if n := ledger.Open(dataDirFor(c.cfg.HomeDir)).String(ledger.TUI, "worlds", world, "profile"); n != "" {
		return n
	}
	return wm.DefaultProfile
}

func (c *Client) loadWorldProfile(world string) *wm.Profile {
	return wm.LoadProfile(c.layoutsPath(world), c.activeProfile(world), "tui")
}

// saveWorldProfile writes the foreground world's profile (its terminal list only).
func (c *Client) saveWorldProfile() { c.saveProfileFor(c.fgName()) }

// saveProfileFor writes a world's terminal profile: wpmu's own panels and the world's window
// manager's share it.
func (c *Client) saveProfileFor(world string) {
	p := c.profileFor(world)
	var live []string
	if hl := c.hl; hl != nil && world == c.fgName() {
		for k := range hl.panels {
			live = append(live, k)
		}
	}
	if err := wm.SaveProfile(c.layoutsPath(world), world, c.activeProfile(world), "tui", p, live, time.Now()); err != nil {
		c.echoLine("% Could not save the panel layout: " + err.Error())
	}
}

// setWorldProfile replaces a world's profile (a load, a reset, an import) everywhere it is used.
func (c *Client) setWorldProfile(world string, p *wm.Profile) {
	if c.wprof == nil {
		c.wprof = map[string]*wm.Profile{}
	}
	c.wprof[world] = p
	if c.js != nil {
		if m := c.js.wms[world]; m != nil {
			m.SetProfile(tuiHead, p)
		}
	}
}

// saveWMProfile saves a world's profile after the user changed one of its window manager's panels
// (the WM holds the same profile as wpmu's own panels: profileFor).
func (c *Client) saveWMProfile(world string) { c.saveProfileFor(world) }

// layoutCmd is /winnav layout save [name] | load <name> | list | delete <name> | reset [-g] |
// export [file] [-p name] | import <file>.
func (c *Client) layoutCmd(rest string) bool {
	world := c.fgName()
	f := strings.Fields(rest)
	if len(f) == 0 {
		c.echoLine("% usage: /winnav layout save [name] | load <name> | list | delete <name> | reset [-g] | export [file] [-p name] | import <file>")
		return false
	}
	led := ledger.Open(dataDirFor(c.cfg.HomeDir))
	path := c.layoutsPath(world)
	switch f[0] {
	case "save":
		name := c.activeProfile(world)
		if len(f) > 1 {
			name = f[1]
		}
		if err := wm.SaveProfile(path, world, name, "tui", c.hostProfile(), nil, time.Now()); err != nil {
			c.echoLine("% " + err.Error())
			return false
		}
		_ = led.Set(ledger.TUI, []string{"worlds", world, "profile"}, name)
		c.echoLine("% Panel layout saved as " + name + ".")
	case "load":
		if len(f) < 2 {
			return false
		}
		if !containsStr(wm.ProfileNames(path), f[1]) {
			c.echoLine("% No panel layout " + f[1] + " for this world (/winnav layout list).")
			return false
		}
		_ = led.Set(ledger.TUI, []string{"worlds", world, "profile"}, f[1])
		c.setWorldProfile(world, wm.LoadProfile(path, f[1], "tui"))
		c.afterTask()
	case "list":
		cur := c.activeProfile(world)
		for _, n := range wm.ProfileNames(path) {
			mark := " "
			if n == cur {
				mark = "*"
			}
			c.echoLine("% " + mark + " " + n)
		}
	case "delete":
		if len(f) < 2 {
			return false
		}
		if err := wm.DeleteProfile(path, world, f[1]); err != nil {
			c.echoLine("% " + err.Error())
			return false
		}
	case "reset":
		if len(f) > 1 && f[1] == "-g" {
			c.dtLay = dtLayout{}
			saveDevtoolsLayout(c.cfg.HomeDir, c.dtLay)
		} else {
			c.setWorldProfile(world, &wm.Profile{})
			c.saveWorldProfile()
		}
		c.afterTask()
	case "export":
		file, prof := "", ""
		for i := 1; i < len(f); i++ {
			if f[i] == "-p" && i+1 < len(f) {
				prof = f[i+1]
				i++
			} else {
				file = f[i]
			}
		}
		b, err := wm.ExportLayouts(path, prof)
		if err != nil {
			c.echoLine("% " + err.Error())
			return false
		}
		if file == "" {
			file = filepath.Join(dataDirFor(c.cfg.HomeDir), "exports", wm.SafeName(world)+"-layouts.json")
		}
		file = expandHome(file, c.cfg.HomeDir)
		_ = os.MkdirAll(filepath.Dir(file), 0o700)
		if err := os.WriteFile(file, append(b, '\n'), 0o600); err != nil {
			c.echoLine("% " + err.Error())
			return false
		}
		c.echoLine("% Panel layouts written to " + file)
	case "import":
		if len(f) < 2 {
			return false
		}
		b, err := os.ReadFile(expandHome(f[1], c.cfg.HomeDir))
		if err != nil {
			c.echoLine("% " + err.Error())
			return false
		}
		in, err := wm.ValidateLayouts(b)
		if err != nil {
			c.echoLine("% " + err.Error())
			return false
		}
		if err := wm.ImportLayouts(path, world, in); err != nil {
			c.echoLine("% " + err.Error())
			return false
		}
		c.setWorldProfile(world, c.loadWorldProfile(world))
		c.echoLine("% Panel layouts imported.")
		c.afterTask()
	default:
		return false
	}
	return true
}

// ---- focus mode, badges, the status line, the cursor ----

// focusMode is the %focus_mode setting: the focused panel is tinted.
func (c *Client) focusMode() bool {
	switch strings.ToLower(strings.TrimSpace(c.in.Var("focus_mode"))) {
	case "on", "1", "yes":
		return true
	}
	return false
}

// showBadges shows the panel numbers for about two seconds.
func (c *Client) showBadges() {
	c.badges = true
	c.badgeGen++
	gen := c.badgeGen
	time.AfterFunc(2*time.Second, func() {
		c.Post(func(*gtfparser.Interp) {
			if c.badges && c.badgeGen == gen {
				c.badges = false
				c.afterTask()
			}
		})
	})
	c.afterTask()
}

// badgeKey takes the key typed while the numbers show: a digit or letter jumps there; anything else
// hides them, and Esc is used up doing it.
func (c *Client) badgeKey(s string) bool {
	if !c.badges {
		return false
	}
	c.badges = false
	c.afterTask()
	if len(s) == 1 && (s[0] >= '1' && s[0] <= '9' || s[0] >= 'a' && s[0] <= 'z') {
		ring := c.focusRing()
		rp := make([]wm.RingPlace, len(ring))
		for i, p := range ring {
			rp[i] = wm.RingPlace{Key: p}
		}
		if k, ok := wm.ByBadge(rp, s); ok {
			c.panelFocus(k)
		} else if k, ok := c.displayBadge(s); ok {
			c.openPanelMenu(k) // a display-only panel takes no focus: its menu opens instead
		}
		return true
	}
	return s == "\x1b"
}

// drawBadges puts the panel numbers in the top-left corner of every place: the world's output
// first, then the panels in ring order.
func (c *Client) drawBadges() {
	if !c.badges || !c.ui.Visual {
		return
	}
	w, h := c.ui.W, c.ui.OutRows()
	if w < 8 || h < 2 {
		return
	}
	sf := c.ui.Surf
	if sf == nil || sf.Grid == nil || sf.Grid.W != w || sf.Grid.H != h {
		sf = &ui.Surface{Grid: layout.NewGrid(w, h), Text: layout.Rect{W: w, H: h}}
		c.ui.Surf = sf
	}
	if len(sf.Over) != w*h {
		sf.Over = make([]bool, w*h)
	}
	used := map[[2]int]bool{}
	badge := func(x, y int, label string) {
		for used[[2]int{x, y}] {
			x += 4
		}
		used[[2]int{x, y}] = true
		a := layout.Attr{FG: dtBg, BG: dtFocusC, Bold: true}
		if c.ui.Depth < 256 {
			a = layout.Attr{Reverse: true, Bold: true}
		}
		for i, r := range " " + label + " " {
			if x+i < w && y < h {
				sf.Grid.Set(x+i, y, layout.Cell{R: r, A: a})
				sf.Over[y*w+x+i] = true
			}
		}
	}
	ring := c.ringPlaces()
	for i, p := range ring {
		if i == 0 {
			badge(sf.Text.X, sf.Text.Y, wm.Badge(0))
			continue
		}
		badge(int(p.Box.X), int(p.Box.Y), wm.Badge(i))
	}
	// display-only panels go on after the ring, dimmed: their number opens the panel's menu
	dim := layout.Attr{FG: dtFg, BG: dtBar}
	if c.ui.Depth < 256 {
		dim = layout.Attr{Reverse: true, Dim: true}
	}
	hl := c.hostLayout()
	for i, k := range c.displayOnly() {
		if pl := hl.res.Places[k]; pl != nil {
			label := wm.Badge(len(ring) + i)
			x, y := int(pl.Box.X), int(pl.Box.Y)
			for used[[2]int{x, y}] {
				x += 4
			}
			used[[2]int{x, y}] = true
			for j, r := range " " + label + " " {
				if x+j < w && y < h {
					sf.Grid.Set(x+j, y, layout.Cell{R: r, A: dim})
					sf.Over[y*w+x+j] = true
				}
			}
		}
	}
}

// displayOnly lists the shown panels that are not in the ring (focus none: a gtf /panel, a gauge
// or a label), in the order window mode arranges them; their badges follow the ring's.
func (c *Client) displayOnly() []string {
	ring := c.focusRing()
	hl := c.hostLayout()
	var out []string
	for _, k := range c.arrangeable() {
		if pl := hl.res.Places[k]; pl != nil && !pl.Hidden && !containsStr(ring, placeName(k)) {
			out = append(out, k)
		}
	}
	return out
}

// displayBadge finds a display-only panel by its badge label.
func (c *Client) displayBadge(label string) (string, bool) {
	label = strings.TrimSpace(label)
	n := len(c.focusRing())
	for i, k := range c.displayOnly() {
		if wm.Badge(n+i) == label {
			return placeName(k), true
		}
	}
	return "", false
}

// focusStatus puts the focus at the right end of the status line while a panel is open and the
// hint bar is not showing it: "[DevTools › Network]".
func (c *Client) focusStatus(rows [][]layout.Cell) {
	if len(c.focusRing()) < 2 || len(rows) == 0 || c.hl != nil && c.hl.bar {
		return
	}
	tag := "[" + c.focusLabel() + "]"
	row := rows[0]
	x := len(row) - cellWidth(tag)
	if x < 0 {
		return
	}
	a := layout.Attr{Bold: true}
	if len(row) > 0 {
		a = row[len(row)-1].A
		a.Bold = true
	}
	for _, r := range tag {
		if x < len(row) {
			row[x] = layout.Cell{R: r, A: a}
		}
		x += max(ui.RuneWidth(r), 1)
	}
}

// focusCursor puts the cursor where the focus is: in the bottom input line for the world, inside
// the panel otherwise, with the world's input line dimmed.
func (c *Client) focusCursor(u *ui.UI) {
	v := c.dtv
	u.InputAway = v != nil && c.dtFocus && u.Visual && u.Surf != nil
	if u.InputAway {
		u.Cursor = v.cursor
	}
}

// winnavAPI is wpmu.ui.focus(op, arg) for Lua and JavaScript: the /winnav operations. It returns
// the place that has focus afterwards, or for "list" the places ({n, id, title, focused}).
func (c *Client) winnavAPI(_ string, op, arg string) (any, error) {
	op = strings.ToLower(strings.TrimSpace(op))
	switch op {
	case "list":
		var out []any
		for i, p := range c.focusRing() {
			out = append(out, map[string]any{"n": i + 1, "id": p, "title": c.panelTitle(p), "focused": p == c.focused()})
		}
		return out, nil
	case "keys":
		return nil, fmt.Errorf("winnav keys is a command for people; use list")
	}
	if !c.cmdWinnav(c.in, strings.TrimSpace(op+" "+arg)).Truth() {
		return nil, fmt.Errorf("winnav %s: not possible here", op)
	}
	return c.focused(), nil
}

// cairnMissingNote is said once when panels are used and no key runs /winnav.
const cairnMissingNote = "% The panel keys (Ctrl-O, Ctrl-X o, Ctrl-X 0 ...) come with the cairn-tf library (cairn-kbbind.tf), which is not loaded (`/lib install cairn-tf`); /winnav works without it."

// winnavBound reports whether any key binding runs /winnav (cairn-kbbind.tf, or the user's).
func (c *Client) winnavBound() bool {
	for _, b := range c.in.Bindings() {
		if strings.Contains(b.Macro.Body, "/winnav") {
			return true
		}
	}
	return false
}

// cairnAfterRestore loads cairn-tf's key bindings after a /restart from a binary that never ran the
// boot layer (gtf): the restored state has no /winnav keys. Installed: cairn-kbbind.tf is loaded
// quietly, so the restored screen is unchanged. Not installed: nothing now; cairnNote says
// how to get it when a panel is first used.
func (c *Client) cairnAfterRestore() {
	if c.winnavBound() {
		return
	}
	dir, ok := findCairn(c.cfg.HomeDir)
	if !ok {
		return // cairnNote says how to get it when a panel is first used
	}
	kb := filepath.Join(dir, "cairn-kbbind.tf")
	if !fileExists(kb) {
		return
	}
	if err := c.in.LoadFile(kb); err != nil {
		c.echoLine("% Could not load " + kb + ": " + err.Error())
	}
}

// cairnNote says once, when a panel first opens, that its keys need cairn-tf.
func (c *Client) cairnNote() {
	if c.cairnNoted || c.winnavBound() {
		return
	}
	c.cairnNoted = true
	c.termNote(cairnMissingNote)
}
