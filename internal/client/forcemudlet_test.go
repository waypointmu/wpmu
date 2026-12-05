// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
)

// lua_force_mudlet reaches the resolver (mpkg Options.ForceMudlet): /worldset for one world, else /set.
func TestLuaForceMudletSetting(t *testing.T) {
	c, _, _ := newTestClient(t)
	var one, other string
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld a localhost 4000")
		in.Exec("/addworld b localhost 4001")
		in.Exec("/set lua_force_mudlet=json")
		in.Exec("/worldset a lua_force_mudlet=all")
		one, other = c.luaForceMudlet("a"), c.luaForceMudlet("b")
	})
	if one != "all" || other != "json" {
		t.Fatalf("a %q, b %q", one, other)
	}
}
