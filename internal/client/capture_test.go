// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"errors"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/net/nettest"
	wsess "github.com/itsnotyoutoday/waypointmu/session"
)

// wpmu.session.capture: the commands go out between marker lines and the game's answer comes back
// to the script instead of the screen, the triggers and the history.
func TestLuaSessionCaptureQuietRead(t *testing.T) {
	c, srv, scr := luaClient(t, `/def -i -t'*hidden thing*' sawit = /echo TRIGGER FIRED`)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/lua local ls, err = wpmu.session.capture({"examine me"}, {timeout = 3000}); wpmu.echo("captured: " .. (ls and table.concat(ls, "|") or ("error " .. tostring(err))))`)
	})
	answerCapture(t, srv, "examine me", "A hidden thing.\r\nIt glows.\r\n", "after the capture\r\n")
	waitScreen(t, c, scr, "captured: A hidden thing.|It glows.")
	waitScreen(t, c, scr, "after the capture")
	text := scr.Text()
	for _, gone := range []string{"SQUATCAP", "TRIGGER FIRED"} {
		if strings.Contains(text, gone) {
			t.Fatalf("%q reached the screen:\n%s", gone, scr.Dump())
		}
	}
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) == "It glows." || strings.TrimSpace(l) == "A hidden thing." {
			t.Fatalf("a captured line reached the screen:\n%s", scr.Dump())
		}
	}
	var hist []string
	c.Do(func(in *gtfparser.Interp) { hist = in.HistoryLines(gtfparser.HistWorld, "w") })
	for _, h := range hist {
		if strings.Contains(h, "hidden thing") {
			t.Fatalf("a captured line is in the world's history: %q", hist)
		}
	}
}

// answerCapture reads a capture's lines from the game's side and answers with body between the
// markers, then after.
func answerCapture(t *testing.T, srv *nettest.Server, cmd, body, after string) {
	t.Helper()
	var got strings.Builder
	for !strings.HasSuffix(got.String(), "-END\r\n") {
		got.Write(srv.Read(1))
	}
	var begin, end string
	for _, l := range strings.Split(strings.TrimSpace(got.String()), "\r\n") {
		switch {
		case strings.HasSuffix(l, "-BEGIN"):
			begin = strings.TrimPrefix(l, "think ")
		case strings.HasSuffix(l, "-END"):
			end = strings.TrimPrefix(l, "think ")
		case l != cmd:
			t.Fatalf("unexpected line sent: %q", l)
		}
	}
	srv.Send([]byte(begin + "\r\n" + body + end + "\r\n" + after))
}

// As a relay, wpmu runs an attached display's quiet read on the session it holds
// (remote.Server.Capture); a session it does not hold answers ErrCaptureEnded.
func TestRelayCapture(t *testing.T) {
	c, srv, scr := luaClient(t)
	type res struct {
		lines []string
		err   error
	}
	got := make(chan res, 2)
	c.Do(func(*gtfparser.Interp) {
		c.sessionOf("w").squatID = "s1"
		c.relayCapture(nil, "nosuch", []string{"x"}, wsess.CaptureOptions{}, func(l []string, err error) { got <- res{l, err} })
		c.relayCapture(nil, "s1", []string{"examine me"}, wsess.CaptureOptions{}, func(l []string, err error) { got <- res{l, err} })
	})
	if r := <-got; !errors.Is(r.err, wsess.ErrCaptureEnded) {
		t.Fatalf("unknown session: %+v", r)
	}
	answerCapture(t, srv, "examine me", "One line.\r\n", "shown\r\n")
	r := <-got
	if r.err != nil || len(r.lines) != 1 || r.lines[0] != "One line." {
		t.Fatalf("%+v", r)
	}
	waitScreen(t, c, scr, "shown")
}
