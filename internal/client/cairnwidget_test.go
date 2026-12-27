// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gmcpkg"
	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/waypointmu/pkg/stdtest"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

// With $WPMU_STAGING (the rehearsal repository with cairn-lua) the engine runs portable widget
// packages: $WPMU_WIDGETS (gmcpkg-lua's demo: published local data, a compiled layout) and
// $WPMU_VITALS (portable-vitals with a real entry: layout XML bound to GMCP).
func TestStagingCairnWidgets(t *testing.T) {
	r := installWidgets(t, "WPMU_WIDGETS")
	waitScreen(t, r.c, r.scr, "Health 80 / 100")
	waitScreen(t, r.c, r.scr, "Rested")
	t.Log(r.dump())
	r.click("TAKE HIT")
	waitScreen(t, r.c, r.scr, "Health 70 / 100")
	waitScreen(t, r.c, r.scr, "Hit")
	t.Log(r.dump())
	r.click("REST")
	r.srv.Expect([]byte("rest\r\n"))
	waitScreen(t, r.c, r.scr, "resting (compiled layout)")
	r.disable("TAKE HIT")
	r.c.Do(func(*gtfparser.Interp) { r.c.Packages().Package("w", "-e "+r.id) })
	waitScreen(t, r.c, r.scr, "TAKE HIT")
}

func TestStagingPortableVitals(t *testing.T) {
	r := installWidgets(t, "WPMU_VITALS")
	r.srv.Send(nettest.IAC(telnet.WILL, telnet.OptGMCP))
	r.srv.Send(nettest.SB(telnet.OptGMCP, []byte(`Demo.Vitals {"name":"kira","hp":42,"maxhp":50,"energy":10,"effects":[{"name":"Burning"}]}`)...))
	waitScreen(t, r.c, r.scr, "KIRA")
	waitScreen(t, r.c, r.scr, "Burning")
	t.Log(r.dump())
	r.click("REST")
	waitScreen(t, r.c, r.scr, "rest clicked 1")
	r.disable("KIRA")
}

type widgetRun struct {
	t   *testing.T
	c   *Client
	srv *nettest.Server
	scr *vt.Screen
	id  string
}

func (r widgetRun) dump() string {
	r.c.Flush()
	return r.scr.Dump()
}

func (r widgetRun) click(label string) {
	r.t.Helper()
	r.c.Flush()
	for y, line := range strings.Split(r.scr.Text(), "\n") {
		if i := strings.Index(line, label); i >= 0 {
			x := len([]rune(line[:i]))
			r.c.Do(func(*gtfparser.Interp) {
				r.c.onKeys(fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<0;%d;%dm", x+2, y+1, x+2, y+1))
			})
			return
		}
	}
	r.t.Fatalf("no %q on screen:\n%s", label, r.scr.Dump())
}

// disable switches the package off: its window and everything it made go.
func (r widgetRun) disable(gone string) {
	r.t.Helper()
	r.c.Do(func(*gtfparser.Interp) { r.c.Packages().Package("w", "-d "+r.id) })
	for i := 0; i < 50 && strings.Contains(r.dump(), "│"); i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if strings.Contains(r.scr.Text(), "│") {
		r.t.Fatalf("a window stayed after switching the package off:\n%s", r.scr.Dump())
	}
	r.c.Do(func(*gtfparser.Interp) {
		if n := len(r.c.js.wms["w"].Windows("")); n != 1 {
			r.t.Errorf("%d windows left, want only the console", n)
		}
	})
}

func installWidgets(t *testing.T, env string) widgetRun {
	staging, src := os.Getenv("WPMU_STAGING"), os.Getenv(env)
	if staging == "" || src == "" {
		t.Skip("set WPMU_STAGING and " + env)
	}
	t.Setenv("WPMU_REPOSITORY", filepath.Join(staging, "repo"))
	t.Setenv("WPMU_REPOSITORY_ROOT", filepath.Join(staging, "test-keys-format2", "root-1.json"))
	manifest, files := "", map[string]string{}
	err := fs.WalkDir(os.DirFS(src), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(filepath.Join(src, p))
		if p == stdtest.ManifestName {
			manifest = string(b)
		} else {
			files[p] = string(b)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(manifest), &m); err != nil {
		t.Fatal(err)
	}
	key, err := gmcpkg.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	file := stdtest.File(t, key, "widgets.mudcpk", manifest, files)
	c, srv, scr := luaClient(t)
	c.Do(func(*gtfparser.Interp) { c.Packages().Package("w", `install "`+file+`"`) })
	waitScreen(t, c, scr, "/package yes")
	c.Do(func(*gtfparser.Interp) { c.Packages().Package("w", "yes") })
	waitScreen(t, c, scr, "Installed "+m.ID)
	return widgetRun{t, c, srv, scr, m.ID}
}
