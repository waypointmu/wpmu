// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/lang/tf/boot"
	"github.com/itsnotyoutoday/waypointmu/pkg"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

// offlineLibs is the boot's library source in tests: the lock is read, the registry is never reached.
type offlineLibs struct{ *pkg.Libs }

var errNoNetwork = errors.New("no network in tests")

func (offlineLibs) Resolve(context.Context, []pkg.Need) ([]pkg.Missing, error) {
	return nil, errNoNetwork
}
func (offlineLibs) Install(context.Context, pkg.Missing) (pkg.Found, error) {
	return pkg.Found{}, errNoNetwork
}
func (offlineLibs) Newest(context.Context, []pkg.Need) ([]pkg.Missing, error) {
	return nil, errNoNetwork
}

// bootSource is fakeSource (libs_upgrade_test.go) as the boot's source.
type bootSource struct{ *fakeSource }

func (bootSource) Newest(context.Context, []pkg.Need) ([]pkg.Missing, error) { return nil, nil }

// fakeBootRegistry makes the boot's registry a fake that offers 0.4.0 of every library.
func fakeBootRegistry(t *testing.T, home string) *fakeSource {
	src := &fakeSource{t: t, home: home}
	old := newBootSource
	newBootSource = func(string) boot.Source { return bootSource{src} }
	t.Cleanup(func() { newBootSource = old })
	return src
}

// answerAsk answers the question wpmu shows, as a key would.
func answerAsk(t *testing.T, c *Client, yes bool) boot.Question {
	t.Helper()
	cmEventually(t, "a question", func() bool {
		n := 0
		c.Do(func(*gtfparser.Interp) { n = len(c.asks) })
		return n > 0
	})
	var q boot.Question
	var ok bool
	c.Do(func(*gtfparser.Interp) {
		if len(c.asks) > 0 {
			a := c.asks[0]
			c.asks = c.asks[1:]
			q, ok = a.q, true
			a.answer(yes)
		}
	})
	if !ok {
		t.Fatal("no question")
	}
	return q
}

// The first JavaScript offers wpmu-ui; the code runs once it is answered, with wpmu.ui when the
// answer was yes. Later JavaScript asks nothing.
func TestFirstJavaScriptOffersWpmuUI(t *testing.T) {
	noBundledLibs(t)
	home := t.TempDir()
	src := fakeBootRegistry(t, home)
	scr := vt.New(100, 30)
	c, err := New(Config{Term: scr, HomeDir: home, NoRC: true, Quiet: true, Interactive: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	exec(c, "/js wpmu.tf.eval('/echo ran ' + 'one')")
	q := answerAsk(t, c, true)
	if !strings.Contains(q.Text, "wpmu.ui") || !strings.Contains(q.Text, "Download wpmu-ui now?") {
		t.Fatalf("question %+v", q)
	}
	waitScreen(t, c, scr, "ran one")
	if strings.Join(src.installed, ",") != "wpmu-ui 0.4.0" {
		t.Fatalf("installed %v", src.installed)
	}
	exec(c, "/js wpmu.tf.eval('/echo ran ' + 'two')")
	waitScreen(t, c, scr, "ran two")
	var asks int
	c.Do(func(*gtfparser.Interp) { asks = len(c.asks) })
	if asks != 0 {
		t.Fatal("asked again")
	}
}

// Headless: nothing is asked or downloaded; the code runs and the library is named once.
func TestHeadlessJavaScriptDefersWpmuUI(t *testing.T) {
	noBundledLibs(t)
	home := t.TempDir()
	src := fakeBootRegistry(t, home)
	scr := vt.New(100, 30)
	c, err := New(Config{Term: scr, HomeDir: home, NoRC: true, Quiet: true, Interactive: false, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	exec(c, "/js wpmu.tf.eval('/echo ran ' + 'headless')")
	waitScreen(t, c, scr, "ran headless")
	waitScreen(t, c, scr, "nothing can be asked here")
	if len(src.installed) != 0 {
		t.Fatalf("installed %v", src.installed)
	}
}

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

// cmcp-0.2, wpmu-ui and mudlet-lua are marked on demand for the boot (pkg.Need.OnDemand).
func TestOnDemandNeedsMarked(t *testing.T) {
	var ids []string
	for _, n := range libNeeds {
		if n.OnDemand {
			ids = append(ids, n.ID)
		}
	}
	if strings.Join(ids, " ") != "cmcp-0.2 wpmu-ui mudlet-lua" || !onDemandLibs["mudlet-lua"] || onDemandLibs["tf-lib"] {
		t.Fatalf("on demand %v", ids)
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
	if needs != "tf-lib cairn-tf cmcp-0.2 wpmu-ui mudlet-lua" {
		t.Fatalf("lib_needs() %q", needs) // every library is the boot's; only the start needs are offered at start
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

// A game that first offers CMCP 0.2 with cmcp-0.2 missing: the built-in screens draw it now and
// the library is offered; a yes installs it for the world's next connection.
func TestCmcpGameOffersCmcpLibrary(t *testing.T) {
	noBundledLibs(t)
	home := t.TempDir()
	src := fakeBootRegistry(t, home)
	scr := vt.New(100, 32)
	d := &cmcpDialer{t: t, cfg: testServerConfig()}
	var c *Client
	d.c = &c
	var err error
	c, err = New(Config{Term: scr, HomeDir: home, NoRC: true, Quiet: true, Dialer: d, Interactive: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	exec(c, "/connect localhost 4101")
	waitScreen(t, c, scr, "uses wpmu's built-in CMCP screens")
	q := answerAsk(t, c, true)
	if !strings.Contains(q.Text, "offers CMCP 0.2 screens") || !strings.Contains(q.Text, "Download cmcp-0.2 now?") {
		t.Fatalf("question %+v", q)
	}
	waitScreen(t, c, scr, "from its next connection")
	if strings.Join(src.installed, ",") != "cmcp-0.2 0.4.0" {
		t.Fatalf("installed %v", src.installed)
	}
	var native bool
	c.Do(func(*gtfparser.Interp) { native = c.fg != nil && c.fg.cmcpNative })
	if !native {
		t.Fatal("this connection should keep the built-in screens")
	}
}

// lua_mode=mudlet with mudlet-lua missing: native Lua for now, and the library is offered once.
func TestMudletModeOffersMudletLua(t *testing.T) {
	t.Setenv("WPMU_MUDLET_LUA", "")
	t.Setenv("WPMU_SCRIPTLIBS", t.TempDir())
	src := &fakeSource{t: t}
	old := newBootSource
	newBootSource = func(h string) boot.Source { src.home = h; return bootSource{src} }
	t.Cleanup(func() { newBootSource = old })
	c, _, scr := luaClient(t, `/set mudlet_lua_dir=/nonexistent/mudlet-lua`)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec(`/worldset w lua_mode=mudlet`)
		in.Exec(`/lua wpmu.echo("native " .. type(cecho))`)
	})
	waitScreen(t, c, scr, "native nil")
	q := answerAsk(t, c, false)
	if !strings.Contains(q.Text, "lua_mode=mudlet") || !strings.Contains(q.Text, "Download mudlet-lua now?") {
		t.Fatalf("question %+v", q)
	}
	waitScreen(t, c, scr, "/lib install mudlet-lua")
	c.Do(func(in *gtfparser.Interp) { in.Exec(`/lua_reload`) })
	var asks int
	c.Do(func(*gtfparser.Interp) { asks = len(c.asks) })
	if asks != 0 || len(src.installed) != 0 {
		t.Fatalf("asked again (%d) or installed %v", asks, src.installed)
	}
}
