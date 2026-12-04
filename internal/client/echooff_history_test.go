//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package client

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/net/nettest"
	"github.com/itsnotyoutoday/waypointmu/net/telnet"
)

// A line typed while the server has echo off (a password) is sent but never
// recorded: not in the input history the recall keys use, not in /recall's.
func TestEchoOffLineNotInHistory(t *testing.T) {
	r := newRig(t)
	srv := r.connect("w", "4000")
	r.a.Do(func(*gtfparser.Interp) { r.a.onKeys("look\r") })
	srv.Expect([]byte("look\r\n"))
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptEcho), []byte("Password: "))
	srv.Expect(nettest.IAC(telnet.DO, telnet.OptEcho))
	r.wait("Password:")
	time.Sleep(50 * time.Millisecond)
	r.a.Do(func(*gtfparser.Interp) { r.a.onKeys("hunter2secret\r") })
	srv.Expect([]byte("hunter2secret\r\n"))
	srv.Send(nettest.IAC(telnet.WONT, telnet.OptEcho), []byte("Welcome\r\n"))
	srv.Expect(nettest.IAC(telnet.DONT, telnet.OptEcho))
	r.wait("Welcome")
	time.Sleep(50 * time.Millisecond)
	r.a.Do(func(*gtfparser.Interp) { r.a.onKeys("say hi\r") })
	srv.Expect([]byte("say hi\r\n"))
	var hist, recall []string
	r.a.Do(func(in *gtfparser.Interp) {
		hist = in.InputHistory()
		recall = in.HistoryLines(gtfparser.HistInput, "")
	})
	if !slices.Equal(hist, []string{"look", "say hi"}) {
		t.Fatalf("keyboard history: %q", hist)
	}
	if strings.Contains(strings.Join(recall, "\n"), "hunter2secret") {
		t.Fatalf("/recall history kept the password: %q", recall)
	}
}
