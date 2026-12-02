package client

import (
	"testing"
	"time"

	"github.com/itsnotyoutoday/wpmu/internal/net/nettest"
	"github.com/itsnotyoutoday/wpmu/internal/net/telnet"
	"github.com/itsnotyoutoday/gtfparser"
)

// /localecho negotiates TELNET ECHO as tf does: off sends IAC DO ECHO, on sends IAC DONT ECHO, and the engine's echo
// state is what the server agreed to.
func TestLocalEchoNegotiatesTelnetEcho(t *testing.T) {
	c, _, d := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	localEcho := func() bool {
		var on bool
		c.Do(func(in *gtfparser.Interp) { on = in.LocalEcho("w") })
		return on
	}
	waitFor := func(want bool, what string) {
		t.Helper()
		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			if localEcho() == want {
				return
			}
		}
		t.Fatalf("%s: local echo is %v", what, !want)
	}
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var up bool
		c.Do(func(*gtfparser.Interp) { s := c.sessionOf("w"); up = s != nil && s.conn != nil })
		if up {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("never connected")
		}
	}
	c.Do(func(in *gtfparser.Interp) { in.Exec("/localecho off") })
	srv.Expect(nettest.IAC(telnet.DO, telnet.OptEcho))
	if !localEcho() {
		t.Fatal("the echo state must not change before the server answers")
	}
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptEcho))
	waitFor(false, "after the server's WILL ECHO")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/localecho on") })
	srv.Expect(nettest.IAC(telnet.DONT, telnet.OptEcho))
	srv.Send(nettest.IAC(telnet.WONT, telnet.OptEcho))
	waitFor(true, "after the server's WONT ECHO")
}
