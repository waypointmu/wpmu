// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"strings"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
)

// A Mudlet script's addon command is listed by /commands, runs with /command (its handler gets
// sysCommandClicked), and is refused when commands_user says deny.
func TestAddonCommandsInWpmu(t *testing.T) {
	c, srv, scr := luaClient(t, `/set mudlet_lua_dir=`+pinnedMudletLua(t))
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/worldset w lua_mode=mudlet`)
		in.Exec(`/lua registerAnonymousEventHandler("sysCommandClicked", function(_, id) echo("clicked " .. id .. "\n") end)`)
		in.Exec(`/lua cmdId = addCommand{name = "Say hello", menuPath = "Greetings"}`)
		in.Exec(`/commands`)
		in.Exec(`/command say hello`)
	})
	srv.Send([]byte("sync line\r\n"))
	waitScreen(t, c, scr, "clicked 1")
	text := scr.Text()
	if !strings.Contains(text, "Greetings > Say hello") || !strings.Contains(text, "from your scripts") {
		t.Fatalf("/commands did not list the command:\n%s", scr.Dump())
	}
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/set commands_user=deny`)
		in.Exec(`/lua local id, msg = addCommand{name = "Nope"}; echo("refused: " .. tostring(msg) .. "\n")`)
	})
	srv.Send([]byte("sync two\r\n"))
	waitScreen(t, c, scr, "refused: console may not add commands")
}
