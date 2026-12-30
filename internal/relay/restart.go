// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build unix

package relay

// Restarting and updating a relay without ending its players' games, with relay_auth=jwt.
//
// The process replaces itself (exec, so it keeps its process id, which is what lets it be the main
// process of a container). The sockets to the games stay open over the exec; what the relay knows
// about each game is written to a private file first and read back by the new program. Browsers
// lose their WebSocket for a moment and attach again by themselves; what a game says meanwhile is
// held for them, as after any dropped connection.
//
// Carried: games over plain TCP, guest passes, idle clocks and bans; MCCP is always decompressed here,
// so its inflater state goes along. Not carried: games over TLS (crypto/tls cannot give up a live
// session) and games reached over a WebSocket (relay_forward=xff); those end.
//
// Before anything is touched the new program is run once to say that it can take over. If it
// cannot, or the exec fails, this process goes on serving.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	osexec "os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/sys/unix"
)

const (
	envHandoff      = "WPMU_RELAY_HANDOFF"       // the state file the previous program left
	envHandoffProbe = "WPMU_RELAY_HANDOFF_PROBE" // set for the rehearsal: say whether we can take over, and exit
	handoffFormat   = 1
	handoffSaid     = "relay-handoff ok"
	// restartHold is the least time a carried game waits for its browser to come back.
	restartHold = 2 * time.Minute
)

// The rehearsal is answered before the program does anything else.
func init() {
	if os.Getenv(envHandoffProbe) != "" {
		fmt.Printf("%s %d\n", handoffSaid, handoffFormat)
		os.Exit(0)
	}
}

// startExe is the program as it was started. It is read once: after an update has moved files
// about, the operating system's answer for a running program can be a stale name.
var startExe, _ = os.Executable()

type savedUnits struct {
	Seq      []byte
	State    byte
	SbIAC    bool
	Overflow bool
}

type savedHuffman struct {
	Count  [16]uint16
	Symbol []uint16
}

type savedInflater struct {
	In        []byte
	Pos       int
	BitBuf    uint32
	BitCnt    uint
	State     int
	Final     bool
	Lit, Dist *savedHuffman
	Stored    int
	Hist      []byte
	A, B      uint32
}

type savedGrant struct {
	Sub                string
	Guest              bool
	Group              string
	Keep               bool
	MaxUser, PerDevice int
	Hold, Idle         time.Duration
	Forward, WSPath    string
}

type savedSession struct {
	Tag                 string `json:",omitempty"`
	FD                  int
	Key, SID            string
	Device, User        string
	Host                string
	Port                int
	Created, Last       time.Time
	IP, GameAddr, Local string
	Hold                time.Duration
	Grant               *savedGrant
	Buf                 []byte
	Served              bool
	NegState            byte
	NegSbIAC            bool
	Will, Ask           []byte
	Sub                 []byte
	GMCP                map[string][]byte
	Stream              bool
	Units               savedUnits
	Agreed              bool
	Z                   *savedInflater
	Hist                []byte
	HistState           int
	HasHist             bool
	HistBase            int64         `json:",omitempty"` // offset of Hist[0], so a head's mark stays good across a restart
	OOB                 []oobItem     `json:",omitempty"` // the recent out-of-band messages (resume.go)
	OOBSeq              int64         `json:",omitempty"`
	OOBCur              []byte        `json:",omitempty"` // a subnegotiation half read
	Heads               int           `json:",omitempty"` // heads attached when saved: always 0, heads reattach themselves
	Spill               bool          `json:",omitempty"` // the game's history was spilling to disk (spill.go): the new program goes on with the same files
	Control             *savedControl `json:",omitempty"` // the control lease (lock.go); optional, so the handoff format stays 1
}

type savedPerson struct {
	Last time.Time
	Idle time.Duration
}

type handoffState struct {
	Format   int
	RelayID  string
	Command  string // the administrator's command this is the end of, to report on
	Sessions []savedSession
	Dropped  []Event // games that could not come along, for the event log
	People   map[string]savedPerson
	Guests   map[string]string // pass -> the guest it belongs to
}

func saveHuffman(h *huffman) *savedHuffman {
	if h == nil {
		return nil
	}
	return &savedHuffman{Count: h.count, Symbol: h.symbol}
}

func loadHuffman(h *savedHuffman) *huffman {
	if h == nil {
		return nil
	}
	return &huffman{count: h.Count, symbol: h.Symbol}
}

// save describes s for the next program. The caller has stopped the goroutine that reads the game.
func (s *bridgeSession) save(fd int) savedSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := savedSession{FD: fd, Key: s.key, Tag: s.tag, SID: s.sid, Device: s.device, User: s.user, Host: s.target.host, Port: s.target.port,
		Created: s.created, Last: s.last, IP: s.ip, GameAddr: s.gameAddr, Local: s.localAddr, Hold: s.hold,
		Buf: s.buf, Served: s.served, NegState: s.neg.state, NegSbIAC: s.neg.sbIAC, Sub: s.neg.sub, GMCP: s.neg.gmcp}
	for o := range s.neg.will {
		out.Will = append(out.Will, o)
	}
	for o := range s.neg.ask {
		out.Ask = append(out.Ask, o)
	}
	if g := s.grant; g != nil {
		out.Grant = &savedGrant{Sub: g.sub, Guest: g.guest, Group: g.group, Keep: g.keep, MaxUser: g.maxUser, PerDevice: g.perDevice, Hold: g.hold, Idle: g.idle, Forward: g.forward, WSPath: g.wsPath}
	}
	if st := s.stream; st != nil {
		out.Stream, out.Agreed = true, st.agreed
		out.Units = savedUnits{st.u.seq, st.u.state, st.u.sbIAC, st.u.overflow}
		if z := st.z; z != nil {
			out.Z = &savedInflater{In: z.in, Pos: z.pos, BitBuf: z.bitBuf, BitCnt: z.bitCnt, State: z.state, Final: z.final,
				Lit: saveHuffman(z.lit), Dist: saveHuffman(z.dist), Stored: z.stored, Hist: z.hist, A: z.adl.a, B: z.adl.b}
		}
	}
	if s.hist != nil {
		out.HasHist, out.Hist, out.HistState, out.HistBase = true, s.hist.text, s.hist.state, s.hist.base
		out.OOB, out.OOBSeq, out.OOBCur = s.hist.oob.items, s.hist.oob.seq, s.hist.oob.cur
		out.Spill = s.spill != nil
	}
	out.Control = s.lockSaveLocked()
	return out
}

func (b *Bridge) load(v savedSession, game net.Conn) *bridgeSession {
	s := &bridgeSession{b: b, key: v.Key, tag: v.Tag, id: v.Key, sid: v.SID, device: v.Device, user: v.User,
		target: target{host: v.Host, port: v.Port}, game: game, created: v.Created, last: v.Last,
		ip: v.IP, gameAddr: v.GameAddr, localAddr: v.Local, hold: v.Hold, buf: v.Buf, served: v.Served}
	s.neg = negotiation{state: v.NegState, sbIAC: v.NegSbIAC, sub: v.Sub, gmcp: v.GMCP, will: map[byte]bool{}, ask: map[byte]bool{}}
	for _, o := range v.Will {
		s.neg.will[o] = true
	}
	for _, o := range v.Ask {
		s.neg.ask[o] = true
	}
	if g := v.Grant; g != nil {
		s.grant = &grant{sub: g.Sub, guest: g.Guest, group: g.Group, keep: g.Keep, maxUser: g.MaxUser, perDevice: g.PerDevice, hold: g.Hold, idle: g.Idle, forward: g.Forward, wsPath: g.WSPath}
	}
	if v.Stream {
		s.stream = &gameStream{u: units{v.Units.Seq, v.Units.State, v.Units.SbIAC, v.Units.Overflow}, agreed: v.Agreed}
		if z := v.Z; z != nil {
			s.stream.z = &inflater{in: z.In, pos: z.Pos, bitBuf: z.BitBuf, bitCnt: z.BitCnt, state: z.State, final: z.Final,
				lit: loadHuffman(z.Lit), dist: loadHuffman(z.Dist), stored: z.Stored, hist: z.Hist, adl: adlerAcc{z.A, z.B}}
		}
	}
	s.lockLoad(v.Control)
	if v.HasHist {
		s.hist = &history{text: v.Hist, state: v.HistState, base: v.HistBase}
		s.hist.oob.items, s.hist.oob.seq, s.hist.oob.cur = v.OOB, v.OOBSeq, v.OOBCur
		for _, m := range v.OOB {
			s.hist.oob.size += len(m.Data)
		}
		switch {
		case b.spills != nil:
			// the same session id, so the same directory: the spill goes on where it left off
			if s.spill = b.spills.open(s); s.spill != nil {
				s.spill.resume(s.hist.total(), s.hist.base, s.hist.text)
				s.hist.sink = s.spill.add
			}
		case v.Spill:
			b.log.Warn("relay: this game's history was spilling to disk but relay_history_spill is off now; its files stay until they are swept", "session", v.SID)
		}
	}
	return s
}

// probeProgram runs exe to ask whether it is a wpmu that can take over this relay's games.
func probeProgram(exe string) error {
	cmd := osexec.Command(exe, "--version")
	cmd.Env = append(os.Environ(), envHandoffProbe+"=1")
	cmd.WaitDelay = time.Second
	timer := time.AfterFunc(15*time.Second, func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})
	defer timer.Stop()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("the program does not run: %v", err)
	}
	if !strings.Contains(string(out), fmt.Sprintf("%s %d", handoffSaid, handoffFormat)) {
		return errors.New("that version cannot take over running games; use Force restart if you want it anyway")
	}
	return nil
}

var handoffMu sync.Mutex

// execProgram replaces the process; swapped in tests.
var execProgram = syscall.Exec

// HandoffItem is one game session as a restart sees it.
type HandoffItem struct {
	Name   string
	Kind   string // for a carried game: what carries it
	Reason string // for a game that ends: why
}

// handoffKind says whether s survives a restart, and if not why not.
func (s *bridgeSession) handoffKind() (kind, why string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.target.tls {
		return "", "a TLS game connection cannot be kept"
	}
	if _, ok := s.game.(*net.TCPConn); !ok {
		return "", "a game reached over a WebSocket (relay_forward=xff) cannot be kept"
	}
	if s.stream != nil && s.stream.agreed {
		return "tcp, compressed", ""
	}
	return "tcp", ""
}

func (s *bridgeSession) handoffName() string {
	who := s.user
	if who == "" {
		who = s.device
	}
	return fmt.Sprintf("multi-user game %s:%d (%s)", s.target.host, s.target.port, who)
}

// HandoffPlan says which game sessions a restart carries and which end.
func (b *Bridge) HandoffPlan() (carried, ends []HandoffItem) {
	b.mu.Lock()
	list := make([]*bridgeSession, 0, len(b.sessions))
	for _, s := range b.sessions {
		list = append(list, s)
	}
	b.mu.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].key < list[j].key })
	for _, s := range list {
		s.mu.Lock()
		closed := s.closed
		s.mu.Unlock()
		if closed {
			continue
		}
		kind, why := s.handoffKind()
		it := HandoffItem{Name: s.handoffName(), Kind: kind, Reason: why}
		if kind == "" {
			ends = append(ends, it)
		} else {
			carried = append(carried, it)
		}
	}
	return
}

// prepareHandoff brings every carriable game to rest and describes them. add takes a duplicate of a
// game's descriptor and returns what the saved session should say to find it again (the descriptor
// itself for a handoff by exec, a slot for the client's restart file). With ownFDs the descriptors
// are closed here when the handoff is undone; otherwise whoever add gave them to owns them. undo
// puts everything back as it was.
func (b *Bridge) prepareHandoff(command string, ownFDs bool, add func(name string, fd int) int) (state handoffState, undo func(), err error) {
	b.mu.Lock()
	b.stopping = true // no new games, no new attachments, until this is over
	list := make([]*bridgeSession, 0, len(b.sessions))
	for _, s := range b.sessions {
		list = append(list, s)
	}
	b.mu.Unlock()

	type held struct {
		s      *bridgeSession
		fd     int
		paused chan struct{}
	}
	var carried []held
	var paused []held
	undo = func() {
		if ownFDs {
			for _, h := range carried {
				_ = unix.Close(h.fd)
			}
		}
		for _, h := range paused {
			s := h.s
			s.mu.Lock()
			s.handing = nil
			if !s.closed && s.ws == nil && s.timer == nil && s.hold >= 0 {
				s.timer = time.AfterFunc(max(s.hold, restartHold), s.expire)
			}
			closed := s.closed
			s.mu.Unlock()
			s.gwmu.Unlock()
			if !closed {
				_ = s.game.SetReadDeadline(time.Time{})
				go s.readGame()
			}
		}
		b.mu.Lock()
		b.stopping = false
		b.mu.Unlock()
		if b.spills != nil {
			b.spills.relock() // the handoff is off: this program keeps the history directory
		}
	}

	state = handoffState{Format: handoffFormat, RelayID: b.cfg.ID, Command: command, People: map[string]savedPerson{}, Guests: map[string]string{}}
	for _, s := range list {
		tcp, ok := s.game.(*net.TCPConn)
		if kind, why := s.handoffKind(); !ok || kind == "" {
			e := s.event("disconnected", "")
			e.Reason = "the relay restarted; this kind of game connection cannot be kept"
			if why != "" {
				e.Reason = "the relay restarted; " + why
			}
			state.Dropped = append(state.Dropped, e)
			continue
		}
		h := held{s: s, paused: make(chan struct{})}
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			continue
		}
		s.handing = h.paused
		s.mu.Unlock()
		_ = tcp.SetReadDeadline(time.Now())
		select {
		case <-h.paused:
		case <-time.After(5 * time.Second):
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				continue
			}
			s.mu.Lock()
			s.handing = nil
			s.mu.Unlock()
			_ = tcp.SetReadDeadline(time.Time{})
			undo()
			return state, nil, fmt.Errorf("the connection to %s did not come to rest; try again", s.target.host)
		}
		s.gwmu.Lock() // nothing is written to the game from here on
		paused = append(paused, h)
		// the browser lets go; it will attach to the new program
		s.wmu.Lock()
		s.mu.Lock()
		ws, done := s.ws, s.done
		s.ws, s.done = nil, nil
		if done != nil {
			close(done)
		}
		letGo := s.takeHeadsLocked() // heads reattach themselves to the new program
		if s.timer != nil {
			s.timer.Stop()
			s.timer = nil
		}
		s.mu.Unlock()
		s.wmu.Unlock()
		if ws != nil {
			go ws.Close(websocket.StatusServiceRestart, "the relay is restarting")
		}
		closeHeads(letGo, websocket.StatusServiceRestart, "the relay is restarting")
		raw, err := tcp.SyscallConn()
		var dupErr error
		if err == nil {
			err = raw.Control(func(fd uintptr) {
				h.fd, dupErr = unix.Dup(int(fd)) // without close-on-exec: it is meant to survive
			})
		}
		if err == nil {
			err = dupErr
		}
		if err != nil {
			undo()
			return state, nil, fmt.Errorf("a game connection could not be kept: %v", err)
		}
		carried = append(carried, h)
		s.flushSpill() // what is queued reaches the disk before the new program reads it
		state.Sessions = append(state.Sessions, s.save(add(s.key, h.fd)))
	}
	if b.spills != nil {
		b.spills.release() // the new program takes the history directory's lock (an exec would close it anyway)
	}

	b.mu.Lock()
	for sub, p := range b.people {
		state.People[sub] = savedPerson{Last: p.last, Idle: p.idle}
	}
	guests := b.guests
	b.mu.Unlock()
	if guests != nil {
		guests.mu.Lock()
		for tok, e := range guests.by {
			state.Guests[tok] = e.name
		}
		guests.mu.Unlock()
	}
	return state, undo, nil
}

// Handoff replaces this process with exe, keeping the players' games. It returns only if it could
// not, and then everything goes on as before (browsers may have to attach again). command is
// reported as done by the new program.
func (b *Bridge) Handoff(exe, command string) error {
	handoffMu.Lock()
	defer handoffMu.Unlock()
	if err := probeProgram(exe); err != nil {
		return err
	}
	state, undo, err := b.prepareHandoff(command, true, func(_ string, fd int) int { return fd })
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "wpmu-relay-handoff-*") // created 0600
	if err != nil {
		undo()
		return err
	}
	path := f.Name()
	err = json.NewEncoder(f).Encode(state)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		b.log.Info("relay: handing over", "program", exe, "games", len(state.Sessions), "ending", len(state.Dropped))
		time.Sleep(300 * time.Millisecond) // let the close frames leave
		err = execProgram(exe, os.Args, append(os.Environ(), envHandoff+"="+path))
	}
	_ = os.Remove(path)
	undo()
	return fmt.Errorf("the new program could not be started: %v", err)
}

// HandoffSave is the client's /restart carrier's way in (restart_relay.go): it brings the games to
// rest, hands each carriable one's descriptor to add (which returns the slot it will be found in) and
// returns the state to write into the restart file. add owns the descriptors from then on. rollback
// puts the games back if the restart is abandoned. The state is in the same format (1) as the file
// of the relay's own handoff.
func (b *Bridge) HandoffSave(command string, add func(name string, fd int) int) (data []byte, rollback func(), err error) {
	handoffMu.Lock()
	defer handoffMu.Unlock()
	state, undo, err := b.prepareHandoff(command, false, add)
	if err != nil {
		return nil, nil, err
	}
	data, err = json.Marshal(state)
	if err != nil {
		undo()
		return nil, nil, err
	}
	b.log.Info("relay: handing over with the client's restart", "games", len(state.Sessions), "ending", len(state.Dropped))
	return data, undo, nil
}

// CheckHandoffData says whether data, saved by HandoffSave, can be taken over by this program.
func CheckHandoffData(data []byte) error {
	var state handoffState
	if err := json.Unmarshal(data, &state); err != nil {
		return err
	}
	if state.Format != handoffFormat {
		return fmt.Errorf("the relay's games were saved in format %d; this program reads %d", state.Format, handoffFormat)
	}
	return nil
}

// HandoffAdopt takes over the games HandoffSave left. file returns the inherited descriptor of a
// slot. The command the old program was carrying out is reported as done when the bridge starts.
func (b *Bridge) HandoffAdopt(data []byte, file func(slot int) (*os.File, error)) (games int, err error) {
	var state handoffState
	if err := json.Unmarshal(data, &state); err != nil {
		return 0, err
	}
	if state.Format != handoffFormat {
		return 0, fmt.Errorf("the relay's games were saved in format %d; this program reads %d", state.Format, handoffFormat)
	}
	n := b.adoptState(state, func(v savedSession) (net.Conn, error) {
		f, err := file(v.FD)
		if err != nil {
			return nil, err
		}
		unix.CloseOnExec(int(f.Fd()))
		conn, err := net.FileConn(f)
		_ = f.Close()
		return conn, err
	})
	b.mu.Lock()
	if state.Command != "" {
		b.doneCommand = state.Command
	}
	b.mu.Unlock()
	return n, nil
}

var adoptOnce sync.Once

// adoptHandoff takes over the games the previous program left, if there was one. It returns the
// command that program was carrying out.
func (b *Bridge) adoptHandoff() (command string) {
	adoptOnce.Do(func() {
		path := os.Getenv(envHandoff)
		if path == "" {
			return
		}
		_ = os.Unsetenv(envHandoff)
		raw, err := os.ReadFile(path)
		_ = os.Remove(path)
		var state handoffState
		if err == nil {
			err = json.Unmarshal(raw, &state)
		}
		if err != nil || state.Format != handoffFormat {
			b.log.Error("relay: the games left by the previous program could not be read", "err", err)
			return
		}
		command = state.Command
		b.adoptState(state, func(v savedSession) (net.Conn, error) {
			unix.CloseOnExec(v.FD)
			f := os.NewFile(uintptr(v.FD), "game")
			conn, err := net.FileConn(f)
			_ = f.Close()
			return conn, err
		})
	})
	return command
}

// adoptState registers the games of state, each connection opened by open, and starts them.
func (b *Bridge) adoptState(state handoffState, open func(savedSession) (net.Conn, error)) int {
	var list []*bridgeSession
	for _, v := range state.Sessions {
		conn, err := open(v)
		if err != nil {
			b.log.Error("relay: a game connection did not come through", "host", v.Host, "err", err)
			continue
		}
		list = append(list, b.load(v, conn))
	}
	if b.spills != nil {
		for _, e := range state.Dropped { // those games ended with the restart: so did their history
			if validSID(e.Session) {
				_ = os.RemoveAll(filepath.Join(b.spills.set.dir, e.Session))
			}
		}
	}
	b.mu.Lock()
	for sub, p := range state.People {
		b.people[sub] = &person{last: p.Last, idle: p.Idle}
	}
	for _, s := range list {
		b.sessions[s.key] = s
	}
	guests := b.guests
	b.mu.Unlock()
	if guests != nil {
		guests.mu.Lock()
		for tok, sub := range state.Guests {
			guests.by[tok] = tokenEntry{name: sub, expires: time.Now().AddDate(10, 0, 0)}
		}
		guests.mu.Unlock()
	}
	for _, s := range list {
		s.mu.Lock()
		if s.hold >= 0 {
			s.timer = time.AfterFunc(max(s.hold, restartHold), s.expire)
		}
		s.mu.Unlock()
		go s.readGame()
	}
	b.log.Info("relay: took over", "games", len(list))
	if len(state.Dropped) > 0 {
		go func() {
			time.Sleep(2 * time.Second) // the event log is opened after the relay starts
			for _, e := range state.Dropped {
				b.record(e)
			}
		}()
	}
	return len(list)
}
