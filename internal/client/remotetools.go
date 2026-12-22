// SPDX-License-Identifier: GPL-3.0-or-later

package client

// remotetools.go: the terminal's own remote-control tools, beside the ones every front end has
// (waypointmu/remotecontrol).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/waypointmu/waypointmu/remotecontrol"

	"github.com/waypointmu/wpmu/internal/layout"
)

type rcNoIn struct{}

type rcShotIn struct {
	Format string `json:"format,omitempty" jsonschema:"empty: a PNG picture and the grid; image: the picture only; grid: the rows with their colour runs only; ansi: the rows with escape sequences"`
}

type rcKeysIn struct {
	Text string   `json:"text,omitempty" jsonschema:"text typed first, without control characters"`
	Keys []string `json:"keys,omitempty" jsonschema:"keys pressed after it, one name each: enter, tab, shift-tab, esc, backspace, up, down, left, right, pageup, pagedown, home, end, f1..f12, ctrl-a..ctrl-z, alt-<char>, alt-up..., or one character"`
}

type rcMouseIn struct {
	X      int    `json:"x" jsonschema:"column of the terminal, from 0 (as in the screenshot grid)"`
	Y      int    `json:"y" jsonschema:"row, from 0"`
	Action string `json:"action,omitempty" jsonschema:"click (default), wheel_up or wheel_down"`
}

type rcPaneIn struct {
	Op   string `json:"op" jsonschema:"focus, next, prev, left, right, up, down, open, close, hide, show, dock, float, tab, untab, resize, reset, zoom, mode or menu"`
	Pane string `json:"pane,omitempty" jsonschema:"a pane's id, number or name from ui_windows (devtools, user/panel:<name>, ...); empty: the focused one"`
	Arg  string `json:"arg,omitempty" jsonschema:"dock: left, right, top or bottom; tab: the pane to tab with, or next/prev; resize: +n, -n, N% or N"`
}

type rcSizeIn struct {
	Rows string `json:"rows" jsonschema:"the input window's height: N, +N, -N or default"`
}

type rcRunIn struct {
	Command string `json:"command" jsonschema:"one /command: help, listworlds, listsockets, world, connect, fg, dc, recall, winnav, widget, devtools, inputsize, hints, dokey, package list|info, /set of display settings..."`
}

// FrontTools implements remotecontrol.FrontTools. A tool named as a common one replaces it.
func (h rcHost) FrontTools(s *remotecontrol.Server, srv *mcp.Server) {
	look := func(name string, v func() any) {
		remotecontrol.AddTool(s, srv, name, rcLookDesc[name], false,
			func(context.Context, rcNoIn) (*mcp.CallToolResult, error) {
				sc := s.Scrub()
				var out any
				if err := h.Do(func() { out = v() }); err != nil {
					return nil, err
				}
				return remotecontrol.Result(sc.Value(out))
			})
	}
	look("ui_windows", h.c.rcWindows)
	look("terminal", h.c.rcTerminal)
	look("pending_questions", h.c.rcQuestions)
	h.gpStatusTool(s, srv) // remotegp.go

	remotecontrol.AddTool(s, srv, "screenshot", "The terminal screen as it is now: a PNG picture with its colours and cursor, and the same as a text grid with colour runs.", false,
		func(_ context.Context, in rcShotIn) (*mcp.CallToolResult, error) {
			if !slices.Contains([]string{"", "image", "grid", "ansi"}, in.Format) {
				return nil, errors.New("format is empty, image, grid or ansi")
			}
			secrets := h.Secrets()
			shot, err := h.shoot(s.Scrub().Text, secrets)
			if err != nil {
				return nil, err
			}
			res := &mcp.CallToolResult{}
			if in.Format == "" || in.Format == "image" {
				b, err := rcPNG(shot.cells, shot.w, shot.h, shot.cx, shot.cy, shot.colours)
				if err != nil {
					return nil, err
				}
				res.Content = append(res.Content, &mcp.ImageContent{Data: b, MIMEType: "image/png"})
			}
			switch in.Format {
			case "", "grid":
				res.Content = append(res.Content, &mcp.TextContent{Text: shot.grid()})
			case "ansi":
				res.Content = append(res.Content, &mcp.TextContent{Text: shot.ansi()})
			}
			return res, nil
		})

	act := func(fn func() error) (*mcp.CallToolResult, error) {
		if err := h.do(fn); err != nil {
			return nil, err
		}
		return remotecontrol.Done("done")
	}
	remotecontrol.AddTool(s, srv, "keys", "Type text and press keys in the terminal, as keys at the keyboard act, except that they answer no question, count as no typed command, and refused commands are not submitted.", true,
		func(_ context.Context, in rcKeysIn) (*mcp.CallToolResult, error) {
			if len(in.Text) > 4096 || len(in.Keys) > 64 {
				return nil, errors.New("too much at once")
			}
			return act(func() error { return h.c.rcType(in.Text, in.Keys) })
		})
	remotecontrol.AddTool(s, srv, "mouse", "Click or turn the wheel at a cell of the terminal. It works whether or not the terminal reports the mouse (see terminal).", true,
		func(_ context.Context, in rcMouseIn) (*mcp.CallToolResult, error) {
			return act(func() error { return h.c.rcClick(in.X, in.Y, in.Action) })
		})
	remotecontrol.AddTool(s, srv, "pane", "Focus, open, close, move, dock, float, tab or resize a pane (/winnav).", true,
		func(_ context.Context, in rcPaneIn) (*mcp.CallToolResult, error) {
			return act(func() error { return h.c.rcPane(in) })
		})
	remotecontrol.AddTool(s, srv, "input_size", "Change the input window's height.", true,
		func(_ context.Context, in rcSizeIn) (*mcp.CallToolResult, error) {
			return act(func() error {
				_, err := h.c.rcRun("/inputsize " + in.Rows)
				return err
			})
		})
	remotecontrol.AddTool(s, srv, "run_command", "Run one client /command of those that only look, arrange or move between worlds, and return what it printed.", true,
		func(_ context.Context, in rcRunIn) (*mcp.CallToolResult, error) {
			sc := s.Scrub()
			var out []string
			if err := h.do(func() (err error) {
				out, err = h.c.rcRun(in.Command)
				return err
			}); err != nil {
				return nil, err
			}
			if len(out) == 0 {
				return remotecontrol.Done("done (nothing printed)")
			}
			return remotecontrol.Done("%s", sc.Text(strings.Join(out, "\n")))
		})
}

var rcLookDesc = map[string]string{
	"ui_windows":        "The terminal's areas and panes: output, status, input, each pane's edge, box, size, tabs and state, which has the focus and the order Ctrl-O goes round.",
	"terminal":          "The terminal: size, colour depth, whether mouse reporting is on, and what wpmu detected of it.",
	"pending_questions": "What is being asked and not yet answered (only the player can answer): one-key questions, package questions, open dialogs and pickers.",
}

func (c *Client) rcPane(in rcPaneIn) error {
	pane, arg := strings.TrimSpace(in.Pane), strings.TrimSpace(in.Arg)
	if strings.ContainsFunc(pane+arg, unicode.IsControl) || strings.ContainsAny(arg, " ") {
		return errors.New("pane and arg are single words")
	}
	var line string
	switch in.Op {
	case "focus":
		line = "goto " + pane
		if pane == "world" || pane == "" {
			line = "world"
		}
	case "next", "prev", "left", "right", "up", "down":
		line = in.Op
	case "open":
		line = "open " + pane + " -f"
	case "close", "hide", "show", "float", "untab", "reset", "mode", "menu":
		line = in.Op + " " + pane
	case "zoom":
		line = "zoom"
	case "dock", "resize":
		line = in.Op + " " + arg + " " + pane
	case "tab":
		line = "tab " + arg + " " + pane
	default:
		return errors.New("unknown op " + in.Op)
	}
	var ok bool
	c.rcInjected(func() { ok = c.cmdWinnav(c.in, strings.TrimSpace(line)).String() != "0" })
	c.afterTask()
	if !ok {
		return fmt.Errorf("/winnav %s did nothing: check the pane's name with ui_windows", strings.TrimSpace(line))
	}
	return nil
}

func rcRect(r layout.Rect) map[string]int {
	return map[string]int{"x": r.X, "y": r.Y, "w": r.W, "h": r.H}
}

func (c *Client) rcWindows() any {
	c.Render()
	u := c.ui
	in := c.in.Input()
	input := map[string]any{"rows": u.ISize, "echoOff": u.Hidden}
	if !u.Hidden {
		input["text"], input["cursor"] = in.Text(), in.Cursor()
	}
	out := map[string]any{
		"terminal": map[string]int{"cols": u.W, "rows": u.H}, "output": rcRect(u.MainRect()),
		"statusRows": u.StatH, "input": input, "focused": c.focused(), "visual": u.Visual,
		"windowMode": c.wmode != nil, "panelMenu": c.pmenu != nil,
	}
	var ring []map[string]any
	for i, p := range c.focusRing() {
		ring = append(ring, map[string]any{"number": i + 1, "id": p, "title": c.panelTitle(p), "focused": p == c.focused()})
	}
	out["ring"] = ring
	panes := []map[string]any{}
	if hl := c.hl; hl != nil {
		keys := make([]string, 0, len(hl.res.Places))
		for k := range hl.res.Places {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			m := map[string]any{}
			b, _ := json.Marshal(hl.res.Places[k])
			_ = json.Unmarshal(b, &m)
			m["title"] = c.panelTitle(placeName(k))
			panes = append(panes, m)
		}
		out["layoutMode"] = hl.res.Mode
	}
	out["panes"] = panes
	world := ""
	if c.fg() != nil {
		world = c.fg().scriptWorld()
		out["world"] = c.fg().World.Name
		if v := c.fg().gpv; v != nil {
			g := map[string]any{"hidden": v.off, "keyboardOnScreen": v.focus, "drawn": c.gp.active}
			if v.model != nil {
				g["presentation"], g["place"] = v.model.Presentation, v.model.Place
			}
			if u.Surf != nil {
				g["textArea"], g["inputMovedToRow"] = rcRect(u.Surf.Text), u.Surf.InputAt
			}
			out["gmcpplus"] = g
		}
	}
	all, _ := c.panelsAPI(world)
	if l, ok := all.([]any); ok {
		var script []any
		for _, x := range l {
			if m, ok := x.(map[string]any); ok && m["owner"] != "client" {
				script = append(script, m)
			}
		}
		out["scriptAndGamePanes"] = script
	}
	if v := c.dtv; v != nil {
		out["devtools"] = map[string]any{"tab": dtTabs[v.panel], "dock": c.dtLay.dock(), "zoomed": v.zoom}
	}
	if u.Overlay != nil {
		out["overlay"] = rcRect(u.OverlayAt)
	}
	if c.dlg != nil {
		out["dialog"] = c.dlg.title
	}
	return out
}

func (c *Client) rcTerminal() any {
	out := map[string]any{
		"cols": c.ui.W, "rows": c.ui.H, "colorDepth": int(c.ui.Depth), "visual": c.ui.Visual,
		"mouseReporting": c.mouseOn, "mouseOnlyForPlainOutput": c.mousePlain, "mouseSetting": c.in.Var("mouse"),
		"mouseAllowed": c.mouseAllowed(), "terminal": c.terminalName(), "insideTmux": inTmux(),
		"inputRows": c.ui.ISize, "statusRows": c.ui.StatH, "detected": c.term.on,
	}
	if c.term.on {
		out["theme"], out["glyphs"] = c.term.caps.Color.Theme, c.term.caps.Glyphs
	}
	return out
}

func (c *Client) rcQuestions() any {
	qs := []map[string]any{}
	for i, a := range c.asks {
		keys := []string{"y yes", "n no"}
		if a.choices != nil {
			keys = nil
			for _, k := range a.choices {
				keys = append(keys, string(k.key)+" "+k.label)
			}
		}
		qs = append(qs, map[string]any{"kind": "one-key question", "answerableNow": i == c.frontAsk(), "world": a.world, "title": a.q.Title,
			"details": a.q.Details, "question": a.q.Text, "keys": keys})
	}
	if c.rc.ask != "" {
		qs = append(qs, map[string]any{"kind": "remote control", "shown": true, "question": "allow /remote " + c.rc.ask + "?"})
	}
	for _, a := range c.cmdAsks {
		who := strings.TrimPrefix(a.owner, "pkg:")
		qs = append(qs, map[string]any{"kind": "package commands", "world": a.world, "package": who,
			"question": "may it add commands?", "answeredBy": "/command allow " + who + " or /command deny " + who})
	}
	if c.pkgs != nil {
		worlds := []string{""}
		for _, s := range c.order() {
			worlds = append(worlds, s.scriptWorld())
		}
		slices.Sort(worlds)
		for _, w := range slices.Compact(worlds) {
			if con, ok := c.pkgs.Commands().Pending(w); ok {
				qs = append(qs, map[string]any{"kind": "package", "world": w, "title": con.Title, "warning": con.Warn,
					"details": con.Lines, "answeredBy": "/package yes or /package no"})
			}
		}
	}
	if d := c.dlg; d != nil {
		var fields []string
		for _, f := range d.fields {
			fields = append(fields, f.label)
		}
		qs = append(qs, map[string]any{"kind": "dialog", "title": d.title, "note": d.note, "fields": fields})
	}
	for kind, open := range map[string]bool{"help pager": c.helpRest != nil, "widget picker": c.gp.picker != nil,
		"emoji picker": c.emo.picker != nil, "panel menu": c.pmenu != nil} {
		if open {
			qs = append(qs, map[string]any{"kind": kind})
		}
	}
	return map[string]any{"pending": qs}
}

// ---- the screenshot ----

type rcScreen struct {
	cells        []layout.Cell
	w, h, cx, cy int
	colours      rcColours
}

// shoot takes the screen and removes what clean would from its rows.
func (h rcHost) shoot(clean func(string) string, secrets []string) (*rcScreen, error) {
	sh := &rcScreen{}
	if err := h.Do(func() {
		h.c.Render()
		sh.cells, sh.w, sh.h, sh.cx, sh.cy = h.c.ui.Cells()
		sh.colours = h.c.rcColours()
	}); err != nil {
		return nil, err
	}
	rcMask(sh.cells, sh.w, sh.h, clean, secrets)
	return sh, nil
}

// rcMask rewrites the rows that hold a secret, also one broken over two rows.
func rcMask(cells []layout.Cell, w, h int, clean func(string) string, secrets []string) {
	row := func(y int) string {
		var b strings.Builder
		for _, c := range cells[y*w : (y+1)*w] {
			if c.R != 0 {
				b.WriteRune(c.R)
			}
		}
		return strings.TrimRight(b.String(), " ")
	}
	put := func(y int, text string) {
		r := []rune(text)
		for x := range w {
			c := layout.Cell{R: ' '}
			if x < len(r) {
				c.R = r[x]
			}
			cells[y*w+x] = c
		}
	}
	rows := make([]string, h)
	for y := range rows {
		rows[y] = row(y)
	}
	for y := 0; y+1 < h; y++ {
		joined := rows[y] + strings.TrimLeft(rows[y+1], " ")
		for _, s := range secrets {
			if len(s) >= 4 && strings.Contains(joined, s) && !strings.Contains(rows[y], s) && !strings.Contains(rows[y+1], s) {
				put(y, "[redacted]")
				put(y+1, "[redacted]")
			}
		}
	}
	for y := range h {
		if t := row(y); clean(t) != t {
			put(y, clean(t))
		}
	}
}

func rcColourName(c layout.Color) string {
	switch c.Kind {
	case layout.ANSI:
		return fmt.Sprintf("ansi:%d", c.N)
	case layout.Indexed:
		return fmt.Sprintf("256:%d", c.N)
	case layout.RGB:
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return ""
}

// grid is the screen as JSON: each row's text, and a run [column, cells, fg, bg, styles] for every
// stretch that is not in the default style.
func (sh *rcScreen) grid() string {
	var b strings.Builder
	fmt.Fprintf(&b, `{"cols":%d,"rows":%d,"cursor":[%d,%d],"colorDepth":%d,"lines":[`, sh.w, sh.h, sh.cx, sh.cy, int(sh.colours.depth))
	for y := range sh.h {
		line := sh.cells[y*sh.w : (y+1)*sh.w]
		var text strings.Builder
		for _, c := range line {
			if c.R != 0 {
				text.WriteRune(c.R)
			}
		}
		var runs [][]any
		for x := 0; x < len(line); {
			a, end := line[x].A, x+1
			for end < len(line) && (line[end].A == a || line[end].R == 0) {
				end++
			}
			if a != (layout.Attr{}) {
				var styles []string
				for name, on := range map[string]bool{"bold": a.Bold, "dim": a.Dim, "italic": a.Italic, "underline": a.Underline, "reverse": a.Reverse} {
					if on {
						styles = append(styles, name)
					}
				}
				slices.Sort(styles)
				runs = append(runs, []any{x, end - x, rcColourName(a.FG), rcColourName(a.BG), strings.Join(styles, " ")})
			}
			x = end
		}
		m := map[string]any{"y": y, "text": strings.TrimRight(text.String(), " ")}
		if runs != nil {
			m["runs"] = runs
		}
		j, _ := json.Marshal(m)
		if y > 0 {
			b.WriteByte(',')
		}
		b.WriteString("\n")
		b.Write(j)
	}
	b.WriteString("\n]}")
	return b.String()
}

func (sh *rcScreen) ansi() string {
	var b strings.Builder
	for y := range sh.h {
		cur := layout.Attr{}
		for _, c := range sh.cells[y*sh.w : (y+1)*sh.w] {
			if c.R == 0 {
				continue
			}
			if c.A != cur {
				b.WriteString(c.A.SGR(sh.colours.depth))
				cur = c.A
			}
			b.WriteRune(c.R)
		}
		b.WriteString("\x1b[0m\n")
	}
	return b.String()
}

// Screenshot implements remotecontrol.Host (the screenshot tool above replaces the common one).
func (h rcHost) Screenshot(_ context.Context, clean func(string) string) (remotecontrol.Shot, error) {
	sh, err := h.shoot(clean, h.Secrets())
	if err != nil {
		return remotecontrol.Shot{}, err
	}
	return remotecontrol.Shot{Text: sh.grid(), ANSI: sh.ansi()}, nil
}
