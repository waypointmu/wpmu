// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"context"
	"net"
	"testing"
	"time"

	gnet "github.com/waypointmu/waypointmu/net"
	"github.com/waypointmu/waypointmu/net/route"
)

// Finding out a plain port that greets: one connection, and what it said is not lost.
func TestDialFindsOutPlain(t *testing.T) {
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
		c.Write([]byte("hello there\r\n"))
		time.Sleep(time.Second)
		c.Close()
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	kind := ""
	conn, err := NetDialer{}.Dial(context.Background(), World{Name: "w", Host: "127.0.0.1", Port: port},
		&DialTrace{Mode: route.ModeUpgrade, Kind: func(k string) { kind = k }})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	select {
	case ev := <-conn.Events():
		if x, ok := ev.(gnet.Text); !ok || string(x.Data) != "hello there\r\n" && string(x.Data) != "hello there\n" {
			t.Fatalf("%#v", ev)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("nothing")
	}
	if kind != route.KindPlain {
		t.Fatal(kind)
	}
}
