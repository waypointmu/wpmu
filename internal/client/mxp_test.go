package client

import (
	"context"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	gnet "github.com/waypointmu/waypointmu/net"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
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

// The terminal client does not support MXP: a game offering option 91 is always refused
// (IAC DONT MXP), whatever mxp is set to.
func TestMXPOffRefuses(t *testing.T) {
	_, srv, _ := mxpClient(t, "/set mxp=off")
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptMXP))
	srv.Expect(nettest.IAC(telnet.DONT, telnet.OptMXP))
}

func TestMXPRefusedByDefault(t *testing.T) {
	_, srv, _ := mxpClient(t)
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptMXP))
	srv.Expect(nettest.IAC(telnet.DONT, telnet.OptMXP))
}

// /set mxp=on and /set pueblo=auto are ignored: MXP is still refused, the Pueblo banner is still
// not answered, and the player is told once for each.
func TestMXPPuebloSettingsIgnored(t *testing.T) {
	_, srv, shows := mxpClient(t, "/set mxp=on", "/set pueblo=auto")
	shows(`mxp: "on" is ignored`)
	shows(`pueblo: "auto" is ignored`)
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptMXP))
	srv.Expect(nettest.IAC(telnet.DONT, telnet.OptMXP))
	srv.Send([]byte("This world is Pueblo 1.10 Enhanced.\r\n"))
	shows("This world is Pueblo 1.10 Enhanced.")
	time.Sleep(300 * time.Millisecond)
	srv.Send(nettest.IAC(telnet.WILL, telnet.OptMXP))
	srv.Expect(nettest.IAC(telnet.DONT, telnet.OptMXP)) // nothing else was written before it
}

// MXP-looking and Pueblo-looking text is plain text: shown exactly as received, tags and entities
// included, TF triggers see it too, and nothing on screen is a link.
func TestMXPPuebloTextIsPlain(t *testing.T) {
	c, srv, shows := mxpClient(t, `/def -t'*&lt;*' seen = /set got=%{*}`)
	srv.Send([]byte("\x1b[1z<send href=\"x\">y</send> &lt;\r\n"))
	shows(`<send href="x">y</send> &lt;`)
	waitVar(t, c, "got", `<send href="x">y</send> &lt;`)
	srv.Send([]byte("<b>x</b><BR>\r\n"))
	shows("<b>x</b><BR>")
	c.Do(func(*gtfparser.Interp) { c.onKeys("\x1b;") })
	var sel uint32
	var nlinks int
	c.Do(func(*gtfparser.Interp) { sel, nlinks = c.mx.sel, len(c.mxpVisibleLinks()) })
	if sel != 0 || nlinks != 0 {
		t.Fatalf("plain text has links: sel %d, visible %d", sel, nlinks)
	}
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
