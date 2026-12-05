// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
)

// What wpmu kept under an attached world's old key (its TF name) moves to the relay identity, with
// backups as *.pre-relaykey; nothing is moved onto data the new key already has.
func TestRelayKeyMigrate(t *testing.T) {
	c, _, _ := newTestClient(t)
	home := wpmuHome(c.cfg.HomeDir)
	old, key := "w@relayhost", "game.example:4000 @relayhost"
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var oldPkg, newPkg, oldMud, newMud string
	c.Do(func(*gtfparser.Interp) {
		oldPkg = filepath.Join(home, "packages", "w_relayhost")
		newPkg = filepath.Join(home, "packages", strings.TrimPrefix(c.mudletHome(key), filepath.Join(home, "mudlet")+string(filepath.Separator)))
		oldMud, newMud = c.mudletHome(old), c.mudletHome(key)
	})
	write(filepath.Join(oldPkg, "index.json"), `{"schema":2}`)
	write(filepath.Join(oldMud, "profile.txt"), "mine")
	write(filepath.Join(home, "packages", "activations.json"), `{"schema":1,"global":[{"id":"x","state":"active","excluded":["w_relayhost"]}]}`)
	c.Do(func(*gtfparser.Interp) { c.relayKeyMigrate(old, key) })
	for _, p := range []string{filepath.Join(newPkg, "index.json"), filepath.Join(newMud, "profile.txt"),
		filepath.Join(oldPkg+".pre-relaykey", "index.json"), filepath.Join(oldMud+".pre-relaykey", "profile.txt"),
		filepath.Join(home, "packages", "activations.json.pre-relaykey")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("missing after the migration: %s", p)
		}
	}
	if _, err := os.Stat(oldPkg); err == nil {
		t.Error("the old package folder is still there")
	}
	b, _ := os.ReadFile(filepath.Join(home, "packages", "activations.json"))
	if strings.Contains(string(b), `"w_relayhost"`) || !strings.Contains(string(b), filepath.Base(newPkg)) {
		t.Errorf("activations.json: %s", b)
	}
	// a second world under the same old name with data already under the key: left alone
	write(filepath.Join(oldPkg, "index.json"), `{"schema":2}`)
	c.Do(func(*gtfparser.Interp) { c.relayKeyMigrate(old, key) })
	if _, err := os.Stat(filepath.Join(oldPkg, "index.json")); err != nil {
		t.Error("data under the old key was moved onto the new key's")
	}
}
