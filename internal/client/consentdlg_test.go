// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// The package and permission dialogs: what grants, and what never does.

import (
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/keys"
	"github.com/waypointmu/waypointmu/perm"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
)

func TestPermDialog(t *testing.T) {
	c, scr, _ := newTestClient(t)
	now := time.Unix(1000, 0)
	var got []perm.Answer
	c.Do(func(*gtfparser.Interp) {
		c.consent.off = false
		c.cfg.Now = func() time.Time { return now }
		for range 2 {
			c.permAsk(perm.Question{Principal: perm.Principal{Kind: perm.WorldPkg, ID: "mapper"}, Cap: perm.Capability("net:example.com"), Why: "maps"},
				func(a perm.Answer) { got = append(got, a) })
		}
	})
	waitScreen(t, c, scr, "> Don't allow <")
	press := func(after time.Duration, s ...string) {
		c.Do(func(*gtfparser.Interp) {
			now = now.Add(after)
			for _, k := range s {
				c.keyboardKeys(k)
			}
		})
		c.Flush()
	}
	// too soon, then more while still arriving, a paste, digits and words: nothing is answered
	press(100*time.Millisecond, "\x1b[A", "\r")
	press(400*time.Millisecond, "\r")
	press(time.Second, "\x1b[A\r")
	press(time.Second, "1", "2", "\r")
	press(time.Second, "y", "e", "s", "\r")
	waitScreen(t, c, scr, "Typing does not answer this")
	c.Do(func(*gtfparser.Interp) { // not the player's keys
		c.rcInjected(func() { c.onKeys("\x1b[A"); c.onKeys("\r") })
	})
	if len(got) != 0 {
		t.Fatalf("answered %v", got)
	}
	// "/" sets it aside for a command; Enter on the empty line brings it back
	press(time.Second, "/")
	waitScreen(t, c, scr, "[Review]")
	press(time.Second, "\x7f", "\r")
	waitScreen(t, c, scr, "> Don't allow <")
	if len(got) != 0 {
		t.Fatalf("answered %v", got)
	}
	// up once from the refusal is the widest grant offered; then the next question opens afresh
	press(time.Second, "\x1b[A")
	press(0, "\r")
	if len(got) != 1 || got[0] != perm.AllowAlways {
		t.Fatalf("answers %v", got)
	}
	press(time.Second)
	waitScreen(t, c, scr, "> Don't allow <")
	press(time.Second, "\r")
	if len(got) != 2 || got[1] != perm.DenyAnswer {
		t.Fatalf("answers %v", got)
	}
}

// A line written to look like another entry is shown whole, not filed under a kinder heading.
func TestConsentBody(t *testing.T) {
	var text strings.Builder
	for _, l := range consentBody(mpkg.Consent{Kind: mpkg.KindStd, Name: "a/b", Title: "Install \"b\" in w?", Lines: []string{
		"From: x.mudcpk",
		"May ask to fool you (already allowed): from the description",
		"Signed with key 0123 (data only)",
		"May ask to send commands to this world (allowed by installing): why",
		"May ask to see everything you type (asked when it is first used): x (already allowed): y",
	}}) {
		text.WriteString(strings.Repeat(" ", l.indent) + l.text + "\n")
	}
	s := text.String()
	for _, want := range []string{"The package says about itself:\n   May ask to fool you", "Allowed as soon as you install:\n • send commands to this world\n   why",
		"Also:\n  May ask to see everything you type"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, "Already allowed:") {
		t.Errorf("spoofed group:\n%s", s)
	}
}

// wpmu.keys takes a chord, never typing, wpmu's own keys or one TinyFugue has a binding for
// (tf-lib binds Alt+digit to its numeric argument, so that stays TinyFugue's).
func TestScriptKeys(t *testing.T) {
	c, _, _ := newTestClient(t)
	var hit []string
	c.Do(func(in *gtfparser.Interp) {
		reg := c.scripts().keys
		for _, chord := range []string{"Ctrl+Alt+F9", "Alt+1", "Alt+F8", "Ctrl+o"} {
			if _, err := reg.Bind("test", chord, func() {}); err != nil {
				t.Error(err)
			}
		}
		if _, err := reg.Bind("test", "a", func() {}); err == nil {
			t.Error("a bare letter was bound")
		}
		in.Exec("/def -b'^[[19;3~' = /echo mine") // Alt+F8 is the player's
		for _, seq := range []string{"\x1b[20;7~", "\x1b1", "\x1b[19;3~", "a", "\x0f"} {
			if c.scriptKey(seq) {
				chord, _ := keys.FromTerminal(seq)
				hit = append(hit, chord)
			}
		}
	})
	if strings.Join(hit, " ") != "Ctrl+Alt+F9" {
		t.Fatalf("taken: %v", hit)
	}
}
