// SPDX-License-Identifier: GPL-3.0-or-later

package client

// gmcpplus.go wires GMCP+ (waypointmu gplus) to wpmu's connections: the GNext handshake on each
// world's GMCP, the packages a game offers (asked in the output), their scripts' gnext object,
// and one presentation per connection, which gmcpplusscr.go draws. Sessions are keyed by world
// name, as the GMCP layer's are. Settings (/set, or /worldset for the first two):
//
//	gmcpplus               on (default) or off: announce GNext to games
//	gmcpplus_packages      ask (default), never or automatic: the packages a game offers
//	gmcpplus_signed        on (default) or off: install what the game signed without asking
//	gmcpplus_view          immersive (default) or widgets: for a place not chosen for before
//	gmcpplus_look          auto (default) or a look's name
//	gmcpplus_textport      auto (default), left, right or stacked
//	gmcpplus_textport_size large (default), balanced or compact: what the text always keeps
//	gmcpplus_textport_cols 80 (60 to 120): the text beside a screen
//	gmcpplus_motion        on (default) or off
//	gmcpplus_bell          off (default) or on: ring for a game's alerts
//	gmcpplus_key_screen    F4 (hide or show the screen or widgets), gmcpplus_key_focus Tab

import (
	"cmp"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/gmcp/gnext"
	"github.com/waypointmu/waypointmu/gmcp/gnext/mux"
	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/lang/tf/boot"
	"github.com/waypointmu/waypointmu/perm"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/waypointmu/ui/mudart"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
)

// gpState is the client's GMCP+ side.
type gpState struct {
	bell       bool      // gmcpplus_bell as last passed on
	belled     time.Time // when GNext.Sound last rang
	gnext      *gnext.Client
	client     *gplus.Client // nil until a game turns GMCP on
	relay      *mux.Mux      // this wpmu's connections as shared with displays (gmcpplusrelay.go)
	relayTicks bool          // its Tick is on the loop
	ticks      bool
	dev        *bool // developer mode, as last read
	caps       string
	mode       string
	look       string
	active     bool // the screen drawn this frame is ours
	picker     *gpPicker
	keys       *bool // whether titles show the widgets' keys, as last read (widgetkeys.go)
	cols       int   // the width the screen was last laid out for (0: the terminal's)
	// whether each world's screen or widgets are hidden, kept across its connections (3.2.13, rule 8)
	kept map[string]bool
}

// gpView is one connection's presentation.
type gpView struct {
	offSound func() // ends gpSoundListen
	world    *gplus.World
	model    *gplus.Model
	dirty    bool
	state    *gpcell.State
	pix      *gpcell.Pixels // gmcpplus_pix.go
	result   gpcell.Result
	last     gpcell.Result // as drawn, to show again while nothing changes
	key      string        // what last was drawn from
	took     time.Duration // drawing it
	clock    int64         // the time moving drawings show
	slow     bool          // it was said that a screen takes too long
	retries  int           // frames drawn again for what did not fit
	focus    bool          // the keyboard is on the screen
	off      bool          // the player hid the screen or widgets
	anim     time.Time
	animFor  time.Duration
	next     time.Time // of a moving drawing's frames
	raised   bool      // as the screen last had it
	art      map[string]*mudart.Doc
	imgs     map[string]image.Image // raster pictures a drawing names, read once
	vs       *viewscreenFeed        // the pictures of the screen's viewscreens (viewscreen.go)
	versions map[string]string      // package -> the release presented
	removed  *gpRemoved             // for /widget undo
	// the game's packages that were not installed: the last reason, and that it was explained
	refusal     string
	refusalSaid bool
}

// gnextClient is the GNext protocol on the client's GMCP layer, made before any script runtime.
func (c *Client) gnextClient() *gnext.Client {
	if c.gp.gnext == nil {
		c.gp.gnext = gnext.New(c.gm, gplus.GNextOptions(c.gpCaps(), gnext.Options{
			// room for a large command catalogue or document (the default is 16 KiB)
			MaxBody: 1 << 18,
			Show: func(session, notice string) {
				if text := gpcell.Clean(notice); text != "" {
					c.gpSay(session, "% "+text)
				}
			},
			OnError: func(session string, err error) {
				c.devtoolsLog("", "warn", "gmcp+", session, gpcell.Clean(err.Error()))
			},
		}))
	}
	return c.gp.gnext
}

func (c *Client) gpCaps() gplus.Caps {
	colour := "truecolor"
	switch {
	case c.asciiOnly() && c.ui.Depth >= layout.Depth16:
		// no UTF-8: no art either, so a pack's layout for plain terminals is the one to use
		colour = "ansi16"
	case c.ui.Depth <= layout.DepthMono:
		colour = "mono"
	case c.ui.Depth < layout.Depth256:
		colour = "ansi16"
	case c.ui.Depth < layout.DepthTrue:
		colour = "ansi256"
	}
	features := slices.Clone(gplus.BaseFeatures)
	if c.ui.Depth < layout.Depth256 || c.asciiOnly() {
		// no character art: package widgets take their fallbacks
		features = slices.DeleteFunc(features, func(f string) bool { return f == "widgetdefs" })
	}
	caps := gplus.Caps{Client: WireName, Surface: gplus.Terminal, Classes: []string{"cell", "text"}, Colour: colour,
		Cols: cmp.Or(c.gp.cols, c.ui.W), Features: features, ReducedMotion: !c.gpMotion()}
	if c.ui.Depth >= layout.Depth256 && !c.asciiOnly() {
		// the art is painted in sub-cell pixels, so what is anchored on it is placed there, and the
		// viewscreen's 3D view is a picture painted into its place (viewscreen.go)
		caps.Anchored, caps.Widgets = true, []string{"viewscreen"}
	}
	return caps
}

func (c *Client) gpVar(name string) string { return strings.ToLower(strings.TrimSpace(c.in.Var(name))) }

func (c *Client) gpWorldVar(world, name string) string {
	if v, ok := c.ws.book.Setting(world, name); ok && strings.TrimSpace(v) != "" {
		return strings.ToLower(strings.TrimSpace(v))
	}
	return c.gpVar(name)
}

func (c *Client) gpMotion() bool {
	switch c.gpVar("gmcpplus_motion") {
	case "off", "0", "no", "false":
		return false
	}
	return true
}

func (c *Client) gpEnabled(world string) bool {
	switch c.gpWorldVar(world, "gmcpplus") {
	case "off", "0", "no", "false":
		return false
	}
	return true
}

// gpClient is the presentation engine, made when first needed.
func (c *Client) gpClient() *gplus.Client {
	if c.gp.client != nil {
		return c.gp.client
	}
	caps := c.gpCaps()
	c.gp.client = gplus.NewClient(gplus.ClientOptions{
		Engine: gplus.Options{Caps: caps, DataDir: wpmuHome(c.cfg.HomeDir), LayoutMode: c.gpVar("gmcpplus_view"),
			Look: c.gpVar("gmcpplus_look"), Viewed: c.diag().View},
		GNext: c.gnextClient(), GMCP: c.gm, Packages: c.pkgManager(), Asker: gpAsker{c},
		Policy: func(world string) perm.PushPolicy { return c.gpPolicy(c.tfWorld(world)) },
		Show: func(session, text string) {
			if s := c.sess(session); s != nil && s.gpv != nil &&
				(strings.Contains(text, " "+mpkg.OfferRefused+": ") || strings.Contains(text, " "+mpkg.OfferFailed+": ")) {
				s.gpv.refusal = text // why, for gpNotInstalled
			}
			c.gpSay(session, text)
		},
		Relayed: func(session string) bool {
			s := c.sess(session)
			return s != nil && s.remote != nil
		},
		// a headless wpmu installs nothing a game offers: its displays do
		NoOffers:   func(string) bool { return c.cfg.Headless },
		PlayerSend: c.gpPlayerSend,
		SendLine:   func(session, text string) { c.Send(session, text) },
		Sound:      func(_ string, ref gplus.SoundRef) { c.gpBell(ref.Cue) },
		// runs inside the engine: only note it
		Changed: func(session string) {
			if s := c.sess(session); s != nil && s.gpv != nil {
				s.gpv.dirty = true
				c.scheduleRender()
			}
		},
	})
	c.gp.caps, c.gp.mode, c.gp.look = gpCapsKey(caps), c.gpVar("gmcpplus_view"), c.gpVar("gmcpplus_look")
	c.gp.bell = c.gpBellOn()
	return c.gp.client
}

func gpCapsKey(c gplus.Caps) string {
	return c.Colour + " " + strconv.Itoa(c.Cols) + " " + strings.Join(c.Features, ",") + " " + strconv.FormatBool(c.ReducedMotion) +
		" " + strings.Join(c.Widgets, ",") + " " + strconv.FormatBool(c.Anchored)
}

// gpSettings passes changed settings and the terminal's size on.
func (c *Client) gpSettings() {
	if c.gp.client == nil {
		return
	}
	if caps := c.gpCaps(); gpCapsKey(caps) != c.gp.caps {
		c.gp.caps = gpCapsKey(caps)
		c.gp.client.SetCaps(caps)
	}
	if v := c.gpVar("gmcpplus_view"); v != c.gp.mode {
		c.gp.mode = v
		c.gp.client.SetLayoutMode(v)
	}
	if v := c.gpVar("gmcpplus_look"); v != c.gp.look {
		c.gp.look = v
		c.gp.client.SetLook(v)
	}
	if on := c.gpBellOn(); on != c.gp.bell {
		c.gp.bell = on
		for _, s := range c.order() {
			if s.gpv != nil {
				c.gpSoundAsk(s, s.scriptWorld())
			}
		}
	}
}

// gpSay puts a line of the client's own in a world's window. The text may come from a game or a
// package: only its printable characters are shown.
func (c *Client) gpSay(session, text string) {
	scr := c.screenFor()
	if s := c.sess(session); s != nil {
		scr = s.scr
	}
	c.echoTo(scr, "", gpcell.Clean(text))
}

func (c *Client) gpPolicy(world string) perm.PushPolicy {
	if p, err := perm.ParsePushPolicy(c.guardedSetting(world, "gmcpplus_packages")); err == nil {
		return p
	}
	return perm.PushAsk
}

// gpAsker asks about a game's packages with a one-key question in the output, kept above the input
// line until answered (askbar.go). Keys answer only while the input line is empty, and Enter means
// no; /package yes|no and the bar's buttons answer too.
type gpAsker struct{ c *Client }

func (a gpAsker) Confirm(con mpkg.Consent, answer func(bool)) {
	c := a.c
	title := strings.TrimSuffix(gpcell.Clean(con.Title), "?") // the question adds its own mark
	if con.World != "" {
		title = gpcell.Clean(con.World) + ": " + title
	}
	var details []string
	if con.Warn != "" {
		details = append(details, "WARNING: "+gpcell.Clean(con.Warn))
	}
	for _, l := range con.Lines[:min(len(con.Lines), 24)] {
		details = append(details, gpcell.Clean(l))
	}
	if c.cfg.Headless {
		c.echoLine("% " + title + " Refused: nobody can answer a headless wpmu.")
		answer(false)
		return
	}
	yes, no := "install", "don't install"
	if con.Yes != "" {
		yes = gpcell.Clean(con.Yes)
	}
	if con.No != "" {
		no = gpcell.Clean(con.No)
	}
	text := "Install it?"
	if con.Question == mpkg.QuestionTrustGame {
		text = "Run its code?"
	}
	c.enqueueAsk(keyAsk{q: boot.Question{Title: title, Details: details, Text: text},
		choices: []keyChoice{{'y', yes, func() { answer(true) }}, {'n', no, func() { answer(false) }}}, def: 'n',
		idle: true, pkg: true, world: con.World, wait: waitText(con), con: &con})
}

// gpOption follows telnet option 201 of a world: called before GMCP is enabled, so the first
// Core.Supports.Set names GNext. An attached world's GMCP is its relay's: gmcpplusrelay.go
// presents its GMCP+ here.
func (c *Client) gpOption(s *Session, on bool) {
	name := s.World.Name
	if s.remote != nil {
		return
	}
	if !on {
		if s.gpv != nil {
			c.gnextClient().Reset(name)
			s.gpv.world.Disconnected()
		}
		return
	}
	if !c.gpEnabled(name) || s.gpv != nil || !c.gpLocalScreen(name) {
		return
	}
	host, port, ok := gpAddr(s)
	if !ok {
		return
	}
	// the origin is the address the player's world names, never anything the game says
	c.gpPresent(s, name, host, port)
}

// gpPresent starts presenting a connection's GNext session; name keys it, host and port are the
// game's origin.
func (c *Client) gpPresent(s *Session, name, host string, port int) {
	gp := c.gpClient()
	gn := c.gnextClient()
	w, err := gp.Attach(name, name, host, port)
	if err != nil {
		c.gpSay(name, "% GMCP+: "+err.Error())
		return
	}
	if err := gn.Attach(name); err != nil {
		gp.Detach(name)
		c.gpSay(name, "% GMCP+: "+err.Error())
		return
	}
	s.gpv = &gpView{world: w, dirty: true, state: gpcell.NewState(), art: map[string]*mudart.Doc{}, imgs: map[string]image.Image{}, versions: map[string]string{}}
	s.gpv.off = c.gp.kept[name]
	c.gpSoundListen(s, name)
	if err := w.ChoicesError(); err != nil {
		c.gpSay(name, "% GMCP+: "+err.Error())
	}
	if !c.gp.ticks {
		c.gp.ticks = true
		c.run.loop.Every(250*time.Millisecond, gn.Tick)
	}
}

// gpClose ends a connection's presentation. The listeners of running scripts stay for the next
// connection of the world.
func (c *Client) gpClose(s *Session) {
	if s.remote == nil && s.dead() && c.gp.relay != nil {
		c.gp.relay.Drop(s.World.Name) // the connection ended: the displays' screens go with it
	}
	if s.gpv == nil {
		return
	}
	name := s.scriptWorld()
	if c.gp.kept == nil {
		c.gp.kept = map[string]bool{}
	}
	c.gp.kept[name] = s.gpv.off
	s.gpv.offSound()
	s.gpv.vs.close()
	c.gp.client.Detach(name)
	c.gnextClient().Suspend(name)
	s.gpv = nil
	if c.gp.picker != nil && c.gp.picker.s == s {
		c.gpClosePicker()
	}
}

// gpRename follows a world renamed while connected.
func (c *Client) gpRename(old, name string) {
	var err error
	if c.gp.client != nil {
		err = c.gp.client.Rename(old, name)
	} else {
		err = gplus.New(gplus.Options{DataDir: wpmuHome(c.cfg.HomeDir)}).Rename(old, name)
	}
	c.gnextClient().Rename(old, name)
	if c.gp.relay != nil {
		c.gp.relay.Rename(old, name)
	}
	if err != nil {
		c.echoLine("% widget choices: " + err.Error())
	}
}

// gpPackagesChanged follows an install, a removal or a switch of a world's packages. It runs
// after the caller, which may be the presentation itself.
func (c *Client) gpPackagesChanged() {
	c.gp.dev = nil
	if c.gp.client == nil {
		return
	}
	c.run.loop.Post(srcEngine, func() {
		for _, s := range c.order() {
			c.gpSyncPackages(s)
		}
	})
}

func (c *Client) gpSyncPackages(s *Session) {
	v := s.gpv
	if v == nil {
		return
	}
	world := s.scriptWorld()
	if _, ok := c.gnextClient().Welcome(world); !ok {
		return
	}
	clear(v.art) // a package may have changed on disk
	have := v.world.Packages()
	want := map[string]bool{}
	pres := c.pkgManager().Presented(world)
	var specs []gplus.PackageSpec
	for _, l := range pres {
		id := l.Manifest.ID
		want[id] = true
		release := l.Manifest.Version + " " + l.Dir
		if old, ok := v.versions[id]; slices.Contains(have, id) && (!ok || old == release) {
			v.versions[id] = release
			continue
		}
		v.versions[id] = release
		specs = append(specs, gplus.PackageSpec{ID: id, Version: l.Manifest.Version, Dir: l.Dir,
			Profile: l.Manifest.Profiles["gmcp-plus"].File, Skin: l.Manifest.Kind == "skin"})
	}
	// together, so the look is worked out once for the lot
	if len(specs) > 0 {
		for _, err := range v.world.AddPackages(specs) {
			if err != nil {
				c.gpSay(world, "% "+err.Error())
			}
		}
	}
	for _, id := range have {
		if !want[id] {
			v.world.RemovePackage(id)
			delete(v.versions, id)
		}
	}
	c.scheduleRender()
}

func (c *Client) gpDeveloper() bool {
	if c.gp.dev == nil {
		on := c.pkgManager().Developer()
		c.gp.dev = &on
	}
	return *c.gp.dev
}

// drawing reads a drawing of a presented package once.
func (v *gpView) drawing(pkg, name string) *mudart.Doc {
	key := pkg + "\x00" + name
	d, ok := v.art[key]
	if !ok {
		if b, err := v.world.File(pkg, name); err == nil {
			d, _ = mudart.Read(b)
		}
		// every drawing a few looks have; past it, one is dropped rather than read each frame
		if len(v.art) >= 2048 {
			clear(v.art)
		}
		v.art[key] = d
	}
	return d
}
