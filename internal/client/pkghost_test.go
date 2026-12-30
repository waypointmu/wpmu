// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/display"
	"github.com/waypointmu/waypointmu/front/gui"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/tfe"
	wui "github.com/waypointmu/waypointmu/ui"
)

// pkgDisplay is an attached window (a front/gui head fed by a remote.Link) that answers the
// engine's package questions and records what else the link delivers.
type pkgDisplay struct {
	gh   *gui.Head
	link *remote.Link
	yes  bool

	mu      sync.Mutex
	asks    []remote.PkgAsk
	changed []remote.PkgChanged
}

func (d *pkgDisplay) ID() head.ID         { return d.gh.ID() }
func (d *pkgDisplay) Kind() head.Kind     { return head.GUI }
func (d *pkgDisplay) Close(reason string) { d.gh.Close(reason) }
func (d *pkgDisplay) Deliver(b []head.Message) error {
	var rest []head.Message
	for _, m := range b {
		switch p := m.Payload.(type) {
		case remote.PkgAsk:
			d.mu.Lock()
			d.asks = append(d.asks, p)
			d.mu.Unlock()
			go d.link.AnswerPackage(p.Ask, d.yes)
		case remote.PkgChanged:
			d.mu.Lock()
			d.changed = append(d.changed, p)
			d.mu.Unlock()
		case remote.PkgProgress:
		default:
			rest = append(rest, m)
		}
	}
	return d.gh.Deliver(rest)
}

func (d *pkgDisplay) sawChange(world string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.changed {
		if c.World == world {
			return true
		}
	}
	return false
}

// mudletTrees are the widget trees of world's Mudlet layer this display holds, with their widgets.
func (d *pkgDisplay) mudletTrees(world string) (n int, widgets []string) {
	s, _ := d.gh.Model()
	for _, tr := range s.Trees {
		if string(tr.Owner) == "mudlet:"+world {
			n++
			widgetsOf(tr.Root, &widgets)
		}
	}
	return n, widgets
}

// mudletText is every text and message prop in world's Mudlet trees on this display.
func (d *pkgDisplay) mudletText(world string) string {
	s, _ := d.gh.Model()
	var b strings.Builder
	var walk func(n *wui.Node)
	walk = func(n *wui.Node) {
		if n == nil {
			return
		}
		for _, k := range []string{"text", "message", "title", "html"} {
			if v, ok := n.Props[k]; ok {
				b.WriteString(fmt.Sprint(v))
				b.WriteByte('\n')
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, tr := range s.Trees {
		if string(tr.Owner) == "mudlet:"+world {
			walk(tr.Root)
		}
	}
	return b.String()
}

func newPkgDisplay(t *testing.T, eng *Client, role, name string, yes bool) *pkgDisplay {
	t.Helper()
	d := &pkgDisplay{yes: yes}
	d.gh = gui.NewHead(gui.Options{ID: head.ID(name), Emit: gui.EmitFunc(func(string, any) {}),
		Input: func(in head.Input) { d.link.Input(in) }, OnResync: func(string) { d.link.ModelGet() }})
	key, _ := auth.GenerateKey()
	caps := display.GUICaps(140, 45, false)
	if err := pairKey("wss://"+v(eng, "squatter_addr"), key, pairCode(t, eng, role), name); err != nil {
		t.Fatal(err)
	}
	d.link = remote.NewLink(remote.LinkConfig{URL: "wss://" + v(eng, "squatter_addr"), Key: key, DeviceName: name, Fingerprint: v(eng, "squatter_fingerprint"), Sink: d, Display: &caps})
	t.Cleanup(d.link.Close)
	return d
}

// geyserPackage is a Mudlet package that draws a Geyser label when it loads.
func geyserPackage(t *testing.T) []byte {
	t.Helper()
	xml := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE MudletPackage>
<MudletPackage version="1.001"><ScriptPackage><Script isActive="yes" isFolder="no"><name>ui</name><script>
pkgLabel = Geyser.Label:new({name = "pkgLabel", x = 0, y = 0, width = 300, height = 20, message = "PACKAGE LABEL"})
</script><eventHandlerList/></Script></ScriptPackage></MudletPackage>`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for n, c := range map[string]string{"config.lua": "mpackage = 'geyserpkg'\nversion = '1.0'", "geyserpkg.xml": xml} {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(c))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// A window attached to this wpmu installs a package for the attached world: the file it drops
// travels to the engine, the engine asks that window, installs the package in its own world (the
// world turns Mudlet mode on for it), the package's Geyser label reaches the window as a widget
// tree, and the engine's /package sees the same state. A viewer may list but not install.
func TestAttachedDisplaySeesRelayPackages(t *testing.T) {
	c, scr, d := squatClient(t, `/set mudlet_lua_dir=`+pinnedMudletLua(t))
	c.Do(func(in *tfe.Interp) {
		in.Exec("/addworld w localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Send([]byte("Welcome to the test game\r\n"))
	waitScreen(t, c, scr, "Welcome to the test game")

	op := newPkgDisplay(t, c, "operator", "gui-op", true)
	viewer := newPkgDisplay(t, c, "viewer", "gui-viewer", true)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, x := range []*pkgDisplay{op, viewer} {
		if err := x.link.Connect(ctx); err != nil {
			t.Fatal(err)
		}
		if !x.link.Has(remote.FeatPkg) {
			t.Fatalf("pkg not agreed: %v", x.link.Info().Features)
		}
	}
	sid := op.link.Info().Sessions[0].ID

	// displays never change a relay's packages (doc 25 5.3): install over the link is refused for
	// every role, and so is an upload
	if _, err := op.link.PackageUpload(ctx, "geyserpkg.mpackage", geyserPackage(t)); err == nil {
		t.Fatal("an operator uploaded a package to the relay")
	}
	if _, err := op.link.Package(ctx, remote.PkgReq{Session: sid, Op: remote.PkgInstall, Arg: "https://example.invalid/x.mpackage"}); err == nil || !strings.Contains(err.Error(), "manage it there") {
		t.Fatalf("an operator installed on the relay: %v", err)
	}
	// a relay package is installed on the relay itself
	file := filepath.Join(t.TempDir(), "geyserpkg.mpackage")
	if err := os.WriteFile(file, geyserPackage(t), 0o644); err != nil {
		t.Fatal(err)
	}
	c.Do(func(in *tfe.Interp) { asTyped(c, in, "/package -w w install "+file) })
	// the relay's own questions (the install consent, then which Lua library) are answered on the relay
	answered := 0
	deadline := time.Now().Add(10 * time.Second)
	for {
		c.Flush()
		if n := strings.Count(scr.Text(), "/package yes"); n > answered {
			answered = n
			c.Do(func(in *tfe.Interp) { asTyped(c, in, "/package yes") })
		}
		var n int
		c.Do(func(*tfe.Interp) { n = len(c.pkgManager().Owned("w", "geyserpkg")) })
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			c.Flush()
			t.Fatalf("the package was not installed on the relay:\n%s", scr.Dump())
		}
		time.Sleep(50 * time.Millisecond)
	}
	var mudletOn bool
	var owned map[string]int
	c.Do(func(*tfe.Interp) {
		mudletOn = c.ls != nil && c.ls.mudlet["w"] != nil
		owned = c.pkgManager().Owned("w", "geyserpkg")
	})
	if !mudletOn || len(owned) == 0 {
		t.Fatalf("the package does not run in the engine's world: mudlet %v, owned %v", mudletOn, owned)
	}
	waitFor(t, "the package's label on the operator's window", 10*time.Second, func() bool {
		return strings.Contains(op.mudletText("w"), "PACKAGE LABEL")
	})
	// the window draws a world's Mudlet layer from the world's layout: its "mudlet" window and tree
	waitFor(t, "the Mudlet layer in the window's layout of the world", 10*time.Second, func() bool {
		snap, layouts := op.gh.Model()
		for _, l := range layouts {
			if tid, ok := l.Trees["mudlet"]; ok && l.Session == "w" {
				if tr, ok := snap.Tree(tid); ok && tr.Root != nil && tr.Root.Widget == "layer" {
					return true
				}
			}
		}
		return false
	})
	waitFor(t, "the label on the viewer's window too", 10*time.Second, func() bool {
		return strings.Contains(viewer.mudletText("w"), "PACKAGE LABEL")
	})
	waitFor(t, "pkg.changed at the viewer", 5*time.Second, func() bool { return viewer.sawChange("w") })

	// one package state: the window's list is the engine's /package list
	res, err := viewer.link.Package(ctx, remote.PkgReq{Session: sid, Op: remote.PkgList})
	if err != nil || len(res.Packages) != 1 || res.Packages[0].Name != "geyserpkg" || !res.Packages[0].Enabled {
		t.Fatalf("viewer list: %+v %v", res, err)
	}
	if _, err := viewer.link.Package(ctx, remote.PkgReq{Session: sid, Op: remote.PkgInstall, Arg: "https://example.invalid/x.mpackage"}); err == nil {
		t.Fatal("a viewer installed a package")
	}
	if _, err := viewer.link.PackageUpload(ctx, "x.mpackage", []byte("x")); err == nil {
		t.Fatal("a viewer uploaded a package file")
	}
	// /package typed on the engine changes what the windows see
	viewer.mu.Lock()
	viewer.changed = nil
	viewer.mu.Unlock()
	c.Do(func(in *tfe.Interp) { in.Exec("/package disable geyserpkg") })
	waitFor(t, "pkg.changed after /package disable", 5*time.Second, func() bool { return viewer.sawChange("w") })
	waitFor(t, "the label gone from the window", 10*time.Second, func() bool {
		return !strings.Contains(op.mudletText("w"), "PACKAGE LABEL")
	})
	res, err = op.link.Package(ctx, remote.PkgReq{Session: sid, Op: remote.PkgList})
	if err != nil || len(res.Packages) != 1 || res.Packages[0].Enabled {
		t.Fatalf("list after the engine's disable: %+v %v", res, err)
	}
	if _, err := op.link.Package(ctx, remote.PkgReq{Session: sid, Op: remote.PkgUninstall, Name: "geyserpkg"}); err == nil {
		t.Fatal("an operator uninstalled a relay package")
	}
}

// A world with a Mudlet package runs Mudlet mode unless its lua_mode says native.
func TestPackageMudletModeFollowsPackages(t *testing.T) {
	c, _, scr := luaClient(t, `/set mudlet_lua_dir=`+pinnedMudletLua(t))
	c.Do(func(in *tfe.Interp) {
		in.Exec(`/lua x = 1`) // a native Lua state already runs
	})
	var mode string
	c.Do(func(*tfe.Interp) { mode = c.luaMode("w") })
	if mode != "native" {
		t.Fatalf("mode %q", mode)
	}
	dir := t.TempDir()
	p := dir + "/geyserpkg.mpackage"
	if err := os.WriteFile(p, geyserPackage(t), 0o644); err != nil {
		t.Fatal(err)
	}
	c.Do(func(in *tfe.Interp) { asTyped(c, in, `/package install `+p) })
	waitScreen(t, c, scr, "Install the Mudlet package")
	c.Do(func(in *tfe.Interp) { asTyped(c, in, `/package yes`) })
	// which Lua library: Mudlet's, which is there (/set mudlet_lua_dir), recommended
	waitScreen(t, c, scr, "was written for Mudlet")
	waitScreen(t, c, scr, "(installed; recommended for Mudlet packages)")
	c.Do(func(in *tfe.Interp) { asTyped(c, in, `/package yes`) })
	waitScreen(t, c, scr, "now runs Mudlet mode")
	waitScreen(t, c, scr, "PACKAGE LABEL")
	c.Do(func(*tfe.Interp) { mode = c.luaMode("w") })
	if mode != "mudlet" {
		t.Fatalf("mode %q", mode)
	}
	// the player's own choice wins
	c.Do(func(in *tfe.Interp) { in.Exec(`/worldset w lua_mode=native`) })
	c.Do(func(*tfe.Interp) { mode = c.luaMode("w") })
	if mode != "native" {
		t.Fatalf("mode %q after /worldset", mode)
	}
}

// widgetsOf lists the widget of every node of a tree.
func widgetsOf(n *wui.Node, out *[]string) {
	if n == nil {
		return
	}
	*out = append(*out, n.Widget)
	for _, c := range n.Children {
		widgetsOf(c, out)
	}
}
