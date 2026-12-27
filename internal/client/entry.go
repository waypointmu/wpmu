package client

// The text boxes of package windows (a chat's say box): a click puts the keyboard in one, what
// is typed shows in it, Enter submits it and Esc gives the keyboard back to the input line.

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/waypointmu/waypointmu/front/tui"
	wui "github.com/waypointmu/waypointmu/ui"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"
)

type entryKey struct {
	world string
	node  wui.NodeID
	win   string
}

type entryState struct {
	on     bool
	key    entryKey
	tree   string
	events []string
	secret bool
	at     int // the cursor, in runes of the draft
	drafts map[entryKey][]rune
}

// entryOpen puts the keyboard in the box t of a tree.
func (c *Client) entryOpen(tree string, t tui.Target) {
	e := &c.mui.entry
	e.on, e.tree, e.events = true, tree, slices.Clone(t.Events)
	e.key = entryKey{c.mui.world, t.Node, t.Window}
	if e.drafts == nil {
		e.drafts = map[entryKey][]rune{}
	}
	n := c.entryNode(e.key.world, t.Node)
	e.secret = n != nil && n.Props["secret"] == true
	// what a script put in the box is what is edited
	if len(e.drafts[e.key]) == 0 && n != nil {
		if v, ok := n.Props["value"].(string); ok {
			e.drafts[e.key] = []rune(v)
		}
	}
	e.at = len(e.drafts[e.key])
	c.scheduleRender()
}

func (c *Client) entryNode(world string, id wui.NodeID) *wui.Node {
	if c.js == nil {
		return nil
	}
	var find func(n *wui.Node) *wui.Node
	find = func(n *wui.Node) *wui.Node {
		if n == nil || n.ID == id {
			return n
		}
		for _, k := range n.Children {
			if f := find(k); f != nil {
				return f
			}
		}
		return nil
	}
	snap := c.js.trees.Snapshot(world)
	for _, t := range snap.Trees {
		if f := find(t.Root); f != nil {
			return f
		}
	}
	return nil
}

// entryEmit tells the box's script what is in it.
func (c *Client) entryEmit(event string) {
	e := &c.mui.entry
	if c.js != nil && slices.Contains(e.events, event) {
		_ = c.js.trees.Emit(e.tree, e.key.node, event, string(e.drafts[e.key]))
	}
}

// entryKey takes a key for the box that has the keyboard; false leaves it to the rest.
func (c *Client) entryKey(s string) bool {
	e := &c.mui.entry
	if !e.on {
		return false
	}
	if c.fg() == nil || c.fg().scriptWorld() != e.key.world {
		e.on = false
		return false
	}
	d := e.drafts[e.key]
	e.at = min(e.at, len(d))
	changed := false
	switch s {
	case "\x1b", "\t":
		e.on = false
	case "\r", "\n", "\r\n":
		c.entryEmit("submit")
		delete(e.drafts, e.key)
		e.at = 0
		c.scheduleRender()
		return true
	case "\x7f", "\b":
		if e.at > 0 {
			d, e.at, changed = slices.Delete(d, e.at-1, e.at), e.at-1, true
		}
	case "\x1b[3~":
		if e.at < len(d) {
			d, changed = slices.Delete(d, e.at, e.at+1), true
		}
	case "\x15": // Ctrl-U
		d, e.at, changed = d[e.at:], 0, true
	case "\x1b[D", "\x1bOD":
		e.at = max(e.at-1, 0)
	case "\x1b[C", "\x1bOC":
		e.at = min(e.at+1, len(d))
	case "\x01", "\x1b[H", "\x1bOH", "\x1b[1~":
		e.at = 0
	case "\x05", "\x1b[F", "\x1bOF", "\x1b[4~":
		e.at = len(d)
	default:
		text := strings.TrimSuffix(strings.TrimPrefix(s, "\x1b[200~"), "\x1b[201~")
		if r, _ := utf8.DecodeRuneInString(text); text == "" || r != '\n' && r != '\r' && !unicode.IsPrint(r) {
			return false // a chord or a function key stays what it was
		}
		for _, r := range text {
			if r == '\r' || r == '\n' {
				r = ' '
			}
			if unicode.IsPrint(r) && len(d) < 4096 {
				d, e.at, changed = slices.Insert(d, e.at, r), e.at+1, true
			}
		}
	}
	e.drafts[e.key] = d
	if len(d) == 0 {
		delete(e.drafts, e.key)
	}
	if changed {
		c.entryEmit("change")
	}
	c.scheduleRender()
	return true
}

// entryPaint writes what was typed over the boxes among targets, and the cursor in the one that
// has the keyboard.
func (c *Client) entryPaint(g *layout.Grid, world string, targets []tui.Target) {
	e := &c.mui.entry
	for _, t := range targets {
		if t.Widget != "input" {
			continue
		}
		k := entryKey{world, t.Node, t.Window}
		d, on := e.drafts[k], e.on && e.key == k
		r := t.Rect
		if len(d) == 0 && !on || r.W < 4 || r.Y < 0 || r.Y >= g.H || r.X < 0 || r.X+r.W > g.W {
			continue
		}
		at := g.At(r.X, r.Y).A
		text := layout.Attr{BG: at.BG}
		g.Set(r.X, r.Y, layout.Cell{R: '›', A: layout.Attr{FG: at.FG, BG: at.BG, Bold: true}})
		g.Set(r.X+1, r.Y, layout.Cell{R: ' ', A: text})
		if e.secret && on {
			d = []rune(strings.Repeat("•", len(d)))
		}
		room := r.W - 2
		cur := len(d)
		if on {
			cur = min(e.at, len(d))
		}
		// the end being typed stays in view (a wide rune takes two cells)
		from := 0
		for runesWide(d[from:cur])+1 > room {
			from++
		}
		x := r.X + 2
		for i := from; i <= len(d); i++ {
			ch, w, a := ' ', 1, text
			if i < len(d) {
				ch, w = d[i], max(ui.RuneWidth(d[i]), 1)
			}
			if x+w > r.X+r.W {
				break
			}
			if on && i == cur {
				a.Reverse = true
			}
			g.Set(x, r.Y, layout.Cell{R: ch, A: a})
			if w == 2 {
				g.Set(x+1, r.Y, layout.Cell{A: a})
			}
			x += w
		}
		for ; x < r.X+r.W; x++ {
			g.Set(x, r.Y, layout.Cell{R: ' ', A: text})
		}
	}
}

func runesWide(rs []rune) (n int) {
	for _, r := range rs {
		n += max(ui.RuneWidth(r), 1)
	}
	return n
}
