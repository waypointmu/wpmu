// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/lang/tf/boot"
	"github.com/itsnotyoutoday/waypointmu/pkg"
)

func needIDs(ns []pkg.Need) string {
	var ids []string
	for _, n := range ns {
		ids = append(ids, n.ID)
	}
	return strings.Join(ids, " ")
}

// Only tf-lib and cairn-tf are needed to start; cmcp-0.2, wpmu-ui and mudlet-lua are on demand.
func TestStartNeedsAreTFLibAndCairn(t *testing.T) {
	if got := needIDs(startNeeds()); got != "tf-lib cairn-tf" {
		t.Fatalf("start needs %q", got)
	}
	for _, n := range libNeeds {
		if !onDemandLibs[n.ID] && n.ID != "tf-lib" && n.ID != boot.LibID {
			t.Fatalf("%s is neither a start need nor on demand", n.ID)
		}
	}
}

// The boot manages the start needs and the on-demand libraries already installed: a missing
// on-demand one is never offered at start.
func TestBootNeedsLeaveOutMissingOnDemand(t *testing.T) {
	noBundledLibs(t)
	t.Setenv("WPMU_MUDLET_LUA", "")
	home := t.TempDir()
	cfg := Config{HomeDir: home, LibDir: t.TempDir()}
	if got := needIDs(bootNeeds(cfg)); got != "tf-lib cairn-tf" {
		t.Fatalf("boot needs %q", got)
	}
	installFake(t, home, cmcpExtID, "0.4.0")
	if got := needIDs(bootNeeds(cfg)); got != "tf-lib cairn-tf cmcp-0.2" {
		t.Fatalf("boot needs with cmcp-0.2 installed %q", got)
	}
}

// cairnOnly is a $WPMU_SCRIPTLIBS holding the pinned cairn-tf and nothing else.
func cairnOnly(t *testing.T) string {
	t.Helper()
	dev := t.TempDir()
	src, err := filepath.Abs("../../testdata/libs/cairn-tf")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(src, filepath.Join(dev, boot.LibID)); err != nil {
		t.Fatal(err)
	}
	return dev
}

// The owner's case: a first start with tf-lib and cairn-tf in place and cmcp-0.2, wpmu-ui and
// mudlet-lua missing asks nothing; cairn-tf's real entry point runs to the end.
func TestStartAsksNothingForOnDemandLibraries(t *testing.T) {
	t.Setenv("WPMU_SCRIPTLIBS", cairnOnly(t))
	t.Setenv("WPMU_HOME", "")
	t.Setenv("WPMU_MUDLET_LUA", "")
	c, _, _ := newTestClientCfg(t, Config{LibDir: "../../testdata/libs/tf-lib"})
	var missing, needs string
	var asks int
	c.Do(func(in *gtfparser.Interp) {
		missing = in.Exec("/test lib_missing()").String()
		needs = in.Exec("/test lib_needs()").String()
		asks = len(c.asks)
	})
	if !c.boot.Cairn() || !c.boot.Finished() {
		t.Fatal("cairn-tf did not run the start-up to the end")
	}
	if asks != 0 || missing != "" {
		t.Fatalf("asked at start: %d questions, lib_missing() %q", asks, missing)
	}
	if needs != "tf-lib cairn-tf" {
		t.Fatalf("lib_needs() %q", needs)
	}
}

// `wpmu --fetch-libs` fetches what wpmu needs to start; others by name or --all.
func TestFetchLibsStartNeedsByDefault(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--yes"}, "cairn-tf tf-lib"},
		{[]string{"--yes", mudletLuaID}, "mudlet-lua"},
		{[]string{"-y", cmcpExtID, "wpmu-ui"}, "cmcp-0.2 wpmu-ui"},
		{[]string{"--yes", "--all"}, "cairn-tf cmcp-0.2 mudlet-lua tf-lib wpmu-ui"},
	} {
		_, src := firstRunHome(t)
		var out bytes.Buffer
		if code := FetchLibsMain(tc.args, strings.NewReader(""), &out); code != 0 {
			t.Fatalf("%v: exit %d\n%s", tc.args, code, out.String())
		}
		var got []string
		for _, s := range src.installed {
			got = append(got, strings.Fields(s)[0])
		}
		sort.Strings(got)
		if strings.Join(got, " ") != tc.want {
			t.Fatalf("%v installed %v, want %s", tc.args, got, tc.want)
		}
	}
	var out bytes.Buffer
	if FetchLibsMain([]string{"no-such-lib"}, strings.NewReader(""), &out) != 2 || !strings.Contains(out.String(), "--all") {
		t.Fatalf("unknown library: %s", out.String())
	}
}

// The first-run prompt says the others come only when needed.
func TestFirstRunSaysOthersOnDemand(t *testing.T) {
	cfg, _ := firstRunHome(t)
	var out bytes.Buffer
	firstRunLibs(cfg, strings.NewReader("n\n"), &out)
	if !strings.Contains(out.String(), "only when something first needs them") || strings.Contains(out.String(), "and the rest") {
		t.Fatalf("output:\n%s", out.String())
	}
}

// `wpmu --libs` fails only for a missing start need.
func TestLibsStatusIgnoresOnDemand(t *testing.T) {
	t.Setenv("WPMU_SCRIPTLIBS", cairnOnly(t))
	t.Setenv("WPMU_HOME", "")
	t.Setenv("WPMU_MUDLET_LUA", "")
	var out bytes.Buffer
	cfg := Config{HomeDir: t.TempDir(), LibDir: "../../testdata/libs/tf-lib"}
	if code := LibsMain(cfg, &out); code != 0 || !strings.Contains(out.String(), "offered when first needed") {
		t.Fatalf("exit %d\n%s", code, out.String())
	}
	cfg.LibDir = ""
	t.Setenv("TFLIBDIR", "")
	out.Reset()
	if code := LibsMain(cfg, &out); code != 1 {
		t.Fatalf("tf-lib missing should fail: exit %d\n%s", code, out.String())
	}
}
