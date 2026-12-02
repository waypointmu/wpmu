// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package telnet

import (
	"testing"

	"github.com/itsnotyoutoday/gtf/internal/net/nettest"
	itel "github.com/itsnotyoutoday/gtf/internal/net/telnet"
)

func TestHandlersPicksByName(t *testing.T) {
	names := map[string]bool{}
	for _, n := range HandlerNames() {
		names[n] = true
	}
	for _, n := range []string{"naws", "charset", "gmcp", "ttype"} {
		if !names[n] {
			t.Fatalf("built-in handler %q missing from %v", n, HandlerNames())
		}
	}
	got := Handlers("naws", "charset", "nonesuch")
	if len(got) != 2 || got[0].Name() == got[1].Name() {
		t.Fatalf("want naws and charset, got %v", got)
	}
	if len(Handlers()) != 0 {
		t.Fatal("no names should give no handlers")
	}
}

// A connection without a GMCP handler refuses the server's offer.
func TestPlainClientRefusesGMCP(t *testing.T) {
	rw, srv := nettest.Pair(t)
	c := NewConn(rw, Options{Handlers: Handlers("naws")})
	defer c.Close()
	srv.Send(nettest.IAC(itel.WILL, itel.OptGMCP))
	srv.Expect(nettest.IAC(itel.DONT, itel.OptGMCP))
}

// A GMCP handler built with GMCP() announces exactly its packages.
func TestGMCPAnnouncesOnlyGivenPackages(t *testing.T) {
	rw, srv := nettest.Pair(t)
	c := NewConn(rw, Options{Handlers: []Handler{GMCP("Core 1", "NPC 1")}})
	defer c.Close()
	srv.Send(nettest.IAC(itel.WILL, itel.OptGMCP))
	srv.Expect(nettest.IAC(itel.DO, itel.OptGMCP))
	srv.Expect(nettest.SB(itel.OptGMCP, []byte(`Core.Hello {"client":"GTF","version":"0.1"}`)...))
	srv.Expect(nettest.SB(itel.OptGMCP, []byte(`Core.Supports.Set ["Core 1","NPC 1"]`)...))
}
