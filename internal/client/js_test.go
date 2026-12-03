// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
)

// /js runs console code in the current world; a JS trigger runs after TF's on a game line; two /js
// lines typed before the console realm has loaded share one realm.
func TestJSConsoleTrigger(t *testing.T) {
	c, scr, d := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w 127.0.0.1 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/js var n = 0; wpmu.triggers.add({pattern: 'orc', fn: function() { n++; wpmu.tf.eval('/echo js saw ' + wpmu.line.text()) }})")
		in.Exec("/js wpmu.tf.eval('/echo js says ' + (6 * 7))")
	})
	waitScreen(t, c, scr, "js says 42")
	srv.Send([]byte("The orc attacks.\r\n"))
	waitScreen(t, c, scr, "js saw The orc attacks.")
}
