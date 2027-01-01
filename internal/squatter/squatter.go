// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package squatter is wpmu's relay (/relay): the listener, TLS identity, pairing and the
// SWP/TFSP wire protocol run inside the wpmu process and talk to its sessions through the Host
// interface. There is no helper process and no local IPC; every call into wpmu is posted to
// the engine goroutine by the Host.
//
// The wire-level packages (wire, auth, tlsutil, proto, scrollback) are in
// github.com/waypointmu/waypointmu/swp; this package is the wpmu-specific part. It imports no
// wpmu package and no engine: internal/client wires it up.
//
// Threading: Apply, Stop, the session taps (Line, SessionOpened, ...) and the command
// helpers are called on the engine goroutine. The wire.Backend methods run on network
// goroutines and reach gtf only through Host.Do.
package squatter

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/swp/tlsutil"
	"github.com/waypointmu/waypointmu/swp/wire"
)

// SendOpts says how a remote line is delivered.
type SendOpts struct {
	Origin  string // the device id, for the echo
	Secret  bool   // password line: no echo, no record
	Command bool   // run as a tf command (admin only, squatter_commands on); otherwise raw text to the game
}

// ConnectTarget is what a peer asks for with session.connect.
type ConnectTarget struct {
	Ref  string // a world defined in gtf
	Name string
	Host string
	Port int
	TLS  bool
	// RefID is the holder's record id of an existing world (set only for a peer that agreed feature
	// "ids"); it wins over Ref, Host and Port. Fresh asks for another connection even when the world
	// has a live session (otherwise a repeated connect attaches to the live one).
	RefID string
	Fresh bool
	// Type and GameType are the tf world type and the kind of game the peer has for Host and Port
	// ("" none); they describe a record made for this request, never a saved world.
	Type     string
	GameType string
}

// Host is gtf as the squatter sees it. Do and Post may be called from any goroutine; every
// other method is only called inside a Do or Post closure, i.e. on the engine goroutine.
type Host interface {
	Do(f func())   // run f on the engine goroutine and wait for it (never call it from that goroutine)
	Post(f func()) // queue f on the engine goroutine
	SendLine(session, text string, o SendOpts) error
	Connect(t ConnectTarget) (session string, err error)
	Disconnect(session string) error
	SendGMCP(session, pkg, data string) error
	SendMSDP(session, name string, value any) error
	// Exec runs a tf command line and returns what it printed (ok=false when it reported an error).
	// device is the paired device the line came from: the host runs it (and anything it defines) under the
	// restriction configured for that origin (squatter_restrict).
	Exec(line, device string) (ok bool, out []string)
	Worlds() []proto.TFWorld // with Rev set
	// EditWorld applies a peer's world edit (gtf extension). Errors: *WorldConflict, ErrWorldMissing,
	// ErrWorldExists, ErrWorldBusy, or any other error (reported as bad_request).
	EditWorld(e WorldEdit) (WorldResult, error)
	// ApplyNAWS tells the game of a session the terminal width cols (the rows stay gtf's own).
	ApplyNAWS(session string, cols int)
	Hook(event string, args ...string)
	SetVars(vars map[string]string) // the read-only status variables
	Notice(text string)             // a line for the local user
	// HeadJoined and HeadLeft report a peer as a display (a remote head) to the engine's head
	// registry: id is stable for the connection, role is the device role ("owner", "admin",
	// "operator", "viewer").
	HeadJoined(id, device, name, role string)
	HeadLeft(id, reason string)
}

// Options configures New.
type Options struct {
	Version string // shown in the welcome: "gtf/<version>"
	Home    string // home directory (for the default state directory)
	Logger  *slog.Logger
	// TLS, if set, makes the clients' TLS connections exportable so that /restart can carry them (handoff_conns.go).
	// Without it the standard library's TLS is used and a connected client is dropped by a restart (it reconnects).
	TLS TLSMigrator
	// Heads serves SWP's ext.head (waypointmu front/remote): a peer that offers it becomes a remote
	// head on the engine's hub instead of a registry-only one (Host.HeadJoined is not called for it).
	// Its DetachAll, Reconnect, Sessions and Primary are set by New.
	Heads *remote.Server
	// LocalHead is the hub id of the local terminal's head ("" when headless): the scripts focus
	// when squatter_naws chose the terminal's width.
	LocalHead head.ID
	// Account says whether a device may now pair with the relay passphrase (signed in, not
	// disconnected), and the one web origin a browser's pairing is taken from. Nil: never. Called
	// on network goroutines.
	Account func() (origin string, ok bool)
}

// TLSMigrator is TLS whose live connections can be handed to another process. The squatter imports no gtf
// package; internal/client implements this with internal/net/tlsmigrate.
type TLSMigrator interface {
	// Listen wraps a bound socket in a TLS listener whose connections this migrator can export.
	Listen(raw net.Listener, cfg *tls.Config) (net.Listener, error)
	// Check says whether nc is one of its connections and whether it could be exported now (a TLS 1.2
	// CBC session never can): mine=false means it is not a TLS connection of this migrator.
	Check(nc net.Conn) (mine bool, err error)
	// Export returns the session state of nc (KEY MATERIAL) and a duplicate of its TCP socket. nc is left as it is.
	Export(nc net.Conn) (blob []byte, sock *os.File, err error)
	// Import continues an exported session over a duplicate of its socket: no I/O, no handshake.
	Import(sock net.Conn, blob []byte) (net.Conn, error)
	// Discard ends nc's use of the session silently (no close_notify) once another process owns it.
	Discard(nc net.Conn) error
}

// Squatter is the daemon.
type Squatter struct {
	host    Host
	log     *slog.Logger
	version string
	active  atomic.Bool
	tlsm    TLSMigrator
	account func() (string, bool)

	mu       sync.Mutex // config, listener, registry
	cfg      Config
	state    string
	stateErr string
	run      *running
	holderID atomic.Value // string: the id announced to peers (holder.go)
	sessions map[string]*session
	order    []string
	serial   uint64
	announce map[string]bool // device ids already announced as paired
	inherit  net.Listener    // an inherited listening socket for the next start (AdoptListener)
	carry    *carryState     // a handover under way (old process, handoff_conns.go)
	pending  *pendingConns   // clients inherited from the old process, adopted by the first start (new process)
	hintPort int             // the port the previous process was bound to (used when squatter_port=0 and nothing was inherited)

	pmu   sync.Mutex // peers, presence, the local terminal's state
	peers map[uint64]*peerInfo
	local localState

	noLocal  atomic.Bool  // headless: no terminal of its own (SetNoLocal)
	wrapSize atomic.Int64 // the wrap width the player chose, 0 for none (SetWrapSize, naws.go)
	nmu      sync.Mutex   // NAWS debounce
	ntimers  map[string]*time.Timer
	ctlUsed  sync.Map       // session -> true once control changed hands on it (naws.go controllerChoiceLocked)
	nsent    map[string]int // the width last handed to the game, per session

	ctl       *ctlState      // control and observing (control.go); nil without ext.head
	heads     *remote.Server // ext.head (nil: not served)
	localHead head.ID        // the local terminal's hub head (Options.LocalHead)

	extra    map[string]http.Handler // relay bridge and admin endpoints, served beside the SWP path
	extraTag any                     // what extra belongs to (extratag.go)

	wmu     sync.Mutex // world edit bookkeeping (naws.go / worlds_x.go)
	wlimits map[string]bool
}

type peerInfo struct {
	p      wire.Peer
	role   string
	joined time.Time
	gtf    *gtfPeer // the gtf extension state; nil for a plain peer
	// head: the window size a plain swp peer (a WaypointMU head, which has no gtf extension) reported with
	// resize, per session, and when it last typed into it. It feeds squatter_naws like a gtf peer's width.
	head *headSize
	// kicked: Kick (or Unpair) closed it; it stays in peers until its connection has ended, but a
	// later Kick does not count it (nor its device, when that has no other connection)
	kicked bool
}

// running is one listener generation.
type running struct {
	ln   net.Listener
	hs   *http.Server
	srv  *wire.Server
	as   *auth.Store
	fp   string
	addr string
	cfg  Config
	tcfg *tls.Config // nil without TLS
	tag  any         // the extra handlers' tag when the listener started (extratag.go)
}

const (
	StateOff       = "off"
	StateListening = "listening"
	StateError     = "error"
)

// New builds a stopped squatter.
func New(h Host, o Options) *Squatter {
	l := o.Logger
	if l == nil {
		l = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	v := o.Version
	if v == "" {
		v = "dev"
	}
	s := &Squatter{host: h, log: l, version: v, tlsm: o.TLS, account: o.Account, state: StateOff, cfg: DefaultConfig(o.Home),
		sessions: map[string]*session{}, peers: map[uint64]*peerInfo{}, announce: map[string]bool{},
		ntimers: map[string]*time.Timer{}, nsent: map[string]int{}, local: localState{cols: 80, rows: 24}, heads: o.Heads, localHead: o.LocalHead}
	if s.heads != nil {
		s.heads.DetachAll = s.DetachPeer
		s.heads.Reconnect = (&backend{s: s}).reconnect
		// feature scripts (head.scripts): the sessions, and the primary head squatter_naws chose
		s.heads.Sessions = s.sessionIDs
		s.heads.Primary = s.primaryHead
		s.initControl() // feature lock: who controls a session (control.go)
	}
	return s
}

// DetachPeer detaches p from every session (an ext.head peer that answered head.resync: it
// re-attaches each from the last seq it holds).
func (s *Squatter) DetachPeer(p wire.Peer) {
	for _, ss := range s.sessionList() {
		ss.detach(p)
	}
}

// offersHead reports whether p offered ext.head and will be a remote head.
func (s *Squatter) offersHead(p wire.Peer) bool {
	if s.heads == nil {
		return false
	}
	ex, ok := p.(wire.Extender)
	if !ok {
		return false
	}
	_, ok = remote.Negotiate(ex.Ext(remote.Name), remote.AllFeatures)
	return ok
}

// Active reports whether the squatter is running (cheap; the taps check it first).
func (s *Squatter) Active() bool { return s.active.Load() }

// Config returns the configuration last applied.
func (s *Squatter) Config() Config { s.mu.Lock(); defer s.mu.Unlock(); return s.cfg }

// SetExtra registers extra HTTP endpoints served beside the SWP path (the relay bridge and admin
// API). Call before Apply so the next listen serves them; a nil or empty map serves only SWP.
func (s *Squatter) SetExtra(extra map[string]http.Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.extra = extra
}

// Apply makes the squatter match cfg: start, stop or restart the listener as needed.
// Engine goroutine. Sessions survive a restart of the listener; they are dropped only when
// the squatter is switched off. seed, called when the squatter goes from off to on, registers
// the sessions that already exist.
func (s *Squatter) Apply(cfg Config, seed func()) {
	s.mu.Lock()
	old := s.cfg
	wasOn := s.active.Load()
	if cfg == old && wasOn == cfg.Enabled && (s.state == StateListening || s.state == StateError || s.state == StateOff) {
		s.mu.Unlock()
		return
	}
	// squatter_local only says what is forwarded: it takes effect at once without restarting the listener (which would drop the clients)
	if same := cfg; same.Local != old.Local {
		same.Local = old.Local
		if same == old && wasOn == cfg.Enabled && (s.state == StateListening || s.state == StateError || s.state == StateOff) {
			s.cfg.Local = cfg.Local
			s.mu.Unlock()
			return
		}
	}
	s.cfg = cfg
	r := s.run
	s.run = nil
	s.mu.Unlock()
	if r != nil {
		s.closeRunning(r)
		removeEndpoint(old.Dir)
	}
	if !cfg.Enabled {
		s.controlStop()
		s.active.Store(false)
		s.mu.Lock()
		for _, ss := range s.sessions {
			ss.close()
		}
		s.sessions, s.order = map[string]*session{}, nil
		s.state, s.stateErr = StateOff, ""
		in := s.inherit
		s.inherit = nil
		s.mu.Unlock()
		s.dropInherited(in)
		s.publish(nil)
		return
	}
	if !wasOn {
		s.active.Store(true)
		s.controlStart()
		if seed != nil {
			seed()
		}
	}
	if err := cfg.Validate(); err != nil {
		s.fail(err)
		return
	}
	nr, err := s.start(cfg)
	if err != nil {
		s.fail(err)
		return
	}
	s.mu.Lock()
	s.run, s.state, s.stateErr = nr, StateListening, ""
	s.mu.Unlock()
	s.publish(nr)
	writeEndpoint(cfg, nr) // for `wpmu --pair` (endpoint.go)
	_, port, _ := net.SplitHostPort(nr.addr)
	if w := cfg.ListeningNotice(port); w != "" {
		s.host.Notice("% " + w)
	}
}

func (s *Squatter) fail(err error) {
	s.mu.Lock()
	s.state, s.stateErr = StateError, err.Error()
	in := s.inherit
	s.inherit = nil
	s.mu.Unlock()
	s.dropInherited(in)
	s.publish(nil)
	s.host.Notice("% squatter: " + err.Error())
}

// publish writes the status variables.
func (s *Squatter) publish(r *running) {
	s.mu.Lock()
	vars := map[string]string{VarState: s.state, VarError: s.stateErr, VarFingerprint: "", VarAddr: ""}
	if r != nil {
		vars[VarFingerprint], vars[VarAddr] = r.fp, r.addr
	}
	s.mu.Unlock()
	vars[VarPeers] = strconv.Itoa(s.NumPeers())
	s.host.SetVars(vars)
}

func (s *Squatter) start(cfg Config) (*running, error) {
	if err := os.MkdirAll(cfg.Dir, 0o700); err != nil {
		return nil, fmt.Errorf("state directory: %w", err)
	}
	_ = os.Chmod(cfg.Dir, 0o700)
	as, err := auth.Open(cfg.Dir)
	if err != nil {
		return nil, err
	}
	var tcfg *tls.Config
	fp := ""
	if cfg.TLS {
		cert, err := LoadCert(cfg)
		if err != nil {
			return nil, err
		}
		tcfg = tlsutil.ServerConfig(cert)
		// the certificate for browsers is an extra: a relay whose apps work must not stop over it
		if err := addWebCert(tcfg, cfg); err != nil {
			s.host.Notice("% squatter: " + err.Error() + " (browsers are shown the relay's own certificate)")
		}
		fp = tlsutil.CertFingerprint(cert)
	}
	s.mu.Lock()
	raw := s.inherit
	s.inherit = nil
	ptls := cfg.TLS
	if s.pending != nil {
		ptls = s.pending.tls
	}
	s.mu.Unlock()
	if raw != nil && !inheritUsable(cfg, raw, ptls) {
		s.dropInherited(raw) // the configuration changed since: the clients reconnect
		raw = nil
	}
	if raw == nil && cfg.Port == 0 {
		// a restarted gtf that could not inherit the socket asks for the old port again, so that a
		// client that knows the address finds it; any free port will do when that is taken
		s.mu.Lock()
		hint := s.hintPort
		s.hintPort = 0
		s.mu.Unlock()
		if hint > 0 {
			if l, err := net.Listen("tcp", net.JoinHostPort(strings.Trim(cfg.Bind, "[]"), strconv.Itoa(hint))); err == nil {
				raw = l
			}
		}
	}
	if raw == nil {
		var err error
		raw, err = listenPort(cfg)
		if err != nil {
			return nil, err
		}
	}
	nr := s.serve(cfg, as, tcfg, fp, raw)
	s.adoptPending(nr)
	return nr, nil
}

// LoadCert returns the TLS identity: the configured files, or the one in <dir>/tls (made on first use).
func LoadCert(cfg Config) (tls.Certificate, error) {
	if cfg.CertFile != "" {
		return tlsutil.Load(cfg.CertFile, cfg.KeyFile)
	}
	return tlsutil.LoadOrCreate(cfg.Dir + "/tls")
}

// serve starts the HTTP/WebSocket server on an already bound listener (also used to adopt a
// listener inherited across a restart).
func (s *Squatter) serve(cfg Config, as *auth.Store, tcfg *tls.Config, fp string, raw net.Listener) *running {
	feats := []string{wire.FeatureTF, wire.FeatureWorlds, wire.FeatureState, wire.FeatureGmcp, wire.FeatureMsdp}
	if cfg.Commands {
		feats = append(feats, wire.FeatureExec)
	}
	sc := wire.ServerConfig{Backend: &backend{s: s}, Auth: as, ServerName: "gtf/" + s.version, Logger: s.log,
		MaxClients: cfg.MaxClients, Path: cfg.Path(), Instance: cfg.Name, Zlink: cfg.Zlink, PublicURL: cfg.publicURL(portOf(raw.Addr().String())),
		AccountPairing: s.accountPairing(cfg)}
	sc.TrustedProxies, _ = proxyPrefixes(cfg.TrustedProxies)
	if fp != "" {
		sc.TLSBinding = []byte(fp)
	}
	sc.Kind = proto.KindTFSquatterd
	sc.ExtraFeatures = feats
	if id, err := LoadHolderID(cfg.Dir); err == nil {
		sc.HolderID = id
		s.holderID.Store(id)
	} else {
		s.log.Warn("squatter: no holder id", "err", err)
	}
	srv := wire.NewServer(sc)
	r := &running{ln: raw, srv: srv, as: as, fp: fp, addr: raw.Addr().String(), cfg: cfg, tcfg: tcfg}
	s.listen(r, raw)
	return r
}

// listen serves r.srv on the bound socket raw (TLS on top of it when configured). With a TLSMigrator
// the TLS layer is one whose connections can be handed to the next process by /restart (a
// configuration it cannot express falls back to the standard library: such a client is simply dropped
// by a restart and reconnects).
func (s *Squatter) listen(r *running, raw net.Listener) {
	handler := r.srv.Handler()
	s.mu.Lock()
	extra := s.extra
	r.tag = s.extraTag
	s.mu.Unlock()
	if len(extra) > 0 {
		mux := http.NewServeMux()
		mux.Handle(r.cfg.Path(), handler)
		for p, h := range extra {
			mux.Handle(p, h)
		}
		handler = mux
	}
	hs := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second,
		ErrorLog: slog.NewLogLogger(s.log.Handler(), slog.LevelWarn)}
	var l net.Listener = raw
	if r.tcfg != nil {
		hs.TLSConfig = r.tcfg
		l = tls.NewListener(raw, r.tcfg)
		if s.tlsm != nil {
			if ml, err := s.tlsm.Listen(raw, r.tcfg); err == nil {
				l = ml
			}
		}
	}
	s.mu.Lock()
	r.hs, r.ln = hs, raw
	s.mu.Unlock()
	go func() {
		if err := hs.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.log.Warn("squatter: server stopped", "err", err)
		}
	}()
}

// closeRunning stops accepting at once and drops the clients in the background (a client
// goroutine may be waiting for the engine goroutine, which is the caller).
func (s *Squatter) closeRunning(r *running) {
	_ = r.hs.Close()
	go r.srv.Close()
}

// Retry makes the next Apply of an unchanged configuration try again after an error.
func (s *Squatter) Retry() {
	s.mu.Lock()
	if s.state == StateError {
		s.state = ""
	}
	s.mu.Unlock()
}

// Stop shuts everything down (the client is quitting).
func (s *Squatter) Stop() {
	s.Apply(func() Config { c := s.Config(); c.Enabled = false; return c }(), nil)
}

// Addr is the address being listened on ("" when not listening).
func (s *Squatter) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil {
		return ""
	}
	return s.run.addr
}

// Fingerprint is the TLS certificate fingerprint ("" without TLS or when stopped).
func (s *Squatter) Fingerprint() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil {
		return ""
	}
	return s.run.fp
}

// State is "off", "listening" or "error", and the error text.
func (s *Squatter) State() (string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, s.stateErr
}

// NumPeers is the number of authenticated clients.
func (s *Squatter) NumPeers() int {
	s.pmu.Lock()
	defer s.pmu.Unlock()
	return len(s.peers)
}

func (s *Squatter) peerList() []wire.Peer {
	s.pmu.Lock()
	defer s.pmu.Unlock()
	out := make([]wire.Peer, 0, len(s.peers))
	for _, p := range s.peers {
		out = append(out, p.p)
	}
	return out
}

// ---------------------------------------------------------------- command helpers

// PeerInfo describes a connected client.
type PeerInfo struct {
	DeviceID, Name, Role string
	Since                time.Time
}

// Peers lists the connected clients.
func (s *Squatter) Peers() []PeerInfo {
	s.pmu.Lock()
	defer s.pmu.Unlock()
	var out []PeerInfo
	for _, p := range s.peers {
		out = append(out, PeerInfo{p.p.DeviceID(), p.p.DeviceName(), p.role, p.joined})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Since.Before(out[j].Since) })
	return out
}

// DeviceInfo describes a paired device.
type DeviceInfo struct {
	DeviceID, Name, Role string
	Created, LastSeen    time.Time
	Online               bool
	Via                  string // "account": paired with the relay passphrase
}

func (s *Squatter) store() *auth.Store {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run != nil {
		return s.run.as
	}
	return nil
}

// Devices lists the paired devices (needs the squatter to be running).
func (s *Squatter) Devices() ([]DeviceInfo, error) {
	as := s.store()
	if as == nil {
		return nil, errors.New("the squatter is not running")
	}
	ds, err := as.Devices()
	if err != nil {
		return nil, err
	}
	online := map[string]bool{}
	for _, p := range s.Peers() {
		online[p.DeviceID] = true
	}
	out := make([]DeviceInfo, 0, len(ds))
	for _, d := range ds {
		role := d.Role
		if role == "" {
			role = "admin"
		}
		out = append(out, DeviceInfo{d.DeviceID, d.Name, role, time.UnixMilli(d.CreatedAt), time.UnixMilli(d.LastSeen), online[d.DeviceID], d.Via})
	}
	return out, nil
}

// MinIDPrefix is the shortest device id prefix accepted by Kick and Unpair.
const MinIDPrefix = 4

type devRef struct{ id, name string }

func (d devRef) String() string { return fmt.Sprintf("%s (%s)", d.name, d.id[:min(8, len(d.id))]) }

// pick resolves what a user typed to exactly one device: an exact device name (case-insensitive;
// names may contain spaces), else an id prefix of MinIDPrefix or more characters. Several different
// devices matching is an error that lists them.
func pick(name string, devs []devRef) ([]devRef, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil
	}
	var hit []devRef
	for _, d := range devs {
		if strings.EqualFold(d.name, name) {
			hit = append(hit, d)
		}
	}
	if len(hit) == 0 && len(name) >= MinIDPrefix {
		for _, d := range devs {
			if strings.HasPrefix(d.id, strings.ToLower(name)) {
				hit = append(hit, d)
			}
		}
	}
	if len(hit) > 1 {
		parts := make([]string, len(hit))
		for i, h := range hit {
			parts[i] = h.String()
		}
		return nil, fmt.Errorf("%q is ambiguous, it matches %s: use the id", name, strings.Join(parts, ", "))
	}
	return hit, nil
}

// Kick disconnects the connections of the device whose name or id prefix is name; it returns how
// many. Several devices matching is an error naming them.
func (s *Squatter) Kick(name string) (int, error) {
	var devs []devRef
	seen := map[string]bool{}
	s.pmu.Lock()
	for _, p := range s.peers {
		if !p.kicked && !seen[p.p.DeviceID()] {
			seen[p.p.DeviceID()] = true
			devs = append(devs, devRef{p.p.DeviceID(), p.p.DeviceName()})
		}
	}
	hit, err := pick(name, devs)
	if err != nil || len(hit) == 0 {
		s.pmu.Unlock()
		return 0, err
	}
	var conns []wire.Peer
	for _, p := range s.peers {
		if !p.kicked && p.p.DeviceID() == hit[0].id {
			p.kicked = true
			conns = append(conns, p.p)
		}
	}
	s.pmu.Unlock()
	for _, p := range conns {
		p.Close("kicked from wpmu")
	}
	return len(conns), nil
}

// Unpair removes the paired device whose name or id (prefix) is name and disconnects it. It returns
// the names removed; several devices matching is an error naming them.
func (s *Squatter) Unpair(name string) ([]string, error) {
	as := s.store()
	if as == nil {
		return nil, errors.New("the squatter is not running")
	}
	ds, err := as.Devices()
	if err != nil {
		return nil, err
	}
	devs := make([]devRef, len(ds))
	for i, d := range ds {
		devs[i] = devRef{d.DeviceID, d.Name}
	}
	hit, err := pick(name, devs)
	if err != nil || len(hit) == 0 {
		return nil, err
	}
	if err := as.Revoke(hit[0].id); err != nil {
		return nil, err
	}
	_, _ = s.Kick(hit[0].id)
	return []string{hit[0].name}, nil
}

// PairInfo is a fresh pairing code with what the client needs to verify the server.
type PairInfo struct {
	Code        string
	Role        string
	Expires     time.Time
	Fingerprint string
	URL         string
}

// Pair creates a single-use pairing code (role "" = squatter_pair_role, ttl 0 = squatter_pair_ttl).
func (s *Squatter) Pair(role string, ttl time.Duration) (PairInfo, error) {
	s.mu.Lock()
	r, cfg := s.run, s.cfg
	s.mu.Unlock()
	if r == nil {
		return PairInfo{}, errors.New("the squatter is not running (/set squatter=on)")
	}
	if role == "" {
		role = cfg.PairRole
	}
	if !ValidRole(role) {
		return PairInfo{}, fmt.Errorf("role must be viewer, operator or admin")
	}
	if ttl <= 0 {
		ttl = cfg.PairTTL
	}
	code, exp, err := r.as.NewPairingRole(ttl, role)
	if err != nil {
		return PairInfo{}, err
	}
	return PairInfo{Code: code, Role: role, Expires: exp, Fingerprint: r.fp, URL: pairURL(cfg, r.addr)}, nil
}

// Lines is the pairing information: the code, its expiry, the address, and one line holding both
// that a client takes pasted.
func (p PairInfo) Lines() []string {
	l := []string{
		fmt.Sprintf("Pairing code:    %s   (role: %s)", p.Code, p.Role),
		fmt.Sprintf("Valid until:     %s (%s, single use)", p.Expires.Format(time.RFC1123), time.Until(p.Expires).Round(time.Second)),
	}
	if p.URL == "" {
		return l
	}
	l = append(l, "Connect to:      "+p.URL)
	u, err := url.Parse(p.URL)
	if err != nil || u.Scheme != "wss" {
		return append(l, "A client pairs over TLS only: set squatter_tls=on, or squatter_public_url to the proxy's wss:// address.")
	}
	at := u.Host
	if u.Port() == "" {
		at += ":443"
	}
	if u.Path != "" && u.Path != "/" && u.Path != "/tfsp" {
		at += u.Path
	}
	return append(l, "Or paste:        "+at+" "+p.Code)
}

// StatusLines is the text of /squatter status.
func (s *Squatter) StatusLines() []string {
	st, e := s.State()
	cfg := s.Config()
	out := []string{"squatter: " + st}
	if e != "" {
		out = append(out, "  error:       "+e)
	}
	if st == StateListening {
		out = append(out, "  listening:   "+s.Addr()+" ("+cfg.Path()+", "+map[bool]string{true: "TLS", false: "plain ws"}[cfg.TLS]+")")
		if fp := s.Fingerprint(); fp != "" {
			out = append(out, "  fingerprint: "+fp)
		}
		out = append(out, "  name:        "+cfg.Name, "  state dir:   "+cfg.Dir)
		if cfg.Address != "" {
			out = append(out, "  address:     "+cfg.publicURL(portOf(s.Addr())))
		}
		if cfg.publicURL(portOf(s.Addr())) == "" {
			out = append(out, "  web client:  cannot pair until /relay address <host[:port]> names this relay")
		}
		out = append(out, fmt.Sprintf("  clients:     %d connected, %d sessions", s.NumPeers(), s.NumSessions()))
	}
	return out
}

// Wait is for tests: it blocks until the listener of the last Apply accepts connections.
func (s *Squatter) Wait(ctx context.Context) error {
	for {
		if a := s.Addr(); a != "" {
			if c, err := net.DialTimeout("tcp", a, 200*time.Millisecond); err == nil {
				c.Close()
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// portFile remembers, per user, the port a squatter that had to leave the default was given.
func portFile(cfg Config) string { return filepath.Join(cfg.Dir, "port") }

// listenPort binds the squatter's port. A port that was asked for is the only one tried. The
// default port is shared by everyone on a machine, so when another account has it (two people
// running the same installed wpmu), the port this user had last time is tried, then any free
// one, and the choice is kept in the user's own state folder so their devices find it again.
func listenPort(cfg Config) (net.Listener, error) {
	host := strings.Trim(cfg.Bind, "[]")
	try := func(port int) (net.Listener, error) {
		return net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	}
	if cfg.PortExplicit || cfg.Port == 0 {
		l, err := try(cfg.Port)
		if err != nil {
			return nil, fmt.Errorf("listen on %s:%d: %w", cfg.Bind, cfg.Port, err)
		}
		return l, nil
	}
	if b, err := os.ReadFile(portFile(cfg)); err == nil {
		if p, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && p > 0 && p < 65536 {
			if l, err := try(p); err == nil {
				return l, nil
			}
		}
	}
	l, err := try(cfg.Port)
	if err == nil {
		_ = os.Remove(portFile(cfg))
		return l, nil
	}
	if !errors.Is(err, syscall.EADDRINUSE) {
		return nil, fmt.Errorf("listen on %s:%d: %w", cfg.Bind, cfg.Port, err)
	}
	l, err2 := try(0)
	if err2 != nil {
		return nil, fmt.Errorf("listen on %s:%d: %w", cfg.Bind, cfg.Port, err)
	}
	if a, ok := l.Addr().(*net.TCPAddr); ok {
		_ = os.WriteFile(portFile(cfg), []byte(strconv.Itoa(a.Port)+"\n"), 0o600)
	}
	return l, nil
}
