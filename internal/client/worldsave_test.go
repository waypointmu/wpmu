// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/waypointmu/waypointmu/tfe"
)

// saveForm opens the form on the world and saves it, after change.
func saveForm(t *testing.T, c *Client, name string, change func(*dialog)) {
	t.Helper()
	c.Do(func(in *tfe.Interp) {
		w, ok := in.World(name)
		if !ok || !c.openWorldForm(&w) {
			t.Errorf("no form for %s", name)
			return
		}
		if change != nil {
			change(c.dlg)
		}
		c.submitWorldForm(c.dlg, &w)
		if c.dlg != nil {
			t.Errorf("the form stayed open: %s", c.dlg.note)
		}
	})
}

func worldNow(c *Client, name string) (w tfe.WorldInfo, ok bool) {
	c.Do(func(in *tfe.Interp) { w, ok = in.World(name) })
	w.Rev = 0
	return
}

// Saving an unchanged form keeps the world and the world file as they were: options, charset,
// flags, id, and the file's own comments.
func TestWorldFormSaveKeepsEverything(t *testing.T) {
	for _, line := range []string{
		`/addworld -ocharset=latin1 -ofoo=bar -gcobramush -n"My Cave" Cave cave.example 4201`,
		`/addworld -TTINY -x -p -e -sfrom.example Cave bob pw cave.example 4201 cave.tf`,
		`/addworld -ofoo=bar Cave cave.example 4201`,
	} {
		c, keys, screen := dlgClient(t)
		wf := worldFile(t, c)
		os.WriteFile(wf, []byte("; my worlds\n/test addworld(\"Old\", \"tiny\", \"old.example\", \"23\")\n; the end\n"), 0o600)
		keys("/loadworld", "\r", line, "\r")
		before, ok := worldNow(c, "Cave")
		if !ok {
			t.Fatalf("%s:\n%s", line, screen())
		}
		saveForm(t, c, "Cave", nil) // appends it
		first, _ := os.ReadFile(wf)
		saveForm(t, c, "Cave", nil) // replaces it
		second, _ := os.ReadFile(wf)
		if string(first) != string(second) {
			t.Fatalf("%s: the second save changed the file:\n%s\n---\n%s", line, first, second)
		}
		if after, _ := worldNow(c, "Cave"); !equalWorld(before, after) {
			t.Fatalf("%s:\nbefore %+v\nafter  %+v", line, before, after)
		}
		s := string(second)
		if !strings.HasPrefix(s, "; my worlds\n") || !strings.Contains(s, "\n; the end\n") {
			t.Fatalf("comments lost:\n%s", s)
		}
		c.Do(func(in *tfe.Interp) { in.Exec("/unworld Cave"); in.Exec("/loadworld " + wf) })
		if after, _ := worldNow(c, "Cave"); !equalWorld(before, after) {
			t.Fatalf("%s, reloaded:\nbefore %+v\nafter  %+v\n%s", line, before, after, second)
		}
	}
}

func equalWorld(a, b tfe.WorldInfo) bool {
	return reflect.DeepEqual(a, b)
}

// Changing a field keeps the rest; a new game type or name replaces what -g and -n gave.
func TestWorldFormChangeKeepsTheRest(t *testing.T) {
	c, keys, _ := dlgClient(t)
	wf := worldFile(t, c)
	keys(`/addworld -ocharset=latin1 -gcobramush -n"My Cave" Cave cave.example 4201`, "\r")
	saveForm(t, c, "Cave", func(d *dialog) {
		d.field("Port").set("9")
		d.field("Name").set("Deep Cave")
		d.field("Game type").ci = 0
	})
	w, ok := worldNow(c, "Deep_Cave")
	if !ok || w.Port != "9" || w.Opts["charset"] != "latin1" || w.Opts["game_type"] != "" || w.Opts["name"] != "Deep Cave" {
		t.Fatalf("%v %+v", ok, w)
	}
	b, _ := os.ReadFile(wf)
	if strings.Count(string(b), ";;; -x") != 1 || strings.Contains(string(b), "cobramush") || strings.Contains(string(b), "My Cave") {
		t.Fatalf("world file:\n%s", b)
	}
}

// A typed /addworld names a world as the form does; a world already saved under the typed name
// keeps it.
func TestTypedAddworldNamesAsTheForm(t *testing.T) {
	c, keys, screen := dlgClient(t)
	keys(`/addworld "Bob's Place" bob.example 1`, "\r")
	w, ok := worldNow(c, tfWorldName("Bob's Place"))
	var shown string
	c.Do(func(*tfe.Interp) { shown = c.worldDisplay("Bob_s_Place") })
	if !ok || w.Host != "bob.example" || shown != "Bob's Place" {
		t.Fatalf("%v %+v shown %q\n%s", ok, w, shown, screen())
	}
	keys(`/addworld "Bob's Place" bob.example 2`, "\r") // the same world again
	if w, _ = worldNow(c, "Bob_s_Place"); w.Port != "2" {
		t.Fatalf("%+v", w)
	}
	c.Do(func(in *tfe.Interp) { in.Exec(`/test addworld("Al's", "", "al.example", "1")`) })
	keys(`/addworld Al's al.example 2`, "\r")
	if w, ok = worldNow(c, "Al's"); !ok || w.Port != "2" {
		t.Fatalf("the saved world was not kept: %v %+v", ok, w)
	}
	if _, ok = worldNow(c, "Al_s"); ok {
		t.Fatal("a second world was made")
	}
	c.Do(func(in *tfe.Interp) { in.Exec(`/addworld Sc's sc.example 1`) }) // not typed: TinyFugue's
	if _, ok = worldNow(c, "Sc's"); !ok {
		t.Fatal("a script's name changed")
	}
}

// /saveworld makes a missing data folder, for the owner only.
func TestSaveworldMakesTheDataFolder(t *testing.T) {
	c, keys, screen := dlgClient(t)
	var dir, wf string
	c.Do(func(*tfe.Interp) { dir, wf = wpmuHome(c.cfg.HomeDir), worldFilePath(c) })
	if !strings.HasPrefix(dir, c.cfg.HomeDir) || filepath.Dir(wf) != dir {
		t.Fatal(dir, wf)
	}
	for _, cmd := range []string{"/saveworld", "/saveworld -a " + wf} {
		os.RemoveAll(dir)
		keys("/addworld Zed zed.example 1", "\r", cmd, "\r")
		st, err := os.Stat(dir)
		if err != nil {
			t.Fatalf("%s: %v\n%s", cmd, err, screen())
		}
		if runtime.GOOS != "windows" && st.Mode().Perm() != 0o700 {
			t.Fatalf("%s: mode %v", cmd, st.Mode())
		}
		if b, _ := os.ReadFile(wf); !strings.Contains(string(b), `"Zed"`) {
			t.Fatalf("%s:\n%s", cmd, screen())
		}
	}
	other := filepath.Join(c.cfg.HomeDir, "elsewhere", "w.tf")
	keys("/saveworld "+other, "\r")
	if _, err := os.Stat(filepath.Dir(other)); err == nil {
		t.Fatal("made a folder outside the data folder")
	}
}

// The form writes through a linked world file.
func TestWorldFormKeepsTheLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks")
	}
	c, keys, _ := dlgClient(t)
	wf := worldFile(t, c)
	real := filepath.Join(c.cfg.HomeDir, "real.tf")
	os.WriteFile(real, nil, 0o600)
	os.Remove(wf)
	if err := os.Symlink(real, wf); err != nil {
		t.Fatal(err)
	}
	keys("/addworld Zed zed.example 1", "\r")
	saveForm(t, c, "Zed", nil)
	st, err := os.Lstat(wf)
	if b, _ := os.ReadFile(real); err != nil || st.Mode()&os.ModeSymlink == 0 || !strings.Contains(string(b), `"Zed"`) {
		t.Fatalf("%v %v %q", err, st.Mode(), b)
	}
}
