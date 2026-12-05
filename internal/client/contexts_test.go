// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"strings"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/core"
)

// The execution contexts (waypointmu doc 24 P2): TF has its context from the start, a world's Lua
// state opens its world context, received lines go through the sequencer (TF, the world context,
// then display) and each world's state is published per line.
func TestContextsLinesAndWorldContext(t *testing.T) {
	c, srv, scr := luaClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/lua wpmu.on('line', function(l) if l.text:find('hides') then return {gag = true} end end)`)
	})
	srv.Send([]byte("Lua hides this one.\r\nfirst\r\nsecond\r\n"))
	waitScreen(t, c, scr, "second")
	var (
		tfCtx, worldCtx bool
		stats           core.LineStats
		st              *core.WorldState
		dbg             []string
	)
	c.Do(func(*gtfparser.Interp) {
		_, tfCtx = c.cx.cs.Get(core.ContextID(core.KindTF, ""))
		_, worldCtx = c.cx.cs.World("w")
		stats = c.cx.lines.Stats("w")
		st = c.cx.mirrors.Load("w")
		for _, ci := range c.dbgr.srv.Contexts() {
			dbg = append(dbg, ci.ID)
		}
	})
	if !tfCtx || !worldCtx {
		t.Fatalf("contexts: tf %v, world:w %v", tfCtx, worldCtx)
	}
	if stats.Lines < 3 || stats.Hits < 3 {
		t.Fatalf("line stats %+v, want at least 3 lines, all through the world stage", stats)
	}
	if st == nil || st.World != "w" || !st.Connected || st.Seq < 3 {
		t.Fatalf("world state %+v", st)
	}
	if strings.Contains(scr.Text(), "Lua hides this one.") {
		t.Fatalf("the world stage's gag was lost:\n%s", scr.Dump())
	}
	if len(dbg) == 0 {
		t.Fatal("the debugger lists no contexts")
	}
}
