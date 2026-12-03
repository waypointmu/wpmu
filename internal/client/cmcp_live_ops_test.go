// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

// TestCmcpLiveOps runs the real client against the local Evennia test game (WPMU_LIVE=127.0.0.1:4101,
// WPMU_LIVE_LOGIN="alice test") with both presentations over the engine's CMCP core: board the
// Resolute, man ops (the operations screen shows), then the damage-team order (dmg.assign, team 3 to
// Port_Nacelle) and the game's reply. Skipped unless WPMU_LIVE is set.
func TestCmcpLiveOps(t *testing.T) {
	addr := os.Getenv("WPMU_LIVE")
	if addr == "" {
		t.Skip("set WPMU_LIVE=host:port (the local test game) to run")
	}
	login := os.Getenv("WPMU_LIVE_LOGIN")
	if login == "" {
		login = "alice test"
	}
	for _, mode := range []string{"native", "js"} {
		t.Run(mode, func(t *testing.T) {
			libs, _ := filepath.Abs(filepath.Join("..", "..", "testdata", "libs"))
			t.Setenv("WPMU_SCRIPTLIBS", libs)
			host, port, _ := strings.Cut(addr, ":")
			scr := vt.New(160, 50)
			c, err := New(Config{Term: scr, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Interactive: true, NoUpdateCheck: true})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(c.Close)
			exec(c, "/set cmcp_dev_loopback_http=on", "/set enable_builtin_cmcp2="+map[string]string{"native": "true", "js": "false"}[mode],
				"/connect "+host+" "+port)
			time.Sleep(1500 * time.Millisecond)
			exec(c, "connect "+login)
			ready := func() bool {
				ok := false
				c.Do(func(*gtfparser.Interp) { ok = c.fg != nil && c.fg.cm != nil && c.fg.cm.UI().State == "ready" })
				return ok
			}
			cmEventually(t, "CMCP ready", ready)
			for _, cmd := range []string{"unman", "board resolute", "man ops"} {
				exec(c, cmd)
				time.Sleep(1500 * time.Millisecond)
			}
			// the CMCP screen is drawn: the interpreted state holds the operations screen's bound tree
			cmEventually(t, "the operations screen", func() bool {
				m := capture(c, "").model
				return strings.Contains(m, "operations") && strings.Contains(m, `"widget"`)
			})
			var js bool
			c.Do(func(*gtfparser.Interp) { js = c.fg.cmcpJS })
			if js != (mode == "js") {
				t.Fatalf("presentation: js %v in mode %s", js, mode)
			}
			exec(c, "/cmcp screen fspace-federation/damage")
			time.Sleep(1200 * time.Millisecond)
			exec(c, "/cmcp send dmg.assign team=3 system=Port_Nacelle")
			time.Sleep(2500 * time.Millisecond)
			c.Flush()
			text := scr.Text()
			if strings.Contains(text, "% dmg.assign:") {
				t.Errorf("the order was refused:\n%s", scr.Dump())
			}
			if !strings.Contains(text, "cmcp> dmg assign") && !strings.Contains(text, "dmg assign") {
				t.Errorf("no echo of the order:\n%s", scr.Dump())
			}
			var pending int
			c.Do(func(*gtfparser.Interp) { pending = c.fg.cm.UI().Pending })
			if pending != 0 {
				t.Errorf("%d commands still wait for a reply", pending)
			}
			exec(c, "unman")
			time.Sleep(800 * time.Millisecond)
			if os.Getenv("WPMU_LIVE_DUMP") != "" {
				t.Log("\n" + scr.Dump())
			}
		})
	}
}
