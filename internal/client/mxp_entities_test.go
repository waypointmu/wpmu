package client

import (
	"testing"

	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
)

// A MUSH offering MXP is refused, so it sends plain text: if one sends MXP entities and secure
// lines anyway, they show exactly as received, and triggers see the same text.
func TestMXPEntitiesShownAsReceived(t *testing.T) {
	c, srv, shows := mxpClient(t, `/def -t'*&lt;TL&gt;*' seen = /set got=%{*}`)
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptMXP))
	srv.Expect(nettest.IAC(telnet.DONT, telnet.OptMXP))
	srv.Send([]byte("\x1b[1z\x1b[1;36m&lt;TL&gt; Turbolift &amp; more\x1b[0m\r\n"))
	shows("&lt;TL&gt; Turbolift &amp; more")
	waitVar(t, c, "got", "&lt;TL&gt; Turbolift &amp; more")
}

// /restart carries the game connection; the new process still shows MXP and Pueblo text as text
// (nothing the old process saw can turn markup on).
func TestRestartKeepsMarkupOff(t *testing.T) {
	r := newRig(t)
	srv := r.connect("w", "4000")
	srv.Send([]byte("This world is Pueblo 1.10 Enhanced.\r\n"))
	r.wait("Pueblo 1.10 Enhanced.")
	srv.Send([]byte("\x1b[1z&lt;A&gt; before\r\n"))
	r.wait("&lt;A&gt; before")
	if err := r.restart(false); err != nil {
		t.Fatal(err)
	}
	srv.Send([]byte("</xch_mudtext><b>Exits:</b> &lt;TL&gt; Turbolift\r\n"))
	r.wait("<b>Exits:</b> &lt;TL&gt; Turbolift")
}
