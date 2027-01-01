// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// squatter.go connects internal/squatter (the relay that other clients pair with) to this
// client: it reads the squatter_* variables, implements squatter.Host on
// top of the client's Sessions, mirrors every world screen to the squatter through
// ui.Screen.Tap, and defines /relay and /pair. Everything here runs on the engine
// goroutine, except Host.Do/Post which are the doors the network goroutines use.

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	wsess "github.com/waypointmu/waypointmu/session"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/wpmu/internal/detach"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/registry"
	"github.com/waypointmu/wpmu/internal/relay"
	"github.com/waypointmu/wpmu/internal/squatter"
	"github.com/waypointmu/wpmu/internal/ui"
)

// squatQueue holds the work the squatter's network goroutines have asked the engine goroutine to do
// (Host.Do and Host.Post). It is run by tasks posted to the engine, and by /restart's quiesce, which
// occupies the engine goroutine while a client's request may be waiting for it.
type squatQueue struct {
	mu sync.Mutex
	q  []func()
}

func (q *squatQueue) push(f func()) {
	q.mu.Lock()
	q.q = append(q.q, f)
	q.mu.Unlock()
}

// drain runs what is queued, in order, on the calling goroutine (the engine goroutine).
func (q *squatQueue) drain() {
	for {
		q.mu.Lock()
		if len(q.q) == 0 {
			q.mu.Unlock()
			return
		}
		f := q.q[0]
		q.q[0] = nil
		q.q = q.q[1:]
		q.mu.Unlock()
		f()
	}
}

type squatState struct {
	relayStop func()          // stops the running bridge's background work
	bridges   []*relay.Bridge // every bridge made: one replaced by a config change keeps its sessions
	q         squatQueue
	quiesced  bool // a /restart has quiesced the squatter's connections and not yet resumed or exec'd
	c         *Client
	sq        *squatter.Squatter
	sig       string
	warned    map[string]bool
	lastView  string  // the foreground session last reported to the squatter
	worldSum  string  // content last written to the world file by a peer's edit (see saveWorlds)
	ra        raState // /relayadmin (relayadmin.go)
}

func newSquatState(c *Client) *squatState {
	st := &squatState{c: c, warned: map[string]bool{}}
	local := localHeadID // the scripts focus when the terminal's width is the game's (squatter naws.go)
	if c.cfg.Headless {
		local = ""
	}
	c.account = onlineClient(c.cfg.HomeDir)
	st.sq = squatter.New(&squatHost{c: c}, squatter.Options{Version: strings.TrimPrefix(Version, "v"), Home: c.cfg.HomeDir, TLS: squatTLS{},
		Account: accountGate(c.account),
		Heads:   c.remoteHeadServer(), LocalHead: local})
	st.sq.SetNoLocal(c.cfg.Headless) // no terminal: its nominal width is no NAWS candidate (hostdisplays.go)
	return st
}

func (st *squatState) stop() {
	for _, b := range st.bridges {
		b.Shutdown() // records the end of each game session
	}
	st.sq.Stop()
}

func (st *squatState) active() bool { return st.sq.Active() }

// worldIDsCheck turns the engine's stable world ids on once start-up has run the rc file (so a
// /set world_ids=off there is honoured). Ids that exist are kept when it is switched off later.
func (c *Client) worldIDsCheck() {
	if c.in == nil || c.in.WorldIDsEnabled() {
		return
	}
	switch strings.ToLower(strings.TrimSpace(c.in.Var("world_ids"))) {
	case "off", "0", "no", "false":
		return
	}
	c.in.EnableWorldIDs(true)
}

// squatCheck applies the squatter_* variables when any of them changed (and once at startup). It
// is cheap: a dozen map lookups.
func (c *Client) squatCheck() {
	if c.upgradeBooting() {
		return // the carried relay is taken over first
	}
	c.worldIDsCheck()
	if c.sq == nil || c.closed.Load() {
		return
	}
	c.squatLocalView()
	var b strings.Builder
	for _, n := range squatter.ConfigVars {
		b.WriteString(c.in.Var(n))
		b.WriteByte(0)
	}
	for _, n := range relay.ConfigVars {
		b.WriteString(c.in.Var(n))
		b.WriteByte(0)
	}
	b.WriteString(c.in.Var("wp_multi_user"))
	b.WriteByte(0)
	sig := b.String()
	if sig == c.sq.sig {
		return
	}
	c.sq.sig = sig
	cfg, warns := squatter.ConfigFromVars(c.in.Var, c.cfg.HomeDir)
	for _, w := range warns {
		if !c.sq.warned[w] {
			c.sq.warned[w] = true
			c.privateLine("% squatter: " + w)
		}
	}
	c.sq.relayApply()
	c.sq.sq.Apply(cfg, c.squatSeed)
}

// relayApply reads the relay_* variables and serves the bridge (and later the admin API) on the
// squatter's server. It is called before Apply so the next listen serves them. Changing relay
// variables at run time needs a restart: the squatter only restarts its listener when a squatter_*
// variable changed.
func (st *squatState) relayApply() {
	// wp_multi_user is the name for the relay switch; relay still works (the old name).
	getRelay := func(name string) string {
		if name == relay.VarEnabled {
			if v := strings.TrimSpace(st.c.in.Var("wp_multi_user")); v != "" {
				return v
			}
		}
		return st.c.in.Var(name)
	}
	cfg, warns := relay.ConfigFromVars(getRelay, st.c.cfg.HomeDir)
	if st.relayStop != nil {
		st.relayStop() // the previous bridge's heartbeats, re-checks and log drain
		st.relayStop = nil
	}
	for _, w := range warns {
		if !st.warned[w] {
			st.warned[w] = true
			st.c.privateLine("% relay: " + w)
		}
	}
	if !cfg.Enabled {
		st.sq.SetExtra(nil)
		st.sq.SetExtraTag(nil)
		return
	}
	if err := cfg.Validate(); err != nil {
		st.c.privateLine("% relay: " + err.Error())
		st.sq.SetExtra(nil)
		st.sq.SetExtraTag(nil)
		return
	}
	extra := map[string]http.Handler{}
	used := map[string]bool{"/swp": true, "/tfsp": true} // the squatter's own paths
	var users relay.UserStore                            // an interface: a nil *relay.Users in it would not be nil
	var tokens *relay.Tokens
	if cfg.UsersFile != "" {
		users = relay.NewUsers(cfg.UsersFile)
		if err := users.Load(); err != nil {
			st.c.privateLine("% relay: " + err.Error())
		}
		tokens = relay.NewTokens(cfg.TokenTTL)
	}
	var bridge *relay.Bridge
	if cfg.Bridge {
		if used[cfg.Path] {
			st.c.privateLine("% relay: " + cfg.Path + " is the squatter's own path; the bridge is off")
		} else {
			bridge = relay.NewBridge(cfg, nil)
			st.bridges = append(st.bridges, bridge)
			bridge.SetAuth(users, tokens)
			bridge.SetMaps(st.c.relayMaps.roles)
			bridge.SetVersion(Version)
			st.c.relayBridgeReady(bridge)
			bridge.SetLostHook(st.c.relayLostHook)
			st.relayStop = bridge.Start()
			if cfg.EventLog != "" {
				sink, err := relay.OpenEventLog(cfg.EventLog)
				if err != nil {
					st.c.privateLine("% relay: event log not opened: " + err.Error())
				} else {
					bridge.SetEventSink(sink)
				}
			}
			extra[cfg.Path] = bridge.Handler()
			used[cfg.Path] = true
		}
	}
	extra["/health"] = relay.HealthHandler(bridge)
	admin := relay.NewAdmin(cfg, nil) // /relayadmin's too, so it exists without an auth file
	admin.SetBridge(bridge)
	admin.SetPlayers(users, tokens)
	admin.SetWall(func(text string) {
		st.c.run.Do(func(*tfe.Interp) { st.c.privateLine("% RELAY: " + text) })
	})
	st.sq.SetExtraTag(admin)
	if cfg.AuthFile != "" {
		if used[cfg.AdminPath] {
			st.c.privateLine("% relay: " + cfg.AdminPath + " is already in use; the admin API is off")
		} else {
			extra[cfg.AdminPath] = admin.Handler()
			extra[cfg.AdminPath+"/"] = admin.Handler()
			if users != nil {
				extra["/auth"] = admin.AuthHandler()
			}
		}
	}
	st.sq.SetExtra(extra)
}

// squatSeed registers the connections that exist when the squatter is switched on, with the text
// their screens still hold.
func (c *Client) squatSeed() {
	for _, s := range c.order() {
		if s.state == tfe.SockResolving || s.dead() && s.state == tfe.SockDead {
			continue
		}
		s.restored = nil // the screen's lines below include what was restored from the buffer
		c.squatOpen(s)
		if s.squatID == "" {
			continue
		}
		sb := s.scr.SB
		keepLocal := c.sq.sq.Config().Local
		for i := max(0, sb.Logical()-2000); i < sb.Logical(); i++ {
			kind := proto.KindGame
			if sb.IsLocal(i) {
				if !keepLocal || sb.IsPrivate(i) {
					continue // relay-local output is not replayed to remote clients (tapKind)
				}
				kind = proto.KindSystem
			}
			c.sq.sq.Line(s.squatID, kind, c.wireSpans(sb.Cells(i)), false, "")
		}
		if s.open() {
			c.sq.sq.SessionConnected(s.squatID)
		}
		if s.dead() {
			c.squatEnded(s)
		}
	}
}

func (c *Client) squatOpen(s *Session) {
	if !c.sq.active() {
		return
	}
	port, _ := strconv.Atoi(s.World.Port)
	id, temp := c.worldRef(s)
	ord := 0
	if s.ordinal() > 1 {
		ord = s.ordinal() // a further session of one world: the relay lists it as "name (N)"
	}
	c.setSquat(s, c.sq.sq.SessionOpened(squatter.SessionMeta{World: s.World.Name, WorldID: id, Temp: temp, Host: s.World.Host, Port: port, TLS: s.World.SSL,
		StartedAt: c.cfg.Now().UnixMilli(), Ordinal: ord}))
	if c.squatNew != nil {
		c.squatNew(s)
	}
	if s.gt != nil {
		c.squatGameType(s, s.gt.Result())
	}
	c.bufSeedSquatter(s)
}

// worldRef is the record id of the world a session is (kept on the session once known) and whether
// the record is a temp one.
func (c *Client) worldRef(s *Session) (id string, temp bool) {
	if w, ok := c.in.World(s.World.Name); ok {
		if s.worldID == "" {
			s.worldID = w.ID
		}
		temp = w.Temp
	}
	if s.worldID == "" {
		s.worldID = s.World.ID
	}
	return s.worldID, temp
}

// squatWorldRef tells the squatter the session's record again (a temp world that was saved).
func (c *Client) squatWorldRef(s *Session) {
	if s.squatID == "" || c.sq == nil || !c.sq.active() {
		return
	}
	id, temp := c.worldRef(s)
	c.sq.sq.SetSessionWorld(s.squatID, id, temp)
}

// sockEvent tells the engine's notifier about a connection's life (op add, state or remove).
func (c *Client) sockEvent(op string, s *Session) {
	id, _ := c.worldRef(s)
	si := tfe.SocketInfo{World: s.World.Name, State: s.state, WorldID: id, SSL: s.World.SSL, ID: c.sid(s), Ordinal: s.ordinal()}
	if s.ordinal() > 1 {
		si.Label = s.label()
	}
	c.in.SocketEvent(op, si)
}

func (c *Client) squatConnected(s *Session) {
	if s.squatID != "" {
		c.sq.sq.SessionConnected(s.squatID)
	}
}

func (c *Client) squatEnded(s *Session) {
	if s.squatID == "" {
		return
	}
	r := s.endReason
	if r == "" {
		r = "client_quit"
	}
	c.sq.sq.SessionEnded(s.squatID, r, s.endDetail)
}

func (st *squatState) setRemoteEcho(s *Session, on bool) {
	if s.squatID != "" {
		st.sq.SetRemoteEcho(s.squatID, on)
	}
}

func (st *squatState) gmcp(s *Session, name, raw string) {
	if s.squatID != "" {
		st.sq.Gmcp(s.squatID, name, raw)
	}
}

func (st *squatState) msdp(s *Session, name string, v any) {
	if s.squatID != "" {
		st.sq.Msdp(s.squatID, name, v)
	}
}

// squatTap mirrors a line shown on a world's screen to the squatter, when it goes there at all
// (tapKind).
func (c *Client) squatTap(s *Session, cells []layout.Cell) {
	if s.squatID == "" || c.noTap {
		return
	}
	kind, ok := c.tapKind(cells)
	if !ok {
		return
	}
	c.sq.sq.Line(s.squatID, kind, c.wireSpans(cells), false, "")
}

// squatGame forwards a line the game sent, as it arrived: before this wpmu's triggers, hilites,
// substitutions, gags and Lua/JS see it. The displays run their own scripts on the game's stream
// (waypointmu docs/design/05-forwarding.md, "Relay-local output stays local"), so what the relay's
// own scripts do to a line changes this terminal only.
func (c *Client) squatGame(s *Session, cells []layout.Cell) {
	if s.squatID == "" || c.noTap {
		return
	}
	c.sq.sq.Line(s.squatID, proto.KindGame, c.wireSpans(cells), false, "")
}

// tapKind says whether a line shown on a world's screen goes to the squatter's clients, and as what.
//
// Relay-local output stays local: the displays get the game's stream (squatGame, squatPrompt, the
// echoes of what is sent to the game) and the session's state, and run their own scripts. Nothing
// this wpmu prints for itself is forwarded: not its messages, command output, script errors, what
// its triggers, hooks, Lua or JS print or add to a game line, /recall, nor the game line as its
// triggers changed it (the raw line already went out). squatter_local=on is the explicit opt-in to
// forward that text as "system" lines. Notes about this wpmu's own terminal or UI (termNote: the
// mouse, tmux, the clipboard, panel keys, visual mode) never go out, squatter_local or not.
func (c *Client) tapKind(cells []layout.Cell) (string, bool) {
	if c.localOnly {
		return "", false
	}
	if c.tapGame && !c.gameLine {
		return "", false // a game line: forwarded raw before the triggers ran (squatGame)
	}
	if c.sq.sq.Config().Local {
		return proto.KindSystem, true
	}
	return "", false
}

// squatPrompt mirrors a prompt (a partial line flushed by GA/EOR/timeout).
func (c *Client) squatPrompt(s *Session, cells []layout.Cell) {
	if s.squatID != "" && len(cells) > 0 {
		c.sq.sq.Line(s.squatID, proto.KindGame, c.wireSpans(cells), true, "")
	}
}

// squatLocalEcho mirrors a line the local side sent to the game (typed, or sent by a script);
// lines sent by a remote client are echoed by the squatter itself.
func (c *Client) squatLocalEcho(s *Session, text string) {
	if s.squatID == "" || c.remoteSend {
		return
	}
	c.sq.sq.Line(s.squatID, proto.KindEcho, []proto.Span{{S: text}}, false, "tf")
}

// addLine puts a line on a screen. While a remote tf.exec captures output it is diverted into
// the capture instead and addLine returns true (nothing is displayed or recorded).
func (c *Client) addLine(scr *ui.Screen, cells []layout.Cell) bool {
	c.noteScroll()
	if c.capture != nil {
		*c.capture = append(*c.capture, ui.StripCells(cells))
		return true
	}
	// the client's own text (everything but the game's lines) is not replayed to remote clients when
	// they attach, nor a terminal note even with squatter_local=on (squatSeed)
	scr.Local = !c.tapGame || c.gameLine
	scr.Private = c.localOnly
	if !c.localOnly {
		c.bufLine(scr, cells) // a terminal note is about this moment's terminal: not kept for a restore
	}
	c.ui.AddLine(scr, cells)
	scr.Local, scr.Private = false, false
	return false
}

// termNote shows a note about this wpmu's own terminal or UI (the mouse, tmux, the clipboard, panel
// and screen keys, visual mode, the window's size) on the current screen. It stays on this terminal:
// never forwarded to attached displays (whatever squatter_local says) and not stored in the
// persistent scrollback. (A device's tf.exec still gets the output of the command it ran.)
func (c *Client) termNote(text string) { c.termNoteTo(c.screenFor(), text) }

// keepLocal marks what is printed until the returned func runs as termNote is: this terminal only.
func (c *Client) keepLocal() func() {
	was := c.localOnly
	c.localOnly = true
	return func() { c.localOnly = was }
}

// termNoteTo is termNote on a given screen.
func (c *Client) termNoteTo(scr *ui.Screen, text string) {
	c.localOnly = true
	defer func() { c.localOnly = false }()
	c.echoTo(scr, "", text)
}

// privateLine shows text to whoever ran the command, without recording it in history, the log or
// the squatter's scrollback (a pairing code is a secret).
func (c *Client) privateLine(text string) {
	if c.capture != nil {
		*c.capture = append(*c.capture, text)
		return
	}
	c.noTap = true
	defer func() { c.noTap = false }()
	scr := c.screenFor()
	scr.Local = true
	c.ui.AddLine(scr, ui.PlainCells(text, layout.Attr{}))
	scr.Local = false
	c.scheduleRender()
}

func colorOfCell(k layout.Color) *proto.Color {
	var out proto.Color
	switch k.Kind {
	case layout.ANSI, layout.Indexed:
		out = proto.Palette(k.N)
	case layout.RGB:
		out = proto.RGB(k.R, k.G, k.B)
	default:
		return nil
	}
	return &out
}

// wireSpans converts display cells to wire spans for the squatter's clients: colours, attributes
// and each MXP/Pueblo link whole (proto.Span.Lk), so a display's links work, also after a replay.
func (c *Client) wireSpans(cells []layout.Cell) []proto.Span {
	return remote.ProtoSpans(c.lineSpans(cells))
}

// cellsToSpans converts display cells to wire spans (adjacent cells of the same style merge).
func cellsToSpans(cells []layout.Cell) []proto.Span {
	var out []proto.Span
	for _, cl := range cells {
		if cl.R == 0 {
			continue
		}
		sp := proto.Span{S: string(cl.R), Fg: colorOfCell(cl.A.FG), Bg: colorOfCell(cl.A.BG), B: cl.A.Bold, Dim: cl.A.Dim,
			I: cl.A.Italic, U: cl.A.Underline, Rev: cl.A.Reverse}
		if n := len(out); n > 0 && out[n-1].SameStyle(sp) {
			out[n-1].S += sp.S
		} else {
			out = append(out, sp)
		}
	}
	return out
}

// ---------------------------------------------------------------- squatter.Host

type squatHost struct{ c *Client }

func (h *squatHost) Do(f func()) {
	c := h.c
	d := make(chan struct{})
	c.sq.q.push(func() { f(); close(d) })
	c.Post(func(*tfe.Interp) { c.sq.q.drain() })
	select {
	case <-d:
	case <-c.done:
	}
}

func (h *squatHost) Post(f func()) {
	c := h.c
	c.sq.q.push(func() { f(); c.afterTask() })
	c.Post(func(*tfe.Interp) { c.sq.q.drain() })
}

func (c *Client) squatSession(id string) *Session {
	if rec := c.reg().BySquat(id); rec != nil {
		return rec.Obj
	}
	return nil
}

func (h *squatHost) SendLine(id, text string, o squatter.SendOpts) error {
	c := h.c
	s := c.squatSession(id)
	if s == nil || !s.open() {
		return fmt.Errorf("not connected")
	}
	c.remoteSend = true
	defer func() { c.remoteSend = false }()
	if o.Command {
		// like a line typed in that world: the world is the context, the output lands on its screen
		origin := c.peerOrigin(o.Origin)
		c.withWorld(s, func() { c.in.DoAs(origin, func() { c.in.ExecFull(text) }) })
		c.afterTask()
		return nil
	}
	return s.sendLine(text)
}

func (h *squatHost) Connect(t squatter.ConnectTarget) (string, error) {
	c := h.c
	line := "/connect -b "
	var wantName string // the world the connect command names ("" = host and port form)
	switch {
	case t.RefID != "":
		// the holder's own record id wins over a name and over host and port
		w, ok := c.worldByID(t.RefID)
		if !ok || w.Name == "" || strings.EqualFold(w.Name, "default") {
			return "", fmt.Errorf("no such world")
		}
		if !safeWord(w.Name) {
			return "", fmt.Errorf("bad world name")
		}
		// a live connection of this record is attached to; with t.Fresh another session is opened
		// beside it on the same record (/connect -a), never a second record
		if live := c.liveSession(w.Name); live != nil {
			if !t.Fresh {
				return live.squatID, nil
			}
			line = "/connect -b -a "
		}
		line += w.Name
		wantName = w.Name
	case t.Ref != "":
		if !safeWord(t.Ref) {
			return "", fmt.Errorf("bad world name")
		}
		if t.Fresh && c.liveSession(t.Ref) != nil {
			line = "/connect -b -a "
		}
		line += t.Ref
		wantName = t.Ref
	default:
		if !safeWord(t.Host) {
			return "", fmt.Errorf("bad host name")
		}
		if name, reuse, noLogin := c.adhocWorld(t); name != "" {
			if reuse != nil {
				if !t.Fresh {
					return reuse.squatID, nil // a game connection to this world is live: attach to it
				}
				line = "/connect -b -a " // fresh: another session on the same record
				if noLogin {
					line = "/connect -b -a -l "
				}
			} else if noLogin {
				line = "/connect -b -l " // the rendering client logs in itself
			}
			wantName = name
			line += name
			break
		}
		if t.TLS {
			line = "/connect -b -x "
		}
		line += t.Host + " " + strconv.Itoa(t.Port)
	}
	// the session this call creates: squatOpen reports each new session to c.squatNew, and the one
	// that matches what this command opens is ours, whatever else a hook connects meanwhile
	var mine *Session
	c.squatNew = func(s *Session) {
		if mine != nil {
			return
		}
		if wantName != "" && !strings.EqualFold(s.World.Name, wantName) {
			return
		}
		if wantName == "" && (!strings.EqualFold(s.World.Host, t.Host) || s.World.Port != strconv.Itoa(t.Port)) {
			return
		}
		mine = s
	}
	var out []string
	c.capture, c.captureWarn = &out, false
	c.in.ExecFull(line)
	c.capture, c.squatNew = nil, nil
	c.afterTask()
	if mine == nil || mine.squatID == "" {
		if len(out) == 0 {
			out = []string{"the connection could not be started"}
		}
		return "", fmt.Errorf("%s", strings.TrimPrefix(out[len(out)-1], "% "))
	}
	return mine.squatID, nil
}

// adhocWorld decides which world record a peer's ad hoc connection (host, port, tls and a name, no
// Ref) uses. It returns the world name to connect ("" = none usable: fall back to the engine's
// "(unnamedN)"), a live session to attach to instead of connecting (or nil), and whether the
// connect must not log in.
//
// Matching rule (find or reuse, never number):
//
//	a. A defined, non-temp world with the same host, port and tls (host folded, port compared as
//	   text) is reused when the peer's name equals its name (case folded) or it is the only such
//	   world at that address. It is connected by name with NoLogin, because the rendering client
//	   logs in itself.
//	b. Else a temp world with the same address and the peer's name (or the stable label below) is
//	   reused: attach to its session when one is live (not ended), else connect it by name again.
//	c. Else a temp world is created with the peer's name. When that name belongs to a world at a
//	   different address the record is called "<name>-<host>-<port>": unique, and the same every
//	   time, so a later connect finds it by rule b. name-2, name-3 are never made.
//
// A fresh second connection to a world that already has a live session (t.Fresh, from a peer that
// agreed "ids") opens another session on the same record (Connect); without it a repeated connect
// attaches.
func (c *Client) adhocWorld(t squatter.ConnectTarget) (name string, reuse *Session, noLogin bool) {
	var b strings.Builder
	for _, r := range strings.TrimSpace(t.Name) {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.:[]", r) {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	base := b.String()
	if len(base) > 48 {
		base = base[:48]
	}
	if base == "" || strings.Trim(base, "_") == "" || strings.EqualFold(base, "default") || base[0] == '/' {
		return "", nil, false
	}
	port := strconv.Itoa(t.Port)
	label := fmt.Sprintf("%s-%s-%d", base, t.Host, t.Port)
	same := func(w tfe.WorldInfo) bool {
		return strings.EqualFold(w.Host, t.Host) && w.Port == port && w.SSL == t.TLS
	}
	live := c.liveSession
	// a. a saved world at this address
	var saved []tfe.WorldInfo
	for _, w := range c.in.Worlds() {
		if !w.Temp && same(w) && !strings.EqualFold(w.Name, "default") {
			saved = append(saved, w)
		}
	}
	pick := -1
	for i, w := range saved {
		if strings.EqualFold(w.Name, base) {
			pick = i
		}
	}
	if pick < 0 && len(saved) == 1 {
		pick = 0
	}
	if pick >= 0 {
		return saved[pick].Name, live(saved[pick].Name), true
	}
	// b. a temp world at this address
	for _, n := range []string{base, label} {
		if w, ok := c.in.World(n); ok && w.Temp && same(w) {
			c.describeAdhoc(w.Name, t)
			return w.Name, live(w.Name), false
		}
	}
	// c. create it
	n := base
	if w, taken := c.in.World(n); taken && !same(w) {
		n = label
		if w, taken := c.in.World(n); taken && !same(w) {
			return "", nil, false
		}
	}
	w, err := c.in.AllocTempWorld(t.Host, port, n, t.TLS) // the engine owns the name and the id
	if err != nil {
		return "", nil, false
	}
	c.describeAdhoc(w.Name, t)
	return w.Name, nil, false
}

// describeAdhoc gives a peer's world the types the peer has for it. They come from another machine, so
// only what a type can be is taken.
func (c *Client) describeAdhoc(name string, t squatter.ConnectTarget) {
	tfType, game := t.Type, strings.ToLower(strings.TrimSpace(t.GameType))
	if len(tfType) > 64 || !safeWord(tfType) {
		tfType = ""
	}
	if game == "auto" || !wsess.ValidGameType(game) {
		game = ""
	}
	c.in.DescribeTempWorld(name, tfType, game)
}

// liveSession is the squatter-visible session of the world called n that has not ended, or nil.
func (c *Client) liveSession(n string) *Session {
	for _, s := range c.order() {
		if strings.EqualFold(s.World.Name, n) && !s.dead() && s.squatID != "" {
			return s
		}
	}
	return nil
}

// worldByID finds a world record by its stable id.
func (c *Client) worldByID(id string) (tfe.WorldInfo, bool) {
	if id == "" {
		return tfe.WorldInfo{}, false
	}
	for _, w := range c.in.Worlds() {
		if w.ID == id {
			return w, true
		}
	}
	return tfe.WorldInfo{}, false
}

// safeWord allows only what can be a world name or host name inside a command line.
func safeWord(s string) bool {
	if s == "" || len(s) > 255 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.:[]", r)) {
			return false
		}
	}
	return true
}

func (h *squatHost) Disconnect(id string) error {
	c := h.c
	s := c.squatSession(id)
	if s == nil || s.dead() {
		return fmt.Errorf("not connected")
	}
	err := c.eh.DisconnectSocket(c.sid(s)) // this session, not the world's first
	c.afterTask()
	return err
}

func (h *squatHost) SendGMCP(id, pkg, data string) error {
	s := h.c.squatSession(id)
	if s == nil || s.conn == nil || !s.open() {
		return fmt.Errorf("not connected")
	}
	var v any
	if data != "" {
		v = data
	}
	if err := s.sendProto("gmcp", pkg, v); err != nil {
		return fmt.Errorf("the game did not negotiate GMCP")
	}
	return nil
}

func (h *squatHost) SendMSDP(id, name string, value any) error {
	s := h.c.squatSession(id)
	if s == nil || s.conn == nil || !s.open() {
		return fmt.Errorf("not connected")
	}
	if err := s.sendProto("msdp", name, value); err != nil {
		return fmt.Errorf("the game did not negotiate MSDP")
	}
	return nil
}

func (h *squatHost) Exec(line, device string) (bool, []string) {
	c := h.c
	out := []string{}
	c.capture, c.captureWarn = &out, false
	origin := c.peerOrigin(device)
	c.in.DoAs(origin, func() { c.in.ExecFull(line) })
	c.capture = nil
	ok := !c.captureWarn
	c.afterTask()
	return ok, out
}

// peerOrigin is the engine origin of a paired device's code, with its restriction level set from
// squatter_restrict (none | shell | file | world; default file: no shell and no file access).
// Everything the peer runs, and every macro, trigger, hook or timer it defines, carries this origin
// and stays restricted when it fires later; the owner at the terminal is never restricted.
//
// The variable is one any script can set, a restricted peer's too, so on its word the level only
// rises. It is lowered by the owner: the value the startup files leave, or a /set of it that the
// owner types (ownLine).
func (c *Client) peerOrigin(device string) string {
	origin := "peer:" + device
	r := &c.peers
	if !r.known {
		r.level, r.known = restrictLevel(""), true // no startup value to go by (a restart): the default
	}
	r.level = max(r.level, restrictLevel(c.in.Var("squatter_restrict")))
	if r.origins == nil {
		r.origins = map[string]bool{}
	}
	r.origins[origin] = true
	c.applyPeerLevel(origin)
	return origin
}

// peerRestriction is the level of paired devices' code (peerOrigin).
type peerRestriction struct {
	level   int
	known   bool
	typed   bool // the owner set it at the keyboard: origins kept from before follow
	origins map[string]bool
}

func (c *Client) applyPeerLevel(origin string) {
	have := c.in.OriginRestriction(origin)
	switch {
	case have <= c.peers.level:
		c.in.SetOriginRestriction(origin, c.peers.level)
	case c.peers.typed:
		c.in.LiftOriginRestriction(origin, c.peers.level)
	}
}

// startPeerLevel takes the level the startup files left.
func (c *Client) startPeerLevel() {
	c.peers.level, c.peers.known = restrictLevel(c.in.Var("squatter_restrict")), true
}

// ownLine is told each line the player entered with their own keys (kbline.go). A "/set
// squatter_restrict=..." typed so is the owner's word on what paired devices may do.
func (c *Client) ownLine(line string) {
	cmd, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
	rest = strings.TrimSpace(rest)
	value := ""
	switch cmd {
	case "/unset":
		if rest != "squatter_restrict" {
			return
		}
	case "/set":
		name, v, ok := strings.Cut(rest, "=")
		if !ok {
			name, v, ok = strings.Cut(rest, " ")
		}
		if !ok || strings.TrimSpace(name) != "squatter_restrict" {
			return
		}
		value = v
	default:
		return
	}
	c.peers.level, c.peers.known, c.peers.typed = restrictLevel(value), true, true
	for origin := range c.peers.origins {
		c.applyPeerLevel(origin)
	}
}

// restrictLevel maps the squatter_restrict setting to the engine /restrict levels; an unknown or empty
// value is the safe default (file).
func restrictLevel(v string) int {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "none", "off", "0":
		return tfe.RestrictNone
	case "shell", "1":
		return tfe.RestrictShell
	case "world", "3":
		return tfe.RestrictWorld
	}
	return tfe.RestrictFile
}

func (h *squatHost) Worlds() []proto.TFWorld {
	var out []proto.TFWorld
	for _, w := range h.c.worldList(registry.WorldsForPeers) {
		out = append(out, tfWorld(w))
	}
	return out
}

// tfWorld is the wire form of a world: never the password (PassSet only) nor the macro file.
func tfWorld(w tfe.WorldInfo) proto.TFWorld {
	return proto.TFWorld{Name: w.Name, Host: w.Host, Port: w.Port, Type: w.Type, Char: w.Character,
		PassSet: w.Password != "", TLS: w.SSL, Echo: w.Echo, Charset: w.Charset, Temp: w.Temp, Rev: w.Rev}
}

func (h *squatHost) ApplyNAWS(id string, cols int) {
	if s := h.c.squatSession(id); s != nil && s.conn != nil && s.open() {
		s.resize(cols, h.c.ui.H)
	}
}

func (h *squatHost) Hook(event string, args ...string) { h.c.in.FireHookArgs(event, args...) }

func (h *squatHost) SetVars(vars map[string]string) {
	for k, v := range vars {
		h.c.in.SetVar(k, v)
	}
}

// Notice shows a line to the local user only: what the squatter says (state, paths, device names,
// audit lines) is never added to a session's scrollback, which every paired device can replay.
func (h *squatHost) Notice(text string) { h.c.privateLine(text) }

// ---------------------------------------------------------------- commands

// squatUsage is the one-line usage shown for a mistake; the full text is /help squatter.
const squatUsage = `usage: /relay [status | on | off | list | who | kick <name> | unpair <name> | fingerprint | port <n> | bind <addr> | name <name> | pair [role] | passphrase [off] | address [host[:port]|off] | cert [<chain> <key>|off]]`

// out prints the squatter's own output privately (see privateLine): it names the fingerprint, the
// state directory and the paired devices, so it must not enter any scrollback.
func (c *Client) out(lines ...string) {
	for _, l := range lines {
		c.privateLine(l)
	}
}

func (c *Client) cmdSquatter(in *tfe.Interp, args string) tfe.Value {
	f := strings.Fields(args)
	sub := ""
	rest := "" // the rest of the line after the subcommand (device names contain spaces)
	if len(f) > 0 {
		sub = strings.ToLower(f[0])
		f = f[1:]
		rest = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(args), strings.Fields(args)[0]))
	}
	sq := c.sq.sq
	set := func(name, val string) tfe.Value {
		in.SetVar(name, val)
		c.sq.sq.Retry() // "/relay on" after an error tries again
		c.sq.sig = ""   // re-read the variables even if none changed
		c.squatCheck()
		c.out(sq.StatusLines()...)
		return tfe.Int(1)
	}
	switch sub {
	case "", "status":
		c.out(sq.StatusLines()...)
		if st, _ := sq.State(); st == squatter.StateOff {
			c.out("  (/relay on starts it; put /set squatter=on in your rc file to start it every time)")
		}
		return tfe.Int(1)
	case "on", "off":
		return set(squatter.VarEnabled, sub)
	case "port":
		if len(f) != 1 {
			c.out("% usage: /relay port <number>")
			return tfe.Int(0)
		}
		if n, err := strconv.Atoi(f[0]); err != nil || n < 0 || n > 65535 {
			c.out("% /relay: " + f[0] + " is not a port number")
			return tfe.Int(0)
		}
		return set(squatter.VarPort, f[0])
	case "bind", "name":
		if len(f) != 1 {
			c.out("% usage: /relay " + sub + " <value>")
			return tfe.Int(0)
		}
		return set("squatter_"+sub, f[0])
	case "fingerprint":
		fp := sq.Fingerprint()
		if fp == "" {
			c.out("% /relay: no TLS fingerprint (the squatter is off, or runs without TLS)")
			return tfe.Int(0)
		}
		c.out("TLS fingerprint: " + fp)
		return tfe.Int(1)
	case "kick":
		if rest == "" {
			c.out("% usage: /relay kick <device name or id prefix>")
			return tfe.Int(0)
		}
		n, err := sq.Kick(rest)
		if err != nil {
			c.out("% /relay: " + err.Error())
			return tfe.Int(0)
		}
		c.out(fmt.Sprintf("%% squatter: %d client(s) disconnected", n))
		return tfe.Int(int64(n))
	case "unpair":
		if rest == "" {
			c.out("% usage: /relay unpair <device name or id prefix>")
			return tfe.Int(0)
		}
		names, err := sq.Unpair(rest)
		if err != nil {
			c.out("% /relay: " + err.Error())
			return tfe.Int(0)
		}
		if len(names) == 0 {
			c.out("% /relay: no paired device " + rest)
			return tfe.Int(0)
		}
		c.out("% squatter: unpaired " + strings.Join(names, ", "))
		return tfe.Int(int64(len(names)))
	case "list":
		c.squatList()
		return tfe.Int(1)
	case "doctor":
		c.out(c.relayDoctor()...)
		return tfe.Int(1)
	case "who":
		c.squatWho()
		return tfe.Int(1)
	case "pair":
		return c.cmdPair(in, strings.Join(f, " "))
	case "passphrase":
		if !c.typedBy(args, "relay") {
			return tfe.Int(0)
		}
		return c.relayPassphrase(rest)
	case "address", "cert":
		if len(f) > 0 && !c.typedBy(args, "relay") {
			return tfe.Int(0)
		}
		// every variable first, then one apply: a certificate without its key stops the listener
		apply := func(nameValue ...string) {
			for i := 0; i+1 < len(nameValue); i += 2 {
				in.SetVar(nameValue[i], nameValue[i+1])
			}
			c.sq.sq.Retry()
			c.sq.sig = ""
			c.squatCheck()
		}
		if sub == "cert" {
			return c.relayCert(f, apply)
		}
		return c.relayAddress(f, apply)
	case "help", "?":
		c.showHelp("squatter") // the full text is /help squatter
		return tfe.Int(1)
	}
	c.out("% /relay: unknown subcommand " + sub)
	c.out(squatUsage, "% /help squatter explains them.")
	return tfe.Int(0)
}

func (c *Client) squatList() {
	sq := c.sq.sq
	c.out(sq.StatusLines()...)
	peers := sq.Peers()
	c.out(fmt.Sprintf("Connected clients (%d):", len(peers)))
	for _, p := range peers {
		c.out(fmt.Sprintf("  %-20s %-9s %s  since %s", p.Name, p.Role, p.DeviceID[:min(8, len(p.DeviceID))], p.Since.Format("15:04:05")))
	}
	if devs, err := sq.Devices(); err == nil {
		c.out(fmt.Sprintf("Paired devices (%d):", len(devs)))
		for _, d := range devs {
			on := ""
			if d.Online {
				on = " (connected)"
			}
			seen := "never"
			if d.LastSeen.UnixMilli() > 0 {
				seen = d.LastSeen.Format("2006-01-02 15:04")
			}
			if d.Via == "account" {
				on += "  (paired with the passphrase)"
			}
			c.out(fmt.Sprintf("  %-20s %-9s %s  last seen %s%s", d.Name, d.Role, d.DeviceID[:min(8, len(d.DeviceID))], seen, on))
		}
	}
	c.out(fmt.Sprintf("Sessions held: %d", sq.NumSessions()))
}

// squatWho shows who is attached (peers and this terminal), what each views and who is typing.
func (c *Client) squatWho() {
	pres := c.sq.sq.Presence()
	c.out(fmt.Sprintf("Attached (%d):", len(pres)))
	name := func(id string) string {
		if id == "" {
			return "-"
		}
		if s := c.squatSession(id); s != nil {
			return s.World.Name
		}
		return id
	}
	for _, p := range pres {
		typing := ""
		if p.Typing != "" {
			typing = "  typing in " + name(p.Typing)
		}
		ext := ""
		if p.Ext && !p.Local {
			ext = " [wpmu]"
		}
		c.out(fmt.Sprintf("  %-20s %-9s views %-16s%s%s", p.Name, p.Role, name(p.View), ext, typing))
	}
	if cols := c.sq.sq.Config().NAWS; cols != "" {
		c.out("  width reported to games: policy " + cols)
	}
	c.controlWho() // who controls each session (control.go)
}

// cmdPair creates a one-time pairing code and prints it. The code is a
// secret: it is shown only to whoever ran the command (not recorded in history, logs or scrollback).
func (c *Client) cmdPair(_ *tfe.Interp, args string) tfe.Value {
	// a code lets another device in: the player's alone (or their startup files' and -c, which is
	// how a headless relay is paired)
	if !c.ownStartup && !tf.PlayerTyped(c, args, "pair") && !tf.PlayerTyped(c, strings.TrimSpace("pair "+args), "relay") {
		c.echoLine(mpkg.NotTyped)
		return tfe.Int(0)
	}
	role, ttl, err := squatter.ParsePairArgs(strings.Fields(args))
	if err != nil {
		c.out("% /relay pair: " + err.Error())
		return tfe.Int(0)
	}
	info, err := c.sq.sq.Pair(role, ttl)
	if err != nil {
		c.out("% /relay pair: " + err.Error())
		return tfe.Int(0)
	}
	for _, l := range info.Lines() {
		c.privateLine(l)
	}
	return tfe.Int(1)
}

var sockStateNames = map[tfe.SockState]string{tfe.SockNew: "new", tfe.SockResolving: "resolving",
	tfe.SockResolved: "resolved", tfe.SockConnecting: "connecting", tfe.SockConnected: "connected",
	tfe.SockOpen: "open", tfe.SockZombie: "ended (unseen text)", tfe.SockDead: "ended"}

// relayDoctor is /relay doctor: what this engine holds, read only, so an operator can tell whether
// a shell and the relay are the same engine (they are when the pid and the sessions agree).
func (c *Client) relayDoctor() []string {
	out := []string{fmt.Sprintf("%% relay doctor: engine pid %d, data dir %s", os.Getpid(), dataDir(c.cfg.HomeDir))}
	held := 0
	if c.sq != nil && c.sq.active() {
		held = c.sq.sq.NumSessions()
		out = append(out, fmt.Sprintf("%% squatter: on, listening at %s", c.sq.sq.Addr()))
	} else {
		out = append(out, "% squatter: off")
	}
	out = append(out, fmt.Sprintf("%% squatter sessions held: %d", held), fmt.Sprintf("%% client sessions: %d", len(c.order())))
	if c.sq != nil && c.sq.active() {
		if id := c.sq.sq.HolderID(); id != "" {
			out = append(out, "% holder id: "+id)
		}
	}
	c.syncPipes()
	for _, rec := range c.reg().Sessions(registry.Viewer{Audience: registry.Doctor}) {
		if rec.Kind == registry.KindPipe {
			out = append(out, fmt.Sprintf("%%   pipe %s  address=%s  owner=%s  holder=%s  state=%s  since=%s", rec.ID, rec.Address, orStr(rec.Owner, "-"), rec.Holder,
				c.reg().StateOf(rec), rec.Since.Format("15:04:05")))
			continue
		}
		s := rec.Obj
		kind := rec.Kind.String()
		id := s.squatID
		if id == "" {
			id = "-"
		}
		wid := s.worldID
		if wid == "" {
			wid = "-"
		}
		more := ""
		if s.ordinal() > 1 {
			more = fmt.Sprintf("  ordinal=%d  session id=%s", s.ordinal(), rec.ID) // a further session of one world
		}
		out = append(out, fmt.Sprintf("%%   %s  world=%s  world id=%s  address=%s:%s%s  state=%s  kind=%s  squat id=%s%s", s.label(), s.World.Name,
			wid, s.World.Host, s.World.Port, map[bool]string{true: " (tls)"}[s.World.SSL], sockStateNames[s.state], kind, id, more))
	}
	if n := len(c.registryVerify()); n > 0 {
		out = append(out, fmt.Sprintf("%% registry: %d problem(s); /registry verify lists them", n))
	} else {
		out = append(out, "% registry ok")
	}
	for _, p := range c.in.VerifyWorlds() {
		if strings.HasPrefix(p, "socket for world ") {
			continue // reported below with what kind of session it is
		}
		out = append(out, "% world check: "+p)
	}
	for _, s := range c.order() {
		if _, ok := c.in.World(s.World.Name); ok {
			continue
		}
		if s.key != "" {
			out = append(out, fmt.Sprintf("%% session %s is attached to a world of another holder (no local record, expected)", s.World.Name))
		} else {
			out = append(out, fmt.Sprintf("%% session %s has no world record in the database", s.World.Name))
		}
	}
	others := detach.List(detach.RunDir(wpmuHome(c.cfg.HomeDir)), os.Getpid(), 300*time.Millisecond)
	out = append(out, fmt.Sprintf("%% other wpmu instances in the run dir: %d", len(others)))
	for _, in := range others {
		name, worlds := in.Alias, strings.Join(in.Worlds, " ")
		if name == "" {
			name = "-"
		}
		if worlds == "" {
			worlds = "-"
		}
		out = append(out, fmt.Sprintf("%%   pid %d  name=%s  state=%s  worlds=%s", in.PID, name, in.State, worlds))
	}
	return out
}

// relayLostHook tells the owner, in the terminal, that a game connection was lost (the relay stopped
// without handing it over) and that the text it kept is still there. Posted, never run in place: the
// relay calls it from its own goroutines, and from Start on the engine's.
func (c *Client) relayLostHook(n relay.LostNotice) {
	line := relay.LostLine(n)
	c.run.Post(func(*tfe.Interp) { c.privateLine(line) })
}
