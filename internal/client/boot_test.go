// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/lang/tf/boot"
	"github.com/waypointmu/waypointmu/net/nettest"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

// newTestClientCfg is newTestClient with extra Config fields (LibDir, Mode).
func newTestClientCfg(t *testing.T, extra Config) (*Client, *vt.Screen, Dialer) {
	t.Helper()
	scr := vt.New(100, 30)
	cfg := Config{Term: scr, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Interactive: true, NoUpdateCheck: true,
		Dialer: &fakeDialer{t: t, srv: make(chan *nettest.Server, 4)}, LibDir: extra.LibDir, Mode: extra.Mode, HTTP: offlineHTTP()}
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	askInText(c)
	return c, scr, cfg.Dialer
}

// fakeCairnDir is a development copy of cairn-tf ($WPMU_SCRIPTLIBS/cairn-tf) whose terminal entry
// point defines a key binding (as cairn-kbbind.tf does) and finishes the start-up.
func fakeCairnDir(t *testing.T) string {
	t.Helper()
	dev := t.TempDir()
	d := filepath.Join(dev, boot.LibID)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(d, boot.Common), []byte("/set cairn_common=1\n"), 0o644)
	os.WriteFile(filepath.Join(d, boot.EntryName("tui")), []byte("/eval /load -q %{wpmu_cairn}/"+boot.Common+"\n/def -i wpmu_boot_start = /wpmu_boot done\n/def -b'^Xn' = /winnav next\n/wpmu_boot_start\n"), 0o644)
	return dev
}

// The compatibility gate (scripts/compat.py, make compat) must never load cairn-tf: its bindings
// take macro numbers, which renumber TF's own output against the gtf baseline (78 matches drop to
// 62). The harness passes --no-stdlib; this test fails if that is ever dropped, and checks that
// --no-stdlib keeps cairn-tf out even when it is installed where the harness points.
func TestCompatNeverLoadsCairn(t *testing.T) {
	b, err := os.ReadFile("../../scripts/compat.py")
	if err != nil {
		t.Fatal(err)
	}
	popen := regexp.MustCompile(`subprocess\.Popen\(\[binary,[^\]]*\]`).FindAllString(string(b), -1)
	if len(popen) == 0 {
		t.Fatal("compat.py: no subprocess.Popen([binary, ...]) found")
	}
	for _, p := range popen {
		if !strings.Contains(p, "'--no-stdlib'") {
			t.Fatalf("compat.py starts wpmu without --no-stdlib: %s", p)
		}
	}

	t.Setenv("WPMU_SCRIPTLIBS", fakeCairnDir(t))
	c, _, _ := newTestClientCfg(t, Config{LibDir: "../../testdata/libs/tf-lib", Mode: boot.Mode{NoStdlib: true}})
	var common string
	var bound bool
	c.Do(func(in *gtfparser.Interp) {
		common, bound = in.Var("cairn_common"), in.FindMacro("wpmu_boot_start") != nil
	})
	if common != "" || bound || c.boot.Cairn() {
		t.Fatal("--no-stdlib loaded cairn-tf")
	}

	// without --no-stdlib the same setup does load it (so the check above means something)
	c2, _, _ := newTestClientCfg(t, Config{LibDir: "../../testdata/libs/tf-lib"})
	c2.Do(func(in *gtfparser.Interp) { common = in.Var("cairn_common") })
	if common != "1" || !c2.boot.Cairn() || !c2.boot.Finished() {
		t.Fatalf("cairn-tf not loaded: common %q", common)
	}
}

// With %more off (tf's default) the screen never pages, from the first line on. Startup output
// and the -c commands run before the first repaint (which copies %more to the screens); the
// no-world screen used to start with paging on, so a startup that wrote more than a window of
// lines (long paths wrap) left lines held, and morepaused(), moresize() and nactive() reported
// them: the compat gate's term case failed wherever the checkout or $TMPDIR path was long.
func TestNoWorldScreenFollowsMoreBeforeFirstRepaint(t *testing.T) {
	c, _, _ := newTestClient(t)
	var got string
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/for i 1 100 /echo startup line $[i]")
		got = in.Exec(`/test strcat(more, " ", morepaused(), " ", moresize(), " ", moresize("", "nowhere"), " ", nactive("nowhere"), " ", morescroll(5))`).String()
	})
	if got != "off 0 0 0 0 0" {
		t.Fatalf("more, morepaused, moresize, moresize w, nactive w, morescroll after 100 startup lines = %q, want \"off 0 0 0 0 0\"", got)
	}
}

// The compat gate prints the same paths on every machine: its run directory is under /tmp and the
// libraries are reached through links in it, never through the checkout's or $TMPDIR's own path
// (whose length decides how many rows the startup messages wrap onto, and so what the term case's
// moresize(), morescroll() and nactive() report).
func TestCompatPathsFixedLength(t *testing.T) {
	b, err := os.ReadFile("../../scripts/compat.py")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, "tempfile.mkdtemp(prefix='compat-', dir='/tmp'") {
		t.Error("compat.py: the run directory is not made under /tmp")
	}
	for _, re := range []string{`env\['WPMU_LIBDIR'\] = os\.path\.join\(REPO`, `env\['WPMU_SCRIPTLIBS'\] = os\.path\.join\(REPO`, `'-L' \+ os\.path\.join\(REPO`} {
		if regexp.MustCompile(re).MatchString(s) {
			t.Errorf("compat.py passes a checkout path to the client (%s): use the links in the run directory", re)
		}
	}
}
