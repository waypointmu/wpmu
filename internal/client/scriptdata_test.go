// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"path/filepath"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/pkg/itemtree"
)

// One item tree per world: an item native Lua adds is in the client's tree and JavaScript finds
// it; wpmu.db keeps a file per name in the world's and owner's folder.
func TestScriptItemsAndDB(t *testing.T) {
	c, _, scr := luaClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/lua assert(wpmu.items.add("trigger", {name = "orc", patterns = {{type = "substring", text = "orc"}}, script = "x = 1"}))`)
		in.Exec(`/lua local db = assert(wpmu.db.open("kills")); db:exec("CREATE TABLE k (n INTEGER)"); db:exec("INSERT INTO k VALUES (?)", 7); db:close()`)
		in.Exec(`/lua local db = assert(wpmu.db.open("kills")); local rows = db:query("SELECT n FROM k"); wpmu.tf("/echo db " .. rows[1].n); db:close()`)
	})
	waitScreen(t, c, scr, "db 7")
	var n int
	c.Do(func(*gtfparser.Interp) {
		if tree := c.items["w"]; tree != nil {
			n, _ = tree.Count(itemtree.KindTrigger)
		}
	})
	if n != 1 {
		t.Fatalf("w's tree holds %d triggers, want 1", n)
	}
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/js wpmu.tf.eval('/echo js found ' + wpmu.items.find('trigger', 'orc').length)`)
	})
	waitScreen(t, c, scr, "js found 1")

	files, _ := filepath.Glob(filepath.Join(wpmuHome(c.cfg.HomeDir), "db", "w", "*", "kills.sqlite"))
	if len(files) != 1 {
		t.Fatalf("database files %v", files)
	}
}

func TestSafeOwner(t *testing.T) {
	if got := safeOwner("console"); got != "console" {
		t.Errorf("console -> %q", got)
	}
	a, b := safeOwner("pkg:a.b"), safeOwner("pkg:a_b")
	if a == b || filepath.Base(a) != a {
		t.Errorf("pkg owners %q %q", a, b)
	}
}

// Mudlet mode shares the world's tree: an alias permAlias makes is the one JavaScript finds, and
// it runs at the send boundary.
func TestMudletItemsShared(t *testing.T) {
	c, srv, scr := luaClient(t, `/set mudlet_lua_dir=`+pinnedMudletLua(t))
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/worldset w lua_mode=mudlet`)
		in.Exec(`/lua permAlias("greet", "", "^hi$", [[send("hello")]])`)
		in.Exec(`/js wpmu.tf.eval('/echo js found ' + wpmu.items.find('alias', 'greet').length)`)
	})
	waitScreen(t, c, scr, "js found 1")
	c.Do(func(in *gtfparser.Interp) { in.Exec(`/send hi`) })
	srv.Expect([]byte("hello\r\n"))
}
