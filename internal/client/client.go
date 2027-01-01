// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package client wires the interpreter (the gtfparser engine), the network
// stack and the terminal UI together. Everything runs on the engine Runner's
// goroutine: key bytes, socket events, timers and resizes are posted to it,
// so the UI and the sessions need no locking.
//
// The engine owns tf's state (input buffer, key bindings, status fields,
// history, world database, /limit, /log, ...). The client implements the
// engine's optional host interfaces (WorldHost, SocketHost, MoreHost,
// LimitHost, ...), feeds it (RecordWorldLine, SetMoreState, KeyPressed) and
// draws from it (Input(), StatusRows).
package client

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/waypointmu/waypointmu/widgetset"

	"github.com/waypointmu/waypointmu/debug"
	"github.com/waypointmu/waypointmu/devtools"
	"github.com/waypointmu/waypointmu/diaglog"
	"github.com/waypointmu/waypointmu/fetch"
	"github.com/waypointmu/waypointmu/lang/tf/boot"

	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/gmcp"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/paths"
	"github.com/waypointmu/waypointmu/pkg"
	"github.com/waypointmu/waypointmu/pkg/itemtree"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/waypointmu/remotecontrol"
	"github.com/waypointmu/waypointmu/speech"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/waypointmu/tfe/gtflib"
	"github.com/waypointmu/waypointmu/world"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/online"
	"github.com/waypointmu/wpmu/internal/raster"
	"github.com/waypointmu/wpmu/internal/ui"
)

// Config describes how to run the client.
type Config struct {
	Term    ui.Terminal
	Keys    io.Reader // raw key bytes (nil: no keyboard)
	Resized <-chan struct{}
	Suspend func() // SIGTSTP handler (nil: /suspend warns)
	LibDir  string // directory with the tf library (empty: the embedded copy)
	HomeDir string // default os.UserHomeDir
	// NoUpdateCheck turns off the startup look for a newer gtf (tests, embedding).
	NoUpdateCheck bool
	// DevtoolsRemote is which remote heads may use the debugger (--devtools-remote); "" is off.
	DevtoolsRemote debug.Policy
	// Headless: no terminal and no local head (wpmu --headless); the terminal is a sink.
	Headless bool
	// Buffer keeps every world's scrollback on disk (buffer.go; Main sets it unless --no-buffer).
	Buffer bool
	NoRC   bool // -f: do not load the personal config
	// NoSystemRC skips the administrator's startup files; only root or developer mode may ask for it
	NoSystemRC bool
	// SystemDir and SystemOwner move the administrator's folder and say who may own its files (tests);
	// the defaults are /etc/wpmu and root
	SystemDir   string
	SystemOwner int
	// Mode is the start mode: --safe, --no-stdlib, --no-rc, --no-ext, --stdlib=<path>, and
	// $WPMU_BOOTMODE / $WPMU_STDLIB (boot.go; docs/design/08).
	Mode     boot.Mode
	RCFile   string // -f<file>: load this file instead of the personal config (as tf does)
	NoLogin  bool   // -l
	NoAuto   bool   // -n: no autoconnect
	Quiet    bool   // -q
	Commands []string
	World    string // world (or host port) to connect at startup
	Dialer   Dialer // nil: real network
	// Reader is the command line's say on screen-reader mode: "on" (-s, --reader), "off", "auto" or "" (reader.go)
	Reader string
	// HTTP is the client the package manager downloads with (nil: a default client). Tests give one
	// that never leaves the machine, so an install does not wait for the network.
	HTTP fetch.HTTPClient
	Now  func() time.Time
	// Interactive says whether a human is at the terminal (enables visual).
	Interactive bool
	// ProbeTerminal: Term is a real terminal, so detect what it can do (environment, then a probe of
	// the terminal itself; docs/design/04-widget-display-standard.md, section 10). Off in tests,
	// headless and embedding.
	ProbeTerminal bool

	// Restore, when set, starts the client from the state a /restart left
	// (see LoadRestoration): no library, no rc file, no startup commands or
	// connection; the interpreter, screens and sockets come from the state.
	Restore *Restoration
	// RestartLost is said on the screen of a start that could not use a /restart's state (Main).
	RestartLost string
	// ExePath and Args are what /restart starts again (default: os.Executable
	// and just the path; Main passes os.Args).
	ExePath string
	Args    []string
	// RestartTimeout is how long /restart waits for the new binary to report
	// ready (default 10 s; the WPMU_RESTART_TIMEOUT environment variable
	// overrides it, for tests).
	RestartTimeout time.Duration
	// RestartProbe and RestartExec replace the real rehearsal child and the
	// exec (tests).
	RestartProbe func(ProbeRequest) error
	RestartExec  func(exe string, argv, env []string) error
	// MigrateNote is Main's line about moving ~/.gtf to ~/.wpmu ("" = nothing moved, or not run).
	MigrateNote string
	// PreviousVersion is the wpmu that ran here before this start, "" when none is recorded: with
	// UsedBefore that is 0.4.x or earlier, without it a first start (lastrun.go; set by Main).
	PreviousVersion string
	UsedBefore      bool
	// LibsNote is Main's line about libraries that came with wpmu and could not be installed.
	LibsNote string
	// DiagLog is the diagnostics log (diaglog.go; Main opens it with OpenDiagLog). nil: none.
	DiagLog *diaglog.Log
	// Remote are the --remote-inspect, --remote-act and --remote-port options (remotectl.go).
	Remote remotecontrol.Options
	// Door is set when this client runs in the background and is shown through a doorway, so
	// /detach can let the terminal go (detach.go). SingleWhy says why not.
	Door      Doorway
	SingleWhy string
}

// Client is the application.
type Client struct {
	rdr readerState // screen-reader mode (reader.go)

	scrollOff   bool            // %scroll as last seen (noteScroll)
	mail        mailWatch       // local mail files being watched (mail.go)
	peers       peerRestriction // what paired devices code may do (squatter.go)
	relayMaps   *relayMaps      // the relay lookup maps (relaymaps.go)
	relayDecls  []relayDeclRec  // the accepted /relaymap declarations, for /restart (restart_relaymaps.go)
	progMu      sync.Mutex      // guards prog
	prog        string          // what a package install is doing now, "" when nothing (askbar.go)
	migrateNote string          // a line about moving ~/.gtf to ~/.wpmu, shown after the banner
	// Developer Tools (devtools.go): the hub every tap and bus reports to, the open view, and
	// whether a DevTools evaluation is running (its errors go to its result, not the screen)
	dt           *devtools.Hub
	dtv          *dtView
	dtEvaluating bool
	dbgr         *debugger  // the debug protocol's server, agents and the local session (debugger.go)
	dtFocus      bool       // the DevTools panel has the focus (focus.go), not the world's input
	badges       bool       // the panel numbers are showing (^X ?)
	pmenu        *panelMenu // the panel menu bar (^X m), when open (panelmenu.go)
	badgeGen     int
	cairnNoted   bool // the one-time note that the panel keys come with cairn-gtf was shown (focus.go)
	ctlX         bool // a ^X is held until the next key shows the chord (focuskeys.go)
	escAt        time.Time
	escHeld      bool        // an Esc was pressed at escAt: a second one soon after is Esc Esc (focuskeys.go)
	dtLay        dtLayout    // where the DevTools panel sits (wmode.go), remembered
	hits         []hitRegion // what the mouse can click on screen now (mouse.go)
	dragging     bool        // the panel divider is being dragged
	mouseNoted   bool        // the one-time note on selecting text while the mouse is on
	mousePlain   bool        // mouse reports are on only for the wheel and selection over plain output
	tmux         tmuxState   // what tmux said about its mouse and clipboard (tmuxclip.go)
	dlg          *dialog     // the modal dialog on top, while one is open (dialog.go)
	rcl          recallStore // the attributes of recent styled lines, for /recall (recallattrs.go)
	sel          selState    // wpmu's own text selection (selection.go)
	wmode        *windowMode // window mode, while it is on (wmode.go)
	wmState                  // window management (wmhost.go; 19-window-management.md)
	kbLine       string      // the line the player is submitting at the keyboard (kbline.go)
	guard        inputGuard
	choices      tf.Choices      // what the player let games and packages do (kbline.go)
	heldSaid     map[string]bool // looser values already explained
	cfg          Config
	// experimental vector sprites (/sprite): rendered-cell cache
	spriteCache *raster.Cache
	in          *tfe.Interp
	host        *tf.Host       // the interpreter's host (waypointmu lang/tf); this client implements tf.Client
	opStop      map[int]func() // web requests a script is waiting for (ops.go)
	eh          engineHost     // host plus the several-sockets interfaces: what the interpreter is given (sockets.go)
	run         *engine
	cx          *ctxState        // execution contexts and the line sequencer (contexts.go)
	permSig     string           // the permission settings last applied (scope.go)
	heads       *head.Hub        // the attached displays (heads.go)
	hxPrefix    map[head.ID]bool // a remote display's ^X waiting for its next key (hostdisplays.go)
	ui          *ui.UI
	base        *ui.Screen

	regs         *sessReg        // the session set (registry.go)
	rnMudlet     bool            // worldRenamed: the Lua store found a Mudlet layer to start again
	rnExtra      []storeNote     // worldRenamed: errors a store reports under a label of its own
	speechM      *speech.Manager // speech.go
	emo          emojiState      // emoji.go
	alert        *alertState
	alertSeq     uint64
	alertUntil   time.Time
	completions  map[string]*head.Completions // per world: words scripts suggest or block for Tab (scriptinput.go)
	pkgLayoutSig string                       // the widgets the package layout was last checked against
	snap         snapState                    // the foreground world's widgets as arranged and drawn (snapui.go)
	mui          mudletUI                     // the foreground world's Mudlet windows as last drawn (mudletui.go)
	xworld       string                       // world whose text/event is being processed
	switches     int                          // withWorld calls now on the stack
	fullRestart  bool                         // /restart --full is under way: nothing is carried
	xsock        *Session                     // the session whose text/event is being processed (sockets.go)

	panels        *panelState
	help          *helpData
	helpRest      []string                  // help lines the help pager holds (help.go); nil when it is not waiting
	sq            *squatState               // the squatter daemon (squatter.go); inert unless squatter=on
	bf            bufState                  // the persistent scrollback (buffer.go)
	att           *attachState              // /attach: this wpmu as a head of another engine (attach.go); nil when not attached
	attPairing    bool                      // /attach is proving a pairing code
	sl            scriptLimitsState         // script limits from /set (scriptlimits.go)
	mx            mxpState                  // MXP/Pueblo links and settings (mxp.go)
	term          termState                 // terminal detection and the local head's display record (termdetect.go)
	gm            *gmcp.State               // the engine's GMCP layer (gmcplayer.go)
	gp            gpState                   // GMCP+ (gmcpplus.go)
	imm           immState                  // immersive.go
	isz           inputState                // the input window's height per world (inputsize.go)
	ls            *luaStage                 // Lua and the trigger dispatch after TF (luastage.go); nil until first used
	sc            *scriptState              // the trigger dispatch and /scripts switch Lua and JS share (luastage.go); nil until first used
	pkgs          *mpkg.Manager             // packages (packages.go); nil until first used
	grantsBroken  bool                      // grants.tf could not be read: not written over (grants.go)
	pkgHost       *remote.PkgHost           // packages for attached displays (ext.head pkg, packages.go)
	http          *httpState                // scripts' web requests (http.go); nil until first used
	items         map[string]*itemtree.Tree // each world's item tree, shared by Lua, Mudlet and JS (scriptdata.go)
	cmdAsks       map[string]*cmdAsk        // packages waiting for an answer to add addon commands (addoncmds.go)
	cmdAnswered   map[string]bool           // world + owner -> the player's answer this session
	clip          *osClipboard              // the system clipboard for Mudlet scripts (clipboard.go)
	exts          *mpkg.ExtSwitches         // extension switches (extensions.go)
	js            *jsStage                  // JS (lang/js) and the window manager (jsstage.go); nil until first used
	ws            worldsetState             // per-world settings, /worldset (worldset.go)
	rw            relayWorldsState          // the world list as attached displays know it (relayworlds.go)
	tls           tlsState                  // TLS certificate pins (tlscheck.go)
	mudletOffered map[string]bool           // worlds offered mudlet-lua this session (offerMudletLua)
	mxpOff        atomic.Bool               // always true: MXP is refused (read by the dialer goroutine)
	wheelHold     bool                      // the player scrolled back with the wheel or PgUp: keep it there even with `more` off
	nawsWrap      int                       // the wrap column the games were last told (NAWS); a /set wrapsize that changes it re-sends NAWS
	autoWrap      int                       // the %wrapsize gtf set itself (terminal width less one, following resizes); any other value is the player's (explicitWrap)
	sqWrap        int                       // the explicit wrap width last handed to the squatter (SetWrapSize)
	mouseOn       bool                      // terminal mouse reporting is on
	// squatter plumbing (squatter.go): command output capture for tf.exec, what kind of line is
	// being added to a world screen, and remote sends in progress
	capture                              *[]string
	captureWarn                          bool
	tapGame, gameLine, noTap, remoteSend bool
	inLine                               bool           // a line received from a world is being run through triggers and hooks
	localOnly                            bool           // a note about this wpmu's own terminal or UI is being shown (termNote)
	squatNew                             func(*Session) // set while squatHost.Connect runs: told of each session squatOpen creates
	worldAuthor                          string         // device name while a peer's world edit runs ("" = local)

	keyTimer      *time.Timer
	renderMu      sync.Mutex
	renderPending bool
	busy          busyState                // the busy indicator (busy.go)
	transfers     map[string]*transferView // game package downloads, by world (transfer.go)
	started       time.Time
	done          chan struct{}
	account       *online.Client // Waypoint Online (online.go)
	stopSignIn    func()         // gives up the browser sign-in being waited for (nil: none)
	signIn        *dialog        // the box waiting for a pasted sign-in code
	signInPage    string         // and the address that gives it
	doneOnce      sync.Once
	libFound      pkg.Found
	libShadows    []pkg.Shadow
	libDir        string
	closed        atomic.Bool
	// closeMu orders a dial result against Close: the dial goroutine holds it for reading while it
	// checks closed and posts its result; Close takes it for writing once, after setting closed. So
	// a result is either queued (and then sees closed when it runs) or never posted, and the
	// goroutine closes the connection itself. No connection is left open behind a closed client.
	closeMu sync.RWMutex

	// start-up (boot.go)
	boot         *boot.Boot
	worldsLoaded bool         // the saved worlds were loaded before the startup files (cairn-gtf's step 5)
	artAt        int          // where the startup art goes, above the banner
	asks         []keyAsk     // questions waiting for a one-key answer
	consent      consentState // the package and permission dialogs (consentdlg.go)
	card         installCard  // an install's progress (installcard.go)
	askSeq       int
	startCalled  bool // Start ran: the restore step's work may run
	restoreReady bool // the boot reached its restore step
	restoreRan   bool
	ownStartup   bool // the player's startup files or -c commands are running

	// restart state (restart*.go)
	restarting  bool
	restored    *Restoration
	upg         *upgrade04     // a /restart from wpmu 0.4 under way, until its report (upgrade04.go)
	rc          rcState        // remote control (remotectl.go)
	reconnect   []reconnectRec // sessions the old process could not carry: connect again at Start
	uw          *widgetset.Set // the player's widget definitions and switches (userwidgets.go)
	userScripts []userScript   // what /loadlua and /loadjs loaded, for /restart to load again
	// what the startup files of an upgrade loaded, so that it is not loaded twice
	upgradeScripts []userScript
	pendingAlert   time.Duration // an alert carried over: its remaining time
}

// New builds a client. The interpreter is configured and its library loaded
// (stdlib.tf and the personal config) before New returns.
//
// optionalHookEvents are the TF hook events wpmu fires beyond TinyFugue's own: the protocols' and
// the window system's (focus.go). They are enabled again after /restart loads an interpreter state,
// since a state from an older binary (gtf) carries its own, shorter list.
var optionalHookEvents = []string{"GMCP", "GMCP_LOGIN", "MSDP", "SQUAT_CONNECT", "SQUAT_DISCONNECT", "SQUAT_PAIR",
	"PANEL_FOCUS", "PANEL_OPEN", "PANEL_CLOSE", "PANEL_ATTENTION", "WORLD_RENAMED"}

func New(cfg Config) (*Client, error) {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.HomeDir == "" {
		cfg.HomeDir, _ = os.UserHomeDir()
	}
	migrated := cfg.MigrateNote // Main moves ~/.gtf before it opens the diagnostics log
	if migrated == "" {
		migrated = migrateDataDir(cfg.HomeDir) // ~/.gtf -> ~/.wpmu, before anything reads the data directory
	}
	c := &Client{cfg: cfg, done: make(chan struct{}), started: cfg.Now(), migrateNote: migrated}
	c.consent.arm, c.consent.quiet = consentArm, consentQuiet
	c.gm = c.newGMCP()
	c.ws.book = world.NewBook(world.Options{})
	if nd, ok := cfg.Dialer.(NetDialer); cfg.Dialer == nil || (ok && nd.Env == nil) { // wpmu's own dialer
		c.cfg.Dialer = NetDialer{Without: c.mxpWithout, Tap: c.devtoolsTap}
	}
	c.ui = ui.New(cfg.Term)
	c.base = ui.NewScreen("", 20000)
	c.ui.SetScreen(c.base)
	c.panels = newPanelState()
	c.help = &helpData{}
	c.sq = newSquatState(c)

	c.host = tf.NewHost(c)
	c.eh = engineHost{Host: c.host, c: c}
	// the platform, before any library loads (gtfparser2 SEAM-APP-77): a terminal whose line the
	// engine edits, with windows for /addworld and /listworlds
	in := tfe.New(c.eh, tfe.WithoutEnvironment(), tfe.WithIdentity(identity()),
		tfe.WithPlatform(tfe.Platform{Kind: "terminal", OS: runtime.GOOS, Terminal: os.Getenv("TERM"), Capabilities: []string{"dialogs", "charset_menu"}}))
	c.host.Attach(in)
	c.in = in
	// Screens page exactly when %more is on (tf's default is off), checked as each line arrives:
	// the repaint copies %more to the screens too, but startup output and the -c commands run
	// before the first repaint, and the no-world screen paged then, leaving lines held that
	// morepaused(), moresize(), morescroll() and nactive() reported.
	c.ui.MoreOn = func() bool { v := in.Var("more"); return v == "on" || v == "1" }
	// what /features reports: the capabilities gtf really has (the engine reports only what a client declares)
	for _, f := range []string{"256colors", "IPv6", "MCCPv2", "ssl"} {
		in.SetFeature(f, true)
	}
	in.Warn = func(s string) {
		if c.capture != nil {
			c.captureWarn = true
		}
		c.echoLine("% " + s) // relay-local: the squatter does not forward it (tapKind)
	}
	// %wpmu_front is "tui" (read-only) before the library or any startup file loads, so a file both
	// clients share can tell which one runs it
	tf.SetFront(in, tf.FrontTUI)
	c.run = newEngine(in) // the loop starts at the end of New; work posted before then waits
	c.contextsInit()      // execution contexts (contexts.go), before any script runtime
	c.debugInit()         // before any script loads, so the debugger keeps every source (debugger.go)
	c.newHeads()
	c.termInit()
	in.Input().OnChange = c.scheduleRender
	c.ui.Ed = in.Input()
	in.EnableHookEvents(optionalHookEvents...)
	c.enableControlHook() // the CONTROL hook (control.go)
	c.install()
	c.diagInstall() // the diagnostics log follows %diaglog and keeps the Console's script errors
	c.keyDefaults(in)
	// /lib, /wpask, /wpstate, %wpstate_* (also after a /restart)
	c.newBoot()
	if cfg.Restore == nil || !cfg.Restore.Probe { // the rehearsal child never touches the buffer
		c.bufOpen() // before a /restart's state takes over any connection
	}
	if cfg.Restore != nil {
		if err := c.restore(cfg.Restore); err != nil {
			return nil, fmt.Errorf("restoring after /restart: %w", err)
		}
	} else if err := c.loadLibrary(); err != nil {
		c.echoLine("% " + err.Error())
	}
	c.registerStores()
	c.run.start()
	c.scheduleRender()
	return c, nil
}

// Interp returns the interpreter (for tests; use Do from other goroutines).
func (c *Client) Interp() *tfe.Interp { return c.in }

// UI returns the user interface (tests).
func (c *Client) UI() *ui.UI { return c.ui }

// Do runs f on the client's goroutine and waits.
func (c *Client) Do(f func(*tfe.Interp)) { c.run.Do(f) }

// Post queues f on the client's goroutine.
func (c *Client) Post(f func(*tfe.Interp)) {
	defer func() { recover() }() // posting to a closed runner is a no-op
	c.run.Post(f)
}

// Done is closed when the client has quit.
func (c *Client) Done() <-chan struct{} { return c.done }

// Close stops everything.
//
// The sessions are closed on the engine goroutine, like everything else that touches them. A
// connection that finishes dialling meanwhile posts its result to the loop (connect); that result
// sees closed and closes the new connection instead of starting it, whether it runs before or
// after this, or while run.Close drains the queue.
func (c *Client) Close() {
	c.doneOnce.Do(func() { close(c.done) })
	if c.closed.CompareAndSwap(false, true) {
		c.rcClose()      // before the loop stops: requests wait for it
		c.closeMu.Lock() // a dial result being posted right now is queued before what follows
		c.closeMu.Unlock()
		ran := false
		func() { // the squatter writes status variables: stop it on the engine goroutine
			defer func() { recover() }()
			c.run.Do(func(*tfe.Interp) {
				ran = true
				c.bufSave()
				c.sq.stop()
				c.heads.Close()
				for _, s := range c.order() {
					s.close()
				}
			})
		}()
		if !ran { // the loop is not running: nothing else touches the sessions now
			for _, s := range c.order() {
				s.close()
			}
		}
		c.run.Close() // what is still queued runs now
		c.bufClose()
		if c.js != nil {
			c.js.stores.Close() // the packages' storage, once nothing runs on the loop
		}
	}
}

// setupLibDir finds the standard library's folder (libs.go) and adds it to the interpreter's
// search path. A person's own files of it (~/.wpmu/lib/gtflib/) are looked for before it.
func (c *Client) setupLibDir() error {
	l := newLibs(c.cfg.HomeDir)
	if f, ok := l.Find(needFor(boot.LibID)); ok { // for /override and the start's notes
		c.libFound, c.libShadows = f, l.Shadowed(boot.LibID, f)
	}
	dir := stdLibDir(c.cfg)
	c.libDir = dir
	if dir == "" {
		return nil
	}
	// -L's folder goes first; the library the program carries supplies what it lacks
	search := []string{dir}
	own := filepath.Join(wpmuHome(c.cfg.HomeDir), "lib", gtflib.Name)
	if c.cfg.LibDir == "" {
		search = []string{own, dir}
	} else if d, err := gtflib.Install(wpmuHome(c.cfg.HomeDir)); err == nil {
		search = []string{dir, own, d}
	}
	c.in.SetLibDirs(append(search, c.in.LibDirs()...), dir)
	return nil
}

// setLibVars sets the variables that describe this build and its library
// (after a restart they replace the values of the previous binary).
func (c *Client) setLibVars() {
	if c.libDir != "" {
		c.in.SetVar("TFLIBDIR", c.libDir)
	}
	c.in.SetVar("HOME", c.cfg.HomeDir)
	c.in.SetIdentity(identity()) // %version, %app_version: this binary's, not the previous one's
	if d := gtfLibDir(); d != "" {
		c.in.SetVar("WPMULIBDIR", d)
		c.in.SetVar("GTFLIBDIR", d) // the name scripts used before the rename
	}
}

func (c *Client) loadLibrary() error {
	if err := c.setupLibDir(); err != nil {
		return err
	}
	dir := c.libDir
	c.setLibVars()
	c.in.SetVar("TERM", envOr("TERM", "xterm"))
	c.autoWrap = c.ui.W - 1
	c.in.Exec(fmt.Sprintf("/set wrapsize=%d", c.autoWrap))
	if c.cfg.Interactive {
		c.in.Exec("/set visual=on")
	}
	c.artAt = c.base.SB.Logical() // the startup art goes here, above the banner, once the startup files ran
	c.banner()
	if c.migrateNote != "" {
		c.echoLine(c.migrateNote)
	}
	if c.cfg.LibsNote != "" {
		c.echoLine(c.cfg.LibsNote)
	}
	if dir != "" && c.cfg.LibDir == "" {
		for _, l := range checkLibs(c.cfg.HomeDir) {
			c.echoLine(l)
		}
	}
	// TF is the boot layer (boot.go): cairn-gtf.tf loads gtflib, wpmu's own
	// scripts, the saved worlds and the startup files; without it the same steps run in the fixed
	// order (gtflib's stdlib.tf, wpmu-lib, WORLDFILE, the startup files, gtf_startup)
	c.startBoot()
	return nil
}

// setWorldFile makes the world list both WaypointMU clients share, worlds.tf in the data folder,
// TinyFugue's WORLDFILE (which /saveworld writes and wpmu loads at start, gtflib/wpmu/startup.tf).
// It runs after the library, which defines WORLDFILE as ~/tiny.world, and before the startup files,
// which can define it again. A user who has a ~/tiny.world and no worlds.tf yet keeps ~/tiny.world:
// nothing is moved.
func (c *Client) setWorldFile() {
	shared := filepath.Join(wpmuHome(c.cfg.HomeDir), "worlds.tf")
	if fileMissing(shared) && c.cfg.HomeDir != "" && !fileMissing(filepath.Join(c.cfg.HomeDir, "tiny.world")) {
		return
	}
	// forward slashes: a macro body treats "\" as an escape (Windows accepts "/" in paths)
	if c.in.FindMacro("WORLDFILE") == nil { // no TinyFugue library
		c.in.Exec("/def -i WORLDFILE=" + filepath.ToSlash(shared))
		return
	}
	// /undef and /def -i: the library's macro is invisible (/def -i) too, so nothing shows in /list, and
	// /edit would print "% Redefined macro WORLDFILE" at every start
	c.in.Exec("/undef WORLDFILE")
	c.in.Exec("/def -i WORLDFILE=" + filepath.ToSlash(shared))
}

// runStartupMacro runs the gtf_startup macro (gtflib/gtf/startup.tf) if it is still defined: gtf's own startup steps, written in the language so a
// personal config can change or remove them. It runs after the personal config; -f skips it together with the config.
//
// It says whether the world file exists (the macro's argument: 0 or 1), since a /tfopen of a missing file is an
// error the player would see on every start of a fresh install, before any world was saved.
func (c *Client) runStartupMacro() {
	have := "0"
	if p := worldFilePath(c); p != "" && fileExists(p) {
		have = "1"
	}
	c.in.Exec("/if ( ismacro(\"gtf_startup\") ) /gtf_startup " + have + "%; /endif")
}

func (c *Client) banner() {
	if c.cfg.Quiet {
		return
	}
	for _, l := range []string{
		VersionLine() + ", a TinyFugue-compatible client",
		CopyrightLine(),
		"Type `/help copyright' for more information.",
		"+gmcp +msdp +mssp +mccp +tls +layouts",
		"Type `/help', `/help topics', or `/help intro' for help.",
		"Type `/quit' to quit wpmu.",
		"",
	} {
		c.echoLine(l)
	}
}

// existingRC are the files of a startup slot that run: with All every one that exists, else the
// first.
func existingRC(rc paths.RC) []string {
	var out []string
	for _, p := range rc.Paths {
		if _, err := os.Stat(p); err == nil {
			out = append(out, p)
			if !rc.All {
				break
			}
		}
	}
	return out
}

func (c *Client) loadFile(path string) {
	c.echoLine("% Loading commands from " + path + ".")
	if err := c.in.LoadFile(path); err != nil {
		c.echoLine("% " + err.Error())
	}
}

// loadSystemRC runs the administrator's startup files (/etc/wpmu/common.rc, then tui.rc;
// %ProgramData%\WaypointMU on Windows), which come before everything of the user's. They run
// whatever the user's own start options say (-f, --no-rc, --safe): an administrator's /restrict
// there stays in force, since a restriction can be raised but never lowered. Only root, or
// developer mode, may skip them (--no-system-rc). A file anyone but root could have changed is
// not run, and says so.
func (c *Client) loadSystemRC() {
	if c.cfg.NoSystemRC {
		return
	}
	for _, rc := range c.rcFiles() {
		if !rc.System() {
			continue
		}
		for _, p := range existingRC(rc) {
			if err := paths.SafeSystemFileOwnedBy(p, c.cfg.SystemOwner); err != nil {
				c.echoLine("% " + p + " is not run: " + err.Error() + ".")
				continue
			}
			c.loadFile(p)
		}
	}
}

// loadRC loads the user's startup files in the order paths.RCFilesFor gives: TinyFugue's own
// first, exactly as tf looks for it (the first of ~/.tfrc, ~/tfrc, ./.tfrc, ./tfrc; on Windows the
// home ones are in %USERPROFILE%), then the startup files both WaypointMU clients share
// (~/.wpmurc and ~/.wpmu/common.rc; on Windows in the data folder), then wpmu's own
// (~/.wpmu/tui.rc). A ~/.gtfrc from before the rename is read in place of the shared files, with a
// note, while there are none. When there is nothing, ~/.wpmurc is created as a commented starter
// (examples only, so it changes nothing) and loaded.
func (c *Client) loadRC() {
	for _, rc := range c.rcFiles() {
		if rc.System() {
			continue
		}
		files := existingRC(rc)
		if rc.Starter == "shared" && len(files) == 0 && c.cfg.HomeDir != "" {
			own, old := rc.Paths[0], filepath.Join(c.cfg.HomeDir, ".gtfrc")
			if _, err := os.Stat(old); err == nil {
				c.loadFile(old)
				c.echoLine("% " + old + " is from before wpmu became wpmu; rename it to " + own + ".")
			} else if writeStarter(own, rc.Starter) {
				c.echoLine("% Created " + own + ", the startup file wpmu and the WaypointMU Client share (examples only, in comments).")
				c.loadFile(own)
			}
			continue
		}
		for _, p := range files {
			c.loadFile(p)
		}
	}
}

// writeStarter creates the commented starter of a startup file at path (its folder too); false
// when it cannot.
func writeStarter(path, kind string) bool {
	if kind == "" {
		return false
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return false
	}
	_, err = f.WriteString(paths.Starter(kind))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err == nil
}

// Start begins event processing (keys, resizes, startup connection and
// commands). It returns immediately; wait on Done.
func (c *Client) Start() {
	c.rcStart()                                      // remotectl.go: before any connection
	c.Post(func(*tfe.Interp) { c.installShipped() }) // packages.go: the standard widgets
	c.Post(func(*tfe.Interp) { c.retiredOverrideNote() })
	if c.restored != nil {
		c.startRestored()
		c.Post(func(*tfe.Interp) {
			c.squatCheck()
			c.bufLimits()
			c.scriptLimitsCheck()
			c.permSettingsCheck() // speech_packages (scope.go)
			c.termCheck()
			c.cairnAfterRestore()
			c.upgradeReport()
			c.afterTask()
		}) // the restored variables say whether to listen
	} else {
		c.Post(func(in *tfe.Interp) {
			// the -c commands and the world named on the command line belong to the boot's restore
			// step (boot.go): they run here when start-up has reached it, else when it does
			c.startCalled = true
			if c.cfg.RestartLost != "" {
				c.echoLine("% " + c.cfg.RestartLost)
			}
			if c.restoreReady {
				c.runStartCommands(in)
			}
			c.squatCheck() // the rc file and -c commands have set the squatter variables by now
			c.scriptLimitsCheck()
			c.permSettingsCheck() // speech_packages (scope.go)
			c.termCheck()
			if c.restoreReady {
				c.restoreRan = true
				if w := c.cfg.World; w != "" && !c.cfg.NoAuto {
					in.Exec("/connect " + w)
				}
			}
			c.afterTask()
		})
	}
	if c.cfg.Keys != nil {
		go c.readKeys()
	}
	if c.cfg.Resized != nil {
		go func() {
			for range c.cfg.Resized {
				c.Post(func(*tfe.Interp) { c.onResize(); c.afterTask() })
			}
		}()
	}
	go c.clockLoop()
	go c.pollLoop()
	if c.sq != nil {
		go c.accountLoop()
	}
}

// pollLoop notices panel bindings changed by timer-driven script work (/repeat,
// /at, triggers fired from timers), which run on the engine's runner without
// passing through afterTask. It does nothing unless a layout is active.
func (c *Client) pollLoop() {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-t.C:
			c.Post(func(*tfe.Interp) {
				c.in.PollVars() // variable hooks, and %wpmu_front kept read-only after timer work
				if c.boot != nil {
					c.boot.Poll() // the ledger, when the other client changed it
				}
				c.pollPanels()
				c.squatCheck()
				c.scriptLimitsCheck()
				c.permSettingsCheck() // speech_packages (scope.go)
				c.termCheck()
			})
		}
	}
}

// pollPanels re-checks the active layout's variable bindings and repaints when
// one changed.
func (c *Client) pollPanels() {
	if c.panels.current(c) == nil {
		return
	}
	c.checkLayoutDeps()
	// nothing to repaint while no terminal takes it: getting one back redraws (detach.go).
	// Headless and reader mode have other things that ride on a repaint.
	if c.shown() || c.cfg.Headless || c.readerOn() {
		c.scheduleRender()
	}
}

func (c *Client) clockLoop() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	last := ""
	for {
		select {
		case <-c.done:
			return
		case now := <-t.C:
			cur := now.Format("15:04")
			if cur != last {
				last = cur
				c.Post(func(*tfe.Interp) { c.scheduleRender() })
			}
		}
	}
}

func (c *Client) readKeys() {
	buf := make([]byte, 4096)
	for {
		n, err := c.cfg.Keys.Read(buf)
		if n > 0 && c.stopKey(buf[:n]) { // Ctrl-\ while a script holds the loop (debugger.go)
			n = 0
		}
		if n > 0 {
			b := append([]byte(nil), buf[:n]...)
			c.Post(func(in *tfe.Interp) {
				if s := c.termFilter(string(b)); s != "" {
					c.keyboardKeys(s) // the real keyboard (kbline.go)
				}
				c.afterTask()
			})
		}
		if err != nil {
			c.Post(func(in *tfe.Interp) { c.quit() })
			return
		}
	}
}

func (c *Client) onResize() {
	oldW := c.ui.W
	c.ui.Resize()
	c.pickerRefresh() // the emoji picker stays centred (emojipick.go)
	// tf (tty.c): wrapsize follows the width
	ws := atoi(c.in.Var("wrapsize"), oldW-1)
	nw := c.ui.W - (oldW - ws)
	if nw < 1 {
		nw = max(c.ui.W-1, 1)
	}
	if ws == c.autoWrap { // still the width gtf follows by itself; a width the player chose keeps its offset but stays theirs
		c.autoWrap = nw
	}
	c.in.Exec(fmt.Sprintf("/set wrapsize=%d", nw))
	if !(c.sq != nil && c.sq.active() && c.sq.sq.LocalResized(c.ui.W, c.ui.H)) {
		// squatter_naws=local (or no squatter): the game is told the size of this terminal at once; with
		// the other policies the squatter decides, debounced (squatter.go, naws.go)
		for _, s := range c.order() {
			s.resize(c.wrapCols(), c.ui.H)
		}
	}
	c.in.FireHook("RESIZE", fmt.Sprintf("%d %d", c.ui.W, c.ui.H))
	c.mudletResized()
	c.termResize()
}

func (c *Client) quit() {
	c.doneOnce.Do(func() { close(c.done) })
}

// afterTask is called at the end of every unit of work on the client
// goroutine: it notices quit, and schedules a repaint.
func (c *Client) afterTask() {
	if c.in.Quit {
		c.quit()
		return
	}
	c.in.PollVars() // variable hooks: a /set of the read-only %wpmu_front is undone here
	c.squatCheck()
	c.bufLimits()
	c.scriptLimitsCheck()
	c.permSettingsCheck() // speech_packages (scope.go)
	c.termCheck()
	c.checkLayoutDeps()
	c.scheduleRender()
}

// scheduleRender coalesces repaints: the screen is redrawn a few ms after
// the last change so bursts of output cost one repaint.
func (c *Client) scheduleRender() {
	if c.run == nil || !c.run.started.Load() { // still in New: the first repaint comes after start
		return
	}
	c.renderMu.Lock()
	if c.renderPending {
		c.renderMu.Unlock()
		return
	}
	c.renderPending = true
	c.renderMu.Unlock()
	time.AfterFunc(6*time.Millisecond, func() {
		defer func() { recover() }() // the runner may have been closed meanwhile
		select {
		case <-c.done:
			return
		default:
		}
		c.run.Post(func(*tfe.Interp) { c.Render() })
	})
}

// Render repaints now (on the client goroutine).
func (c *Client) Render() {
	c.renderMu.Lock()
	c.renderPending = false
	c.renderMu.Unlock()
	c.consentSync() // a waiting package or permission question's dialog (consentdlg.go)
	c.syncUI()
	c.ui.Render()
}

// Flush performs any pending repaint synchronously (for tests).
func (c *Client) Flush() { c.Do(func(*tfe.Interp) { c.checkLayoutDeps(); c.Render() }) }

// syncUI copies interpreter state that affects the display into the UI.
func (c *Client) syncUI() {
	// each frame starts with no drawn screen; the layers below draw one and ask for mouse reports
	c.ui.Surf, c.mouseWant = nil, false
	c.gpSyncSurface() // GMCP+ (gmcpplusscr.go)
	c.snapSyncSurface()
	c.mudletSyncSurface()
	c.gpDrawPicker() // over everything they drew (widgetmenu.go)
	if c.askNotice() != nil {
		c.mouseWant = true // its buttons (askbar.go)
	}
	c.devtoolsSyncSurface()
	c.gpMouseRegions()
	c.askSyncSurface()
	c.cardSyncSurface()
	c.drawBadges()
	c.drawPanelMenu()
	if t := c.terminalName(); c.in.Var("gtf_terminal") != t {
		c.in.SetVar("gtf_terminal", t) // read-only: what wpmu knows of the terminal
	}
	c.readerSync()
	in := c.in
	u := c.ui
	ts := in.TermSettings()
	u.SetVisual(ts.Visual && !c.readerOn())
	if n := c.inputSize(ts.Isize); n >= 1 { // per world (inputsize.go)
		u.ISize = min(n, max(u.H-3, 1))
	}
	u.StatH = min(max(ts.StatusHeight, 0), max(u.H-u.ISize-1, 0)) // tf's %status_height: any number of rows that leaves room for text
	u.ClearDone = c.in.Var("cleardone") == "on"
	u.ClearFull = c.in.Var("clearfull") == "on"
	u.Wrap.Wrap = ts.Wrap
	u.Wrap.Size = ts.WrapSize
	u.Wrap.Space = ts.WrapSpace
	u.Wrap.Punct = ts.WrapPunct
	c.wrapChanged()
	for _, s := range c.screens() {
		s.More = ts.More
		if !ts.More && s.Paused && !(c.wheelHold && s == c.ui.Scr) {
			s.Flush(u.Winlines())
		}
		if c.wheelHold && s == c.ui.Scr && !s.Paused {
			c.wheelHold = false // back at the live bottom
		}
	}
	if c.fg() != nil {
		u.Hidden = !c.localEchoOf(c.fg())
		u.Prompt = c.fg().prompt
		u.PromptCells = c.fg().promptCells
	} else {
		u.Hidden = false
		u.Prompt = ""
		u.PromptCells = nil
	}
	u.Contrast = c.contrast()
	u.Busy = c.busyLine()
	cells := c.statusCells(u.W)
	c.transferStatus(cells)
	c.applyAlert(cells)
	if !c.snapDrawn() {
		c.focusStatus(cells)
	}
	c.snapStatus(cells)
	c.windowModeStatusRow(cells)
	c.focusCursor(u)
	u.SetStatus(c.rcMarker(u, c.controlMarker(u, cells)))
	u.Layout = c.panels.current(c)
	u.Resolver = c.panels
	c.feedMoreState()
}

func (c *Client) screens() []*ui.Screen {
	out := []*ui.Screen{c.base}
	for _, s := range c.order() {
		out = append(out, s.scr)
	}
	return out
}

// feedMoreState tells the engine each world's paging state (nactive(), the
// @more status field and moresize() read it). It runs on every repaint, and
// SetMoreState notifies "status", which schedules a repaint (Notify): so a
// state is sent only when it changed, or every frame would schedule the next
// and an idle client would repaint ~150 times a second.
func (c *Client) feedMoreState() {
	for _, s := range c.order() {
		st := tfe.MoreState{Paused: s.scr.Paused, Back: s.scr.Held(), New: s.scr.Held(), Above: max(s.scr.Vis()-c.ui.Winlines(), 0)}
		st.BackFiltered, st.NewFiltered = st.Back, st.New
		st.Active = s != c.fg() && s.scr.Unseen > 0
		if s.moreFedName == s.sockKey() && s.moreFed == st {
			continue
		}
		s.moreFed, s.moreFedName = st, s.sockKey()
		c.in.SetMoreState(s.sockKey(), st)
	}
}

func atoi(s string, def int) int {
	n := 0
	neg := false
	if s == "" {
		return def
	}
	for i, ch := range s {
		if i == 0 && ch == '-' {
			neg = true
			continue
		}
		if ch < '0' || ch > '9' {
			return def
		}
		n = n*10 + int(ch-'0')
	}
	if neg {
		n = -n
	}
	return n
}

// statusCells renders the engine's status rows (attributes apply to field
// values only, as in tf).
func (c *Client) statusCells(w int) [][]layout.Cell {
	rows := c.in.StatusRows(w)
	out := make([][]layout.Cell, len(rows))
	for i, r := range rows {
		var base layout.Attr
		if a, err := c.in.ParseAttrs(r.Attrs); err == nil {
			base = toLayout(a, base)
		}
		cells := ui.PlainCells(r.Text, base)
		// field attributes apply to the value runes only
		col := 0
		for _, sp := range r.Spans {
			if sp.Attrs != "" && sp.ValueLen > 0 {
				if a, err := c.in.ParseAttrs(sp.Attrs); err == nil {
					for k := 0; k < sp.ValueLen && sp.Col+sp.ValueStart+k < len(cells); k++ {
						idx := sp.Col + sp.ValueStart + k
						cells[idx].A = toLayout(a, cells[idx].A)
					}
				}
			}
			col = sp.Col + sp.Width
		}
		_ = col
		out[i] = cells
	}
	return out
}

// screenFor is where output for the interpreter's current context goes.
func (c *Client) screenFor() *ui.Screen {
	if cw := c.CurrentWorld(); cw != "" {
		if s := c.sess(cw); s != nil {
			return s.scr
		}
	}
	if c.fg() != nil {
		return c.fg().scr
	}
	return c.base
}

// echoWorld is echoLine on world's own screen, where it has one: a script's message belongs to its
// world, not to whichever is in front when it runs.
func (c *Client) echoWorld(world, text string) {
	if s := c.sess(world); world != "" && s != nil {
		c.echoTo(s.scr, "", text)
		return
	}
	c.echoLine(text)
}

func (c *Client) echoLine(text string) {
	c.echoTo(c.screenFor(), "", text)
}

func (c *Client) echoTo(scr *ui.Screen, attrs, text string) {
	for ln := range strings.SplitSeq(strings.TrimRight(text, "\n"), "\n") {
		if c.upg != nil {
			c.upg.note(ln)
		}
		var cells []layout.Cell
		if c.rcl.active > 0 && attrs == "" {
			cells = c.recallCells(ln) // a line /recall prints: with the recalled line's attributes (recallattrs.go)
		} else {
			cells = c.attrsCells(ln, attrs)
		}
		if c.addLine(scr, cells) {
			continue
		}
		c.recallKeep(cells)
		if scr == c.base || scr == c.fgScreen() {
			c.in.RecordLocalLine(ln)
		}
	}
	c.scheduleRender()
}

func (c *Client) fgScreen() *ui.Screen {
	if c.fg() != nil {
		return c.fg().scr
	}
	return c.base
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func fileMissing(p string) bool { _, err := os.Stat(p); return err != nil }
