// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/line"
	gnet "github.com/waypointmu/waypointmu/net"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/wpmu/internal/client/data"
	"github.com/waypointmu/wpmu/internal/handoff"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/registry"
	"github.com/waypointmu/wpmu/internal/ui"
)

// The core's sections of the state file (docs/RESTART.md has the table).
const (
	secTerminal = "terminal" // v1, required
	secEngine   = "engine"   // v1, required: the interpreter's state (gtfparser SaveState)
	secUI       = "ui"       // v1, required: screens, pager, input window bookkeeping
	secSessions = "sessions" // v1, required: world connections
	secPanels   = "panels"   // v1, optional: layouts, canvases
	secClient   = "client"   // v1, optional: small client state (alert, start time)
)

// coreKnown is what this build reads of the core sections.
func coreKnown() handoff.Known {
	k := handoff.Known{secTerminal: 1, secEngine: 1, secUI: 1, secSessions: 1, secPanels: 1, secClient: 1}
	names, cs := registeredCarriers()
	for i, n := range names {
		k[n] = cs[i].Version()
	}
	return k
}

type terminalSection struct {
	Termios []byte `json:"termios,omitempty"` // the settings to restore at exit (ui.TTY.State)
	W       int    `json:"w,omitempty"`
	H       int    `json:"h,omitempty"`
	Full    bool   `json:"full,omitempty"` // /restart --full: no other section follows but a background client's sockets
}

type engineSection struct {
	State []byte `json:"state"` // gtfparser Interp.SaveState output
}

type uiSection struct {
	Base    ui.ScreenState   `json:"base"`
	Screens []ui.ScreenState `json:"screens,omitempty"` // each world's screen (Name = world), also of worlds without a socket
	UI      ui.UIState       `json:"ui"`
	// the MXP, Pueblo and Mudlet links the screens' cells name (LineState.K), and the next id: without
	// them a restored link would be dead, or name a different link made after the restart
	Links    []linkRec `json:"links,omitempty"`
	LinkNext uint32    `json:"linkNext,omitempty"`
}

type linkRec struct {
	ID          uint32    `json:"id"`
	World       string    `json:"world,omitempty"`
	Link        line.Link `json:"link"`
	MudletWorld string    `json:"mudletWorld,omitempty"`
	MudletHref  string    `json:"mudletHref,omitempty"`
}

type connRec struct {
	Kind  string            `json:"kind"` // "tcp" or "tls"
	Slot  int               `json:"slot"` // the inherited descriptor
	State gnet.HandoffState `json:"state"`
	TLS   []byte            `json:"tls,omitempty"` // key material of a live TLS session: why the file is 0600
}

type sessionRec struct {
	World          string             `json:"world"`
	Ord            int                `json:"ord,omitempty"` // 2.. for a further session of the world (absent: the first)
	SID            string             `json:"sid,omitempty"` // the registry id it had (informational: ids are minted again)
	State          int                `json:"state"`
	Opts           tfe.ConnectOptions `json:"opts"`
	Addr           string             `json:"addr,omitempty"`
	NumQuiet       int                `json:"numquiet,omitempty"`
	ConnectedAt    int64              `json:"connectedAt,omitempty"`
	LastRecv       int64              `json:"lastRecv,omitempty"`
	LastSend       int64              `json:"lastSend,omitempty"`
	Pend           string             `json:"pend,omitempty"` // the line being received (a prompt not yet shown)
	Prompt         string             `json:"prompt,omitempty"`
	Ansi           ui.AnsiParser      `json:"ansi"`
	ActiveNotified bool               `json:"activeNotified,omitempty"`
	Store          data.State         `json:"store"`
	Conn           *connRec           `json:"conn,omitempty"`
	Reconnect      bool               `json:"reconnect,omitempty"` // could not be carried: the new process connects again
	EndReason      string             `json:"endReason,omitempty"`
	Pueblo         bool               `json:"pueblo,omitempty"`  // the Pueblo banner was answered (mxp.go decCarry)
	DecSeen        int                `json:"decSeen,omitempty"` // game lines the markup decoder has seen
}

type sessionsSection struct {
	Sessions []sessionRec `json:"sessions"` // in socket-list order
	Fg       string       `json:"fg,omitempty"`
	HasFg    bool         `json:"hasFg,omitempty"`
}

type layoutRec struct {
	Name   string `json:"name"`
	Script string `json:"script"` // the commands that recreate it (/layout save's form)
}

type canvasRec struct {
	Name string `json:"name"`
	W    int    `json:"w"` // cells
	H    int    `json:"h"`
}

type panelsSection struct {
	Layouts  []layoutRec       `json:"layouts,omitempty"`
	Cur      string            `json:"cur,omitempty"`
	World    map[string]string `json:"world,omitempty"`
	Files    map[string]string `json:"files,omitempty"`
	Canvases []canvasRec       `json:"canvases,omitempty"`
}

type alertRec struct {
	Attrs  []layout.Attr `json:"attrs"`
	Line   ui.LineState  `json:"line"`
	Pos    int           `json:"pos"`
	Len    int           `json:"len"`
	Remain int64         `json:"remainMs"`
}

type clientSection struct {
	Started int64     `json:"started"`
	Alert   *alertRec `json:"alert,omitempty"`
	// what the player switched or loaded since the start (restart_carry.go)
	Remote     *remoteRec   `json:"remote,omitempty"`
	ScriptsOff bool         `json:"scriptsOff,omitempty"`
	OffWorlds  []string     `json:"offWorlds,omitempty"`
	Scripts    []userScript `json:"scripts,omitempty"`
	Choices    []choiceRec  `json:"choices,omitempty"` // empty: the start-up had not ended
}

func unixNano(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixNano()
}

func fromNano(n int64) time.Time {
	if n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n)
}

// ordIf is the ordinal to write for a session: only the further sessions of a world carry one.
func ordIf(s *Session) int {
	if s.ordinal() > 1 {
		return s.ordinal()
	}
	return 0
}

// saveCore writes the core sections. Sockets of carried sessions are exported
// and added to w; sessions in plan.Ends are recorded for reconnection.
func (c *Client) saveCore(f *handoff.File, w *RestartWriter, plan RestartPlan) error {
	c.bufSave() // the new process reads the buffer: everything shown so far is on disk first
	// terminal
	ts := terminalSection{W: c.ui.W, H: c.ui.H}
	if t, ok := c.cfg.Term.(interface{ State() []byte }); ok {
		ts.Termios = t.State()
	}
	ts.Full = c.fullRestart
	if err := f.Set(secTerminal, 1, true, ts); err != nil {
		return err
	}
	if c.fullRestart {
		return nil // /restart --full: the terminal is all the new process is told
	}
	// engine
	var eb bytes.Buffer
	if err := c.in.SaveState(&eb); err != nil {
		return fmt.Errorf("saving the interpreter state: %v", err)
	}
	if err := f.Set(secEngine, 1, true, engineSection{State: eb.Bytes()}); err != nil {
		return err
	}
	clear(eb.Bytes())
	// screens and UI
	us := uiSection{Base: c.base.State(), UI: c.ui.State()}
	names := c.reg().ScreenNames()
	sort.Strings(names)
	for _, n := range names {
		st := c.wscreen(n).State()
		st.Name = n
		us.Screens = append(us.Screens, st)
	}
	us.LinkNext = c.mx.next
	for id, k := range c.mx.links {
		lr := linkRec{ID: id, Link: k.l, MudletWorld: k.mudletWorld, MudletHref: k.mudletHref}
		if k.s != nil {
			lr.World = k.s.sockKey()
		}
		us.Links = append(us.Links, lr)
	}
	sort.Slice(us.Links, func(i, j int) bool { return us.Links[i].ID < us.Links[j].ID })
	if err := f.Set(secUI, 1, true, us); err != nil {
		return err
	}
	// sessions
	w.sec = secSessions
	ss := sessionsSection{}
	if c.fg() != nil {
		ss.Fg, ss.HasFg = c.fg().sockKey(), true
	}
	for _, s := range c.order() {
		rec := sessionRec{
			World: s.World.Name, Ord: ordIf(s), SID: c.sid(s), State: int(s.state), Opts: s.opts, Addr: s.addr, NumQuiet: s.numquiet,
			ConnectedAt: unixNano(s.connectedAt), LastRecv: unixNano(s.lastRecv), LastSend: unixNano(s.lastSend),
			Pend: s.pend, Prompt: s.prompt, Ansi: s.ansi, ActiveNotified: s.activeNotified, Store: s.store.State(),
		}
		rec.Pueblo, rec.DecSeen = s.mxpCarry()
		if !s.dead() && !s.carried(plan) {
			rec.Reconnect = true
			for _, it := range plan.Ends {
				if it.Section == secSessions && it.Name == s.sockKey() {
					rec.EndReason = it.Reason
				}
			}
			rec.State = int(tfe.SockResolving)
			rec.Pend = ""
		} else if s.conn != nil && s.open() {
			st, tlsBlob, file, err := s.conn.Export()
			if err != nil {
				return fmt.Errorf("%s: %v", s.sockKey(), err)
			}
			kind := "tcp"
			if tlsBlob != nil {
				kind = "tls"
			}
			rec.Conn = &connRec{Kind: kind, State: st, TLS: tlsBlob}
			rec.Conn.Slot = w.AddFile(s.sockKey(), file)
		}
		ss.Sessions = append(ss.Sessions, rec)
	}
	err := f.Set(secSessions, 1, true, ss)
	for i := range ss.Sessions {
		if cr := ss.Sessions[i].Conn; cr != nil {
			clear(cr.TLS) // the file holds the key material now; the old process needs it no more
		}
	}
	if err != nil {
		return err
	}
	// panels
	ps := panelsSection{Cur: c.panels.cur, World: c.panels.world, Files: c.panels.files}
	lnames := make([]string, 0, len(c.panels.layouts))
	for n := range c.panels.layouts {
		lnames = append(lnames, n)
	}
	sort.Strings(lnames)
	for _, n := range lnames {
		ps.Layouts = append(ps.Layouts, layoutRec{Name: n, Script: layoutScript(c.panels.layouts[n])})
	}
	cnames := make([]string, 0, len(c.panels.canvases))
	for n := range c.panels.canvases {
		cnames = append(cnames, n)
	}
	sort.Strings(cnames)
	for _, n := range cnames {
		cw, ch := c.panels.canvases[n].Cells()
		ps.Canvases = append(ps.Canvases, canvasRec{Name: n, W: cw, H: ch})
	}
	if err := f.Set(secPanels, 1, false, ps); err != nil {
		return err
	}
	// client
	cs := clientSection{Started: unixNano(c.started)}
	if a := c.alert; a != nil {
		attrs := []layout.Attr{{}}
		ar := &alertRec{Pos: a.pos, Len: a.len, Remain: int64(c.alertRemaining() / time.Millisecond)}
		ar.Line = ui.EncodeCells(a.cells, &attrs, map[layout.Attr]int{{}: 0})
		ar.Attrs = attrs
		cs.Alert = ar
	}
	c.saveChoices(&cs)
	return f.Set(secClient, 1, false, cs)
}

// ---- the new process ----

// RestoreSpec says where the handoff is: the state file and the descriptors
// the old process left open (RestoreSpecFromEnv reads them from the environment).
type RestoreSpec struct {
	Path    string
	FDs     []int  // inherited descriptor numbers, in slot order
	Probe   bool   // a rehearsal: validate and adopt paused, change nothing
	ReadyFD int    // probe only: where to report (-1 = nowhere)
	Termios []byte // the shell's terminal settings, also when the file is unusable
}

// withTermios adds the terminal settings to the environment of the exec'd process.
func withTermios(env []string, termios []byte) []string {
	if len(termios) == 0 {
		return env
	}
	return append(env, envTerm+"="+base64.StdEncoding.EncodeToString(termios))
}

// TakeRestoreSpec is RestoreSpecFromEnv for this process, and removes the handoff from the
// environment: a wpmu started from here (/sh) is a normal start, not another restart's heir.
func TakeRestoreSpec() (*RestoreSpec, error) {
	spec, err := RestoreSpecFromEnv(os.Environ())
	for _, k := range []string{envState, envFDs, envReady, envTerm} {
		os.Unsetenv(k)
		os.Unsetenv(legacyEnv(k))
	}
	return spec, err
}

// RestoreSpecFromEnv returns the handoff described by env, or nil when this
// is a normal start.
func RestoreSpecFromEnv(env []string) (*RestoreSpec, error) {
	get := func(k string) (string, bool) {
		// a gtf from before the rename hands over with GTF_RESTART_* names
		for _, name := range []string{k, legacyEnv(k)} {
			for _, e := range env {
				if strings.HasPrefix(e, name+"=") {
					return e[len(name)+1:], true
				}
			}
		}
		return "", false
	}
	path, ok := get(envState)
	if !ok || path == "" {
		return nil, nil
	}
	spec := &RestoreSpec{Path: path, ReadyFD: -1}
	if v, ok := get(envTerm); ok {
		spec.Termios, _ = base64.StdEncoding.DecodeString(v) // unusable: the file's copy still serves
	}
	if v, ok := get(envFDs); ok && v != "" {
		for p := range strings.SplitSeq(v, ",") {
			n, err := strconv.Atoi(p)
			if err != nil || n < 3 {
				return nil, fmt.Errorf("bad %s", envFDs)
			}
			spec.FDs = append(spec.FDs, n)
		}
	}
	if v, ok := get(envReady); ok {
		n, err := strconv.Atoi(v)
		if err != nil || n < 3 {
			return nil, fmt.Errorf("bad %s", envReady)
		}
		spec.Probe, spec.ReadyFD = true, n
	}
	return spec, nil
}

// Restoration is a decoded handoff, ready for New (Config.Restore).
type Restoration struct {
	Probe  bool
	bundle *handoff.Bundle
	files  []*os.File
	term   terminalSection
}

// Full says that this was /restart --full: there is no state to restore, only a terminal (and a
// background client's sockets) to take over.
func (r *Restoration) Full() bool { return r.term.Full }

// Termios returns the terminal settings to restore at exit (for ui.OpenTTYFrom); nil when none.
func (r *Restoration) Termios() []byte { return r.term.Termios }

// CloseFiles closes the inherited descriptors (when the restoration is abandoned).
func (r *Restoration) CloseFiles() {
	for _, f := range r.files {
		if f != nil {
			f.Close()
		}
	}
}

// LoadRestoration reads and checks the state file. The file is deleted as soon
// as it has been read (not for a probe). Nothing else is touched.
func LoadRestoration(spec RestoreSpec) (*Restoration, error) {
	b, err := handoff.Read(spec.Path, coreKnown(), !spec.Probe)
	if err != nil {
		return nil, err
	}
	r := &Restoration{Probe: spec.Probe, bundle: b}
	if len(b.File.FDs) != len(spec.FDs) {
		return nil, fmt.Errorf("the state file lists %d descriptors but %d were inherited", len(b.File.FDs), len(spec.FDs))
	}
	for i, n := range spec.FDs {
		closeOnExec(n)
		r.files = append(r.files, os.NewFile(uintptr(n), "restart-"+b.File.FDs[i].Section+"-"+b.File.FDs[i].Item))
	}
	if err := r.section(secTerminal, &r.term); err != nil {
		return nil, err
	}
	return r, nil
}

// section decodes a section this build knows into v.
func (r *Restoration) section(name string, v any) error {
	s, ok := r.bundle.Section(name)
	if !ok {
		return fmt.Errorf("the state file has no %q section", name)
	}
	if err := json.Unmarshal(s.Data, v); err != nil {
		return fmt.Errorf("%w: section %s: %v", handoff.ErrCorrupt, name, err)
	}
	return nil
}

func (r *Restoration) optional(name string, v any) error {
	if _, ok := r.bundle.Section(name); !ok {
		return nil
	}
	return r.section(name, v)
}

// restore rebuilds the client's state from r. It runs in New, before the
// runner exists, so it only builds data; Start resumes the sockets.
func (c *Client) restore(r *Restoration) error {
	var es engineSection
	var us uiSection
	var ss sessionsSection
	var ps panelsSection
	var cl clientSection
	if err := r.section(secEngine, &es); err != nil {
		return err
	}
	if err := r.section(secUI, &us); err != nil {
		return err
	}
	if err := r.section(secSessions, &ss); err != nil {
		return err
	}
	if err := r.optional(secPanels, &ps); err != nil {
		return err
	}
	if err := r.optional(secClient, &cl); err != nil {
		return err
	}
	// wpmu 0.4.x ran another script engine: its state cannot be loaded, what is the player's own
	// in it is defined again over a fresh start (upgrade04.go)
	if bytes.HasPrefix(es.State, oldStateMagic) {
		old, err := parseOldState(es.State)
		if err != nil {
			return fmt.Errorf("the state of wpmu 0.4: %w", err)
		}
		clear(es.State)
		if err := c.upgradeFrom04(r, old); err != nil {
			return err
		}
	} else if err := c.restoreInterp(r, es); err != nil {
		return err
	}
	// screens
	if st := us.Base; true {
		scr, err := ui.RestoreScreen(st, nil)
		if err != nil {
			return err
		}
		c.base = scr
	}
	for _, st := range us.Screens {
		name := st.Name
		keep := c.limitKeep(name)
		scr, err := ui.RestoreScreen(st, keep)
		if err != nil {
			return fmt.Errorf("screen %s: %w", name, err)
		}
		c.reg().SetScreen(name, scr)
	}
	c.ui.SetScreen(c.base)
	// sessions
	for _, rec := range ss.Sessions {
		if err := c.restoreSession(r, rec, ss.HasFg && ss.Fg == registry.SockName(rec.World, max(rec.Ord, 1))); err != nil {
			return fmt.Errorf("world %s: %w", rec.World, err)
		}
	}
	if ss.HasFg {
		c.setFg(c.sess(ss.Fg))
	}
	// links, now that their sessions exist
	if us.LinkNext > c.mx.next {
		c.mx.next = us.LinkNext
	}
	for _, lr := range us.Links {
		k := mxpLink{l: lr.Link, mudletWorld: lr.MudletWorld, mudletHref: lr.MudletHref, s: c.sess(lr.World)}
		if k.s == nil && k.mudletHref == "" {
			continue // its world is gone: the link stays dead, as it would have
		}
		if c.mx.links == nil {
			c.mx.links = map[uint32]mxpLink{}
		}
		c.mx.links[lr.ID] = k
	}
	if c.fg() != nil {
		c.ui.SetScreen(c.fg().scr)
	}
	if err := c.ui.SetState(us.UI); err != nil {
		return err
	}
	// panels
	if err := c.restorePanels(ps); err != nil {
		return err
	}
	booted := c.userScripts
	c.restoreChoices(cl) // before any package or script can run
	if c.upg != nil {
		c.upgradeScripts = booted
	}
	if cl.Started != 0 {
		c.started = fromNano(cl.Started)
	}
	if a := cl.Alert; a != nil {
		cells, err := ui.DecodeCells(a.Line, a.Attrs)
		if err == nil && a.Remain > 0 {
			c.alert = &alertState{cells: cells, pos: a.Pos, len: a.Len}
			c.alertSeq++
			c.pendingAlert = time.Duration(a.Remain) * time.Millisecond
		}
	}
	// extra sections
	names, cs := registeredCarriers()
	ctx := &RestoreContext{Probe: r.Probe, files: r.files}
	for _, fd := range r.bundle.File.FDs {
		ctx.owner = append(ctx.owner, fd.Section)
	}
	for i, n := range names {
		sec, ok := r.bundle.Section(n)
		if !ok {
			continue
		}
		if err := cs[i].RestartRestore(c, ctx, sec.V, sec.Data); err != nil {
			return fmt.Errorf("%s: %w", n, err)
		}
	}
	c.restored = r
	return nil
}

// restoreInterp loads the interpreter's state: worlds, macros, variables, histories.
func (c *Client) restoreInterp(r *Restoration, es engineSection) error {
	if err := c.setupLibDir(); err != nil {
		c.echoLine("% " + err.Error())
	}
	if err := c.in.LoadState(bytes.NewReader(es.State)); err != nil {
		return fmt.Errorf("the interpreter state: %w", err)
	}
	clear(es.State)
	_ = c.in.EnableHookEvents(optionalHookEvents...) // a gtf state knows fewer optional events
	// 0.5.0-beta.1 left the status line blank and its state carries that on: restore the underscores
	if strings.Contains(r.bundle.File.Writer, " 0.5.0-beta.1 ") && c.in.Var("status_pad") == " " {
		c.in.SetVar("status_pad", "_")
	}
	c.enableControlHook()
	c.setLibVars()
	c.loadMissedLibrary()
	// the per-world settings are the client's own, not the interpreter's: read them as the start-up
	// does (without them the next /worldset would write the file anew, losing every other line)
	if !c.boot.Mode().NoRC && (c.cfg.RCFile != "" || !c.cfg.NoRC) && !r.Probe {
		c.loadWorldsets()
	}
	return nil
}

// loadMissedLibrary loads WaypointMU's parts of the standard library into a restored session that never
// had them: 0.5.0-beta.1 started without cairn-gtf when /update had installed the program alone, and
// then /listworlds -g, /addworld's form, /lconnect and the panel keys are missing. A file that was
// loaded is not loaded again (/load -o), and what the player defined under these names stays.
func (c *Client) loadMissedLibrary() {
	if c.libDir == "" || c.in.FindMacro("cairn__window") != nil {
		return
	}
	for _, f := range []string{"cairn-names.tf", "cairn-connect.tf", "cairn-worlds.tf", "charset.tf", "cairn-tui.tf"} {
		c.in.Exec("/load -o -q " + f)
	}
}

// limitKeep returns the /limit filter of a world's screen, as newSession sets it.
func (c *Client) limitKeep(world string) func([]layout.Cell) bool {
	return func(cells []layout.Cell) bool {
		return !c.in.LimitedFor(world, ui.StripCells(cells), limitAttrs(cells))
	}
}

// limitAttrs is what "/limit -a" looks at: tf keeps a line that has any
// display attribute, of the whole line or of some of its characters (tf's
// "interesting" test in output.c). A line with a styled cell is reported as
// "h", which the core's limit filter counts as an attribute; a plain line has
// none.
func limitAttrs(cells []layout.Cell) string {
	for _, c := range cells {
		if c.A != (layout.Attr{}) {
			return "h"
		}
	}
	return ""
}

func (c *Client) restoreSession(r *Restoration, rec sessionRec, wasFg bool) error {
	w, ok := c.in.World(rec.World)
	if !ok {
		return errors.New("the world is not in the restored world database")
	}
	ord := max(rec.Ord, 1) // files from before several sessions per world have none: the first
	scr := c.wscreen(registry.SockName(rec.World, ord))
	s := c.newSessionOrd(w, rec.Opts, scr, ord)
	s.state = tfe.SockState(rec.State)
	s.addr, s.numquiet = rec.Addr, rec.NumQuiet
	s.connectedAt, s.lastRecv, s.lastSend = fromNano(rec.ConnectedAt), fromNano(rec.LastRecv), fromNano(rec.LastSend)
	s.pend, s.prompt, s.ansi, s.activeNotified = rec.Pend, rec.Prompt, rec.Ansi, rec.ActiveNotified
	s.store = data.FromState(rec.Store)
	c.registerSession(s, nil)
	if rec.Reconnect {
		c.reconnect = append(c.reconnect, reconnectRec{world: rec.World, ord: ord, opts: rec.Opts, wasFg: wasFg, reason: rec.EndReason})
		s.state = tfe.SockDead
		return nil
	}
	if rec.Conn != nil {
		cr := rec.Conn
		if err := gnet.CheckHandoff(cr.State, cr.TLS); err != nil {
			return err
		}
		if cr.Kind != "tcp" && cr.Kind != "tls" {
			return fmt.Errorf("unknown connection kind %q", cr.Kind)
		}
		f, err := (&RestoreContext{files: r.files}).File(cr.Slot)
		if err != nil {
			return err
		}
		conn, err := gnet.Adopt(cr.State, cr.TLS, f, gnet.Options{Without: c.mxpWithout()}, nil)
		clear(cr.TLS)
		// Adopt made its own copy of the socket. The inherited one must go, or closing the
		// connection later (/dc) would leave it open to the game.
		f.Close()
		if err != nil {
			return err
		}
		s.conn = conn
		s.decSeen = rec.DecSeen
		if mxpOn := conn.Enabled(telnet.OptMXP, telnet.Us) || conn.Enabled(telnet.OptMXP, telnet.Them); mxpOn || rec.Pueblo {
			s.decCarried = &decCarry{MXP: mxpOn, Pueblo: rec.Pueblo}
		}
		st := cr.State.Env
		conn.Env().Do(func(e *telnet.EnvInfo) {
			e.TermName = strings.ToLower(envOr("TERM", "xterm"))
			e.Color256 = strings.Contains(e.TermName, "256") || c.ui.Depth >= 256
			e.TrueColor = c.trueColor()
			e.ClientName, e.ClientVer = WireName, Version
			e.ScreenReader = c.readerMTTS()
			c.hostTelnet(e)
		})
		if st.Cols != c.ui.W || st.Rows != c.ui.H {
			s.resizeAfterRestore = true
		}
		// "the server echoes" (a password prompt: hide what is typed, keep it out of the
		// histories) is not carried by the interpreter's state; the connection still knows
		if conn.Enabled(telnet.OptEcho, telnet.Them) {
			c.in.SetLocalEcho(s.sockKey(), false)
		}
	}
	return nil
}

func (c *Client) restorePanels(ps panelsSection) error {
	for _, lr := range ps.Layouts {
		for ln := range strings.SplitSeq(lr.Script, "\n") {
			if strings.TrimSpace(ln) != "" {
				c.in.Exec(ln)
			}
		}
	}
	c.panels.cur = ps.Cur
	if ps.World != nil {
		c.panels.world = ps.World
	}
	if ps.Files != nil {
		c.panels.files = ps.Files
	}
	for _, cv := range ps.Canvases {
		c.panels.canvases[cv.Name] = layout.NewCanvas(cv.W, cv.H)
	}
	c.panels.seen = map[string]string{}
	return nil
}

type reconnectRec struct {
	world  string
	ord    int // 2.. for a further session of the world, which reconnects beside the first
	opts   tfe.ConnectOptions
	wasFg  bool
	reason string
}
