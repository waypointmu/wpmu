// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"sync"
	"testing"

	"github.com/itsnotyoutoday/cmcp/sdks/go/frame"
	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/display"
	"github.com/itsnotyoutoday/waypointmu/front/gui"
	"github.com/itsnotyoutoday/waypointmu/front/remote"
	"github.com/itsnotyoutoday/waypointmu/head"
	"github.com/itsnotyoutoday/waypointmu/line"
	"github.com/itsnotyoutoday/waypointmu/media"
	"github.com/itsnotyoutoday/waypointmu/net/proto/ttype"
	"github.com/itsnotyoutoday/waypointmu/net/telnet"
	"github.com/itsnotyoutoday/waypointmu/swp/proto"
	"github.com/itsnotyoutoday/waypointmu/ui/wm"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
)

// hostHello is the last Cobra.Hello the fake game holds.
func hostHello(d *cmcpDialer) *msg.Hello {
	g := d.gm()
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.srv.Hello()
}

// attachDisplay attaches a remote head with a display record, as remote.Server and the hub do.
func attachDisplay(t *testing.T, c *Client, id, device string, role head.Role, caps display.Caps) {
	t.Helper()
	c.Do(func(*gtfparser.Interp) {
		if err := c.heads.Attach(sinkHead{id: head.ID(id), kind: head.Remote}, head.Info{Remote: true, Device: device, Name: id, Role: role}); err != nil {
			t.Fatal(err)
		}
		c.heads.SetDisplay(head.ID(id), caps)
		in, _ := c.heads.Info(head.ID(id))
		c.headInput(in, head.Input{Head: head.ID(id), Kind: head.Caps, Caps: &caps})
	})
}

// Tests (1) and (2) through wpmu: a headless host announces %headless_display (gui) with no
// display, then the union of the displays as they attach and detach, re-Helloing each time.
func TestHostHelloFollowsDisplays(t *testing.T) {
	c, _, d := newCmcpTest(t, testServerConfig())
	c.Do(func(*gtfparser.Interp) { c.cfg.Headless = true }) // a host with no terminal of its own
	exec(c, "/connect localhost 4101")
	cmEventually(t, "server ready", func() bool { return d.gm() != nil && d.gm().srv.State() == session.SrvReady })
	h := hostHello(d)
	if h.Client.Kind != "squatter" || h.Render == nil || h.Render.Kind != "gpu" || len(h.Peers) != 0 || h.Audio == nil || !h.Audio.Play {
		t.Fatalf("no display: %+v (render %+v)", h, h.Render)
	}

	attachDisplay(t, c, "7", "dev-term", head.Operator, display.Caps{Frontend: display.TUI, Cols: 80, Rows: 24, Depth: display.Depth256, UTF8: true})
	cmEventually(t, "a re-Hello for the terminal", func() bool { return d.gm().received("Cobra.Hello") == 2 })
	h = hostHello(d)
	if h.Render.Kind != "cell" || len(h.Peers) != 1 || h.Peers[0].Kind != "tty" || h.Peers[0].Role != "operator" || h.Audio.Play {
		t.Fatalf("terminal: render %+v peers %+v audio %+v", h.Render, h.Peers, h.Audio)
	}

	gcaps := display.GUICaps(160, 50, false)
	attachDisplay(t, c, "8", "dev-gui", head.Admin, gcaps)
	cmEventually(t, "a re-Hello for the GUI", func() bool { return d.gm().received("Cobra.Hello") == 3 })
	h = hostHello(d)
	if h.Render.Kind != "gpu" || len(h.Peers) != 2 || !h.Audio.Play || h.Widgets["scope"] == 0 {
		t.Fatalf("GUI: render %+v peers %+v audio %+v widgets %v", h.Render, h.Peers, h.Audio, h.Widgets)
	}

	// the same record again changes nothing: no re-Hello
	c.Do(func(*gtfparser.Interp) {
		in, _ := c.heads.Info("8")
		c.headInput(in, head.Input{Head: "8", Kind: head.Caps, Caps: &gcaps})
	})
	c.Do(func(*gtfparser.Interp) { c.heads.Detach("8", "gone") })
	cmEventually(t, "a re-Hello after the GUI left", func() bool { return d.gm().received("Cobra.Hello") == 4 })
	if h = hostHello(d); h.Render.Kind != "cell" || len(h.Peers) != 1 {
		t.Fatalf("after detach: %+v %+v", h.Render, h.Peers)
	}
}

// A plain wpmu (no squatter, a terminal) still says tty.
func TestHostHelloPlainClientUnchanged(t *testing.T) {
	c, _, d := newCmcpTest(t, testServerConfig())
	exec(c, "/connect localhost 4101")
	cmEventually(t, "server ready", func() bool { return d.gm() != nil && d.gm().srv.State() == session.SrvReady })
	if h := hostHello(d); h.Client.Kind != "tty" || len(h.Peers) != 0 {
		t.Fatalf("plain client: %+v", h)
	}
	var e telnet.EnvInfo
	c.Do(func(*gtfparser.Interp) { e = telnet.EnvInfo{TermName: "xterm"}; c.hostTelnet(&e) })
	if e.TrueColor || e.TermName != "xterm" {
		t.Fatalf("a plain client's terminal answer changed: %+v", e)
	}
}

// Test (3): the host tells the game the ceiling (truecolor), so the game sends 24-bit colour once,
// and each display down-converts the same line for itself: the GUI keeps the RGB, a 256-colour
// terminal gets the nearest xterm index, a 16-colour one the nearest ANSI colour.
func TestHostCeilingAndPerDisplayDownConversion(t *testing.T) {
	c, _, _ := newTestClient(t)
	var e telnet.EnvInfo
	c.Do(func(*gtfparser.Interp) {
		c.cfg.Headless = true
		e = telnet.EnvInfo{TermName: "xterm", UTF8: true, Charset: "UTF-8"}
		c.hostTelnet(&e)
	})
	if !e.TrueColor || ttype.Bits(e)&ttype.TrueColor == 0 {
		t.Fatalf("the host does not advertise truecolor: %+v", e)
	}
	c.Do(func(*gtfparser.Interp) {
		c.in.SetVar(varSquatterCaps, "tui")
		e = telnet.EnvInfo{TermName: "xterm"}
		c.hostTelnet(&e)
	})
	if e.TrueColor || !e.Color256 {
		t.Fatalf("squatter_caps=tui: %+v", e)
	}

	// one game line, as the host's ring holds it and sends it to every display
	orange := proto.RGB(0xff, 0x80, 0x00)
	pl := proto.Line{Session: "s", Seq: 1, Kind: "game", Spans: []proto.Span{{S: "Hull breach", Fg: &orange}}}
	// the GUI display: the span keeps its 24-bit colour
	gl := gui.LineFrom(lineOf(pl), "")
	if len(gl.Spans) == 0 || gl.Spans[0].Fg != "#ff8000" {
		t.Fatalf("GUI line %+v", gl.Spans)
	}
	// terminal displays: the same cells quantised to each depth
	cells := spansToCells(pl.Spans)
	if len(cells) == 0 || cells[0].A.FG.Kind != layout.RGB {
		t.Fatalf("cells %+v", cells)
	}
	c24 := cells[0].A.FG.Quantize(layout.DepthTrue)
	c256 := cells[0].A.FG.Quantize(layout.Depth256)
	c16 := cells[0].A.FG.Quantize(layout.Depth16)
	if c24.Kind != layout.RGB || c24.R != 0xff || c24.G != 0x80 {
		t.Fatalf("24-bit display: %+v", c24)
	}
	if c256.Kind != layout.Indexed || c256.N < 16 {
		t.Fatalf("256-colour display: %+v", c256)
	}
	if c16.Kind != layout.ANSI || c16.N >= 16 {
		t.Fatalf("16-colour display: %+v", c16)
	}
}

// lineOf is the engine line of an SWP entry, as a remote link delivers it.
func lineOf(p proto.Line) line.Line {
	return line.Line{Session: p.Session, Seq: p.Seq, Spans: remote.SpansOf(p.Spans)}
}

// cueHead is a display that records the sound cues it is sent.
type cueHead struct {
	mu   sync.Mutex
	cues []media.Cue
}

func (h *cueHead) ID() head.ID     { return "cues" }
func (h *cueHead) Kind() head.Kind { return head.Remote }
func (h *cueHead) Close(string)    {}
func (h *cueHead) Deliver(b []head.Message) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, m := range b {
		if c, ok := m.Payload.(media.Cue); ok {
			h.cues = append(h.cues, c)
		}
	}
	return nil
}

func (h *cueHead) count(event string) (n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.cues {
		if c.Event == event {
			n++
		}
	}
	return
}

// Test (6) through wpmu: a CMCP sound request is relayed to the displays as a cue (the hub sends it
// only to the ones that play sound: front/remote's TestMediaCueOnlyToSoundHeads).
func TestHostRelaysSoundCues(t *testing.T) {
	cfg := testServerConfig()
	c, _, d := newCmcpTest(t, cfg)
	c.Do(func(*gtfparser.Interp) { c.cfg.Headless = true })
	rec := &cueHead{}
	c.Do(func(*gtfparser.Interp) {
		c.heads.Attach(rec, head.Info{Remote: true, Device: "dev", Role: head.Operator})
		caps := display.GUICaps(100, 40, false)
		c.heads.SetDisplay("cues", caps)
	})
	exec(c, "/connect localhost 4101")
	cmEventually(t, "server ready", func() bool { return d.gm() != nil && d.gm().srv.State() == session.SrvReady })
	cmEventually(t, "client ready", func() bool {
		var st session.State
		c.Do(func(*gtfparser.Interp) { st = c.fg.cm.UI().State })
		return st == session.StateReady
	})
	b, err := frame.Encode("Sound.Play", msg.SoundPlay{Event: "hull_hit"})
	if err != nil {
		t.Fatal(err)
	}
	d.gm().write(b)
	cmEventually(t, "the cue", func() bool { return rec.count("hull_hit") == 1 })
}

// Tests (4) and (5) through wpmu: a display's moves and ^X keys act on its own layout of the world,
// never the host terminal's or another display's, and the layout is kept under its device id.
func TestHostWindowKeysAndLayoutPerDisplay(t *testing.T) {
	c, _, _ := newTestClient(t)
	var m *wm.WM
	c.Do(func(*gtfparser.Interp) {
		st, err := c.jsStageGet()
		if err != nil {
			t.Fatal(err)
		}
		m = c.jsWM(st, "w")
		for _, id := range []string{"map", "chat"} {
			if _, err := m.OpenWindow("user", wm.WindowSpec{ID: id, Title: id, Surface: wm.Dock, Dock: "right", Size: wm.Size{W: "20c"}}, nil); err != nil {
				t.Fatal(err)
			}
		}
	})
	attachDisplay(t, c, "7", "dev-gui", head.Viewer, display.GUICaps(160, 50, false))
	attachDisplay(t, c, "8", "dev-term", head.Operator, display.Caps{Frontend: display.TUI, Cols: 100, Rows: 30, Depth: display.Depth256})
	var in7, in8 head.Info
	c.Do(func(*gtfparser.Interp) { in7, _ = c.heads.Info("7"); in8, _ = c.heads.Info("8") })

	// ^X then n from the terminal display: its own ring moves, the host terminal's and the GUI's do not
	c.Do(func(*gtfparser.Interp) {
		c.headInput(in8, head.Input{Head: "8", Session: "w", Kind: head.Key, Key: "^X"})
		c.headInput(in8, head.Input{Head: "8", Session: "w", Kind: head.Key, Key: "n"})
	})
	var f7, f8, fLocal string
	c.Do(func(*gtfparser.Interp) { f7, f8, fLocal = m.HeadFocus("7"), m.HeadFocus("8"), m.HeadFocus(tuiHead) })
	if f8 == wm.WorldKey || f7 != wm.WorldKey || fLocal != wm.WorldKey {
		t.Fatalf("^X n: terminal %s, GUI %s, host %s", f8, f7, fLocal)
	}
	// the GUI (a viewer: arranging its own display is presentation) docks the map left
	c.Do(func(*gtfparser.Interp) {
		c.headInput(in7, head.Input{Head: "7", Session: "w", Kind: head.Window, Data: head.WindowOp{Kind: wm.OpPlace, Window: "map", Op: "dock", Arg: "left"}})
	})
	var a7, a8 wm.Arrangement
	c.Do(func(*gtfparser.Interp) { a7, _ = m.Arrange("7"); a8, _ = m.Arrange("8") })
	if dockOf(a7, "map") != "left" || dockOf(a8, "map") != "right" {
		t.Fatalf("map: GUI %s, terminal %s", dockOf(a7, "map"), dockOf(a8, "map"))
	}
	// kept under the GUI's device id in this host's panel-layouts/w.json
	var path string
	c.Do(func(*gtfparser.Interp) { path = c.layoutsPath("w") })
	if p := wm.LoadProfile(path, wm.DefaultProfile, wm.HeadFront("dev-gui")); p.Panels["user/map"] == nil || !p.Panels["user/map"].Pinned {
		t.Fatalf("the GUI's layout was not saved under its device: %+v", p)
	}
	if p := wm.LoadProfile(path, wm.DefaultProfile, "tui"); p.Panels["user/map"] != nil {
		t.Fatalf("the host terminal's profile changed: %+v", p.Panels)
	}
	// the same device on a new connection gets its layout back
	c.Do(func(*gtfparser.Interp) { c.heads.Detach("7", "gone") })
	attachDisplay(t, c, "9", "dev-gui", head.Viewer, display.GUICaps(160, 50, false))
	var a9 wm.Arrangement
	c.Do(func(*gtfparser.Interp) { a9, _ = m.Arrange("9") })
	if dockOf(a9, "map") != "left" {
		t.Fatalf("the GUI's layout did not come back: %s", dockOf(a9, "map"))
	}
}

func dockOf(a wm.Arrangement, id string) string {
	for _, p := range a.Windows {
		if p.Window == id {
			return p.Spec.Dock
		}
	}
	return "?"
}
