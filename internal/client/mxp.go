// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/waypointmu/waypointmu/line"
	"github.com/waypointmu/waypointmu/net/proto/mxp"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui"

	gnet "github.com/waypointmu/waypointmu/net"
)

// The terminal client does NOT support MXP or Pueblo. A terminal cannot draw what they describe
// (pictures, sounds, frames, gauges, HTML layout); only the desktop client does. So wpmu never
// accepts telnet option 91 (it answers DONT MXP), never answers a Pueblo banner, and never runs a
// game line through the line.Decoder: text reaches triggers, the screen and the logs exactly as
// received. What is live in this file is the link table that the Mudlet layer's echoLink and
// insertLink use, and the keyboard and mouse paths to links; the MXP and Pueblo parts (mxpOption,
// mxpDecoder, decCarry, the decoding half of mxpLines) are unreachable and kept only until removed.

// mxpLinkMax bounds the link table: older links stop working once this many newer ones exist.
const mxpLinkMax = 4096

type mxpLink struct {
	mudletWorld string // a Mudlet link (echoLink, insertLink): its world
	mudletHref  string // and its href, for the layer's ActivateLink
	s           *Session
	l           line.Link
}

type mxpState struct {
	next   uint32
	links  map[uint32]mxpLink
	sel    uint32 // the link selected with the link key, 0 = not in link mode
	warned map[string]bool
}

// mxpSettingVar is how the terminal client treats mxp and pueblo: always off. A terminal cannot
// draw what these protocols describe (pictures, sounds, frames, gauges, HTML layout), so the client
// never accepts telnet option 91 and never answers a Pueblo banner: the game sees a plain terminal
// and sends plain text. The desktop client is the one that supports them. A game or script that
// sets either variable to something else is told once that it is ignored.
func (c *Client) mxpSettingVar(name string) line.Setting {
	v := strings.ToLower(strings.TrimSpace(c.in.Var(name)))
	switch v {
	case "", "off", "0", "no":
		return line.Off
	}
	if c.mx.warned == nil {
		c.mx.warned = map[string]bool{}
	}
	if msg := name + "=" + v; !c.mx.warned[msg] {
		c.mx.warned[msg] = true
		c.privateLine("% " + name + ": " + strconv.Quote(v) + " is ignored: the terminal client does not support " + strings.ToUpper(name[:1]) + name[1:] + "; use the desktop client")
	}
	return line.Off
}

// mxpWithout is the dialer's list of options to refuse: MXP when mxp=off.
func (c *Client) mxpWithout() []byte {
	if c.mxpOff.Load() { // set on the client goroutine at connect: the dialer runs elsewhere
		return []byte{telnet.OptMXP}
	}
	return nil
}

func (c *Client) mxpDecoder(s *Session) *line.Decoder {
	if s.dec == nil {
		s.dec = line.NewDecoder(line.Options{Client: ShortName, Version: Version, MXP: line.Off, Pueblo: line.Off})
		s.decCarried = nil // never turns markup on: this client does not support it
	}
	return s.dec
}

// decCarry is the markup a connection carried across /restart had on. The game negotiated MXP (or
// sent the Pueblo banner) once, at the start of the connection, and does not do it again: without
// this the new process would show MXP's &lt; &gt; &amp; and tags as text.
type decCarry struct {
	MXP    bool `json:"mxp,omitempty"`    // telnet option 91 is on
	Pueblo bool `json:"pueblo,omitempty"` // the Pueblo banner was answered
}

// apply turns the carried markup on in a new decoder. The decoder has no other way in to its
// Pueblo state than the banner itself, which is decoded here and its reply dropped (the game had
// it before /restart). What the game defined with <!ENTITY> and <!ELEMENT> is not carried.
func (k *decCarry) apply(d *line.Decoder) {
	if k.MXP {
		d.EnableMXP(true)
	}
	if k.Pueblo && !d.MXP() {
		d.Decode("This world is Pueblo 1.10 Enhanced.")
	}
}

// mxpCarry is what restoreSession needs to pick the markup up again: MXP from the telnet state the
// connection carries (the authority for option 91), Pueblo from the decoder.
func (s *Session) mxpCarry() (pueblo bool, seen int) {
	if s.dec != nil {
		pueblo = s.dec.Pueblo()
	} else if s.decCarried != nil {
		pueblo = s.decCarried.Pueblo
	}
	return pueblo, s.decSeen
}

// mxpOption follows option 91: on and the server's start message turn MXP parsing on.
func (c *Client) mxpOption(s *Session, name string) {
	if true { // unsupported: option 91 is refused, so this is not normally reached; never turn MXP on
		return
	}
	d := c.mxpDecoder(s)
	switch name {
	case mxp.On, mxp.Start:
		d.EnableMXP(true)
	case mxp.Off:
		d.EnableMXP(false)
	}
}

// mxpLines turns one raw game line into the lines the pipeline processes: the raw line itself
// while no markup is active, otherwise each decoded line rendered as ANSI with its links marked.
func (c *Client) mxpLines(s *Session, raw string) []string {
	if true { // the terminal client never decodes MXP or Pueblo; the rest is unreachable
		return []string{raw}
	}
	d := c.mxpDecoder(s)
	active := d.MXP() || d.Pueblo()
	if !active && (s.decSeen >= 50 || c.mxpSettingVar("pueblo") == line.Off) {
		return []string{raw}
	}
	s.decSeen++
	res := d.Decode(raw)
	for _, r := range res.Replies {
		s.write(func(cn *gnet.Conn) error { return cn.SendLine(r) })
	}
	for _, ev := range res.Events {
		switch e := ev.(type) {
		case line.PuebloStartEvent:
			c.privateLine("% Pueblo " + e.Version + " enhanced world: links and styles on (/set pueblo=off to turn them off)")
		case line.WarningEvent:
			c.privateLine("% mxp: " + e.Message)
		case line.ExpireEvent:
			c.mxpExpire(s, e.Name)
		}
	}
	if !active {
		return []string{raw}
	}
	out := make([]string, 0, len(res.Lines))
	for _, l := range res.Lines {
		out = append(out, l.ANSI(func(k *line.Link) string { return ui.LinkScheme + strconv.FormatUint(uint64(c.mxpAddLink(s, *k)), 10) }))
	}
	return out
}

func (c *Client) mxpAddLink(s *Session, l line.Link) uint32 {
	if c.mx.links == nil {
		c.mx.links = map[uint32]mxpLink{}
	}
	c.mx.next++
	id := c.mx.next
	c.mx.links[id] = mxpLink{s: s, l: l}
	if id > mxpLinkMax {
		delete(c.mx.links, id-mxpLinkMax)
	}
	return id
}

// mxpExpire disables the session's links with that <expire> name (all of its named links for "").
func (c *Client) mxpExpire(s *Session, name string) {
	for id, k := range c.mx.links {
		if k.s == s && k.l.Expire != "" && (name == "" || strings.EqualFold(k.l.Expire, name)) {
			delete(c.mx.links, id)
		}
	}
}

// mxpActivate runs a link: a send link goes to the world as one literal line at the send
// boundary (after TF, C14: it is never parsed as a TF command), a prompt link fills the input
// line, a URL is shown (the terminal client does not open a browser itself).
func (c *Client) mxpActivate(id uint32) bool {
	k, ok := c.mx.links[id]
	if !ok {
		return false
	}
	if k.mudletHref != "" {
		c.mudletActivate(k)
		return true
	}
	switch k.l.Kind {
	case line.LinkSend:
		if k.s.open() {
			if text, ok := c.atSend(k.s.World.Name, k.l.Action); ok { // links enter at the send boundary (C14)
				k.s.sendLine(text)
			}
		}
	case line.LinkPrompt:
		c.in.Input().Set(k.l.Action, utf8.RuneCountInString(k.l.Action))
	case line.LinkURL:
		c.privateLine("% link: " + k.l.URL)
	}
	return true
}

// mxpVisibleLinks lists the link ids on the visible output, bottom (newest) first.
func (c *Client) mxpVisibleLinks() []uint32 {
	if c.ui == nil || c.ui.Scr == nil {
		return nil
	}
	sc := c.ui.Scr
	var ids []uint32
	seen := map[uint32]bool{}
	rows := c.ui.Winlines()
	for i := sc.Vis() - 1; i >= 0 && i >= sc.Vis()-rows; i-- {
		var row []uint32
		for _, cell := range sc.SB.Phys(i) {
			if cell.L != 0 && !seen[cell.L] {
				if _, ok := c.mx.links[cell.L]; ok {
					seen[cell.L] = true
					row = append(row, cell.L)
				}
			}
		}
		for j := len(row) - 1; j >= 0; j-- {
			ids = append(ids, row[j])
		}
	}
	return ids
}

// mxpLinkKey is the keyboard path to links: Esc-; (Alt-;) selects the newest visible link and
// each further Esc-; the one before it; Enter activates the selection; Esc or any other key leaves
// link mode (the other key is then handled as usual). Esc-; is TinyFugue's /complete
// user_defined binding, so the client only takes it while an MXP or Pueblo link is visible and
// mxp_link_key is not off; otherwise TF's binding runs as always.
func (c *Client) mxpLinkKey(s string) bool {
	if c.mx.sel != 0 {
		switch s {
		case "\r", "\n":
			id := c.mx.sel
			c.mxpLeaveLinks()
			c.mxpActivate(id)
			return true
		case "\x1b":
			c.mxpLeaveLinks()
			return true
		case "\x1b;":
		default:
			c.mxpLeaveLinks()
			return false
		}
	} else if s != "\x1b;" {
		return false
	}
	if v := strings.ToLower(strings.TrimSpace(c.in.Var("mxp_link_key"))); v == "off" || v == "0" {
		return false
	}
	ids := c.mxpVisibleLinks()
	if len(ids) == 0 {
		return false
	}
	next := ids[0]
	for i, id := range ids {
		if id == c.mx.sel && i+1 < len(ids) {
			next = ids[i+1]
		}
	}
	c.mx.sel = next
	c.ui.HiLink = next
	c.ui.Redraw()
	return true
}

func (c *Client) mxpLeaveLinks() {
	c.mx.sel = 0
	if c.ui != nil {
		c.ui.HiLink = 0
		c.ui.Redraw()
	}
}

// mxpClick activates the link under the output-window cell x, y (0-based screen cells).
func (c *Client) mxpClick(x, y int) {
	if c.ui == nil || c.ui.Scr == nil {
		return
	}
	main, sc := c.ui.MainRect(), c.ui.Scr
	n := min(sc.Vis(), main.H)
	i := sc.Vis() - (main.Y + main.H - y)
	if y < main.Y+main.H-n || y >= main.Y+main.H || i < 0 {
		return
	}
	if id := mxpLinkAt(sc.SB.Phys(i), x-main.X); id != 0 {
		c.mxpActivate(id)
	}
}

// mxpLinkAt is the link under an output cell, 0 = none.
func mxpLinkAt(row []layout.Cell, x int) uint32 {
	if x < 0 || x >= len(row) {
		return 0
	}
	return row[x].L
}
