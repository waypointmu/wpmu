package client

import (
	"errors"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/gmcp/gnext"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
)

// SPEC.2 2.1.4, ADR 0007: a name under GNext.Relay. is never written on a direct connection to a game,
// whether the client's GNext layer or a script sends it.
func TestRelayNamesNeverReachAGame(t *testing.T) {
	c, _, d := newTestClient(t)
	run := func(cmd string) {
		c.Do(func(in *gtfparser.Interp) { in.Exec(cmd); c.afterTask() })
	}
	run("/addworld w localhost 4000")
	run("/connect w")
	g := &gpGame{t: t, srv: <-d.srv}
	g.srv.Send(nettest.IAC(telnet.WILL, telnet.OptGMCP))
	g.wait(`"GNext 1"`)

	var errs []error
	c.Do(func(*gtfparser.Interp) {
		s := c.sessions["w"]
		errs = append(errs,
			s.sendProto("gmcp", "GNext.Relay.Listen", `{"names":["Space.Event.*"]}`),
			s.sendProto("gmcp", "gnext.relay.other", `{}`),
			c.gm.Send("w", "GNext.Relay.Listen", map[string]any{"names": []string{}}))
		_ = c.gm.Send("w", "Core.Ping", nil) // after them, so that what they wrote would be before it
	})
	for i, err := range errs[:2] {
		if !errors.Is(err, gnext.ErrRelayName) {
			t.Errorf("send %d: %v", i, err)
		}
	}
	// the GNext layer's own send goes through the relay mux when one is up, which drops it
	if errs[2] != nil && !errors.Is(errs[2], gnext.ErrRelayName) {
		t.Errorf("gm.Send: %v", errs[2])
	}
	g.wait("Core.Ping")
	if strings.Contains(strings.ToLower(string(g.sent)), "relay") {
		t.Fatalf("a relay name reached the game: %q", g.sent)
	}
}
