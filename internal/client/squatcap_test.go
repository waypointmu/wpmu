// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"
	"testing"

	"github.com/waypointmu/waypointmu/tfe"
)

// The object editor's quiet commands reach gtf when both are logged in as the same
// character; gtf/squatcap.tf hides the markers and what lies between them.
func TestSquatcapGag(t *testing.T) {
	c, scr, d := newTestClient(t)
	c.Do(func(in *tfe.Interp) {
		in.Exec("/addworld w localhost 4000")
		in.Exec("/connect w")
	})
	srv := <-d.srv
	srv.Send([]byte("before\r\n" +
		"SQUATCAP-a6c0014d33e6-BEGIN\r\n" +
		"SQUATCAP-a6c0014d33e6-V:1^|^[format(figure,x)]\r\n" +
		"SQUATCAP-a6c0014d33e6-END\r\n" +
		"SQUATCAP-055e5a60b993-BEGIN\r\n" +
		"Room Zero/DESCRIBE - Set.\r\n" +
		"SQUATCAP-055e5a60b993-END\r\n" +
		"after\r\n"))
	waitScreen(t, c, scr, "after")
	txt := scr.Text()
	if !strings.Contains(txt, "before") || strings.Contains(txt, "SQUATCAP") || strings.Contains(txt, "DESCRIBE - Set") {
		t.Fatalf("capture lines shown:\n%s", scr.Dump())
	}
}
