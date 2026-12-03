package client

import (
	"context"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	gnet "github.com/itsnotyoutoday/waypointmu/net"
	"github.com/itsnotyoutoday/waypointmu/net/nettest"
	"github.com/itsnotyoutoday/waypointmu/net/telnet"
)

// mxpDialer is the test dialer with the client's real option choice (mxp=off refuses option 91).
type mxpDialer struct {
	fakeDialer
	c **Client
}

func (d *mxpDialer) Dial(ctx context.Context, w World, tr *DialTrace) (*gnet.Conn, error) {
	rw, srv := nettest.Pair(d.t)
	d.srv <- srv
	return gnet.NewConn(rw, gnet.Options{Without: (*d.c).mxpWithout()}), nil
}

func mxpClient(t *testing.T, setup ...string) (*Client, *nettest.Server, func(string) bool) {
	t.Helper()
	var cp *Client
	d := &mxpDialer{fakeDialer: fakeDialer{t: t, srv: make(chan *nettest.Server, 4)}, c: &cp}
	c, scr, _ := newTestClientWith(t, d)
	cp = c
	c.Do(func(in *gtfparser.Interp) {
		for _, s := range setup {
			in.Exec(s)
		}
		in.Exec("/addworld w localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var up bool
		c.Do(func(*gtfparser.Interp) { s := c.sessionOf("w"); up = s != nil && s.conn != nil })
		if up {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("never connected")
		}
	}
	shows := func(want string) bool {
		waitScreen(t, c, scr, want)
		return true
	}
	return c, srv, shows
}

func varOf(c *Client, name string) string {
	var v string
	c.Do(func(in *gtfparser.Interp) { v = in.Var(name) })
	return v
}

func waitVar(t *testing.T, c *Client, name, want string) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if varOf(c, name) == want {
			return
		}
	}
	t.Fatalf("%%%s = %q, want %q", name, varOf(c, name), want)
}

// A game without MXP or Pueblo: lines reach TF triggers and the screen exactly as before, markup-like
// text included.
func TestNoMXPLinesUntouched(t *testing.T) {
	c, srv, shows := mxpClient(t, `/def -t'<b>bold</b> & \\&hp;' seen = /set got=%{*}`)
	srv.Send([]byte("<b>bold</b> & &hp;\r\n"))
	shows("<b>bold</b> & &hp;")
	waitVar(t, c, "got", "<b>bold</b> & &hp;")
}

// mxp=off refuses option 91 (IAC DONT MXP), as wpmu always did.
func TestMXPOffRefuses(t *testing.T) {
	_, srv, _ := mxpClient(t, "/set mxp=off")
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptMXP))
	srv.Expect(nettest.IAC(telnet.DONT, telnet.OptMXP))
}

// MXP on: tags become styles and links, entities expand, TF triggers see the decoded text, secure
// tags on an open line stay text, and a send link chosen with Esc-; and Enter reaches the game as
// one typed command.
func TestMXPLinksEntitiesAndKeyboard(t *testing.T) {
	c, srv, shows := mxpClient(t, `/def -t'A door here*' seen = /set got=%{*}`)
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptMXP))
	srv.Expect(nettest.IAC(telnet.DO, telnet.OptMXP))
	srv.Send([]byte("\x1b[1z<!ENTITY hp \"42\">\r\n"))
	srv.Send([]byte("\x1b[1zA <send href=\"look door\" hint=\"Look\">door</send> here, HP &hp;.\r\n"))
	shows("A door here, HP 42.")
	waitVar(t, c, "got", "A door here, HP 42.")
	srv.Send([]byte("<send href=\"x\">open line</send>\r\n"))
	shows(`<send href="x">open line</send>`)

	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b;") })
	var sel uint32
	c.Do(func(*gtfparser.Interp) { sel = c.mx.sel })
	if sel == 0 {
		t.Fatal("Esc-; did not select the visible link")
	}
	c.Do(func(*gtfparser.Interp) { c.onKeys("\r") })
	srv.Expect([]byte("look door\r\n"))
}

// Esc-; is TinyFugue's /complete user_defined binding: with no link on screen TF keeps it.
func TestLinkKeyLeftToTFWithoutLinks(t *testing.T) {
	c, srv, shows := mxpClient(t)
	srv.Send([]byte("plain text\r\n"))
	shows("plain text")
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b;") })
	var sel uint32
	c.Do(func(*gtfparser.Interp) { sel = c.mx.sel })
	if sel != 0 {
		t.Fatal("the link key took Esc-; with no link visible")
	}
}

// Pueblo: the banner is answered, and an xch_cmd link sends its command.
func TestPuebloHandshakeAndLink(t *testing.T) {
	c, srv, shows := mxpClient(t)
	srv.Send([]byte("This world is Pueblo 1.10 Enhanced.\r\n"))
	srv.Expect([]byte("PUEBLOCLIENT 1.10\r\n"))
	srv.Send([]byte("</xch_mudtext><b>Exits:</b> <a xch_cmd=\"north\">North</a>\r\n"))
	shows("Exits: North")
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b;") })
	c.Do(func(*gtfparser.Interp) { c.onKeys("\r") })
	srv.Expect([]byte("north\r\n"))
}
