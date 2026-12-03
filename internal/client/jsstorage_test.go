// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/net/nettest"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

// localStorage and wpmu.store reach the package's storage in ~/.wpmu/js-storage, per world, and
// survive a restart of wpmu.
func TestJSStorageWiredAndKept(t *testing.T) {
	home := t.TempDir()
	start := func() (*Client, *vt.Screen) {
		d := &fakeDialer{t: t, srv: make(chan *nettest.Server, 4)}
		scr := vt.New(100, 30)
		c, err := New(Config{Term: scr, HomeDir: home, NoRC: true, Quiet: true, Dialer: d, Interactive: true, NoUpdateCheck: true})
		if err != nil {
			t.Fatal(err)
		}
		c.Do(func(in *gtfparser.Interp) {
			in.Exec("/addworld w 127.0.0.1 4000")
			in.Exec("/addworld v 127.0.0.1 4001")
			in.Exec("/connect w")
		})
		<-d.srv
		return c, scr
	}
	c, scr := start()
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/js localStorage.setItem("k", "kept"); wpmu.store.set("s", {n: 7}).then(() => wpmu.tf.eval("/echo stored " + localStorage.getItem("k")), e => wpmu.tf.eval("/echo failed " + e))`)
	})
	waitScreen(t, c, scr, "stored kept")
	c.Close()

	c2, scr2 := start()
	t.Cleanup(c2.Close)
	c2.Do(func(in *gtfparser.Interp) {
		in.Exec(`/js wpmu.store.get("s").then(v => wpmu.tf.eval("/echo again " + localStorage.getItem("k") + " " + v.n))`)
	})
	waitScreen(t, c2, scr2, "again kept 7")
}
