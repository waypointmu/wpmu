// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/perm"
)

// wpmu's text permission prompt: one key answers it; "every world where it is active" is offered
// to a package the user installed, not to one a game delivered.
func TestPermAskChoices(t *testing.T) {
	c, scr, _ := newTestClient(t)
	var got []perm.Answer
	c.Do(func(*gtfparser.Interp) {
		c.permAsk(perm.Question{Principal: perm.Principal{Kind: perm.WorldPkg, ID: "mapper", World: "w"}, Cap: perm.Capability("net:example.com"), Why: "maps"},
			func(a perm.Answer) { got = append(got, a) })
		c.permAsk(perm.Question{Principal: perm.Principal{Kind: perm.WorldPkg, ID: "gamepkg", World: "w", Pushed: true}, Cap: perm.Capability("net:example.com")},
			func(a perm.Answer) { got = append(got, a) })
	})
	waitScreen(t, c, scr, "3 in every world where it is active")
	c.Do(func(*gtfparser.Interp) {
		if rest := c.answerKey("x"); rest != "x" {
			t.Errorf("a key that is no choice was taken: %q", rest)
		}
		c.answerKey("3")
	})
	waitScreen(t, c, scr, "gamepkg in w asks")
	c.Do(func(*gtfparser.Interp) {
		if rest := c.answerKey("3"); rest != "3" {
			t.Errorf("every world offered to a game's package")
		}
		c.answerKey("\r")
	})
	if len(got) != 2 || got[0] != perm.AllowEveryWorld || got[1] != perm.DenyAnswer {
		t.Fatalf("answers %v", got)
	}
}

// The user's own scripts are perm.User; a package is a world package of the world it runs in.
func TestPrincipalFromActivation(t *testing.T) {
	c, _, _ := newTestClient(t)
	var u, p perm.Principal
	c.Do(func(*gtfparser.Interp) { u, p = c.principal("w", "console"), c.principal("w", "pkg:mapper") })
	if u.Kind != perm.User || p.Kind != perm.WorldPkg || p.World != "w" || p.ID != "mapper" {
		t.Fatalf("user %+v, package %+v", u, p)
	}
}

// session:capture's prompt says that it sends commands quietly.
func TestPermWordingCapture(t *testing.T) {
	if w := permWording(perm.SessionCapture); !strings.Contains(w, "send commands") || !strings.Contains(w, "quietly") {
		t.Fatalf("%q", w)
	}
}
