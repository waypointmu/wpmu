// SPDX-License-Identifier: GPL-3.0-or-later

package relay

import (
	"context"
	"net"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/net/route"
)

func TestDialKind(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		c.Write([]byte("hi\r\n"))
		time.Sleep(time.Second)
	}()
	dial := func(ctx context.Context, host string, port int, useTLS bool) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	}
	mode := connectMode(url.Values{"tls": {"upgrade"}})
	f, err := dialKind(context.Background(), target{host: "127.0.0.1", port: ln.Addr().(*net.TCPAddr).Port}, mode, "", dial)
	if err != nil || f.Kind != route.KindPlain || string(f.Heard) != "hi\r\n" || f.remote == nil {
		t.Fatalf("%v %+v", err, f)
	}
	f.Conn.Close()
	if connectMode(url.Values{"tls": {"1"}}) != "" {
		t.Fatal("tls=1 is not a question")
	}
}
