// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"errors"
	"strconv"
	"time"

	"github.com/waypointmu/waypointmu/abi"
	"github.com/waypointmu/waypointmu/lang/js"
	"github.com/waypointmu/waypointmu/lang/lua"
	gnet "github.com/waypointmu/waypointmu/net"
)

// The world's game session as scripts reach it (lua.SessionHost and js.SessionHost:
// wpmu.session.*, Mudlet's getServerEncoding, setServerEncoding, disconnect and feedTelnet).

var errNoWorldSession = errors.New("no session for this world")

// sessCharset is the session's charset: the connection's while connected, else the one a script
// chose, else the world's setting.
func (c *Client) sessCharset(world string) string {
	s := c.sess(world)
	if s == nil {
		return "UTF-8"
	}
	if s.conn != nil && s.open() {
		return s.conn.Charset()
	}
	if s.loop != nil {
		return s.loop.Charset()
	}
	if s.charset != "" {
		return s.charset
	}
	if cs, err := gnet.LookupCharset(s.World.Charset); err == nil && !gnet.CharsetIsUTF8(s.World.Charset) {
		return cs.Name()
	}
	return "UTF-8"
}

func (c *Client) sessSetCharset(world, name string) error {
	cs, err := gnet.LookupCharset(name)
	if err != nil {
		return err
	}
	s := c.sess(world)
	if s == nil {
		return errNoWorldSession
	}
	s.charset, s.charsetOnce = cs.Name(), false
	if s.loop != nil {
		_ = s.loop.SetCharset(cs.Name())
	}
	if s.conn != nil && s.open() {
		return s.conn.SetCharset(cs.Name())
	}
	return nil
}

// sessFeed parses data as if the game had sent it, through the session's own event path (telnet,
// charset, lines, triggers, display). Only while the world is not connected.
func (c *Client) sessFeed(world string, data []byte) error {
	s := c.sess(world)
	if s == nil {
		return errNoWorldSession
	}
	if s.open() || s.conn != nil && !s.dead() {
		return lua.ErrFeedConnected
	}
	if s.loop == nil {
		s.loop = gnet.NewLoopback(gnet.Options{Without: c.mxpWithout()})
		_ = s.loop.SetCharset(c.sessCharset(world))
	}
	return s.loop.Feed(data, func(ev gnet.Event) { c.onNet(s, ev) })
}

func (h *luaHost) Charset(world string) string          { return h.c.sessCharset(world) }
func (h *luaHost) SetCharset(world, name string) error  { return h.c.sessSetCharset(world, name) }
func (h *luaHost) Feed(world string, data []byte) error { return h.c.sessFeed(world, data) }
func (h *luaHost) Disconnect(world string) error        { return h.c.sessDisconnect(world) }

// sessDisconnect closes the world's connection as /dc does; nothing when it is not connected.
func (c *Client) sessDisconnect(world string) error {
	if s := c.sess(world); s == nil || !s.open() {
		return nil
	}
	return c.Disconnect(world)
}

// jsSessions adapts the client to js.SessionHost.
type jsSessions struct{ c *Client }

func (j jsSessions) Charset(world string) string          { return j.c.sessCharset(world) }
func (j jsSessions) SetCharset(world, name string) error  { return j.c.sessSetCharset(world, name) }
func (j jsSessions) Feed(world string, data []byte) error { return j.c.sessFeed(world, data) }
func (j jsSessions) Disconnect(world string) error        { return j.c.sessDisconnect(world) }

var (
	_ lua.SessionHost = (*luaHost)(nil)
	_ js.SessionHost  = jsSessions{}
)

// sessCharacter is the world's login character ("" when none).
func (c *Client) sessCharacter(world string) string {
	if s := c.sess(world); s != nil {
		return s.World.Character
	}
	return ""
}

// sessLatency is the connection's last measured reply time (net.Conn.Latency).
func (c *Client) sessLatency(world string) time.Duration {
	if s := c.sess(world); s != nil && s.conn != nil {
		return s.conn.Latency()
	}
	return 0
}

func (c *Client) sessConnection(world string) (abi.ConnectionInfo, bool) {
	s := c.sess(world)
	if s == nil {
		return abi.ConnectionInfo{}, false
	}
	port, _ := strconv.Atoi(s.World.Port)
	return abi.ConnectionInfo{Host: s.World.Host, Port: port, Connected: s.open(), TLS: s.World.SSL}, true
}

func (h *luaHost) Connection(world string) (abi.ConnectionInfo, bool) {
	return h.c.sessConnection(world)
}
func (j jsSessions) Connection(world string) (abi.ConnectionInfo, bool) {
	return j.c.sessConnection(world)
}

func (h *luaHost) CharacterName(world string) string    { return h.c.sessCharacter(world) }
func (h *luaHost) Latency(world string) time.Duration   { return h.c.sessLatency(world) }
func (j jsSessions) CharacterName(world string) string  { return j.c.sessCharacter(world) }
func (j jsSessions) Latency(world string) time.Duration { return j.c.sessLatency(world) }
