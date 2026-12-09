package client

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
)

func TestGNextSoundRingsTheBell(t *testing.T) {
	c, scr, d := newTestClient(t)
	run := func(cmd string) {
		c.Do(func(in *gtfparser.Interp) { in.Exec(cmd); c.afterTask() })
	}
	run("/set gmcpplus_bell=on")
	run("/addworld w localhost 4000")
	run("/connect w")
	g := &gpGame{t: t, srv: <-d.srv}
	g.srv.Send(nettest.IAC(telnet.WILL, telnet.OptGMCP))
	// GNext.Sound is a part of the standard (ADR 0011): with the bell on it is not named unsupported
	g.wait(`"GNext 1"`)
	g.send("GNext.Core.Welcome", map[string]any{"edition": 1, "limits": map[string]any{}})
	g.wait(`GNext.Core.Client`)
	g.wait(`"unsupported":["GNext.Package.Upload","GNext.Frame"]`)
	if strings.Contains(string(g.sent), "GNext.Sound") {
		t.Fatalf("sound named unsupported with the bell on: %s", g.sent)
	}

	n := 0
	rings := func(event string) int {
		t.Helper()
		n++
		mark := fmt.Sprintf("mark %d.", n)
		c.Do(func(*gtfparser.Interp) { c.gp.belled = time.Time{} })
		before := scr.Bell
		g.send("GNext.Sound.Play", map[string]any{"event": event})
		g.srv.Send([]byte(mark + "\r\n"))
		waitScreen(t, c, scr, mark)
		return scr.Bell - before
	}
	for event, want := range map[string]int{"alert": 1, "alert.red": 1, "warning": 1, "ui.notify": 1,
		"select": 0, "alert_off": 0, "weapon.fire": 0} {
		if got := rings(event); got != want {
			t.Errorf("%s rang %d times, want %d", event, got, want)
		}
	}
	g.sent = nil
	run("/set gmcpplus_bell=off")
	g.wait(`"unsupported":["GNext.Package.Upload","GNext.Frame","GNext.Sound"]`) // a change: Core.Client again
	if got := rings("alarm"); got != 0 {
		t.Errorf("bell off rang %d times", got)
	}
}
