// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/wpmu/internal/layout"
)

func TestTransferLineFits(t *testing.T) {
	tr := mpkg.Transfer{World: "w", Stage: mpkg.TransferDownloading, Name: "waypoint-vitals 1.2.0", N: 2, Of: 4,
		Done: 1 << 20, Total: 4 << 20, CanCancel: true}
	if s := transferText(tr, 100); !strings.Contains(s, "waypoint-vitals 1.2.0 (2/4) [######..................]  25%  1.0 MB / 4.0 MB") {
		t.Fatal(s)
	}
	for _, w := range []int{100, 80, 60, 40, 24, 12, 5, 0} {
		for _, stage := range []string{mpkg.TransferDownloading, mpkg.TransferChecking, mpkg.TransferFailed} {
			x := tr
			x.Stage, x.Message = stage, "Packages not installed: the server timed out."
			if s := transferText(x, w); utf8.RuneCountInString(s) > w {
				t.Fatalf("%d %s: %q", w, stage, s)
			}
		}
	}
	tr.Total = 0
	if s := transferText(tr, 80); strings.Contains(s, "[") || !strings.Contains(s, "1.0 MB") {
		t.Fatal(s)
	}
}

// The status message goes into a gap of the status line and over none of the fields.
func TestTransferStatusKeepsFields(t *testing.T) {
	text := func(cells []layout.Cell) (s string) {
		for _, c := range cells {
			s += string(c.R)
		}
		return s
	}
	row := func(s string) (out []layout.Cell) {
		for _, r := range s {
			out = append(out, layout.Cell{R: r})
		}
		return out
	}
	c, _, _ := newTestClient(t)
	v := &transferView{Transfer: mpkg.Transfer{Stage: mpkg.TransferDownloading}}
	for in, want := range map[string]string{
		"[world]_______________________________ 12:00": "[world]_ pkg: downloading ____________ 12:00",
		"[world] hp:100 mp:20 12:00":                   "[world] hp:100 mp:20 12:00",
	} {
		rows := [][]layout.Cell{row(in)}
		c.Do(func(*gtfparser.Interp) { c.transferStatusFor(v, rows) })
		if got := text(rows[0]); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
