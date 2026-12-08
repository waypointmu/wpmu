// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
)

// Nothing but the line the player submitted at the keyboard may raise what code may do.
func TestOnlyTheKeyboardMayGiveTrust(t *testing.T) {
	c, srv, scr := luaClient(t)
	refusals := func() int {
		n := 0
		c.Do(func(*gtfparser.Interp) {
			sb := c.sessionOf("w").scr.SB
			for i := range sb.Logical() {
				var b strings.Builder
				for _, cell := range sb.Cells(i) {
					b.WriteRune(cell.R)
				}
				if strings.Contains(b.String(), "Refused: only a line you type") {
					n++
				}
			}
		})
		return n
	}
	exec := func(lines ...string) {
		c.Do(func(in *gtfparser.Interp) {
			for _, l := range lines {
				in.Exec(l)
			}
		})
	}
	typed := func(s string) {
		c.Do(func(*gtfparser.Interp) { c.keyboardKeys(s); c.afterTask() })
	}
	const cmd = "/package developer on"
	exec("/def m = "+cmd, "/def -t'zap*' zap = "+cmd, "/def -b'^G' g = "+cmd,
		`/def -b'^T' tt = /dokey dline%; /test input("`+cmd+`")%; /dokey newline`,
		"/def -hRESIZE r = "+cmd)
	for name, run := range map[string]func(){
		"exec (rc file, -c, a world's command)": func() { exec(cmd) },
		"a macro the player names":              func() { typed("/m\r") },
		"/eval typed":                           func() { typed("/eval " + cmd + "\r") },
		"a trigger on game text":                func() { srv.Send([]byte("zap\r\n")) },
		"a hook":                                func() { c.Do(func(in *gtfparser.Interp) { in.FireHookArgs("RESIZE", "1", "1") }) },
		"a key binding":                         func() { typed("\x07") },
		"a binding that fills the line and submits it": func() { typed("\x14") },
		"a timer":      func() { exec("/repeat -0.02 1 " + cmd) },
		"Lua":          func() { exec(`/lua wpmu.tf("` + cmd + `")`) },
		"yes":          func() { exec("/package yes") },
		"grant":        func() { exec("/package grant x fs:read:/profile/y") },
		"source trust": func() { exec("/package source trust r") },
		"install":      func() { exec("/package install x") },
		"mudletrepo":   func() { exec("/mudletrepo install x") },
		"extensions":   func() { exec("/extensions on cmcp-0.2") },
		"scripts on":   func() { exec("/scripts on") },
	} {
		before := refusals()
		run()
		deadline := time.Now().Add(3 * time.Second)
		for refusals() == before && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if refusals() == before {
			t.Errorf("%s: not refused\n%s", name, scr.Text())
		}
	}
	var dev, asked bool
	c.Do(func(*gtfparser.Interp) {
		dev = c.pkgManager().Developer()
		_, asked = c.Packages().Pending("w")
	})
	if dev || asked {
		t.Fatalf("a script got somewhere: developer %v, question %v", dev, asked)
	}
	before := refusals()
	typed(cmd + "\r")
	c.Do(func(*gtfparser.Interp) {
		q, ok := c.Packages().Pending("w")
		if !ok || q.Name != "developer" {
			t.Errorf("the typed line did not ask: %+v %v", q, ok)
		}
	})
	typed("/package yes\r")
	c.Do(func(*gtfparser.Interp) { dev = c.pkgManager().Developer() })
	if !dev || refusals() != before {
		t.Fatalf("typed by the player: developer %v, refusals %d\n%s", dev, refusals()-before, scr.Text())
	}
}

// asTyped runs a line as the player's own (what the keyboard path does).
func asTyped(c *Client, in *gtfparser.Interp, line string) {
	c.kbLine = line
	defer func() { c.kbLine = "" }()
	in.Exec(line)
}
