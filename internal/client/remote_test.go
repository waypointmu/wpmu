// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/lang/tf/boot"
	"github.com/waypointmu/waypointmu/remotecontrol"

	"github.com/waypointmu/wpmu/internal/layout"
)

// Only the player's typed /remote asks, only the keyboard answers, and the server's own input
// gives no consent and runs nothing refused.
func TestRemoteControlIsThePlayers(t *testing.T) {
	c, _, scr := luaClient(t)
	c.Do(func(*gtfparser.Interp) {
		c.rc.hub = c.devtoolsHub()
		c.rc.ctl.Store(remotecontrol.NewControl(remotecontrol.Config{App: "wpmu", Dir: t.TempDir(),
			Options: remotecontrol.Options{}, DefaultPort: 0, Host: rcHost{c}}))
	})
	typed := func(s string) { c.Do(func(*gtfparser.Interp) { c.keyboardKeys(s); c.afterTask() }) }
	state := func() (ask string, on, act bool) {
		c.Do(func(*gtfparser.Interp) { ask, on, act = c.rc.ask, c.rc.on, c.rc.act })
		return
	}
	do := func(f func() error) (err error) {
		c.Do(func(*gtfparser.Interp) { err = f() })
		return
	}

	c.Do(func(in *gtfparser.Interp) { in.Exec("/def m = /remote act"); in.Exec("/remote act") })
	typed("/m\r")
	typed("/eval /remote act\r")
	if err := do(func() error { return c.rcType("/remote act", []string{"enter"}) }); err == nil {
		t.Error("the server submitted /remote")
	}
	if ask, on, _ := state(); ask != "" || on {
		t.Fatalf("asked %q, on %v without a typed line\n%s", ask, on, scr.Text())
	}

	typed("/remote act\r")
	if ask, _, _ := state(); ask != "act" {
		t.Fatalf("the typed line did not ask\n%s", scr.Text())
	}
	if err := do(func() error { return c.rcType("y", nil) }); err != nil {
		t.Fatal(err)
	}
	if ask, on, _ := state(); ask != "act" || on {
		t.Fatal("the server answered /remote's question")
	}
	do(func() error { return c.rcType("", []string{"backspace"}) })
	typed("y")
	deadline := time.Now().Add(3 * time.Second)
	for _, on, _ := state(); !on && time.Now().Before(deadline); _, on, _ = state() {
		time.Sleep(10 * time.Millisecond)
	}
	if _, on, act := state(); !on || !act {
		t.Fatalf("not on after y\n%s", scr.Text())
	}
	c.Flush()
	if !strings.Contains(scr.Text(), "REMOTE ACT") {
		t.Errorf("no marker\n%s", scr.Text())
	}

	// a question waiting for the player does not see the server's keys
	answered := false
	c.Do(func(*gtfparser.Interp) {
		c.askKey(boot.Question{Text: "Allow it?"}, func(bool) { answered = true })
	})
	do(func() error { return c.rcType("y", []string{"backspace"}) })
	c.Do(func(*gtfparser.Interp) {
		if answered || len(c.asks) != 1 {
			t.Errorf("answered %v, %d waiting", answered, len(c.asks))
		}
		c.asks = nil
	})

	// nor can its clicks on the question bar (askbar.go)
	picked := false
	c.Do(func(*gtfparser.Interp) {
		c.askChoice(boot.Question{Title: "Install it", Text: "Install it?"},
			[]keyChoice{{'y', "install", func() { picked = true }}, {'n', "no", func() { picked = true }}}, 'n')
		c.asks[0].idle = true
		c.mouseOn = true
	})
	c.Flush()
	var x, y int
	for row, l := range strings.Split(scr.Text(), "\n") {
		if i := strings.Index(l, "[install]"); i >= 0 {
			x, y = len([]rune(l[:i]))+1, row
		}
	}
	if x == 0 {
		t.Fatalf("no question bar\n%s", scr.Text())
	}
	do(func() error { return c.rcClick(x, y, "click") })
	c.Do(func(*gtfparser.Interp) {
		if picked || len(c.asks) != 1 {
			t.Errorf("a remote click answered: %v, %d waiting", picked, len(c.asks))
		}
		c.asks = nil
	})

	for _, cmd := range []string{"/quit", "/sh true", "/remote off", "/package developer on", "/package yes",
		"/eval /quit", "/load x", "/connect example.com 23", "/connect -r box", "/winnav layout delete a",
		"/devtools eval tf 1", "/set gmcpplus_packages=automatic", "/help $(/quit)"} {
		if err := do(func() error { _, err := c.rcRun(cmd); return err }); err == nil {
			t.Errorf("%s was run", cmd)
		}
		if err := do(func() error { return c.rcType(cmd, []string{"enter"}) }); err == nil {
			t.Errorf("%s was submitted", cmd)
		}
		c.Do(func(in *gtfparser.Interp) {
			if line := in.Input().Text(); line != "" {
				t.Errorf("%s was left on the input line: %q", cmd, line)
				in.Input().Set("", 0)
			}
		})
	}
	if err := do(func() error { _, err := c.rcRun("/listsockets"); return err }); err != nil {
		t.Error(err)
	}

	typed("/remote off\r")
	if _, on, _ := state(); on {
		t.Error("still on after /remote off")
	}
}

func TestRemotePictureAndMask(t *testing.T) {
	text := "pw hunter22 ─│╭▀▄█▌░⣿ 界"
	cells := make([]layout.Cell, 0, 40)
	for _, r := range text {
		cells = append(cells, layout.Cell{R: r, A: layout.Attr{Bold: true, Underline: true}})
	}
	for len(cells) < 40 {
		cells = append(cells, layout.Cell{R: ' '})
	}
	b, err := rcPNG(cells, 40, 1, 0, 0, rcColours{depth: layout.DepthTrue})
	if err != nil || len(b) == 0 {
		t.Fatal(err)
	}
	rcMask(cells, 40, 1, func(s string) string { return strings.ReplaceAll(s, "hunter22", "[redacted]") }, []string{"hunter22"})
	sh := &rcScreen{cells: cells, w: 40, h: 1}
	if g := sh.grid(); strings.Contains(g, "hunter22") || !strings.Contains(g, "[redacted]") {
		t.Error(g)
	}
}
