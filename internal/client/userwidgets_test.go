// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/widgetset"
)

// wpmu.echo writes to the world's output from a script loaded with /loadjs (it used to fail with
// "this client has no console to write to").
func TestLoadJSEcho(t *testing.T) {
	c, scr, d := newTestClient(t)
	p := filepath.Join(t.TempDir(), "hello.js")
	if err := os.WriteFile(p, []byte(`export function start() { wpmu.echo("hello from a loaded script"); }`), 0o644); err != nil {
		t.Fatal(err)
	}
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w 127.0.0.1 4000")
		in.Exec("/connect w")
	})
	<-d.srv
	c.Do(func(in *gtfparser.Interp) { in.Exec("/loadjs " + p) })
	waitScreen(t, c, scr, "hello from a loaded script")
}

// A widget's script is loaded only while it is on, and /widget on from a macro is refused.
func TestUserWidgetSwitch(t *testing.T) {
	c, scr, d := newTestClient(t)
	p := filepath.Join(t.TempDir(), "hp.js")
	if err := os.WriteFile(p, []byte(`export function start() { wpmu.echo("hp widget started"); }`), 0o644); err != nil {
		t.Fatal(err)
	}
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/addworld w 127.0.0.1 4000")
		in.Exec("/connect w")
	})
	<-d.srv
	var loaded, before bool
	c.Do(func(in *gtfparser.Interp) {
		s := c.userWidgets()
		if err := s.Define(widgetDefForTest(p), ""); err != nil {
			t.Error(err)
			return
		}
		in.Exec("/widget on hp") // no one typed this
		before = widgetHost{c}.ScriptLoaded(c.jsWorld(), p)
		if _, err := s.On(c.jsWorld(), "hp", false); err != nil {
			t.Error(err)
		}
	})
	if before {
		t.Fatal("a line no one typed loaded a script")
	}
	waitScreen(t, c, scr, "hp widget started")
	c.Do(func(in *gtfparser.Interp) {
		if _, err := c.userWidgets().Off(c.jsWorld(), "hp", false); err != nil {
			t.Error(err)
		}
		loaded = widgetHost{c}.ScriptLoaded(c.jsWorld(), p)
	})
	if loaded {
		t.Fatal("off left the script loaded")
	}
}

func widgetDefForTest(p string) widgetset.Def { return widgetset.Def{ID: "hp", Script: p} }
