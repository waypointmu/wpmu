// SPDX-License-Identifier: GPL-3.0-or-later

package client

// GMCP+ end to end in the client: a game offers a package, the player agrees, its screen is drawn
// around the text, and the player operates and arranges it.

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gmcpkg"
	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

func gpPackage(t *testing.T) (archive []byte, sha string) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"mudpackage.json": `{"format":1,"id":"mu/game/hud","kind":"world","version":"1.0.0","title":"HUD","scope":"world",
		  "targets":[{"platform":"gnext","versions":"1","features":["gnext-api-1","GNext.Layout"],"sandbox":"enforced"}],
		  "entries":[{"lang":"lua","file":"main.lua","priority":1}],"profiles":{"gmcp-plus":{"file":"gmcp.xml"}}}`,
		"main.lua": `local api
function title() return "SCRIPTED TITLE" end function start(a) api = a end
function raise() return api:textport("expand") end`,
		"gmcp.xml": `<gmcp format="1"><widgets file="catalogue.xml"/><routes><route kind="room" view="hud"/></routes>
		  <views><view name="hud" reads="Char.Vitals"><layout file="hud.layout.xml" requires="cell widgets"/>
		  <layout file="set.layout.xml" kind="widgets" requires="widgets"/><layout file="floor.layout.xml" requires=""/></view></views></gmcp>`,
		"hud.layout.xml": `<layout format="1" id="hud" version="1"><screen id="hud" title="Hud">
		  <label text="{fn:title}"/><bar label="HP" value="{@Char.Vitals:hp}" max="100"/>
		  <label text="one"/><label text="two"/><label text="three"/><label text="four"/><label text="five"/><label text="six"/>
		  <label text="seven"/><label text="eight"/><label text="nine"/><label text="ten"/>
		  <button id="go" text="Jump" key="j"><on event="click" cmd="hud.go"/></button><textport/></screen></layout>`,
		"set.layout.xml":   `<layout format="1" id="set" version="1"><screen id="hud"><use ref="*"/></screen></layout>`,
		"floor.layout.xml": `<layout format="1" id="floor" version="1"><screen id="floor"><textport/></screen></layout>`,
		"catalogue.xml": `<widgets><widget id="health" name="Health" default="true" zone="float"><bar label="HP" value="{@Char.Vitals:hp}" max="100"/></widget>
		  <widget id="where" name="Where am I" zone="left"><label text="in the bar room"/></widget></widgets>`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	key, err := gmcpkg.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	b, err := gmcpkg.Pack(dir, key, nil, time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	p, err := gmcpkg.Open(b)
	if err != nil {
		t.Fatal(err)
	}
	return b, p.SHA
}

type gpGame struct {
	t    *testing.T
	srv  *nettest.Server
	sent []byte
}

func (g *gpGame) send(name string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		g.t.Fatal(err)
	}
	g.srv.Send(nettest.SB(telnet.OptGMCP, []byte(name+" "+string(b))...))
}

// wait reads what the client sends until it holds want.
func (g *gpGame) wait(want string) {
	g.t.Helper()
	for !strings.Contains(string(g.sent), want) {
		g.sent = append(g.sent, g.srv.Read(1)...)
	}
}

func gone(t *testing.T, c *Client, scr *vt.Screen, text string) {
	t.Helper()
	for range 150 {
		c.Flush()
		if !strings.Contains(scr.Text(), text) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("screen still shows %q:\n%s", text, scr.Dump())
}

func TestGMCPPlusInTheTerminal(t *testing.T) {
	c, scr, d := newTestClient(t)
	run := func(cmd string) {
		c.Do(func(in *gtfparser.Interp) { in.Exec(cmd); c.afterTask() })
	}
	keys := func(s string) {
		c.Do(func(*gtfparser.Interp) { c.onKeys(s); c.afterTask() })
		c.Flush()
	}
	run("/addworld w localhost 4000")
	run("/connect w")
	g := &gpGame{t: t, srv: <-d.srv}
	g.srv.Send(nettest.IAC(telnet.WILL, telnet.OptGMCP))
	g.wait(`"GNext 1"`)

	archive, sha := gpPackage(t)
	g.send("GNext.Core.Welcome", map[string]any{"edition": 1, "limits": map[string]any{},
		"packages": []any{map[string]any{"id": "mu/game/hud", "version": "1.0.0", "manifest_sha256": sha,
			"sha256": gmcpkg.Hash(archive), "size": len(archive)}}})
	g.send("GNext.Package.Chunk", map[string]any{"id": "mu/game/hud", "version": "1.0.0", "n": 1, "of": 1,
		"data": base64.StdEncoding.EncodeToString(archive)})
	waitScreen(t, c, scr, "Run its code?")
	keys("y")
	waitScreen(t, c, scr, "Install it?")
	keys("y")
	g.wait(`"state":"running"`)
	g.send("Player.Place", map[string]any{"places": []any{map[string]any{"kind": "room", "id": "bar"}}})
	// Char.Vitals is another specification's package: asked for with Core.Supports, never GNext.Subscribe,
	// and its document is the message body (ADR 0009)
	g.wait(`"Char.Vitals 1"`)
	if strings.Contains(string(g.sent), "GNext.Subscribe {\"subs\":[{\"pkg\":\"Char.Vitals\"") {
		t.Error("Char.Vitals was subscribed with GNext.Subscribe")
	}
	g.send("Char.Vitals", map[string]any{"hp": 40})
	waitScreen(t, c, scr, "SCRIPTED TITLE")
	waitScreen(t, c, scr, "40/100")
	waitScreen(t, c, scr, "▐ Jump ▌")
	g.srv.Send([]byte("a line of the game\r\n"))
	waitScreen(t, c, scr, "a line of the game")

	// the text keeps at least half of the screen above the status line
	c.Do(func(*gtfparser.Interp) {
		text, rows := c.fg().gpv.result.Text, c.ui.OutRows()
		if text.H*2 < rows-2 || text.W < 80 {
			t.Errorf("text %+v of %d rows", text, rows)
		}
	})

	// keyboard: Tab onto the screen, the button's letter, Esc
	keys("\t")
	waitScreen(t, c, scr, "Esc: type")
	keys("j")
	g.wait(`"cmd":"hud.go"`)
	if strings.Contains(scr.Text(), "> jump") {
		t.Error("the client printed a command no catalogue marked")
	}
	keys("\x1b")
	gone(t, c, scr, "Esc: type")

	// not available: greyed with the game's words until the place changes
	g.send("GNext.Cmd.Reply", map[string]any{"id": 1, "ok": false, "err": "not_available", "hint": "Not from the bar.\u001b[2J"})
	waitScreen(t, c, scr, "▐ Jump ▌ (Not from the bar. [2J)")
	g.send("Char.Vitals", map[string]any{"unavailable": "not available here"}) // a bare document, ADR 0009
	waitScreen(t, c, scr, "(not available here)")
	gone(t, c, scr, "40/100")

	// typing is never taken by the screen
	keys("hello")
	waitScreen(t, c, scr, "hello")
	keys("\x15")

	// a screen's script raises the text, and the screen's own call lowers it; there is no client LOG
	var resting int
	raise := func() {
		c.Do(func(*gtfparser.Interp) {
			if _, err := c.pkgManager().CallExport("w", "mu/game/hud", "raise", nil); err != nil {
				t.Error(err)
			}
		})
		time.Sleep(250 * time.Millisecond) // the transition's four steps
		c.Flush()
	}
	c.Do(func(*gtfparser.Interp) { resting = c.fg().gpv.result.Text.H })
	raise()
	c.Do(func(*gtfparser.Interp) {
		if h := c.fg().gpv.result.Text.H; h <= resting {
			t.Errorf("raised text %d rows, resting %d", h, resting)
		}
		c.fg().gpv.world.RaiseTextport(false)
		c.fg().gpv.dirty = true
		c.scheduleRender()
	})
	keys("\x1bOR") // F3 does nothing to the screen
	gone(t, c, scr, "LOG")
	waitScreen(t, c, scr, "SCRIPTED TITLE")

	// DevTools beside the screen takes its room: the screen is laid out in what is left
	run("/developertools")
	waitScreen(t, c, scr, "DevTools")
	waitScreen(t, c, scr, "SCRIPTED TITLE")
	c.Do(func(*gtfparser.Interp) {
		text, panel := c.fg().gpv.result.Text, c.dtPanelRect()
		if panel.W == 0 || text.X+text.W > panel.X {
			t.Errorf("text %+v under DevTools %+v", text, panel)
		}
		for _, k := range c.fg().gpv.result.Controls {
			if k.Rect.W > 0 && k.Rect.X+k.Rect.W > panel.X {
				t.Errorf("control %q %+v under DevTools %+v", k.ID, k.Rect, panel)
			}
		}
	})
	run("/devtools close")
	gone(t, c, scr, "DevTools")
	waitScreen(t, c, scr, "SCRIPTED TITLE")

	// hide the screen and show it again
	keys("\x1bOS")
	waitScreen(t, c, scr, "Text Only")
	gone(t, c, scr, "SCRIPTED TITLE")
	c.Do(func(*gtfparser.Interp) {
		if text, rows := c.fg().gpv.result.Text, c.ui.OutRows(); text.H != rows-1 {
			t.Errorf("hidden: text %+v of %d rows", text, rows)
		}
	})
	keys("\x1bOS")
	waitScreen(t, c, scr, "SCRIPTED TITLE")
	waitScreen(t, c, scr, "Immersive View")

	// the widgets view: a widget the package suggested to float starts at the side
	run("/widget view widgets")
	waitScreen(t, c, scr, "Health")
	run("/widget add where am I top")
	waitScreen(t, c, scr, "in the bar room")
	run("/widget float health 60 1")
	run("/widget remove where")
	gone(t, c, scr, "in the bar room")

	// widgets arranged by the client keep the view switch on the first row, by mouse and keyboard
	row := func() string { first, _, _ := strings.Cut(scr.Text(), "\n"); return first }
	press := func(text string) {
		t.Helper()
		i := strings.Index(row(), text)
		if i < 0 {
			t.Fatalf("no %q on the first row:\n%s", text, scr.Text())
		}
		x := len([]rune(row()[:i])) + 1
		keys(fmt.Sprintf("\x1b[<0;%d;1M\x1b[<0;%d;1m", x, x))
	}
	waitScreen(t, c, scr, "Widgets ▾")
	if !strings.Contains(row(), "Immersive View │ Widgets ▾ │ Text Only") {
		t.Fatalf("first row %q:\n%s", row(), scr.Text())
	}
	press("Widgets")
	waitScreen(t, c, scr, "Widgets here")
	keys("\x1b")
	gone(t, c, scr, "Widgets here")
	press("Text Only")
	gone(t, c, scr, "Health")
	if !strings.Contains(row(), "Text Only") {
		t.Fatalf("text view has no switch: %q", row())
	}
	press("Widgets")
	waitScreen(t, c, scr, "Health")
	keys("\t")     // the keyboard goes to the switch, on its first control
	keys("\x1b[C") // Widgets
	keys("\r")
	waitScreen(t, c, scr, "Widgets here")
	keys("\x1b")
	gone(t, c, scr, "Widgets here")
	run("/widget")
	waitScreen(t, c, scr, "Widgets here")
	keys("\x1b[B") // down to the second widget
	keys(" ")      // and choose it
	keys("\x1b")
	gone(t, c, scr, "Widgets here")
	waitScreen(t, c, scr, "in the bar room")
	data, err := os.ReadFile(filepath.Join(wpmuHome(c.cfg.HomeDir), "w.gndata.json"))
	if err != nil || !strings.Contains(string(data), `"float"`) || !strings.Contains(string(data), `"where"`) {
		t.Fatalf("choices: %v %s", err, data)
	}

	// the input window: Alt-Up and /inputsize, remembered for the world
	keys("\x1b[1;3A")
	keys("\x1b[1;3A")
	run("/inputsize +1")
	c.Flush()
	c.Do(func(*gtfparser.Interp) {
		if c.ui.ISize != 6 {
			t.Errorf("input window %d lines", c.ui.ISize)
		}
		if v, _ := c.ws.book.Setting("w", "isize"); v != "6" {
			t.Errorf("remembered %q", v)
		}
	})

	// a disconnect ends the screen
	g.srv.Close()
	gone(t, c, scr, "Text Only")
}
