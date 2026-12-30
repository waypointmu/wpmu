// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/waypointmu/world"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

// cairnClient is a test client started as wpmu starts: cairn-tf's entry point (the pinned copy in
// testdata/libs) loads tf-lib with /load, then cairn-worlds.tf, whose /addworld and /listworlds
// open the world dialogs.
func cairnClient(t *testing.T) (*Client, *vt.Screen, *fakeDialer) {
	t.Helper()
	libs, err := filepath.Abs("../../testdata/libs")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WPMU_SCRIPTLIBS", libs)
	c, scr, d := newTestClientCfg(t, Config{})
	if !c.boot.Cairn() || !c.boot.Finished() {
		t.Fatal("cairn-tf did not run the start-up")
	}
	var dlgs string
	c.Do(func(in *tfe.Interp) { dlgs = in.Var("wpmu_dialogs") })
	if dlgs == "" {
		t.Fatal("no %wpmu_dialogs")
	}
	c.Flush()
	if s := scr.Text(); strings.Contains(s, "Redefined macro addworld") || strings.Contains(s, "conflicts with the builtin") {
		t.Fatalf("cairn-worlds.tf was not quiet:\n%s", s)
	}
	return c, scr, d.(*fakeDialer)
}

func dlgClient(t *testing.T) (*Client, func(keys ...string), func() string) {
	t.Helper()
	c, scr, _ := cairnClient(t)
	c.Do(func(in *tfe.Interp) { in.Exec("/visual on") })
	keys := func(ks ...string) {
		for _, k := range ks {
			c.Do(func(*tfe.Interp) { c.onKeys(k) })
		}
	}
	screen := func() string {
		c.Flush()
		return scr.Text()
	}
	return c, keys, screen
}

func worldFile(t *testing.T, c *Client) string {
	var p string
	c.Do(func(*tfe.Interp) { p = worldFilePath(c) })
	if !strings.HasPrefix(p, c.cfg.HomeDir) {
		t.Fatalf("the world file %s is outside the test's home %s", p, c.cfg.HomeDir)
	}
	os.MkdirAll(filepath.Dir(p), 0o700)
	return p
}

func dlgOpen(c *Client) (title string) {
	c.Do(func(*tfe.Interp) {
		if c.dlg != nil {
			title = c.dlg.title
		}
	})
	return
}

// /addworld with no arguments opens the form; Tab moves through it, the password is masked, Enter
// defines the world and the Save box writes its line to the world file (other lines kept).
func TestAddworldForm(t *testing.T) {
	c, keys, screen := dlgClient(t)
	wf := worldFile(t, c)
	os.WriteFile(wf, []byte("; my worlds\n/test addworld(\"Old\", \"tiny\", \"old.example\", \"23\")\n"), 0o600)
	keys("/addworld", "\r") // typed: cairn-tf's macro opens the form
	if got := dlgOpen(c); got != "Add world" {
		t.Fatalf("/addworld with no arguments opened %q", got)
	}
	if s := screen(); !strings.Contains(s, "Add world") || !strings.Contains(s, "Save to ") {
		t.Fatalf("form not drawn:\n%s", s)
	}
	keys("Cave", "\t", "cave.example.org", "\t", "4201", "\t", "bob", "\t", "sw0rd fish", "\t", "\x1b[C") // Type: tiny
	if s := screen(); strings.Contains(s, "sw0rd") || !strings.Contains(s, "••••") {
		t.Fatalf("password not masked:\n%s", s)
	}
	keys("\t", "\t", "\x1b[C") // past Other type; game type: the next choice after auto
	keys("\t", "Caves")        // Group
	keys("\t", " ")            // TLS on
	keys("\r")
	if got := dlgOpen(c); got != "" {
		t.Fatalf("form still open (%q):\n%s", got, screen())
	}
	var w tfe.WorldInfo
	var ok bool
	c.Do(func(in *tfe.Interp) { w, ok = in.World("Cave") })
	if !ok || w.Host != "cave.example.org" || w.Port != "4201" || w.Character != "bob" || w.Password != "sw0rd fish" ||
		w.Type != "tiny" || !w.SSL {
		t.Fatalf("world defined as %+v (%v)", w, ok)
	}
	b, _ := os.ReadFile(wf)
	want := `/test addworld("Cave", "tiny", "cave.example.org", "4201", "bob", "sw0rd fish", "", "x")`
	if !strings.Contains(string(b), "; my worlds\n") || !strings.Contains(string(b), "addworld(\"Old\"") || !strings.Contains(string(b), want) {
		t.Fatalf("world file:\n%s", b)
	}
	var line string
	c.Do(func(in *tfe.Interp) {
		ww, _ := in.World("Cave")
		line = worldLine(ww)
	})
	if line != want {
		t.Fatalf("worldLine %q", line)
	}
	if !strings.Contains(screen(), "Added world Cave") {
		t.Fatal("no confirmation in the output")
	}
	var group string
	c.Do(func(*tfe.Interp) { group, _ = c.ws.book.Setting("Cave", world.GroupSetting) })
	if group != "Caves" {
		t.Fatalf("the form's Group is the world's group setting: %q", group)
	}
}

// The world file line is exactly what /saveworld writes (TinyFugue's format), and lineWorld reads
// the name back from both forms.
func TestWorldLineMatchesSaveworld(t *testing.T) {
	c, _, _ := dlgClient(t)
	dir := t.TempDir()
	c.Do(func(in *tfe.Interp) {
		in.Exec(`/test addworld("A\"b", "lp", "h", "1", "c d", "p\\q", "", "xe")`)
		in.Exec(`/test addworld("Plain", "")`)
		in.Exec("/saveworld " + dir + "/w.tf")
	})
	b, err := os.ReadFile(dir + "/w.tf")
	if err != nil {
		t.Fatal(err)
	}
	var mine []string
	c.Do(func(in *tfe.Interp) {
		for _, w := range in.Worlds() {
			mine = append(mine, worldLine(w))
		}
	})
	for _, l := range mine {
		if !strings.Contains(string(b), l+"\n") {
			t.Errorf("worldLine %q not in /saveworld's output:\n%s", l, b)
		}
	}
	for l, want := range map[string]string{
		`/test addworld("A\"b", "lp")`: `A"b`, `/addworld -Ttiny -x Hub h 1`: "Hub", `/echo hi`: "",
		`/test addworld("Cave", "tiny", "x", "1")`: "Cave",
	} {
		if got := lineWorld(l); got != want {
			t.Errorf("lineWorld(%q) = %q, want %q", l, got, want)
		}
	}
}

// The form refuses a host without a port and says why, keeping the dialog open; Esc cancels.
func TestAddworldFormChecks(t *testing.T) {
	c, keys, screen := dlgClient(t)
	keys("/addworld", "\r")
	keys("X", "\t", "host.example", "\r")
	if dlgOpen(c) == "" || !strings.Contains(screen(), "both a host and a port") {
		t.Fatalf("no error for a host without a port:\n%s", screen())
	}
	keys("\x1b")
	if dlgOpen(c) != "" {
		t.Fatal("Esc did not close the form")
	}
	var ok bool
	c.Do(func(in *tfe.Interp) { _, ok = in.World("X") })
	if ok {
		t.Fatal("a refused world was defined")
	}
}

// With arguments /addworld is TinyFugue's: no dialog, the world defined as TF defines it. From a
// script, and without visual mode, /addworld alone stays TinyFugue's too (addworld() refuses the
// empty name).
func TestAddworldWithArgsNoDialog(t *testing.T) {
	c, keys, screen := dlgClient(t)
	keys("/addworld -Ttiny Cave bob sekrit cave.example.org 4201", "\r")
	if dlgOpen(c) != "" {
		t.Fatal("dialog opened for /addworld with arguments")
	}
	var w tfe.WorldInfo
	var ok bool
	c.Do(func(in *tfe.Interp) { w, ok = in.World("Cave") })
	if !ok || w.Type != "tiny" || w.Character != "bob" || w.Password != "sekrit" || w.Host != "cave.example.org" || w.Port != "4201" {
		t.Fatalf("Cave defined as %+v (%v)", w, ok)
	}
	c.Do(func(in *tfe.Interp) {
		in.Exec("/def -i mine = /addworld")
		in.Exec("/addworld")
	})
	if dlgOpen(c) != "" {
		t.Fatal("dialog opened for /addworld run by a script")
	}
	keys("/mine", "\r")
	if dlgOpen(c) != "" {
		t.Fatal("dialog opened for /addworld in a macro the user typed")
	}
	if !strings.Contains(screen(), "ADDWORLD: illegal world name") {
		t.Fatalf("a script's /addworld did not do what TF's does:\n%s", screen())
	}
	c.Do(func(in *tfe.Interp) { in.Exec("/visual off") })
	c.Flush()
	c.Flush()
	c.Do(func(in *tfe.Interp) { in.Input().Set("/addworld", -1); in.SubmitInput() })
	if dlgOpen(c) != "" {
		t.Fatal("dialog opened without visual mode")
	}
}

// A /def addworld or /def listworlds of the player's own (a startup file runs after cairn-tf)
// replaces cairn-tf's: no dialog.
func TestOwnWorldMacrosWin(t *testing.T) {
	c, keys, screen := dlgClient(t)
	c.Do(func(in *tfe.Interp) {
		in.Exec("/def addworld = /echo my addworld %*")
		in.Exec("/def listworlds = /echo my listworlds %*")
	})
	keys("/addworld", "\r")
	keys("/listworlds -g", "\r")
	if dlgOpen(c) != "" {
		t.Fatal("a dialog opened over the player's own macros")
	}
	if s := screen(); !strings.Contains(s, "my addworld") || !strings.Contains(s, "my listworlds -g") {
		t.Fatalf("the player's macros did not run:\n%s", s)
	}
}

// /wpmu_dialog opens a dialog by name; an unknown name says so and returns 0.
func TestWpmuDialog(t *testing.T) {
	c, keys, screen := dlgClient(t)
	var v int64
	c.Do(func(in *tfe.Interp) { v = in.Exec("/wpmu_dialog klingon").Int() })
	if v != 0 || !strings.Contains(screen(), "no window named klingon (names: worlds worlds-add)") {
		t.Fatalf("unknown name: %d\n%s", v, screen())
	}
	c.Do(func(in *tfe.Interp) { v = in.Exec("/test wpmu_dialog(\"worlds-add\")").Int() })
	if v != 1 || dlgOpen(c) != "Add world" {
		t.Fatalf("wpmu_dialog(\"worlds-add\"): %d, %q", v, dlgOpen(c))
	}
	keys("\x1b")
	c.Do(func(in *tfe.Interp) { v = in.Exec("/wpmu_dialog worlds").Int() })
	if v != 1 || dlgOpen(c) != worldManagerTitle {
		t.Fatalf("/wpmu_dialog worlds: %d, %q", v, dlgOpen(c))
	}
}

// /listworlds -g lists the worlds (from a script too: -g is not TF's); e edits the selected one, d
// deletes it after a confirmation, s saves every world as /saveworld does. Plain /listworlds, typed
// or not, is TF's list in wpmu.
func TestWorldManager(t *testing.T) {
	c, keys, screen := dlgClient(t)
	c.Do(func(in *tfe.Interp) {
		in.Exec("/addworld -Ttiny Alpha alpha.example 1000")
		in.Exec("/addworld Beta beta.example 2000")
		in.Exec("/listworlds -g")
	})
	if dlgOpen(c) != worldManagerTitle {
		t.Fatal("/listworlds -g did not open the manager")
	}
	s := screen()
	if !strings.Contains(s, "Alpha") || !strings.Contains(s, "beta.example 2000") {
		t.Fatalf("manager list:\n%s", s)
	}
	// edit Beta: the port
	keys("\x1b[B", "e")
	if got := dlgOpen(c); got != "Edit world Beta" {
		t.Fatalf("e opened %q", got)
	}
	keys("\t", "\t", "\x15", "2001", "\r")
	if got := dlgOpen(c); got != worldManagerTitle {
		t.Fatalf("after the edit: %q", got)
	}
	var w tfe.WorldInfo
	c.Do(func(in *tfe.Interp) { w, _ = in.World("Beta") })
	if w.Port != "2001" {
		t.Fatalf("Beta's port %q", w.Port)
	}
	if !strings.Contains(screen(), "beta.example 2001") {
		t.Fatalf("list not refreshed:\n%s", screen())
	}
	// delete Alpha: d asks, Cancel is the default, Delete deletes
	keys("\x1b[A", "d")
	if got := dlgOpen(c); got != "Delete world" {
		t.Fatalf("d opened %q", got)
	}
	keys("\r") // Cancel
	var ok bool
	c.Do(func(in *tfe.Interp) { _, ok = in.World("Alpha") })
	if !ok || dlgOpen(c) != worldManagerTitle {
		t.Fatal("Cancel deleted the world or left the manager")
	}
	keys("d", "\x1b[D", "\r")
	c.Do(func(in *tfe.Interp) { _, ok = in.World("Alpha") })
	if ok {
		t.Fatal("Delete did not delete Alpha")
	}
	// save
	keys("s")
	b, err := os.ReadFile(worldFile(t, c))
	if err != nil || !strings.Contains(string(b), `"Beta"`) || strings.Contains(string(b), `"Alpha"`) {
		t.Fatalf("saved world file (%v):\n%s", err, b)
	}
	keys("\x1b")
	if dlgOpen(c) != "" {
		t.Fatal("Esc did not close the manager")
	}
	var n int64
	c.Do(func(in *tfe.Interp) { n = in.Exec("/listworlds -s").Int() })
	if n != 1 || dlgOpen(c) != "" {
		t.Fatalf("plain /listworlds -s: %d, dialog %q", n, dlgOpen(c))
	}
	keys("/listworlds", "\r")
	if dlgOpen(c) != "" || !strings.Contains(screen(), "beta.example") {
		t.Fatalf("typed /listworlds: dialog %q\n%s", dlgOpen(c), screen())
	}
}

// The mouse: a click on a field focuses it, a click on a button presses it, and clicks outside the
// dialog do nothing (it is modal).
func TestDialogMouse(t *testing.T) {
	c, keys, screen := dlgClient(t)
	keys("/addworld", "\r")
	screen()
	var host, cancel, box [2]int
	c.Do(func(*tfe.Interp) {
		d := c.dlg
		h := d.field("Host").at
		cn := d.field("Cancel").at
		host = [2]int{d.box.X + h.X, d.box.Y + h.Y}
		cancel = [2]int{d.box.X + cn.X + 1, d.box.Y + cn.Y}
		box = [2]int{d.box.X, d.box.Y}
	})
	keys(sgr(0, 0, 0, "M"), sgr(0, 0, 0, "m")) // outside (the corner of the screen)
	if dlgOpen(c) == "" {
		t.Fatal("a click outside closed the dialog")
	}
	_ = box
	keys(sgr(0, host[0], host[1], "M"), sgr(0, host[0], host[1], "m"), "h")
	var hv string
	c.Do(func(*tfe.Interp) { hv = c.dlg.field("Host").value() })
	if hv != "h" {
		t.Fatalf("click on Host then typing: host %q", hv)
	}
	keys(sgr(0, cancel[0], cancel[1], "M"), sgr(0, cancel[0], cancel[1], "m"))
	if dlgOpen(c) != "" {
		t.Fatal("click on Cancel did not close the form")
	}
}

// fillForm types the Add world form's fields: name, host and port.
func fillAddForm(keys func(...string), name, host, port string) {
	keys("/addworld", "\r", name, "\t", host, "\t", port)
}

// A name TinyFugue cannot have is kept as the display name: the world is Typhon_Accords for TF
// (world file, /listworlds, /connect), shown as "Typhon Accords" by the manager, kept across a
// restart, and followed by /renameworld.
func TestAddworldFormDisplayName(t *testing.T) {
	c, keys, screen := dlgClient(t)
	wf := worldFile(t, c)
	fillAddForm(keys, "Typhon Accords", "typhon.example", "4201")
	keys("\r")
	if got := dlgOpen(c); got != "" {
		t.Fatalf("form still open (%q):\n%s", got, screen())
	}
	if s := screen(); !strings.Contains(s, "Saved as Typhon_Accords (shown as Typhon Accords)") {
		t.Fatalf("no explanation:\n%s", s)
	}
	var ok bool
	var disp string
	c.Do(func(in *tfe.Interp) {
		_, ok = in.World("Typhon_Accords")
		disp, _ = c.ws.book.Setting("Typhon_Accords", displayNameSetting)
	})
	if !ok || disp != "Typhon Accords" {
		t.Fatalf("world %v, display %q", ok, disp)
	}
	c.Do(func(in *tfe.Interp) { in.Exec("/listworlds") })
	if s := screen(); !strings.Contains(s, "Typhon_Accords") {
		t.Fatalf("/listworlds:\n%s", s)
	}
	c.Do(func(in *tfe.Interp) { in.Exec("/saveworld") })
	if b, _ := os.ReadFile(wf); !strings.Contains(string(b), `addworld("Typhon_Accords"`) || strings.Contains(string(b), "Typhon Accords") {
		t.Fatalf("world file:\n%s", b)
	}
	// the manager shows the display name and edits under it
	c.Do(func(in *tfe.Interp) { in.Exec("/listworlds -g") })
	if s := screen(); !strings.Contains(s, "Typhon Accords") {
		t.Fatalf("manager:\n%s", s)
	}
	keys("e")
	if got := dlgOpen(c); got != "Edit world Typhon Accords" {
		t.Fatalf("edit title %q", got)
	}
	keys("\x1b", "\x1b")
	// worldsets survive a restart
	var line string
	c.Do(func(*tfe.Interp) { line = c.ws.book.Line("Typhon_Accords") })
	if !strings.Contains(line, `name="Typhon Accords"`) {
		t.Fatalf("worldset line %q", line)
	}
	b, _ := os.ReadFile(c.worldsetsPath())
	if !strings.Contains(string(b), `name="Typhon Accords"`) {
		t.Fatalf("worldsets.tf:\n%s", b)
	}
	c.Do(func(*tfe.Interp) {
		c.ws.book.Unset("Typhon_Accords", displayNameSetting)
		c.loadWorldsets()
	})
	c.Do(func(*tfe.Interp) { disp = c.worldDisplay("Typhon_Accords") })
	if disp != "Typhon Accords" {
		t.Fatalf("after reload %q", disp)
	}
	// /connect takes either name; an unknown one is TF's error
	var r1, r2 string
	c.Do(func(*tfe.Interp) { r1 = c.worldByDisplay("Typhon Accords"); r2 = c.worldByDisplay("Typhon") })
	if r1 != "Typhon_Accords" || r2 != "" {
		t.Fatalf("worldByDisplay %q %q", r1, r2)
	}
	// /renameworld moves the display name with the world
	c.Do(func(in *tfe.Interp) { in.Exec("/renameworld Typhon_Accords Typhon2") })
	c.Do(func(*tfe.Interp) { disp = c.worldDisplay("Typhon2") })
	if disp != "Typhon Accords" {
		t.Fatalf("after /renameworld: %q", disp)
	}
	// renaming through the form changes both
	c.Do(func(in *tfe.Interp) { in.Exec("/listworlds -g") })
	keys("e", "\x15", "New Name", "\r")
	c.Do(func(in *tfe.Interp) { _, ok = in.World("New_Name"); disp = c.worldDisplay("New_Name") })
	if !ok || disp != "New Name" {
		t.Fatalf("form rename: %v %q\n%s", ok, disp, screen())
	}
	// editing without retyping keeps the display name
	keys("e", "\r")
	c.Do(func(*tfe.Interp) { disp = c.worldDisplay("New_Name") })
	if disp != "New Name" {
		t.Fatalf("plain edit lost the display name: %q", disp)
	}
}

// /addworld takes a quoted name with spaces: it is added, saved to the world file, loaded again at
// the next start, found by /connect and /world typed with spaces, and shown and clashing as the
// same name given to the form.
func TestAddworldNameWithSpaces(t *testing.T) {
	home := t.TempDir()
	libs, err := filepath.Abs("../../testdata/libs")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WPMU_SCRIPTLIBS", libs)
	start := func() (*Client, func(keys ...string), func() string) {
		scr := vt.New(100, 30)
		c, err := New(Config{Term: scr, HomeDir: home, Quiet: true, Interactive: true, NoUpdateCheck: true,
			Dialer: &fakeDialer{t: t, srv: make(chan *nettest.Server, 4)}, HTTP: offlineHTTP()})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		askInText(c)
		c.Do(func(in *tfe.Interp) { in.Exec("/visual on") })
		return c, func(ks ...string) {
				for _, k := range ks {
					c.Do(func(*tfe.Interp) { c.onKeys(k) })
				}
			}, func() string {
				c.Flush()
				return scr.Text()
			}
	}
	check := func(c *Client, when string) {
		t.Helper()
		c.Do(func(in *tfe.Interp) {
			for name, display := range map[string]string{"Typhon_Accords": "Typhon Accords", "Other_Place": "Other Place", "Form_Town": "Form Town"} {
				if _, ok := in.World(name); !ok {
					t.Errorf("%s: no world %s", when, name)
				}
				if got := c.worldDisplay(name); got != display {
					t.Errorf("%s: %s is shown as %q", when, name, got)
				}
			}
			if v, _ := c.ws.book.Setting("Other_Place", world.GameTypeSetting); v != "cobramush" {
				t.Errorf("%s: game type %q", when, v)
			}
		})
	}

	c, keys, screen := start()
	wf := worldFile(t, c)
	c.Do(func(in *tfe.Interp) {
		in.Exec(`/addworld "Typhon Accords" typhon.example 4201`)
		in.Exec(`/addworld "Other Place" other.example 4202 game_type=cobramush`)
	})
	fillAddForm(keys, "Form Town", "form.example", "4203") // the form saves it itself
	keys("\r")
	check(c, "added")
	// the form refuses the name the typed command took
	fillAddForm(keys, "Typhon Accords", "b.example", "2")
	keys("\r")
	if dlgOpen(c) == "" || !strings.Contains(screen(), "clashes with the world Typhon_Accords") {
		t.Fatalf("no clash message:\n%s", screen())
	}
	keys("\x1b")
	c.Do(func(in *tfe.Interp) { in.Exec("/saveworld") })
	b, err := os.ReadFile(wf)
	for _, want := range []string{`addworld("Typhon_Accords"`, `"name":"Typhon Accords"`, `addworld("Other_Place"`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("world file lacks %s (%v):\n%s", want, err, b)
		}
	}
	c.Close()

	for cmd, want := range map[string]string{"/connect Typhon Accords": "Typhon_Accords", "/world Typhon Accords": "Typhon_Accords",
		"/world typhon accords": "Typhon_Accords", "/connect Form Town": "Form_Town", "/world Form Town": "Form_Town"} {
		c, _, screen := start()
		check(c, "restarted")
		var fg string
		var worlds int
		c.Do(func(in *tfe.Interp) {
			in.Exec(cmd)
			in.Exec(cmd) // open already: brought forward, not opened again
			fg = in.Exec("/test fg_world()").String()
			worlds = len(in.Worlds())
		})
		if fg != want || worlds != 3 {
			t.Fatalf("%s: foreground %q, %d worlds:\n%s", cmd, fg, worlds, screen())
		}
		c.Close()
	}

	// the manager shows the names as typed, and saving an edit keeps one
	c, keys, screen = start()
	keys("/listworlds -g", "\r")
	for _, n := range []string{"Form Town", "Other Place", "Typhon Accords"} {
		if s := screen(); !strings.Contains(s, n) {
			t.Fatalf("manager lacks %q:\n%s", n, s)
		}
	}
	keys("\x1b[B", "e") // the second row: Other Place
	if got := dlgOpen(c); got != "Edit world Other Place" {
		t.Fatalf("edit title %q:\n%s", got, screen())
	}
	keys("\r")
	check(c, "edited")
	// a world renamed away from the name it was typed with is shown by its new name
	var disp string
	c.Do(func(in *tfe.Interp) {
		in.Exec("/renameworld Typhon_Accords Elsewhere")
		disp = c.worldDisplay("Elsewhere")
	})
	if disp != "Elsewhere" {
		t.Fatalf("after /renameworld: %q", disp)
	}
}

// Two display names that make one TF name clash, a leading ( is reserved, and an empty name is refused.
func TestAddworldFormNameChecks(t *testing.T) {
	c, keys, screen := dlgClient(t)
	fillAddForm(keys, "Typhon Accords", "a.example", "1")
	keys("\r")
	fillAddForm(keys, "Typhon Accords", "b.example", "2") // Typhon_Accords again
	keys("\r")
	if dlgOpen(c) == "" || !strings.Contains(screen(), "which clashes with the world Typhon_Accords") {
		t.Fatalf("no clash message:\n%s", screen())
	}
	keys("\x1b")
	fillAddForm(keys, "(unnamed9)", "c.example", "3")
	keys("\r")
	if dlgOpen(c) == "" || !strings.Contains(screen(), "reserved for temporary worlds") {
		t.Fatalf("no ( message:\n%s", screen())
	}
	keys("\x1b")
	keys("/addworld", "\r", "\r")
	if !strings.Contains(screen(), "A world needs a name") {
		t.Fatalf("no empty-name message:\n%s", screen())
	}
	keys("\x1b")
	var ok bool
	c.Do(func(in *tfe.Interp) { _, ok = in.World("(unnamed9)") })
	if ok {
		t.Fatal("refused world defined")
	}
}
