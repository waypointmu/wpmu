// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/front/remote"
	"github.com/itsnotyoutoday/waypointmu/pkg/mpkg"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

// TestAttachedPackagesLive is the end-to-end check of packages for an attached world against the
// local Evennia test game (GTF_LIVE=127.0.0.1:4101; GTF_LIVE_LOGIN, default "alice test"; it
// downloads from Mudlet's package repository): a headless wpmu holds the session, a window
// attached to it as operator installs GUIFlex (GTF_LIVE_PACKAGE overrides) from Mudlet's
// repository, the engine asks that window, installs it in its own world, whose Lua turns Mudlet
// mode on and runs it, and GUIFlex's Geyser windows reach the window as widget trees. A viewer
// window lists the package and is refused an install.
func TestAttachedPackagesLive(t *testing.T) {
	addr := os.Getenv("GTF_LIVE")
	if addr == "" {
		t.Skip("set GTF_LIVE=host:port (the local testgame) to run")
	}
	login := os.Getenv("GTF_LIVE_LOGIN")
	if login == "" {
		login = "alice test"
	}
	pkgName := os.Getenv("GTF_LIVE_PACKAGE")
	if pkgName == "" {
		pkgName = "GUIFlex"
	}
	host, port, _ := strings.Cut(addr, ":")
	home := t.TempDir()
	eng, err := New(Config{Term: vt.New(160, 60), Headless: true, HomeDir: home, NoRC: true, Quiet: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	eng.Do(func(in *gtfparser.Interp) {
		in.Exec("/set mudlet_lua_dir=" + pinnedMudletLua(t))
		in.Exec("/set squatter_port=0")
		in.Exec("/set squatter_bind=127.0.0.1")
		in.Exec("/set squatter_dir=" + home + "/sq")
		in.Exec("/set squatter_name=pkg-live")
		in.Exec("/set squatter=on")
		eng.squatCheck()
		in.Exec("/addworld -Ttiny live " + host + " " + port)
		in.Exec("/connect live")
	})
	waitFor(t, "squatter listening", 10*time.Second, func() bool { return v(eng, "squatter_state") == "listening" })
	time.Sleep(1500 * time.Millisecond)
	eng.Do(func(in *gtfparser.Interp) { in.Exec("/send -wlive connect " + login) })

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	op := newPkgDisplay(t, eng, "operator", "gui-op", true)
	viewer := newPkgDisplay(t, eng, "viewer", "gui-viewer", true)
	for _, d := range []*pkgDisplay{op, viewer} {
		if err := d.link.Connect(ctx); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "the session on the window", 10*time.Second, func() bool { return len(op.link.Info().Sessions) == 1 })
	sid := op.link.Info().Sessions[0].ID

	res, err := op.link.Package(ctx, remote.PkgReq{Session: sid, Op: remote.PkgInstall, Arg: pkgName, Origin: mpkg.OriginRepo})
	if err != nil {
		t.Fatalf("install %s: %+v %v", pkgName, res, err)
	}
	t.Logf("engine: %s", res.Msg)
	var mudletOn bool
	var owned map[string]int
	eng.Do(func(*gtfparser.Interp) {
		mudletOn = eng.ls != nil && eng.ls.mudlet["live"] != nil
		owned = eng.pkgManager().Owned("live", pkgName)
	})
	if !mudletOn || len(owned) == 0 {
		t.Fatalf("%s does not run in the engine's world: mudlet %v, owned %v", pkgName, mudletOn, owned)
	}
	t.Logf("running in the engine's world: %v", owned)
	var trees int
	var widgets []string
	waitFor(t, pkgName+"'s windows on the attached window", 30*time.Second, func() bool {
		trees, widgets = op.mudletTrees("live")
		return trees > 0 && len(widgets) > 3
	})
	t.Logf("the window holds %d Mudlet trees, %d widgets", trees, len(widgets))
	waitFor(t, "the same windows on the viewer", 30*time.Second, func() bool { n, _ := viewer.mudletTrees("live"); return n == trees })

	lr, err := viewer.link.Package(ctx, remote.PkgReq{Session: sid, Op: remote.PkgList})
	if err != nil || len(lr.Packages) != 1 || !strings.EqualFold(lr.Packages[0].Name, pkgName) || len(lr.Packages[0].Running) == 0 {
		t.Fatalf("viewer list: %+v %v", lr, err)
	}
	if _, err := viewer.link.Package(ctx, remote.PkgReq{Session: sid, Op: remote.PkgDisable, Name: pkgName}); err == nil {
		t.Fatal("a viewer disabled a package")
	}
	ur, err := op.link.Package(ctx, remote.PkgReq{Session: sid, Op: remote.PkgUninstall, Name: pkgName})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("uninstall: %s (left %v)", ur.Msg, ur.Left)
	waitFor(t, pkgName+"'s windows gone", 30*time.Second, func() bool { _, w := op.mudletTrees("live"); return len(w) < len(widgets)/10 })
}
