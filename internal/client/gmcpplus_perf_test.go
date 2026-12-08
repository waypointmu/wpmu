// SPDX-License-Identifier: GPL-3.0-or-later

package client

// How long every view of a set of packages takes to draw. It needs the packages and a game's
// sample documents, so it runs only when asked:
//
//	WPMU_PACK_DIR=dir-of-mudcpk WPMU_SAMPLES=dir/samples go test -run TestPackFrameTimes -v ./internal/client
//
// WPMU_SHOTS=dir also writes a picture of every painted frame there.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gmcpkg"
	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/waypointmu/gplus"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/wpmu/internal/gpcell"
	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

func TestPackFrameTimes(t *testing.T) {
	packs, samples := os.Getenv("WPMU_PACK_DIR"), os.Getenv("WPMU_SAMPLES")
	if packs == "" || samples == "" {
		t.Skip("WPMU_PACK_DIR and WPMU_SAMPLES are not set")
	}
	// the client in a terminal of WPMU_TERM (columns x rows), to time typing
	cols, lines := 235, 62
	fmt.Sscanf(os.Getenv("WPMU_TERM"), "%dx%d", &cols, &lines)
	d := &fakeDialer{t: t, srv: make(chan *nettest.Server, 4)}
	scr := vt.New(cols, lines)
	c, err := New(Config{Term: scr, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Dialer: d, Interactive: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	// the test's own home: developer mode takes packages over http from this computer
	c.Do(func(*gtfparser.Interp) {
		std, err := c.pkgManager().Std()
		if err != nil {
			t.Fatal(err)
		}
		if err := std.SetDeveloper(true); err != nil {
			t.Fatal(err)
		}
	})
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w localhost 4000")
		in.Exec("/connect w")
		c.afterTask()
	})
	g := &gpGame{t: t, srv: <-d.srv}
	g.srv.Send(nettest.IAC(telnet.WILL, telnet.OptGMCP))
	g.wait(`"GNext.Package 1"`)
	read := func(name string) map[string]any {
		b, err := os.ReadFile(filepath.Join(samples, name))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(name, err)
		}
		return m
	}
	files, _ := filepath.Glob(filepath.Join(packs, "*.mudcpk"))
	var offers []any
	archives := map[string][]byte{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		p, err := gmcpkg.Open(b)
		if err != nil {
			t.Fatal(err)
		}
		id, version := p.Manifest.ID, p.Manifest.Version
		archives[gmcpkg.Hash(b)] = b
		offers = append(offers, map[string]any{"id": id, "version": version, "manifest_sha256": p.SHA, "sha256": gmcpkg.Hash(b), "size": len(b)})
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if b, ok := archives[strings.TrimSuffix(path.Base(r.URL.Path), ".mudcpk")]; ok {
			w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(web.Close)
	for _, o := range offers {
		m := o.(map[string]any)
		m["url"] = web.URL + "/gnext/blob/" + m["sha256"].(string) + ".mudcpk"
	}
	welcome := read("wire/welcome.json")
	welcome["packages"], welcome["assets"] = offers, map[string]any{"origin": web.URL, "base": "/gnext"}
	g.send("GNext.Core.Welcome", welcome)
	for deadline := time.Now().Add(20 * time.Second); ; {
		time.Sleep(200 * time.Millisecond)
		c.Flush()
		var have int
		c.Do(func(*gtfparser.Interp) { have = len(c.fg.gpv.world.Packages()) })
		if have == len(offers) {
			break
		}
		if strings.Contains(scr.Text(), "?") {
			c.Do(func(*gtfparser.Interp) { c.onKeys("y"); c.afterTask() })
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d of %d packages\n%s", have, len(offers), scr.Text())
		}
	}
	data := func() {
		names, _ := filepath.Glob(filepath.Join(samples, "data", "*.json"))
		subs := []any{map[string]any{"pkg": "Player.Place", "ok": true}}
		for _, f := range names {
			subs = append(subs, map[string]any{"pkg": strings.TrimSuffix(filepath.Base(f), ".json"), "ok": true})
		}
		g.send("GNext.Subscribed", map[string]any{"subs": subs})
		for _, f := range names {
			name := strings.TrimSuffix(filepath.Base(f), ".json")
			if name != "unavailable" {
				g.send(name, read("data/"+name+".json"))
			}
		}
	}

	views := []string{"command", "navigation", "helm", "tactical", "operations", "engineering", "power", "damage", "science",
		"sensors", "communications", "medical", "security", "transporter", "cargo", "away", "deck", "shuttle", "site", "concourse"}
	sizes := [][2]int{{120, 36}, {150, 46}, {239, 65}}
	themes := strings.Split(os.Getenv("WPMU_THEMES"), ",")
	if themes[0] == "" {
		themes = []string{"basic", "federation", "klingon"}
	}
	var worst, slowest time.Duration
	for _, theme := range themes {
		for _, view := range views {
			if only := os.Getenv("WPMU_VIEWS"); only != "" && !strings.Contains(only, view) {
				continue
			}
			ship := map[string]any{"kind": "ship", "id": "acs-resolute", "label": "Resolute", "theme": theme}
			at := map[string]any{"kind": "console", "id": view, "label": view, "ship": "acs-resolute", "theme": theme}
			places := []any{ship, at}
			switch view {
			case "deck":
				places = []any{ship}
			case "shuttle":
				places = []any{ship, map[string]any{"kind": "room", "id": "shuttle", "theme": theme}}
			case "site":
				places = []any{map[string]any{"kind": "site", "id": "aldris", "theme": theme}}
			case "concourse":
				places = []any{map[string]any{"kind": "concourse", "id": "spacedock", "theme": theme}}
			}
			g.send("Player.Place", map[string]any{"f": map[string]any{"places": places}})
			time.Sleep(150 * time.Millisecond)
			c.Flush()
			data()
			time.Sleep(500 * time.Millisecond) // the screens' scripts make their own documents from these
			c.Flush()
			// typing: a key and the screen after it, with the drawings moving
			var typed time.Duration
			for i := range 24 {
				time.Sleep(15 * time.Millisecond)
				start := time.Now()
				key := "a"
				if i%2 == 1 {
					key = "\x15"
				}
				c.Do(func(*gtfparser.Interp) { c.onKeys(key); c.afterTask() })
				c.Flush()
				typed = max(typed, time.Since(start))
			}
			slowest = max(slowest, typed)
			t.Logf("%-10s %-14s typing at %dx%d: worst %s", theme, view, cols, lines, typed.Round(100*time.Microsecond))
			if typed > 500*time.Millisecond {
				t.Errorf("%s %s: a key took %s", theme, view, typed)
			}
			for _, size := range sizes {
				for _, pixels := range []bool{true, false} {
					var line string
					c.Do(func(*gtfparser.Interp) {
						v := c.fg.gpv
						m := v.world.Model()
						if len(m.Screens) == 0 {
							line = "no screen (" + m.Presentation + ")"
							return
						}
						o := gpcell.Options{W: size[0], H: size[1] - 3, Depth: layout.DepthTrue, Art: v.drawing,
							State: gpcell.NewState(), Motion: true, Widgets: true, OffKey: "F4"}
						if pixels {
							o.Pixels = &gpcell.Pixels{}
						}
						var first, slow time.Duration
						rows := 0
						var count func(list []*gplus.Node)
						count = func(list []*gplus.Node) {
							for _, n := range list {
								if n.Drawing != nil {
									r, _ := n.Drawing.State.Rows.(map[string]any)
									for _, v := range r {
										l, _ := v.([]any)
										rows += len(l)
									}
								}
								if n.Slot != nil {
									count(n.Slot.Nodes)
								}
								count(n.Children)
							}
						}
						count(m.Screens[0].Nodes)
						for i := range 6 {
							o.Clock = int64(1000 + 125*i)
							start := time.Now()
							gpcell.Draw(m, o)
							took := time.Since(start)
							if i == 0 {
								first = took
							} else {
								slow = max(slow, took)
							}
						}
						worst = max(worst, first, slow)
						if dir := os.Getenv("WPMU_SHOTS"); dir != "" && pixels {
							res := gpcell.Draw(m, o)
							b, err := rcPNG(res.Grid.Cells, res.Grid.W, res.Grid.H, -1, -1, rcColours{depth: layout.DepthTrue,
								fg: display.RGB{R: 208, G: 208, B: 208}, bg: display.RGB{R: 16, G: 18, B: 22}})
							if err != nil {
								t.Error(err)
							}
							os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s-%s-%dx%d.png", theme, view, size[0], size[1])), b, 0o644)
						}
						slot := ""
						var find func(list []*gplus.Node)
						find = func(list []*gplus.Node) {
							for _, n := range list {
								if n.Slot != nil {
									slot += "/" + n.Slot.ID
								}
								find(n.Children)
							}
						}
						find(m.Screens[0].Nodes)
						how := ""
						if pixels {
							how = " (" + o.Pixels.String() + ")"
						}
						line = m.Screens[0].ID + slot + " rows=" + strconv.Itoa(rows) + how + " first " + first.Round(100*time.Microsecond).String() + " moving " + slow.Round(100*time.Microsecond).String()
						if first > time.Second || slow > time.Second {
							t.Errorf("%s %s %dx%d pixels=%v: %s", theme, view, size[0], size[1], pixels, line)
						}
					})
					t.Logf("%-10s %-14s %3dx%-2d pixels=%-5v %s", theme, view, size[0], size[1], pixels, line)
				}
			}
		}
	}
	t.Logf("worst frame %s, worst key %s", worst, slowest)
}
