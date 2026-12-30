// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"

	gnet "github.com/waypointmu/waypointmu/net"
	"github.com/waypointmu/waypointmu/tfe"
)

// charset.go is /charset, and /charset_menu, which the standard library's charset.tf answers a
// game's character set menu with: as the desktop client has them.

const charsetUsage = "% usage: /charset [-w] [name|auto]   (/charset -l lists the names; -w also saves it as the world's setting)"

var charsetFound = map[string]string{"negotiated": "negotiated with the game", "detected": "detected from the text",
	"override": "the world's setting", "chosen": "chosen for this connection"}

// cmdCharset shows the charset of the world in front and how it was found, or sets it for this
// connection (with -w also as the world's setting, "auto" going back to finding it out).
func (c *Client) cmdCharset(in *tfe.Interp, args string) tfe.Value {
	f := strings.Fields(args)
	save := false
	if len(f) == 1 && f[0] == "-l" {
		c.echoLine("% charsets: auto, " + strings.Join(gnet.Charsets(), ", "))
		return tfe.Int(1)
	}
	if len(f) > 0 && f[0] == "-w" {
		save, f = true, f[1:]
	}
	if len(f) > 1 || save && len(f) == 0 {
		c.echoLine(charsetUsage)
		return tfe.Int(0)
	}
	world := in.CurrentWorld()
	s := c.sess(world)
	if s == nil {
		c.echoLine("% charset: there is no world in front")
		return tfe.Int(0)
	}
	found := func() string {
		if s.conn != nil && s.open() {
			if t := charsetFound[s.conn.CharsetSource()]; t != "" {
				return t
			}
		}
		if s.charset != "" {
			return charsetFound["chosen"]
		}
		if !gnet.CharsetIsAuto(s.World.Charset) {
			return charsetFound["override"]
		}
		return "default"
	}
	if len(f) == 0 {
		set := s.World.Charset
		if gnet.CharsetIsAuto(set) {
			set = "auto"
		}
		c.echoLine("% charset: " + c.sessCharset(world) + " (" + found() + "); the world's setting is " + set)
		return tfe.Int(1)
	}
	enc := gnet.CharsetAuto
	if strings.EqualFold(f[0], gnet.CharsetAuto) {
		s.charset = ""
		if s.conn != nil && s.open() {
			_ = s.conn.SetCharset(gnet.CharsetAuto)
		}
	} else {
		cs, err := gnet.LookupCharset(f[0])
		if err != nil || c.sessSetCharset(world, f[0]) != nil {
			c.echoLine("% charset: unknown charset " + f[0] + " (/charset -l lists them)")
			return tfe.Int(0)
		}
		s.charsetOnce = true // the next connection starts from the world's setting
		if enc = cs.Name(); cs.IsUTF8() {
			enc = "utf-8" // "UTF-8" is what a world with no setting holds
		}
	}
	if !save {
		how, lasts := found(), " for this connection"
		if strings.HasSuffix(how, lasts) {
			lasts = "" // "chosen for this connection" says it already
		}
		c.echoLine("% charset: " + c.sessCharset(world) + " (" + how + ")" + lasts)
		return tfe.Int(1)
	}
	w, ok := in.World(world)
	if !ok || w.Temp || strings.HasPrefix(w.Name, "(unnamed") {
		c.echoLine("% charset: this is not a saved world, so the setting was not saved")
		return tfe.Int(0)
	}
	old := w
	w.Charset, w.DefaultedCharset = enc, ""
	w, err := in.PutWorld(w)
	if err == nil {
		s.World.Charset = enc
		_, err = c.saveWorldLine(w, &old)
	}
	if err != nil {
		c.echoLine("% charset: could not save the world's setting: " + err.Error())
		return tfe.Int(0)
	}
	c.echoLine("% charset: the world's setting is now " + enc)
	return tfe.Int(1)
}

// cmdCharsetMenu is /charset_menu <world> <charset>: the connection takes the charset being
// answered at the game's menu, unless somebody chose another. 1 when it did. It is not a choice:
// the next connection starts from the world's setting.
func (c *Client) cmdCharsetMenu(_ *tfe.Interp, args string) tfe.Value {
	f := strings.Fields(args)
	if len(f) != 2 {
		return tfe.Int(0)
	}
	s := c.sess(f[0])
	cs, err := gnet.LookupCharset(f[1])
	if s == nil || err != nil || s.conn == nil || !s.open() || !gnet.CharsetMenuMaySet(s.World.Charset, s.charset, cs) ||
		s.conn.SetCharset(cs.Name()) != nil {
		return tfe.Int(0)
	}
	return tfe.Int(1)
}
