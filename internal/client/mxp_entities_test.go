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
