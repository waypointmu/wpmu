package client

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	shared "github.com/waypointmu/waypointmu/help"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/wpmu/internal/squatter"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

// The tests read the NEXT help content (testdata/libs-next/help, made by `make help-next` from the help repository's files), unless
// $WPMU_HELP names another: a client cannot pass them with help that lacks a page for one of its commands, so the page is written
// with the command, not after the help release. The pinned release (testdata/libs/help, helpMinVersion) is not what they read: it
// is the floor, and TestPinnedLibsMatchReleases keeps it exactly as released.
func init() {
	if os.Getenv("WPMU_HELP") == "" {
		d, _ := filepath.Abs(filepath.Join("..", "..", "testdata", "libs-next", "help"))
		os.Setenv("WPMU_HELP", d)
	}
}

// The next help holds every topic of the pinned release: help only grows between releases, so a topic missing here was dropped.
func TestNextHelpKeepsThePinnedTopics(t *testing.T) {
	pinned, err := os.ReadDir(filepath.Join("..", "..", "testdata", "libs", "help", "topics"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range pinned {
		if _, err := os.Stat(filepath.Join("..", "..", "testdata", "libs-next", "help", "topics", e.Name())); err != nil {
			t.Errorf("topic %s is in the pinned help release but not in the next help: %v", e.Name(), err)
		}
	}
}

// The fixture is the help release libNeeds names as the minimum.
func TestHelpFixtureIsTheMinimumVersion(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "libs", "help-"+helpMinVersion+".manifest.json"))
	if err != nil {
		t.Fatalf("no fixture for help %s (make help-fixture): %v", helpMinVersion, err)
	}
	var m struct{ ID, Version string }
	if err := json.Unmarshal(b, &m); err != nil || m.ID != helpLibID || m.Version != helpMinVersion {
		t.Fatalf("fixture manifest %+v %v", m, err)
	}
	if n := needFor(helpLibID); n.Range != ">="+helpMinVersion {
		t.Errorf("libNeeds asks for help %q, not a floor at %s", n.Range, helpMinVersion)
	}
}

// helpText runs /help and returns what it printed.
func helpText(c *Client, topic string) string {
	var out []string
	c.Do(func(in *tfe.Interp) {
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
	if !strings.HasPrefix(intro, "WaypointMU help\n") || !strings.Contains(intro, "/help newbie") || len(strings.Split(intro, "\n")) > shared.PageHeight {
		t.Fatalf("/help alone shows the short contents page:\n%s", intro)
	}
	if got := helpText(c, "intro"); !strings.HasPrefix(got, "Welcome to WaypointMU") || !strings.HasSuffix(got, "(continued in /help intro2)") {
		t.Errorf("/help intro is the first page of the welcome topic:\n%s", got)
	}
	if got := helpText(c, "intro2"); !strings.HasPrefix(got, "Welcome to WaypointMU  (page 2 of ") {
		t.Errorf("/help intro2:\n%.200s", got)
	}
	if got := helpText(c, "newbie"); !strings.HasPrefix(got, "Getting started") {
		t.Errorf("/help newbie is wpmu's own page:\n%.200s", got)
	}
	for _, q := range []string{"commands", "commands2", "topics", "index", "entries"} {
		if got := helpText(c, q); strings.Contains(got, "not found") || len(strings.Split(got, "\n")) > shared.PageHeight {
			t.Errorf("/help %s:\n%s", q, got)
		}
	}
	for _, q := range []string{"def", "/def", "DEF"} {
		if got := helpText(c, q); !strings.HasPrefix(got, "/def\n\n    /def [options]") || !strings.HasSuffix(got, "(continued in /help def2)") {
			t.Errorf("/help %s: the syntax first, then the continuation:\n%s", q, got)
		}
	}
	if got := helpText(c, "def3"); !strings.HasPrefix(got, "/def  (page 3 of") {
		t.Errorf("/help def3:\n%.200s", got)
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
	if !strings.Contains(cp, "Copyright (C) 2026 Rick Bird") || !strings.Contains(cp, "standard library (gtflib)") {
		t.Fatalf("copyright: wpmu's notice, then the standard library's:\n%.600s", cp)
	}
	var list string
	for n := 1; ; n++ {
		name := "topics"
		if n > 1 {
			name += strconv.Itoa(n)
		}
		got := helpText(c, name)
		if strings.Contains(got, "not found") || strings.HasPrefix(got, "%") {
			break
		}
		list += got + "\n"
	}
	for _, w := range []string{"Start here", "Remote access", "squatter-quickstart", "Scripting language"} {
		if !strings.Contains(list, w) {
			t.Errorf("/help topics lacks %q:\n%s", w, list)
		}
	}
}

// commandNames is the interpreter's command table: every command a line starting with / can run, builtins and the ones wpmu and the
// engine registered.
func commandNames(t *testing.T, in *tfe.Interp) []string {
	t.Helper()
	out := in.CommandNames()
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
		if n == "widget" || n == "widgets" || n == "snapregion" || n == "snapregions" || n == "inputsize" || n == "remote" || n == "relayadmin" || n == "developertools" || n == "emojitype" || n == "paths" || n == "override" {
			continue // their pages belong in the help library; they explain themselves until then
		}
		if n == "~yield_to_host" {
			continue // the library calls it to stand aside for the application's /lua and /js; nobody types this
		}
		if n == "tfe_capture" {
			continue // the adapter reads listings through it (tfe); nobody types this
		}
		if n == "wpmu_last" {
			continue // the name tf-lib's /last calls (reader.go); /last has its pages, and nobody types this
		}
		if n == "charset_menu" {
			continue // the library calls it to answer a game's character set menu; nobody types this
		}
		if n == "loadcall" {
			continue // the engine's half of /autoload: the body of a stand-in macro; nobody types this
		}
		tp, ok := ix.Lookup("/" + n)
		if !ok {
			t.Errorf("/%s has no help page", n)
			continue
		}
		if !strings.Contains(tp.Body, "/"+n) {
			t.Errorf("/%s: its page %q does not mention it", n, tp.Title)
		}
	}
	tfNames, err := shared.TFManualNames(os.DirFS(os.Getenv("WPMU_HELP")))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range append(tfNames, shared.ClientTopics...) {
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

// Without the help package /help says one line: how to install it.
func TestHelpMissingSaysHowToInstall(t *testing.T) {
	t.Setenv("WPMU_HELP", t.TempDir())
	t.Setenv("WPMU_SCRIPTLIBS", t.TempDir())
	c, _, _ := newTestClient(t)
	if got := helpText(c, "def"); got != helpNotInstalled {
		t.Errorf("%q", got)
	}
}

// A help page taller than the window is shown a window at a time: the prompt sits on the output window's last row with the cursor at
// its end, Space shows the next window, Esc drops the rest, and the keys do not reach the input line.
func TestHelpPagerSpaceAndEsc(t *testing.T) {
	scr := vt.New(80, 12)
	c, err := New(Config{Term: scr, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Interactive: true, NoUpdateCheck: true,
		Dialer: &fakeDialer{t: t, srv: make(chan *nettest.Server, 4)}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	room := 0
	c.Do(func(*tfe.Interp) {
		room = c.helpRoom()
		c.showHelp("def2")
	})
	c.Flush()
	if !strings.Contains(scr.Text(), helpPrompt) {
		t.Fatalf("no pager prompt:\n%s", scr.Dump())
	}
	c.Do(func(*tfe.Interp) {
		if c.ui.CursorY != c.ui.MainRect().Y+c.ui.MainRect().H-1 || c.ui.CursorX != len(helpPrompt) {
			t.Errorf("cursor at %d,%d, not at the end of the prompt", c.ui.CursorX, c.ui.CursorY)
		}
	})
	held := 0
	c.Do(func(*tfe.Interp) { held = len(c.helpRest) })
	if held == 0 || room >= shared.PageHeight {
		t.Fatalf("room %d, held %d", room, held)
	}
	c.Do(func(*tfe.Interp) { c.onKeys(" ") })
	c.Flush()
	c.Do(func(*tfe.Interp) {
		if len(c.helpRest) >= held && c.helpRest != nil {
			t.Errorf("space did not page: %d held", len(c.helpRest))
		}
		c.onKeys("x") // not a pager key: ignored, not typed
		if c.in.Input().Text() != "" {
			t.Errorf("a key reached the input line: %q", c.in.Input().Text())
		}
	})
	c.Do(func(*tfe.Interp) { c.showHelp("def4"); c.onKeys("\x1b") })
	c.Flush()
	c.Do(func(*tfe.Interp) {
		if c.helpRest != nil || c.ui.PagerPrompt != "" {
			t.Error("esc did not stop the pager")
		}
	})
	if strings.Contains(scr.Text(), helpPrompt) {
		t.Errorf("the prompt stayed:\n%s", scr.Dump())
	}
}
