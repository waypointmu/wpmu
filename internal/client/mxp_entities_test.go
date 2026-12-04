package client

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"

	"github.com/itsnotyoutoday/waypointmu/net/nettest"
	"github.com/itsnotyoutoday/waypointmu/net/telnet"
)

// mxpHandshake is what a CobraMUSH game sends when MXP is on (src/connd/net_telnet.c): IAC WILL
// MXP, and after the client's DO the empty subnegotiation that starts MXP, then the <SUPPORT>
// question on a secure line.
func mxpHandshake(t *testing.T, srv *nettest.Server) {
	t.Helper()
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptMXP))
	srv.Expect(nettest.IAC(telnet.DO, telnet.OptMXP))
	srv.Send(nettest.IAC(telnet.SB, telnet.OptMXP), []byte{telnet.IAC, telnet.SE})
	srv.Send([]byte("\x1b[1z<SUPPORT send a>\r\n"))
}

// A MUSH with MXP sends '<', '>' and '&' in text as entities, every line on a secure line with its
// colours as SGR (CobraMUSH's MXP encoder): the screen and TF triggers see the characters.
func TestMXPEntitiesFromAMUSH(t *testing.T) {
	c, srv, shows := mxpClient(t, `/def -t'<TL> Turbolift & more' seen = /set got=%{*}`)
	mxpHandshake(t, srv)
	srv.Send([]byte("\x1b[1z\x1b[1;36m&lt;TL&gt; Turbolift &amp; more\x1b[0m\r\n"))
	shows("<TL> Turbolift & more")
	waitVar(t, c, "got", "<TL> Turbolift & more")
}

// /restart carries the game connection with its telnet state: MXP stays negotiated, so the new
// process must go on decoding it (the game never says WILL MXP again).
func TestRestartKeepsMXP(t *testing.T) {
	r := newRig(t)
	srv := r.connect("w", "4000")
	mxpHandshake(t, srv)
	srv.Send([]byte("\x1b[1z&lt;A&gt; before\r\n"))
	r.wait("<A> before")
	if err := r.restart(false); err != nil {
		t.Fatal(err)
	}
	srv.Send([]byte("\x1b[1z\x1b[36m&lt;TL&gt; Turbolift\x1b[0m\r\n"))
	r.wait("<TL> Turbolift")
	mustNotContain(t, r.scr, "&lt;")
}

// The engine decodes MXP before its lines reach the squatter: a wpmu attached to it as a head
// (/attach) shows the characters, not the entities, live and in the replay.
func TestAttachedHeadSeesDecodedMXP(t *testing.T) {
	eng, escr, d := squatClient(t)
	eng.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w god pw localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Expect([]byte("connect god pw\r\n"))
	mxpHandshake(t, srv)
	srv.Send([]byte("\x1b[1z\x1b[36m&lt;TL&gt; Turbolift\x1b[0m\r\n"))
	waitScreen(t, eng, escr, "<TL> Turbolift")

	hc, hscr, _ := newTestClient(t)
	addr := v(eng, "squatter_addr")
	dir := filepath.Join(wpmuHome(hc.cfg.HomeDir), "attach")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "known_engines"), []byte(addr+" "+v(eng, "squatter_fingerprint")+"\n"), 0o600)
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/attach " + addr + " " + pairCode(t, eng, "operator")) })
	waitScreen(t, hc, hscr, "attached to "+addr)
	world := "w@127.0.0.1"
	eventually(t, "the attached world", func() bool {
		ok := false
		hc.Do(func(*gtfparser.Interp) { ok = hc.sessions[world] != nil })
		return ok
	})
	hc.Do(func(in *gtfparser.Interp) { in.Exec("/fg " + world) })
	waitScreen(t, hc, hscr, "<TL> Turbolift")
	srv.Send([]byte("\x1b[1z&lt;Exits&gt; Bridge &amp; Engineering\r\n"))
	waitScreen(t, hc, hscr, "<Exits> Bridge & Engineering")
	mustNotContain(t, hscr, "&lt;", "&amp;")
}

// A Pueblo world's banner came before /restart: the new process goes on reading its markup.
func TestRestartKeepsPueblo(t *testing.T) {
	r := newRig(t)
	srv := r.connect("w", "4000")
	srv.Send([]byte("This world is Pueblo 1.10 Enhanced.\r\n"))
	srv.Expect([]byte("PUEBLOCLIENT 1.10\r\n"))
	if err := r.restart(false); err != nil {
		t.Fatal(err)
	}
	srv.Send([]byte("</xch_mudtext><b>Exits:</b> &lt;TL&gt; Turbolift\r\n"))
	r.wait("Exits: <TL> Turbolift")
	mustNotContain(t, r.scr, "<b>", "&lt;")
}
