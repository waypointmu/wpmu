// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package client

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/net/telnet"
	"github.com/waypointmu/waypointmu/remotecontrol"
)

// After real execs, ending a connection ends it: the game sees it close. (The new process used to
// keep the inherited socket besides its own copy, so /dc left the player connected.)
func TestRestartRealExecThenDisconnect(t *testing.T) {
	ln, port := game(t)
	p := startProc(t, "GTF_TEST_CMDS=/addworld w localhost "+port+"\n/connect w")
	g := acceptConn(t, ln)
	g.Write([]byte("hello\r\n"))
	p.waitFor("hello")
	for n := 1; n <= 2; n++ {
		p.keys("/restart\r")
		p.waitGeneration(n)
	}
	p.keys("/dc w\r")
	g.SetReadDeadline(time.Now().Add(8 * time.Second))
	if _, err := io.Copy(io.Discard, g); err != nil {
		t.Fatalf("the game never saw the connection close: %v", err)
	}
	p.keys("/quit\r")
}

// A game that has sent more than the client's queues hold when /restart is typed does not stop it:
// the reader is waiting for room, which only the loop that is restarting can make.
func TestRestartUnderAFlood(t *testing.T) {
	r := newRig(t)
	srv := r.connect("w", "4000")
	exec(r.a, `/def -t"last of the flood" ans = flood-answered`)
	var flood bytes.Buffer
	for range 3000 { // each prompt is an event of its own
		flood.WriteString("x\r\n")
		flood.Write(nettest.IAC(telnet.GA))
	}
	flood.WriteString("last of the flood\r\n")
	var err error
	done := make(chan struct{})
	held := make(chan struct{})
	release := make(chan struct{})
	r.a.Post(func(*gtfparser.Interp) {
		defer close(done)
		close(held)
		<-release
		err = r.a.Restart(false)
	})
	<-held
	srv.Send(flood.Bytes())
	time.Sleep(200 * time.Millisecond) // the queues fill while the loop is busy
	close(release)
	<-done
	if err != nil {
		t.Fatal(err)
	}
	r.wait("last of the flood")
	srv.Expect([]byte("flood-answered\r\n")) // what a trigger sent while the restart drained the queue
}

// Remote control after /restart is never more than both the launch options and what the player had.
func TestRestartRemoteChoice(t *testing.T) {
	off, inspect, act := remoteRec{}, remoteRec{Inspect: true}, remoteRec{Inspect: true, Act: true}
	opts := func(r remoteRec) remotecontrol.Options {
		return remotecontrol.Options{Inspect: r.Inspect, Act: r.Act}
	}
	for _, tc := range []struct{ launch, was, want remoteRec }{
		{act, act, act},
		{act, off, off},         // /remote off stays off
		{act, inspect, inspect}, // turned down stays down
		{inspect, act, inspect}, // turned up with /remote ends
		{off, act, off},         // turned on with /remote ends
		{inspect, inspect, inspect},
	} {
		r := newRig(t)
		r.a.Do(func(*gtfparser.Interp) {
			r.a.cfg.Remote = opts(tc.launch)
			was := tc.was
			r.a.restoreChoices(clientSection{Remote: &was})
			if r.a.cfg.Remote != opts(tc.want) {
				t.Errorf("launch %+v, was %+v: got %+v", tc.launch, tc.was, r.a.cfg.Remote)
			}
			var cs clientSection
			r.a.saveChoices(&cs) // and the next /restart keeps it so
			if cs.Remote == nil || *cs.Remote != tc.want {
				t.Errorf("launch %+v, was %+v: saved %+v", tc.launch, tc.was, cs.Remote)
			}
		})
	}
}

// The files the player loaded run again after /restart, and /scripts off is not forgotten.
func TestRestartLoadsScriptsAgain(t *testing.T) {
	r := newRig(t)
	srv := r.connect("w", "4000")
	file := filepath.Join(t.TempDir(), "mine.lua")
	src := `wpmu.alias{match = '^kk$', regex = true, fn = function() wpmu.send('from the script') end}`
	if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	exec(r.a, "/loadlua "+file, "/scripts off -w other")
	r.a.Do(func(*gtfparser.Interp) { r.a.onKeys("kk\r") })
	srv.Expect([]byte("from the script\r\n"))
	if err := r.restart(false); err != nil {
		t.Fatal(err)
	}
	r.wait("loading ")
	srv.Send([]byte("on we go\r\n"))
	r.wait("on we go")
	b := r.newClient()
	b.Do(func(*gtfparser.Interp) { b.onKeys("kk\r") })
	srv.Expect([]byte("from the script\r\n"))
	b.Do(func(*gtfparser.Interp) {
		if !b.scriptsDisabled("other") {
			t.Error("/scripts off was forgotten")
		}
	})
}

// /reboot is TinyFugue's name for it.
func TestRebootIsRestart(t *testing.T) {
	r := newRig(t)
	srv := r.connect("w", "4000")
	r.a.Do(func(in *gtfparser.Interp) { in.Exec("/reboot") })
	if r.newClient() == nil {
		t.Fatalf("/reboot did not restart:\n%s", r.scr.Dump())
	}
	srv.Send([]byte("still here\r\n"))
	r.wait("still here")
}

func TestRestartGoRunDetection(t *testing.T) {
	for path, want := range map[string]bool{
		"/var/folders/x/T/go-build1371047802/b001/exe/wpmu":                                                  true,
		"/home/u/.cache/go-build/66/66618c46802b82f99b7aa594cbc9dca2e097aaa202ef0fe2af863ea9922c1297-d/wpmu": true,
		"/usr/local/bin/wpmu":               false,
		"/Users/u/src/go-build/wpmu":        false,
		"/tmp/go-build123/b001/client.test": false,
	} {
		if got := builtByGoRun(path); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}

// The handoff is taken out of the environment (a wpmu started with /sh is a normal start), and the
// terminal settings travel outside the state file too.
func TestRestartEnvironmentIsTaken(t *testing.T) {
	for _, kv := range withTermios([]string{envState + "=/nowhere", envFDs + "="}, []byte("tio")) {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	spec, err := TakeRestoreSpec()
	if err != nil || spec == nil || string(spec.Termios) != "tio" {
		t.Fatalf("%+v %v", spec, err)
	}
	for _, k := range []string{envState, envFDs, envTerm} {
		if _, ok := os.LookupEnv(k); ok {
			t.Errorf("%s is still set", k)
		}
	}
}

// /worldset settings are read again after /restart: before, they were gone and the next /worldset
// rewrote worldsets.tf with only its own line. A choice about what games may do stays the player's:
// a script's looser value is not taken over.
func TestRestartKeepsWorldSettings(t *testing.T) {
	r := newRig(t)
	r.noRC = false
	r.connect("w", "4000")
	file := filepath.Join(r.home, ".wpmu", "worldsets.tf")
	exec(r.a, "/worldset w mouse=off", "/worldset other tls=pin")
	r.a.Do(func(in *gtfparser.Interp) {
		r.a.armChoices()
		in.Exec("/set mudlet_push=automatic") // not typed: held
	})
	if err := r.restart(false); err != nil {
		t.Fatal(err)
	}
	b := r.newClient()
	exec(b, "/worldset third tls=pin")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mouse=off", "other tls=pin", "third tls=pin"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("worldsets.tf lost %q:\n%s", want, data)
		}
	}
	b.Do(func(*gtfparser.Interp) {
		if v := b.guardedSetting("w", "mudlet_push"); v != "never" {
			t.Errorf("mudlet_push became %q through /restart", v)
		}
	})
}
