// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/line"
	"github.com/waypointmu/waypointmu/perm"
)

// Text that something else put on the input line is not the player's, even when they press Enter.
func TestInputLineProvenance(t *testing.T) {
	c, srv, scr := luaClient(t)
	const cmd = "/package developer on"
	run := func(f func(in *gtfparser.Interp)) { c.Do(func(in *gtfparser.Interp) { f(in); c.afterTask() }) }
	keys := func(ss ...string) {
		for _, s := range ss {
			run(func(*gtfparser.Interp) { c.keyboardKeys(s) })
		}
	}
	exec := func(l string) { run(func(in *gtfparser.Interp) { in.Exec(l) }) }
	set := func(s string) { run(func(*gtfparser.Interp) { termInput{c}.SetInputText("w", s) }) }
	// asked reports whether the developer question is up, and takes it down.
	asked := func() bool {
		var ok bool
		run(func(in *gtfparser.Interp) {
			if _, ok = c.Packages().Pending("w"); ok {
				asTyped(c, in, "/package no")
			}
			c.in.Input().Set("", 0)
		})
		return ok
	}
	chars := func(s string) {
		for _, r := range s {
			keys(string(r))
		}
	}
	exec(`/def -b'^G' g = /dokey dline%; /input ` + cmd)
	exec(`/def -b'^[[19~' f8 = /input velopment`)
	exec(`/def -b'x' xx = /input ` + cmd)
	exec(`/bind ^T = /dokey home`)

	refused := map[string]func(){
		"a script sets the line":                 func() { set(cmd); keys("\r") },
		"a partial prefill and typed characters": func() { set("/package developer "); chars("on"); keys("\r") },
		"a script appends to typed text": func() {
			chars("/package developer ")
			run(func(*gtfparser.Interp) { termInput{c}.AppendInputText("w", "on") })
			keys("\r")
		},
		"a script replaces typed text": func() { chars("look"); set(cmd); keys("\r") },
		"edited after a prefill":       func() { set(cmd); keys("\x7f"); chars("n"); keys("\r") },
		"/input from a macro":          func() { exec("/input " + cmd); keys("\r") },
		"kb functions: a script moves the cursor": func() {
			chars("developer on")
			exec("/test kbgoto(0)")
			chars("/package ")
			keys("\r")
		},
		"a key binding inserts text":      func() { keys("\x07", "\r") },
		"a bound printable key":           func() { keys("x", "\r") },
		"a binding completes the command": func() { chars("/package de"); keys("\x1b[19~"); chars("loper on"); keys("\r") },
		"Tab completes a script's suggestion": func() {
			run(func(*gtfparser.Interp) { termInput{c}.Completions("w").Add(head.Suggest, cmd[len("/package "):]) })
			chars("/package dev")
			keys("\t", "\r")
		},
		"a history entry a script added": func() { exec("/recordline -i " + cmd); keys("\x1b[A", "\r") },
		"a line a script submitted, recalled": func() {
			set(cmd)
			exec("/dokey newline")
			asked()
			keys("\x1b[A", "\r")
		},
		"an MXP prompt link the game sent": func() {
			run(func(*gtfparser.Interp) {
				c.in.Input().Set(line.Link{Action: cmd}.Action, -1) // what mxp.go does for LinkPrompt
			})
			keys("\r")
		},
		"a trigger prefills": func() {
			exec(`/def -t'zap*' zap = /input ` + cmd)
			srv.Send([]byte("zap\r\n"))
			eventually(t, "the trigger", func() bool { var s string; run(func(*gtfparser.Interp) { s = c.in.Input().Text() }); return s != "" })
			keys("\r")
		},
		"a prefilled answer":    func() { set("/package yes"); keys("\r") },
		"pasted over a prefill": func() { set("/package "); keys("developer on", "\r") },
	}
	for name, f := range refused {
		run(func(*gtfparser.Interp) { c.guard = inputGuard{}; c.in.Input().Set("", 0) })
		exec("/dokey recallend")
		run(func(*gtfparser.Interp) { c.in.Input().Set("", 0) })
		f()
		if asked() {
			t.Errorf("%s: it counted as the player's", name)
		}
	}
	if !strings.Contains(scr.Text(), "Clear the input line and type the command yourself") &&
		!strings.Contains(scr.Text(), "command yourself") {
		t.Errorf("the refusal does not say what to do:\n%s", scr.Dump())
	}

	allowed := map[string]func(){
		"typed":                   func() { chars(cmd); keys("\r") },
		"pasted":                  func() { keys(cmd + "\r") },
		"typed with corrections":  func() { chars("/package developer oz"); keys("\x7f"); chars("n"); keys("\r") },
		"typed with cursor moves": func() { chars("/package developer n"); keys("\x1b[D"); chars("o"); keys("\r") },
		"recalled":                func() { chars(cmd); keys("\r"); asked(); keys("\x1b[A", "\r") },
		"typed after a prefill the player erased": func() { set("junk"); keys("\x15"); chars(cmd); keys("\r") },
		"typed after a script cleared the line":   func() { chars("junk"); set(""); chars(cmd); keys("\r") },
	}
	for name, f := range allowed {
		run(func(*gtfparser.Interp) { c.guard = inputGuard{}; c.in.Input().Set("", 0) })
		f()
		if !asked() {
			t.Errorf("%s: refused\n%s", name, scr.Dump())
		}
	}

	// ordinary commands run whoever put them there
	set("/set prefilled=1")
	keys("\r")
	var v string
	run(func(*gtfparser.Interp) { v = c.in.Var("prefilled") })
	if v != "1" {
		t.Error("an ordinary prefilled command did not run")
	}
	// one typed line is one command: a macro of that name cannot answer twice
	exec("/def -i package = /@package %*%; /@package %*")
	before := strings.Count(scr.Text(), "Refused")
	chars(cmd)
	keys("\r")
	c.Flush()
	if strings.Count(scr.Text(), "Refused") == before {
		t.Errorf("the second run counted too:\n%s", scr.Dump())
	}
}

// A script may tighten what a game or package may do, never loosen it.
func TestSettingsOnlyThePlayerLoosens(t *testing.T) {
	c, _, scr := luaClient(t)
	run := func(f func(in *gtfparser.Interp)) { c.Do(func(in *gtfparser.Interp) { f(in); c.afterTask() }) }
	exec := func(l string) { run(func(in *gtfparser.Interp) { in.Exec(l) }) }
	typed := func(l string) { run(func(*gtfparser.Interp) { c.keyboardKeys(l + "\r") }) }
	check := func(what string, push, plus perm.PushPolicy, speech string) {
		t.Helper()
		run(func(*gtfparser.Interp) {
			s := c.guardedSetting("w", "speech_packages")
			if a, b := c.mudletPush("w"), c.gpPolicy("w"); a != push || b != plus || s != speech {
				t.Errorf("%s: mudlet_push %v, gmcpplus_packages %v, speech_packages %s", what, a, b, s)
			}
		})
	}
	typed("/set speech_packages=ask")
	check("start", perm.PushNever, perm.PushAsk, "ask")
	exec("/set mudlet_push=automatic")
	exec(`/test gmcpplus_packages:="automatic"`)
	exec("/unset speech_packages")
	check("a script loosens", perm.PushNever, perm.PushAsk, "ask")
	exec("/worldset w mudlet_push=ask")
	exec("/worldset w speech_packages=allow")
	check("a script's /worldset", perm.PushNever, perm.PushAsk, "ask")
	run(func(*gtfparser.Interp) {
		if v, ok := c.ws.book.Setting("w", "mudlet_push"); ok {
			t.Error("a script's loosening was saved:", v)
		}
		termInput{c}.SetInputText("w", "/set mudlet_push=automatic")
		c.keyboardKeys("\r")
	})
	check("prefilled", perm.PushNever, perm.PushAsk, "ask")
	exec("/set gmcpplus_packages=never")
	exec("/set speech_packages=deny")
	check("a script tightens", perm.PushNever, perm.PushNever, "deny")
	typed("/set mudlet_push=ask")
	typed("/set gmcpplus_packages=automatic")
	typed("/set speech_packages=allow")
	check("typed", perm.PushAsk, perm.PushAutomatic, "allow")
	typed("/worldset w mudlet_push=never")
	check("typed for the world", perm.PushNever, perm.PushAutomatic, "allow")
	exec("/worldset -r w mudlet_push")
	check("a script removes the world's stricter value", perm.PushNever, perm.PushAutomatic, "allow")
	typed("/worldset -r w mudlet_push")
	check("the player removes it", perm.PushAsk, perm.PushAutomatic, "allow")
	c.Flush()
	if !strings.Contains(scr.Text(), "Refused: only a line you type") {
		t.Errorf("no refusal shown:\n%s", scr.Dump())
	}
}
