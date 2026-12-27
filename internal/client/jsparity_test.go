// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"testing"
	"time"

	"github.com/waypointmu/gmcpkg"
	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/pkg/stdtest"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

// The same package written in both languages.
var parityEntries = map[string]string{
	"lua": `function start(api)
  api.on("connect", function() api.send("hello from the package") end)
  api.on("disconnect", function() api.log("warn", "saw the disconnect") end)
  api.on("line", function(text) if text == "ping" then api.send("pong") end end)
  api.on("command", "greet", function(rest) api.send("say hi " .. rest) end)
  api.on("input", function(text) if text == "n" then return "north" end end)
end`,
	"js": `export function start(api) {
  api.on("connect", () => api.send("hello from the package"));
  api.on("disconnect", () => api.log("warn", "saw the disconnect"));
  api.on("line", (text) => { if (text === "ping") api.send("pong"); });
  api.on("command", "greet", (rest) => api.send("say hi " + rest));
  api.on("input", (text) => { if (text === "n") return "north"; });
}`,
}

// An installed package gets lines, typed input and the connection events, and sends, whichever
// language it is written in.
func TestStdPackageParity(t *testing.T) {
	for _, lang := range []string{"lua", "js"} {
		t.Run(lang, func(t *testing.T) {
			key, err := gmcpkg.NewKey()
			if err != nil {
				t.Fatal(err)
			}
			file := stdtest.File(t, key, "p.mudcpk", `{"format":1,"id":"dev/me/parity","kind":"world","version":"1.0.0","title":"Parity","scope":"world",
				"targets":[{"platform":"waypointmu-engine","versions":"*","sandbox":"enforced"}],
				"permissions":[{"name":"lines","reason":"r"},{"name":"send","reason":"r"},{"name":"input","reason":"r"}],
				"entries":[{"lang":"`+lang+`","file":"main.`+lang+`","priority":1}]}`, map[string]string{"main." + lang: parityEntries[lang]})
			home := t.TempDir()
			start := func() (*Client, *nettest.Server, *vt.Screen) {
				d := &fakeDialer{t: t, srv: make(chan *nettest.Server, 4)}
				scr := vt.New(100, 30)
				c, err := New(Config{Term: scr, HomeDir: home, NoRC: true, Quiet: true, Dialer: d, Interactive: true, NoUpdateCheck: true, HTTP: offlineHTTP()})
				if err != nil {
					t.Fatal(err)
				}
				askInText(c)
				c.Do(func(in *gtfparser.Interp) {
					in.Exec("/addworld w localhost 4000")
					in.Exec("/connect w")
				})
				return c, <-d.srv, scr
			}
			typed := func(c *Client, s string) { c.Do(func(*gtfparser.Interp) { c.onKeys(s + "\r") }) }
			use := func(c *Client, srv *nettest.Server, scr *vt.Screen) {
				t.Helper()
				srv.Send([]byte("ping\r\n"))
				srv.Expect([]byte("pong\r\n"))
				typed(c, "greet all")
				srv.Expect([]byte("say hi all\r\n"))
				typed(c, "n")
				srv.Expect([]byte("north\r\n"))
				srv.Close()
				waitScreen(t, c, scr, "saw the disconnect")
			}

			c, srv, scr := start()
			// install once the world is up
			deadline := time.Now().Add(3 * time.Second)
			for up := false; !up; time.Sleep(10 * time.Millisecond) {
				c.Do(func(*gtfparser.Interp) { s := c.sessionOf("w"); up = s != nil && s.conn != nil })
				if !up && time.Now().After(deadline) {
					t.Fatal("never connected")
				}
			}
			c.Do(func(*gtfparser.Interp) { c.Packages().Package("w", `install "`+file+`"`) })
			waitScreen(t, c, scr, "/package yes")
			c.Do(func(*gtfparser.Interp) { c.Packages().Package("w", "yes") })
			waitScreen(t, c, scr, "Installed dev/me/parity")
			// "input" is not given by installing: the client asks when it is first used, and nothing
			// is delivered before the answer. Typing in progress does not answer it.
			waitScreen(t, c, scr, "asks to read and change")
			g, err := c.pkgManager().Std()
			if err != nil {
				t.Fatal(err)
			}
			allowed := func() (yes bool) {
				c.Do(func(*gtfparser.Interp) { yes, _ = g.Allowed("w", "dev/me/parity", "input") })
				return
			}
			c.Do(func(*gtfparser.Interp) { c.onKeys("say ") })
			c.Do(func(*gtfparser.Interp) { c.onKeys("2") })
			if allowed() {
				t.Fatal("a key typed into a command answered the question")
			}
			c.Do(func(*gtfparser.Interp) { c.onKeys("\r") })
			srv.Expect([]byte("say 2\r\n"))
			c.Do(func(*gtfparser.Interp) { c.onKeys("2") }) // always in w
			if !allowed() {
				t.Fatal("the answer was not kept")
			}
			use(c, srv, scr)
			c.Close()

			// the next start: the package is loaded by the connection and still hears it
			c, srv, scr = start()
			t.Cleanup(c.Close)
			srv.Expect([]byte("hello from the package\r\n"))
			use(c, srv, scr)
		})
	}
}
