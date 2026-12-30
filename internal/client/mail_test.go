// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/tfe"
)

// %MAIL is watched every %maildelay: new mail raises MAIL (with its notice) once and counts in
// nmail(); reading or emptying the file clears it.
func TestLocalMailIsWatched(t *testing.T) {
	c, scr, _ := newTestClient(t)
	box := filepath.Join(t.TempDir(), "mbox")
	write := func(text string, read, written time.Time) {
		t.Helper()
		if err := os.WriteFile(box, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(box, read, written); err != nil {
			t.Fatal(err)
		}
	}
	old, now := time.Now().Add(-time.Hour), time.Now()
	write("", old, old)
	c.Do(func(in *tfe.Interp) {
		in.Exec("/set maildelay=0:00:00.05")
		in.Exec("/def -hMAIL mailed = /set got=$[got + 1]")
		in.Exec("/set got=0")
		in.Exec("/set MAIL=" + box)
	})
	count := func() (n string) {
		c.Do(func(in *tfe.Interp) { in.Exec("/test n := nmail()"); n = in.Var("n") + "/" + in.Var("got") })
		return
	}
	is := func(want string) {
		t.Helper()
		eventually(t, "nmail/hooks "+want, func() bool { return count() == want })
	}
	is("0/0")
	write("From a friend\n", old, now)
	is("1/1")
	time.Sleep(200 * time.Millisecond) // several looks: still the one arrival
	is("1/1")
	write("From a friend\n", now.Add(time.Minute), now) // read
	is("0/1")
	write("From a friend\nFrom another\n", now.Add(time.Minute), now.Add(2*time.Minute))
	is("1/2")
	write("", old, now)
	is("0/2")

	// %maildelay=0 stops the watching
	c.Do(func(in *tfe.Interp) { in.Exec("/set maildelay=0") })
	write("From a third\n", old, now.Add(3*time.Minute))
	time.Sleep(200 * time.Millisecond)
	is("0/2")

	// the default notice names the file
	c.Do(func(in *tfe.Interp) { in.Exec("/undef mailed"); in.Exec("/set maildelay=0:00:00.05") })
	waitScreen(t, c, scr, "You have new mail in")
}
