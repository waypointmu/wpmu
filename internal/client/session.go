// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"errors"
	"fmt"
	"github.com/waypointmu/waypointmu/devtools"
	"github.com/waypointmu/waypointmu/gmcp/gnext"
	"github.com/waypointmu/waypointmu/line"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/bufstore"
	gnet "github.com/waypointmu/waypointmu/net"
	"github.com/waypointmu/waypointmu/net/certpin"
	"github.com/waypointmu/waypointmu/net/route"
	"github.com/waypointmu/waypointmu/net/telnet"
	wsess "github.com/waypointmu/waypointmu/session"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/wpmu/internal/client/data"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/registry"
	"github.com/waypointmu/wpmu/internal/ui"
)

// World is a world definition (the engine's database entry).
type World = tfe.WorldInfo

// Session is one world connection with its own screen.
type Session struct {
	c           *Client
	World       World
	conn        *gnet.Conn
	scr         *ui.Screen
	ansi        ui.AnsiParser
	store       *data.Store
	state       tfe.SockState
	pend        string         // partial line (no newline yet)
	charset     string         // the charset a script chose (wpmu.session, setServerEncoding): kept for the next connection
	charsetOnce bool           // /charset chose it: for this connection only
	loop        *gnet.Loopback // what scripts feed while the world is not connected (sessionhost.go)
	prompt      string         // current prompt text (plain)
	promptCells []layout.Cell  // the same with its colours (the server's prompt is ANSI); nil when a script set it
	opts        tfe.ConnectOptions
	addr        string // "ip port" being tried / connected to
	// gt is the connection's game-type detection (gametype.go); gtLast the result last announced,
	// gtGen the version probe's generation
	gt     *wsess.Detector
	gtLast wsess.GameType
	gtGen  int
	// numquiet is tf's "quiet login": how many of the server's first lines are
	// still to be hidden (/connect -q with automatic login)
	numquiet int

	cancel         context.CancelFunc // aborts a dial in progress
	alertID        uint64             // the status-line alert this world raised last (see alert.go)
	pendTimer      *time.Timer
	connectedAt    time.Time
	lastRecv       time.Time
	lastSend       time.Time
	lineSeq        uint64          // lines received, for the world's frozen state (contexts.go)
	key            string          // an attached world's relay identity, its scripts' world (relayworld.go); "" otherwise
	capr           *wsess.Capturer // quiet reads on this connection (capture.go); nil until the first
	activeNotified bool
	logfile        io.Closer

	// the paging state last given to the engine (feedMoreState): it is sent again only when it
	// changes, since SetMoreState notifies "status" and that schedules a repaint
	moreFed     tfe.MoreState
	moreFedName string // the world name it was given under ("" = never fed)

	// pump moves the connection's events to the loop through a bounded inbox (waypointmu/session):
	// a flooding game is slowed at the socket (TCP backpressure) instead of piling up in memory. A
	// restart flushes it synchronously once the connection is paused.
	pump *wsess.Pump
	// w runs the connection's writes in order on its own goroutine, so a game that stops reading
	// never blocks the loop; a full queue ends the connection.
	w *wsess.Writer
	// restartEnd says why this session cannot be carried across /restart ("" = it can)
	restartEnd string
	// resizeAfterRestore: the window changed size while the old and the new process swapped
	resizeAfterRestore bool
	dec                *line.Decoder // MXP and Pueblo decoding for this connection (mxp.go); nil until the first line
	decSeen            int           // game lines the decoder has seen (Pueblo banner detection: the first 50)
	decCarried         *decCarry     // markup that was on before /restart, applied when the decoder is made (mxp.go)
	gpv                *gpView       // the GMCP+ presentation (gmcpplus.go); nil until GMCP is on
	squatID            string        // this connection's id in the squatter ("" when it is off)
	ord                int           // 1 (or 0) for the first session of a world, 2.. for the others opened with /connect -a (sockets.go)
	worldID            string        // the world record's stable id ("" while ids are off); kept for the session's life, a rename does not change it
	remote             *attachRemote // a session held by the engine this wpmu is attached to (attach.go); no conn
	endReason          string        // why the connection ended (a squatter end reason), for the squatter
	endDetail          string
	restored           []bufstore.Record // lines the screen was filled with from the buffer, for the squatter (buffer.go)
}

func (s *Session) open() bool { return s.state == tfe.SockConnected }
func (s *Session) dead() bool { return s.state >= tfe.SockZombie }

func (c *Client) newSession(w World, o tfe.ConnectOptions, scr *ui.Screen) *Session {
	return c.newSessionOrd(w, o, scr, 1)
}

// newSessionOrd is newSession for the ord-th session of a world: its screen is kept under the
// session's own key (the world's name for the first, "name#N" for the others).
func (c *Client) newSessionOrd(w World, o tfe.ConnectOptions, scr *ui.Screen, ord int) *Session {
	now := c.cfg.Now()
	s := &Session{c: c, World: w, store: data.New(), scr: scr, opts: o, state: tfe.SockResolving, lastRecv: now, lastSend: now, ord: ord}
	fresh := scr == nil
	if fresh {
		s.scr = ui.NewScreen(s.sockKey(), 20000)
		c.reg().SetScreen(s.sockKey(), s.scr)
	}
	s.scr.More = c.in.TermSettings().More
	s.scr.SetRing(c.scrollOff)
	s.scr.OnPause = func() { c.in.FireHook("MORE", "") }
	s.scr.Tap = func(cells []layout.Cell) { c.squatTap(s, cells) }
	s.scr.SB.Keep = c.limitKeep(w.Name)
	if fresh && ord <= 1 {
		c.bufRestoreScreen(s) // %scrollback_restore: the world's history from the buffer (a further session starts empty)
	}
	return s
}

// fgContext reports whether the command or event being processed belongs to
// the foreground world (tf: xsock == fsock); a /connect made from there brings
// the new connection to the foreground, one made from a background world's
// trigger leaves it in the background.
func (c *Client) fgContext() bool {
	cw := c.in.CurrentWorld()
	if c.fg() == nil {
		return cw == ""
	}
	return cw == "" || cw == c.fg().World.Name
}

// connect starts a connection to w; events arrive via the runner. As in tf
// (opensock) the new world is brought to the foreground first, so the
// progress messages appear on its own, empty screen; a failed connection
// stays there as a dead socket until another world replaces it.
func (c *Client) connect(w World, o tfe.ConnectOptions) error { return c.connectOrd(w, o, 0) }

// connectOrd is connect for a session of a given ordinal (0: decide). A restart reconnects the
// further sessions of a world into the places they had (restart_child.go).
func (c *Client) connectOrd(w World, o tfe.ConnectOptions, want int) error {
	if c.upgradeBooting() {
		c.echoLine("% " + w.Name + ": not connected by a startup file during the upgrade (connections are carried over).")
		return nil
	}
	old := c.sess(w.Name)
	if old != nil && old.World.Name != w.Name && !strings.EqualFold(old.World.Name, w.Name) {
		old = nil // the name resolved to another world's script key
	}
	ord := 1
	switch {
	case want > 1:
		// that session's own place: recycled when it is a dead one, else a new session under it
		old = c.sess(registry.SockName(w.Name, want))
		if old != nil && !old.dead() {
			return fmt.Errorf("socket to %s already exists", registry.DefaultLabel(w.Name, want))
		}
		ord = want
	case o.Another && c.liveOfWorld(w.Name) != nil:
		// an extra session on the same record: never recycles a dead one, takes the next ordinal
		old = nil
		ord = c.reg().NextOrdinal(w.Name)
	default:
		o.Another = false
		if old != nil && !old.dead() || old == nil && c.liveOfWorld(w.Name) != nil {
			return fmt.Errorf("socket to %s already exists", w.Name)
		}
		if old != nil {
			ord = old.ordinal()
		}
	}
	c.diagAddWorldSecret(w.Password) // the diagnostics log never writes it
	c.mxpOff.Store(true)             // the terminal client refuses MXP always (mxp.go)
	if ord == 1 {
		c.gmcpConnect(w.Name) // GMCP state is the world's: a further session does not clear the first one's
	}
	toFg := o.Foreground || (!o.Background && c.fgContext())
	// a dead socket of the same world is recycled: same place in the list, same screen
	var scr *ui.Screen
	if old != nil {
		scr = old.scr
	} else if ws := c.wscreen(registry.SockName(w.Name, ord)); ws != nil && ord == 1 {
		scr = ws
	}
	s := c.newSessionOrd(w, o, scr, ord)
	if old != nil && !old.charsetOnce {
		s.charset = old.charset
	}
	c.gameTypeStart(s)
	if o.Quiet && !o.NoLogin && !c.cfg.NoLogin && w.Character != "" {
		s.numquiet = maxQuiet
	}
	c.registerSession(s, old)
	c.squatOpen(s)
	c.sockEvent("add", s)
	if toFg {
		c.foreground(s, false)
	}
	c.mxpSettingVar("mxp") // tell the player once that mxp and pueblo are ignored
	c.mxpSettingVar("pueblo")
	// nothing is dialled until the client's extensions and the world's packages have started, so
	// that the hooks they register see this world connect (extstart.go)
	c.whenExtensionsReady(s, func() { c.dial(s, w, o) })
	return nil
}

// dial opens the connection of a session connect made. On the loop.
func (c *Client) dial(s *Session, w World, o tfe.ConnectOptions) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	s.cancel = cancel
	c.BusyBegin(s.busyID(), "Connecting to "+w.Name+"…", 0)
	// a world added by host and port is found out; one defined plain stays plain unless its port is silent
	mode, path := "", ""
	if a, ok, err := route.Address(w.Host); ok && err == nil {
		mode = a.Kind
		w.Host = a.Host
		if u, err := url.Parse(a.URL); err == nil {
			path = u.RequestURI()
		}
	} else if !w.SSL && w.Temp {
		mode = route.ModeAuto
	} else if !w.SSL {
		mode = route.ModeUpgrade
	}
	var tlsCk *certpin.Check
	if w.SSL || mode != "" {
		tlsCk = c.tlsCheck(w)
	}
	kind := route.KindPlain
	if w.SSL {
		kind = route.KindTLS
	}
	tr := &DialTrace{
		TLS:  tlsCk,
		Env:  c.dialEnv(),
		Mode: mode, Path: path,
		Kind: func(k string) { kind = k }, // on the dialing goroutine, before the result is posted
		Lookup: func() {
			c.Post(func(*tfe.Interp) {
				if s.state == tfe.SockResolving {
					c.fireWorld(s, tfe.HookEvent{Name: "PENDING", Args: []string{w.Name}, World: w.Name})
					c.afterTask()
				}
			})
		},
		Try: func(addr string) {
			c.Post(func(*tfe.Interp) {
				if !s.dead() {
					s.state = tfe.SockConnecting
					s.addr = addr
					c.sockEvent("state", s)
					c.fireWorld(s, tfe.HookEvent{Name: "PENDING", Args: []string{w.Name, addr}, World: w.Name})
					c.afterTask()
				}
			})
		},
		Failed: func(addr, why string) {
			c.Post(func(*tfe.Interp) {
				if !s.dead() {
					c.fireWorld(s, tfe.HookEvent{Name: "ICONFAIL", Args: []string{w.Name, addr + ":", why}, World: w.Name})
					c.afterTask()
				}
			})
		},
		Connected: func(addr string) { // the address that won the race (posted before the connection)
			c.Post(func(*tfe.Interp) {
				if !s.dead() {
					s.addr = addr
				}
			})
		},
	}
	go func() {
		defer cancel()
		conn, err := c.cfg.Dialer.Dial(ctx, w, tr)
		c.closeMu.RLock() // see closeMu: posted before Close's shutdown, or not at all
		defer c.closeMu.RUnlock()
		if c.closed.Load() {
			if conn != nil {
				conn.Close()
			}
			return
		}
		c.Post(func(*tfe.Interp) {
			if c.closed.Load() { // the client closed after the dial: the session is gone, start nothing
				if conn != nil {
					conn.Close()
				}
				return
			}
			defer c.afterTask()
			c.BusyEnd(s.busyID())
			if s.dead() { // /dc while connecting
				if conn != nil {
					conn.Close()
				}
				return
			}
			if err != nil {
				c.connectFailed(s, err)
				return
			}
			s.conn = conn
			if s.charset != "" {
				_ = conn.SetCharset(s.charset)
			}
			c.devtoolsConnected(s)
			c.diagConnected(s)
			if route.Encrypted(kind) && !s.World.SSL {
				c.rememberEncrypted(s)
			}
			if kind == route.KindTLS && tlsCk != nil && tlsCk.Mode == certpin.ModeInsecure {
				c.tlsInsecureNote(s)
			}
			s.w = wsess.NewWriter(sendQueueCap, nil)
			s.state = tfe.SockConnected
			c.sockEvent("state", s)
			c.squatConnected(s)
			s.connectedAt = c.cfg.Now()
			s.resize(c.nawsCols(s), c.ui.H)
			c.setEnv(conn)
			if c.readerOn() && c.readerBarMode() == "on" {
				c.readerBar(false)
			}
			c.fireWorld(s, tfe.HookEvent{Name: "CONNECT", Args: []string{w.Name}, World: w.Name})
			c.packagesConnect(w.Name)
			c.luaEvent(w.Name, "connect", map[string]any{"world": w.Name})
			c.fireWorld(s, tfe.HookEvent{Name: "WORLD_READY", Args: []string{w.Name}, World: w.Name})
			c.echoTo(s.scr, "", route.Line(kind))
			if !c.cfg.NoLogin && !o.NoLogin && w.Character != "" && w.Password != "" && loginOn(c.in.Var("login")) {
				c.withWorld(s, func() { c.in.FireHookArgs("LOGIN", w.Name, w.Character, w.Password) })
			}
			c.startPump(s, conn)
		})
	}()
}

// rememberEncrypted records, for this run, that s's port turned out to be encrypted: /reconnect and /connect use
// it. The world file is written only when the player saves.
func (c *Client) rememberEncrypted(s *Session) {
	if a, ok, _ := route.Address(s.World.Host); ok && a.URL != "" {
		return
	}
	s.World.SSL = true
	if def, ok := c.in.World(s.World.Name); ok && !def.Temp {
		def.SSL = true
		_, _ = c.in.PutWorld(def)
	}
}

// maxQuiet is tf's MAXQUIET: lines hidden by a quiet login.
const maxQuiet = 25

// isQuiet is tf's is_quiet: whether this line of the server's login output is
// hidden. The count ends early at the end of a typical login banner.
func (s *Session) isQuiet(line string) bool {
	if s.numquiet == 0 {
		return false
	}
	s.numquiet--
	if s.numquiet == 0 {
		return true
	}
	if strings.HasPrefix(line, "Use the WHO command") || line == "### end of messages ###" {
		s.numquiet = 0
	}
	return true
}

// fireWorld fires an event on behalf of s's world.
func (c *Client) fireWorld(s *Session, ev tfe.HookEvent) *tfe.HookResult {
	if c.dt.Active() {
		args := make([]any, len(ev.Args))
		for i, a := range ev.Args {
			args[i] = a
		}
		c.dt.Event(s.World.Name, ev.Name, "tf", args...)
	}
	var r *tfe.HookResult
	c.withWorld(s, func() { r = c.in.FireHookEvent(ev) })
	return r
}

// connectFailed is tf's CONFAIL: the socket becomes a zombie and the failure
// is reported in its world.
func (c *Client) connectFailed(s *Session, err error) {
	name := s.World.Name
	s.endReason, s.endDetail = "connect_failed", err.Error()
	c.zombie(s)
	var de *DialError
	if !errors.As(err, &de) {
		de = &DialError{Addr: s.World.Host + " " + s.World.Port, Why: err.Error()}
	}
	if de.Lookup {
		// tf's CONFAILHP wording
		c.fireWorld(s, tfe.HookEvent{Name: "CONFAIL", World: name,
			Args:    []string{name, s.World.Host, s.World.Port + ":", de.Why},
			Message: "% Unable to connect to " + name + ": " + s.World.Host + " " + s.World.Port + ": " + de.Why, HasMsg: true})
		return
	}
	c.fireWorld(s, tfe.HookEvent{Name: "CONFAIL", Args: []string{name, de.Addr + ":", de.Why}, World: name})
	if de.Cert != nil {
		c.tlsRefused(s, de.Cert)
	}
}

// withWorld runs f with the interpreter acting for s's world.
func (c *Client) withWorld(s *Session, f func()) {
	old, oldx, oldxs := c.in.CurrentWorld(), c.xworld, c.xsock
	// f may rename a world (/renameworld in a trigger): what is put back is that world's name then
	oldS, oldxS := c.sess(old), c.sess(oldx)
	c.in.SetWorld(s.World.Name)
	c.xworld = s.World.Name
	c.xsock = s
	front := c.fg()
	c.switches++
	defer func() {
		c.switches--
		c.xsock = oldxs
		if oldS != nil {
			old = oldS.World.Name
		}
		if oldxS != nil {
			oldx = oldxS.World.Name
		}
		// A switch inside a run puts the context back. The outermost one hands over to what comes
		// after the run, which is typed into the front: a /fg run by a trigger or hook stays.
		if now := c.fg(); c.switches == 0 && now != front {
			old = ""
			if now != nil {
				old = now.World.Name
			}
		}
		c.in.SetWorld(old)
		c.xworld = oldx
	}()
	f()
}

// dialEnv is the environment a new connection starts with, built on the loop before the dial
// goroutine runs: the connection answers the game's TTYPE as soon as it is open, so what the
// setting says (reader mode, colour depth, the host's ceiling) has to be in it by then.
func (c *Client) dialEnv() *telnet.Env {
	env := telnet.NewEnv()
	c.fillEnv(env)
	return env
}

func (c *Client) setEnv(conn *gnet.Conn) { c.fillEnv(conn.Env()) }

func (c *Client) fillEnv(env *telnet.Env) {
	env.Do(func(e *telnet.EnvInfo) {
		e.TermName = strings.ToLower(envOr("TERM", "xterm"))
		e.Color256 = strings.Contains(e.TermName, "256") || c.ui.Depth >= 256
		e.TrueColor = c.trueColor()
		e.ClientName, e.ClientVer = WireName, Version
		e.ScreenReader = c.readerMTTS() // MTTS bit 64: what this head, the one that opens the connection, says
		c.hostTelnet(e)                 // a host advertises its displays' ceiling (squatter_caps)
	})
}

// inboxCap is how many connection events wait for the loop before the reader stops taking more.
const inboxCap = 512

// sendQueueCap is how many writes wait for a connection before it is ended as stuck.
const sendQueueCap = 4096

// startPump gives s its reader pump and writer and starts forwarding conn's events to the loop.
// Call it on the loop.
func (c *Client) startPump(s *Session, conn *gnet.Conn) {
	if s.w == nil {
		s.w = wsess.NewWriter(sendQueueCap, nil) // a failed write also ends the reader: Closed follows
	}
	s.pump = wsess.StartPump(c.run.loop, nextSource(), conn, inboxCap, func(batch []gnet.Event) {
		for _, ev := range batch {
			c.onNet(s, ev)
			c.afterTask()
		}
		c.run.rearm()
	}, c.done)
}

// drain processes the events a session's connection has delivered so far, now (on the loop).
func (c *Client) drain(s *Session) {
	if s.pump != nil {
		s.pump.Flush()
	}
}

// paused receives once the session's connection has stopped its reader (after Pause).
func (s *Session) paused() <-chan struct{} {
	if s.pump == nil {
		return nil
	}
	return s.pump.Paused()
}

// write queues one write to the connection, in order with every other write. A full queue (the
// game has stopped reading) ends the connection.
func (s *Session) write(f func(*gnet.Conn) error) error {
	if s.conn == nil || !s.open() {
		return fmt.Errorf("not connected")
	}
	conn := s.conn
	if s.w == nil {
		return f(conn)
	}
	err := s.w.Do(func() error { return f(conn) })
	if errors.Is(err, wsess.ErrQueueFull) {
		s.endReason, s.endDetail = "send_queue_full", "the game is not reading"
		conn.Close() // the reader reports Closed and the usual disconnect follows
	}
	return err
}

// sendProto queues structured data for proto ("gmcp", "msdp"); it fails at once when the protocol
// is not available, as a direct send did.
func (s *Session) sendProto(proto, name string, value any) error {
	if proto == "gmcp" && gnext.IsRelayName(name) { // the game's wire: reserved for a relay and its displays (SPEC.2 2.1.4)
		return gnext.ErrRelayName
	}
	if s.conn == nil || !s.open() {
		return fmt.Errorf("not connected")
	}
	if !s.conn.HasProto(proto) {
		return errors.New(proto + ": protocol not available")
	}
	if proto == "gmcp" {
		recordOut(s.World.Name, name, value)
	}
	return s.write(func(c *gnet.Conn) error { return c.SendProto(proto, name, value) })
}

// flushWrites waits (briefly) until every queued write has reached the connection: before a
// connection is handed to another process.
func (s *Session) flushWrites(limit time.Duration) error {
	if s.w == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	return s.w.Flush(ctx)
}

func (c *Client) onNet(s *Session, ev gnet.Event) {
	switch e := ev.(type) {
	case gnet.Text:
		s.lastRecv = c.cfg.Now()
		record(s.World.Name, "in", "text", "", string(e.Data))
		s.feed(string(e.Data))
	case gnet.Prompt:
		s.promptEnd()
	case gnet.OptionChange:
		c.devtoolsEvent(s.World.Name, "telnet.option", "engine", devtools.OptionName(e.Opt), map[telnet.Side]string{telnet.Them: "them", telnet.Us: "us"}[e.Side], e.On)
		if e.Opt == telnet.OptGMCP && e.Side == telnet.Them {
			c.gmcpOption(s, e.On) // Core.Hello and Core.Supports.Set first, as the telnet layer used to
		}
		if e.Opt == telnet.OptEcho && e.Side == telnet.Them {
			// the server will echo: do not echo locally (password entry)
			c.in.SetLocalEcho(s.sockKey(), !e.On)
			c.sq.setRemoteEcho(s, e.On)
		}
	case gnet.Message:
		c.onMessage(s, e)
	case gnet.Subneg:
		// unhandled subnegotiation: ignored
	case gnet.Closed:
		if s.dead() || s.conn == nil { // closed by /dc, or a stale event of a recycled socket
			return
		}
		s.flushPartial()
		s.endReason = "remote_closed"
		if e.Err != nil {
			s.endDetail = e.Err.Error()
		}
		c.zombie(s)
		c.devtoolsHub().Session(s.World.Name).Note("connection closed")
		c.devtoolsEvent(s.World.Name, "session.disconnected", "engine", s.World.Name, s.endDetail)
		c.fireWorld(s, tfe.HookEvent{Name: "DISCONNECT", Args: []string{s.World.Name}, World: s.World.Name})
		c.luaEvent(s.World.Name, "disconnect", map[string]any{"world": s.World.Name})
	}
}

// busyID names this socket's work in the busy indicator.
func (s *Session) busyID() string { return fmt.Sprintf("connect:%p", s) }

// close releases the socket's resources (the state is the caller's business).
func (s *Session) close() {
	if s.cancel != nil {
		s.cancel()
	}
	if s.conn != nil {
		s.conn.Close()
	}
	if w := s.w; w != nil {
		go w.Close() // idempotent; what is queued fails on the closed connection; never wait on the loop
	}
	if s.logfile != nil {
		s.logfile.Close()
		s.logfile = nil
	}
}

func (s *Session) resize(w, h int) {
	if s.conn != nil {
		s.write(func(c *gnet.Conn) error { c.Resize(w, h); return nil })
	}
}

func (s *Session) sendLine(text string) error {
	if s.remote != nil && s.open() {
		s.lastSend = s.c.cfg.Now()
		return s.c.attachSend(s, text)
	}
	if s.conn == nil || !s.open() {
		return fmt.Errorf("not connected")
	}
	s.lastSend = s.c.cfg.Now()
	err := s.write(func(c *gnet.Conn) error { return c.SendLine(text) })
	if err == nil {
		s.c.squatLocalEcho(s, text)
		s.c.bufEcho(s, text)
		s.setPrompt("") // answered
	}
	return err
}

// feed splits incoming text into lines and runs each through the pipeline.
func (s *Session) feed(txt string) {
	s.pend += txt
	for {
		i := strings.IndexByte(s.pend, '\n')
		if i < 0 {
			break
		}
		line := strings.TrimRight(s.pend[:i], "\r")
		s.pend = s.pend[i+1:]
		// a prompt stays until the player answers it or the game sends another (as in TinyFugue): a game that
		// prints a message while a program waits does not repeat the prompt after it
		for _, l := range s.c.mxpLines(s, line) {
			s.c.processLine(s, l)
		}
	}
	if s.pendTimer != nil {
		s.pendTimer.Stop()
		s.pendTimer = nil
	}
	if s.pend != "" {
		c := s.c
		s.pendTimer = time.AfterFunc(c.in.PromptWait(), func() { // %prompt_wait
			c.Post(func(*tfe.Interp) {
				if s.pend != "" {
					s.promptEnd()
					c.afterTask()
				}
			})
		})
	}
}

func (s *Session) setPrompt(text string) {
	if text != "" {
		s.numquiet = 0
	}
	s.prompt = text
	s.promptCells = nil
	s.c.in.SetPrompt(s.sockKey(), text)
}

// promptEnd turns the partial line into a prompt (GA/EOR/timeout).
func (s *Session) promptEnd() {
	if s.pend == "" {
		return
	}
	line := strings.TrimRight(s.pend, "\r")
	s.pend = ""
	if ls := s.c.mxpLines(s, line); len(ls) != 1 {
		for _, l := range ls { // markup that broke or swallowed the prompt: show it as lines
			s.c.processLine(s, l)
		}
		return
	} else {
		line = ls[0]
	}
	var p ui.AnsiParser
	pcells := p.Parse(line)
	plain := ui.StripCells(pcells)
	s.c.squatPrompt(s, pcells)
	s.c.bufPrompt(s, pcells)
	s.c.withWorld(s, func() {
		if r := s.c.in.FireHookArgs("PROMPT", plain); r.Count == 0 {
			s.setPrompt(plain)
			s.promptCells = pcells // after setPrompt: a script-set prompt (SetPrompt) clears the colours
		}
	})
}

// flushPartial shows any partial line (at disconnect).
func (s *Session) flushPartial() {
	if s.pend != "" {
		line := s.pend
		s.pend = ""
		for _, l := range s.c.mxpLines(s, line) {
			s.c.processLine(s, l)
		}
	}
	s.prompt = ""
}

// zombie ends the connection but keeps the socket (tf: zombiesock): its
// screen stays where it is, the status line shows the world as dead, and it
// is forgotten once it has been in the foreground and left it.
func (c *Client) zombie(s *Session) {
	if s.dead() {
		return
	}
	c.diagEnded(s)
	c.captureEnded(s) // running quiet reads fail (capture.go)
	s.state = tfe.SockZombie
	c.sockEvent("state", s)
	c.squatEnded(s)
	s.close()
	c.BusyEnd(s.busyID())
	c.gpClose(s)
	s.setPrompt("")
	s.pend = ""
}

// reap forgets sockets that are dead (tf: nuke_dead_socks); a temporary
// world goes with its socket, a defined one keeps its screen.
func (c *Client) reap() {
	for _, s := range c.order() {
		if s.state != tfe.SockDead || s == c.fg() {
			continue
		}
		id := c.sid(s)
		c.reg().Remove(s) // the name and, with it, the relay identity's alias (relayworld.go)
		c.sockEvent("remove", s)
		if s.alertID != 0 && s.alertID == c.alertSeq {
			c.clearAlert()
		}
		if s.ordinal() > 1 {
			// an extra session leaves nothing behind: its screen and its per-socket engine state go
			c.reg().DropScreen(s.sockKey())
			c.in.SetLocalEcho(s.sockKey(), true)
			c.in.SetPrompt(s.sockKey(), "")
			c.in.SetMoreState(s.sockKey(), tfe.MoreState{})
		}
		if len(c.worldSessions(s.World.Name)) > 0 {
			c.in.WorldClosedSocket(s.World.Name, id) // another session still holds the world: a temp record stays
			continue
		}
		c.forgetWorldLines(s.World.Name)
		if s.key != "" {
			c.forgetWorldLines(s.key)
		}
		c.in.WorldClosedSocket(s.World.Name, id)
		if !c.WorldExists(s.World.Name) {
			// the world is gone with its socket (a temp world, an attached one): its screen and
			// every per-world store go too, so a new world of that name starts clean (worldstores.go)
			c.reg().DropScreen(s.World.Name)
			c.reg().DropWorld(s.World.Name)
			if s.key != "" {
				c.reg().DropWorld(s.key)
			}
		}
	}
}

// foreground makes s (or the base screen when nil) the displayed world
// (tf: fg_sock).
func (c *Client) foreground(s *Session, quiet bool) {
	if c.fg() == s {
		return
	}
	if old := c.fg(); old != nil && old.state == tfe.SockZombie {
		old.state = tfe.SockDead // its text has been seen
	}
	c.setFg(s)
	virt := c.in.TermSettings().Virtscreen
	if s == nil {
		c.ui.SetScreen(c.base)
		c.in.SetWorld("")
		// with %virtscreen on every world has its own screen, so there is no
		// "switch" line to print
		c.in.FireHookEvent(tfe.HookEvent{Name: "WORLD", Message: "---- No world ----", HasMsg: virt == false, NoMessage: virt})
		c.reap()
		return
	}
	if s.alertID != 0 && s.alertID == c.alertSeq {
		c.clearAlert()
	}
	s.alertID = 0
	if virt && s.scr.Unseen > 0 && s.scr.SB.Logical() > s.scr.Unseen {
		// (a divider only separates new lines from lines that were shown before)
		c.textDivider(s.scr)
	}
	s.scr.Unseen = 0
	s.activeNotified = false
	c.ui.SetScreen(s.scr)
	if c.readerOn() && c.readerBarMode() == "on" {
		c.readerBar(false)
	}
	c.in.SetWorld(s.World.Name)
	text := "---- World " + s.label() + " ----"
	if s.state >= tfe.SockZombie {
		text = "---- World " + s.label() + " (dead) ----"
	}
	c.in.FireHookEvent(tfe.HookEvent{Name: "WORLD", Args: []string{s.World.Name}, World: s.World.Name, Message: text, HasMsg: !virt, NoMessage: virt})
	if quiet {
		s.scr.Flush(c.ui.Winlines())
	}
	c.panels.worldChanged(c)
	c.reap()
}

// textDivider marks where the lines that arrived in the background begin
// (the %textdiv and %textdiv_str settings).
func (c *Client) textDivider(scr *ui.Screen) {
	if c.in.Var("textdiv") == "off" || c.in.Var("textdiv") == "clear" {
		return
	}
	str := c.in.Var("textdiv_str")
	if str == "" {
		return
	}
	scr.InsertDivider(scr.Unseen, ui.PlainCells(str, layout.Attr{}))
}
