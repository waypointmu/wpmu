package client

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
	shared "github.com/itsnotyoutoday/waypointmu/help"
	"github.com/itsnotyoutoday/wpmu/internal/squatter"
)

// helpText runs /help and returns what it printed.
func helpText(c *Client, topic string) string {
	var out []string
	c.Do(func(in *gtfparser.Interp) {
		c.capture = &out
		c.showHelp(topic)
		c.capture = nil
	})
	return strings.Join(out, "\n")
}

// /help shows WaypointMU's own topics only: the welcome page, commands with or without the slash, functions with or without the
// parentheses, a search for anything else. TinyFugue's manual is never shown, except its copyright notice under /help copyright.
func TestHelpShowsOurTopicsAndSearches(t *testing.T) {
	c, _, _ := newTestClient(t)
	intro := helpText(c, "")
	if !strings.HasPrefix(intro, "Welcome to WaypointMU") {
		t.Fatalf("/help alone shows the welcome page:\n%.300s", intro)
	}
	for _, q := range []string{"def", "/def", "DEF"} {
		if got := helpText(c, q); !strings.HasPrefix(got, "/def\n") {
			t.Errorf("/help %s:\n%.200s", q, got)
		}
	}
	if got := helpText(c, "strlen"); !strings.HasPrefix(got, "String functions") {
		t.Errorf("/help strlen:\n%.200s", got)
	}
	if got := helpText(c, "squatter"); !strings.Contains(got, "/squatter on") {
		t.Errorf("wpmu's own topics are there:\n%.300s", got)
	}
	for _, q := range []string{"addworld", "intro", "tf intro", "triggers"} {
		if got := helpText(c, q); strings.Contains(got, "TinyFugue manual") || strings.Contains(got, "Defines a new") {
			t.Errorf("/help %s shows TinyFugue's manual:\n%.300s", q, got)
		}
	}
	if got := helpText(c, "speedwalking mapping"); !strings.Contains(got, "mention") || !strings.Contains(got, "Mapping and speedwalking") {
		t.Errorf("a search lists the topics that mention every word:\n%s", got)
	}
	if got := helpText(c, "squatter-"); !strings.Contains(got, "squatter-control") || !strings.Contains(got, "squatter-pairing") {
		t.Errorf("names that start with the word:\n%s", got)
	}
	if got := helpText(c, "nosuchtopicxyz"); !strings.Contains(got, "not found") {
		t.Error(got)
	}
	cp := helpText(c, "copyright")
	if !strings.Contains(cp, "Copyright (C) 2026 Rick Bird") || !strings.Contains(cp, "TinyFugue's original copyright") {
		t.Fatalf("copyright: wpmu's notice, then the tf-lib library's:\n%.600s", cp)
	}
	list := helpText(c, "topics")
	for _, w := range []string{"Start here", "Commands", "Remote access", "squatter-quickstart", "/def"} {
		if !strings.Contains(list, w) {
			t.Errorf("/help topics lacks %q:\n%s", w, list)
		}
	}
}

// commandNames reads the interpreter's command table: every command a line starting with / can run, builtins and the ones wpmu and the
// engine registered.
func commandNames(t *testing.T, in *gtfparser.Interp) []string {
	t.Helper()
	v := reflect.ValueOf(in).Elem().FieldByName("cmds")
	if !v.IsValid() || v.Kind() != reflect.Map {
		t.Fatal("cannot read the interpreter's command table (gtfparser.Interp.cmds); update commandNames")
	}
	var out []string
	for _, k := range v.MapKeys() {
		out = append(out, k.String())
	}
	sort.Strings(out)
	if len(out) < 150 {
		t.Fatalf("only %d commands", len(out))
	}
	return out
}

// Every command wpmu accepts has a help page, and every name of TinyFugue's manual finds one of our topics.
func TestEveryCommandHasAHelpPage(t *testing.T) {
	c, _, _ := newTestClient(t)
	ix := c.loadHelp().ix
	if ix == nil {
		t.Fatal(c.loadHelp().err)
	}
	if errs := ix.Validate(); len(errs) > 0 {
		t.Fatal(strings.Join(errs, "\n"))
	}
	for _, n := range commandNames(t, c.in) {
		tp, ok := ix.Lookup("/" + n)
		if !ok {
			t.Errorf("/%s has no help page", n)
			continue
		}
		if !strings.Contains(tp.Body, "/"+n) {
			t.Errorf("/%s: its page %q does not mention it", n, tp.Title)
		}
	}
	for _, n := range append(shared.TFManualNames(), shared.ClientTopics...) {
		if _, ok := ix.Lookup(n); !ok {
			t.Errorf("/help %s finds nothing", n)
		}
	}
}

// Every topic the squatter help promises exists and is reachable by the names people type.
func TestHelpSquatterTopicsExist(t *testing.T) {
	c, _, _ := newTestClient(t)
	ix := c.loadHelp().ix
	if ix == nil {
		t.Fatal(c.loadHelp().err)
	}
	for _, n := range []string{"squatter", "/squatter", "squatter-quickstart", "squatter-address", "squatter-pairing", "/pair", "squatter-forwarding",
		"squatter-control", "squatter-variables", "squatter-security", "squatter-hooks", "squatter-trouble", "tinyfugue", "intro", "client", "keys", "install"} {
		if _, ok := ix.Lookup(n); !ok {
			t.Errorf("wpmu help has no topic %q", n)
		}
	}
	st, _ := ix.Lookup("squatter-variables")
	for _, v := range squatter.ConfigVars {
		if v == "squatter_control" {
			continue // designed, not built yet: documented in "Who types"
		}
		if !strings.Contains(st.Body, "`"+v+"`") {
			t.Errorf("the squatter settings topic does not mention %q", v)
		}
	}
}
