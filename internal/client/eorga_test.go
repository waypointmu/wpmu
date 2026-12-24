// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"crypto/ed25519"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	gnet "github.com/waypointmu/waypointmu/net"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/swp/wire"
)

// wireLines flattens the peer's events into "G:text" / "P:text" (game line / game prompt) entries.
func wireLines(evs ...wire.Event) (out []string) {
	add := func(kind string, prompt bool, spans []string) {
		p := "G:"
		switch {
		case kind == "echo":
			p = "E:"
		case kind != "game":
			return
		case prompt:
			p = "P:"
		}
		out = append(out, p+strings.Join(spans, ""))
	}
	for _, ev := range evs {
		switch e := ev.(type) {
		case wire.Backlog:
			for _, en := range e.Entries {
				if en.Line != nil {
					var s []string
					for _, sp := range en.Line.Spans {
						s = append(s, sp.S)
					}
					add(en.Line.Kind, en.Line.Prompt, s)
				}
			}
		case wire.Line:
			var s []string
			for _, sp := range e.Line.Spans {
				s = append(s, sp.S)
			}
			add(e.Line.Kind, e.Line.Prompt, s)
		}
	}
	return
}

// relayRun plays segments from a fake MUD into a wpmu with the squatter on, with a peer attached,
// and returns what the peer received and what wpmu's own input line shows.
func relayRun(t *testing.T, wait string, segs []string, until string) (peer []string, c *Client, scr interface{ Dump() string }, srv *nettest.Server, pc *wire.Client, id string) {
	t.Helper()
	cl, vs, d := squatClient(t, "/set prompt_wait="+wait)
	cl.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w localhost 4000")
		in.Exec("/connect w")
	})
	srv = <-d.srv
	srv.Send([]byte("Welcome\r\n"))
	waitScreen(t, cl, vs, "Welcome")
	pc, _ = pairPeer(t, cl, "admin", "phone")
	id = pc.Sessions()[0].ID
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := pc.Attach(ctx, id, nil, 0); err != nil {
		t.Fatal(err)
	}
	readUntilG(t, pc, func(l string) bool { return l == "G:Welcome" })
	for _, s := range segs {
		srv.Send([]byte(s))
		time.Sleep(40 * time.Millisecond)
	}
	got := readUntilG(t, pc, func(l string) bool { return l == until })
	return got, cl, vs, srv, pc, id
}

func readUntilG(t *testing.T, pc *wire.Client, pred func(string) bool) []string {
	t.Helper()
	var all []string
	deadline := time.After(5 * time.Second)
	for {
		select {
		case ev := <-pc.Events():
			ls := wireLines(ev)
			all = append(all, ls...)
			for _, l := range ls {
				if pred(l) {
					return all
				}
			}
		case <-deadline:
			t.Fatalf("timed out; lines so far: %q", all)
		}
	}
}

func TestRelayForwardsPromptMarkers(t *testing.T) {
	ga := string(nettest.IAC(telnet.GA))
	eor := string(nettest.IAC(telnet.EORc))
	will := func(o byte) string { return string(nettest.IAC(telnet.WILL, o)) }
	cases := []struct {
		name  string
		wait  string
		segs  []string
		want  []string // the peer's game lines after "Welcome", in order, ending with END
		input string   // wpmu's own prompt at the end
	}{
		{"EOR", "30", []string{will(25), "HP> " + eor, "END\r\n"}, []string{"P:HP> ", "G:END"}, "HP> "},
		{"GA", "30", []string{"HP> " + ga, "END\r\n"}, []string{"P:HP> ", "G:END"}, "HP> "},
		{"GA split after IAC", "30", []string{"HP> \xff", "\xf9", "END\r\n"}, []string{"P:HP> ", "G:END"}, "HP> "},
		{"timeout only", "0.1", []string{"HP> "}, []string{"P:HP> "}, "HP> "},
		{"ansi prompt text carries no escape bytes", "30", []string{"\x1b[1;36mHP\x1b[0m> " + ga}, []string{"P:HP> "}, "HP> "},
		{"prompt then text then new prompt", "30", []string{"A> " + ga, "hit\r\n", "B> " + ga}, []string{"P:A> ", "G:hit", "P:B> "}, "B> "},
		{"doubled IAC data byte", "30", []string{"x\xff\xff> " + ga}, []string{"P:x\u00ff> "}, "x\u00ff> "},
		{"GA after newline: no prompt line, no blank", "30", []string{"line\r\n" + ga, "END\r\n"}, []string{"G:line", "G:END"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			last := tc.want[len(tc.want)-1]
			peer, c, _, _, _, _ := relayRun(t, tc.wait, tc.segs, last)
			time.Sleep(150 * time.Millisecond)
			if strings.Join(peer, "|") != strings.Join(tc.want, "|") {
				t.Fatalf("peer got %q want %q", peer, tc.want)
			}
			var prompt string
			c.Do(func(*gtfparser.Interp) { prompt = c.fg().prompt })
			if prompt != tc.input {
				t.Fatalf("wpmu's input line prompt %q want %q", prompt, tc.input)
			}
		})
	}
}

// A line the peer sends answers the prompt: wpmu's own prompt is cleared; one wpmu sends clears it too.
func TestRelayPromptClearedOnAnswer(t *testing.T) {
	ga := string(nettest.IAC(telnet.GA))
	_, c, _, srv, pc, id := relayRun(t, "30", []string{"HP> " + ga}, "P:HP> ")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := pc.Send(ctx, id, "look"); err != nil {
		t.Fatal(err)
	}
	srv.Expect([]byte("look\r\n"))
	var prompt string
	eventually(t, "own prompt cleared by the peer's answer", func() bool {
		c.Do(func(*gtfparser.Interp) { prompt = c.fg().prompt })
		return prompt == ""
	})
	_ = gnet.Prompt{}
}

// A peer that attaches after the prompt was shown gets it in the backlog, flagged; one that attaches
// after the prompt was answered (wpmu typed a line) does not get the answered prompt as the live one.
func authKey(t *testing.T) (ed25519.PrivateKey, error) {
	k, err := auth.GenerateKey()
	return k, err
}

func TestRelayBacklogPrompt(t *testing.T) {
	ga := string(nettest.IAC(telnet.GA))
	_, c, _, srv, pc, id := relayRun(t, "30", []string{"HP> " + ga}, "P:HP> ")
	_ = pc
	key, _ := authKey(t)
	var code string
	c.Do(func(*gtfparser.Interp) {
		info, err := c.sq.sq.Pair("admin")
		if err != nil {
			t.Fatal(err)
		}
		code = info.Code
	})
	late, err := dialPeer(t, c, key, code, "tablet")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { late.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := late.Attach(ctx, id, nil, 0); err != nil {
		t.Fatal(err)
	}
	got := readUntilG(t, late, func(l string) bool { return l == "P:HP> " })
	if got[len(got)-1] != "P:HP> " {
		t.Fatalf("late peer: %q", got)
	}
	// the local player answers; a third peer attaching now must not be handed the answered prompt as pending
	c.Do(func(in *gtfparser.Interp) { in.Exec("/send look") })
	srv.Expect([]byte("look\r\n"))
	late2key, _ := authKey(t)
	c.Do(func(*gtfparser.Interp) {
		info, _ := c.sq.sq.Pair("admin")
		code = info.Code
	})
	third, err := dialPeer(t, c, late2key, code, "watch")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { third.Close() })
	if err := third.Attach(ctx, id, nil, 0); err != nil {
		t.Fatal(err)
	}
	got = readUntilG(t, third, func(l string) bool { return l == "E:look" })
	// the backlog lists the prompt and then the answer: a client replaying it sees the answer after the prompt
	if strings.Join(got, "|") != "G:Welcome|P:HP> |E:look" {
		t.Fatalf("third peer backlog: %q", got)
	}
}
