// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// The CMCP parity check (waypointmu decisions R4, C19): a real CMCP 0.2 session recorded against the
// reference game (testdata/cmcp/session-ops-native.ndjson: board the Resolute, man ops, live data, a
// dmg.assign verb and its reply, unman; recorded with $WPMU_GMCP_RECORD) is replayed through both
// CMCP clients: native (wpmu's built-in Go client, enable_builtin_cmcp2=true) and js (the cmcp-0.2
// extension, the default).
//
// What is compared (docs/CMCP.md, "Two clients: native and js"):
//   - the bytes sent: every GMCP message both clients send, in order, must be identical, the
//     damage-team order included (native: /cmcp send; js: the damage screen's team-assigner pressed);
//   - the drawn screen with the console manned, by its content: every phrase the native screen
//     shows must be on the js screen and the js screen may show nothing the native one does not,
//     with the decoration glyphs, the placement and the explicit exceptions of screenTolerance set
//     aside. Each client's screen is also kept as a golden (parity-*-screen.txt);
//   - the automatic grants of the extension and their revocation.
//
// go test -run TestCmcpParity -update rewrites the goldens. Under -race the replay waits longer
// (parityWait) and every check runs.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	gnet "github.com/itsnotyoutoday/waypointmu/net"
	"github.com/itsnotyoutoday/waypointmu/net/telnet"

	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

const recordedOrigin = "http://127.0.0.1:4102"

type parityResult struct {
	mode    string
	sent    []RecordEntry // GMCP the client sent, in order
	screen  string        // the drawn screen with the console manned (160x48 output area)
	final   string        // the drawn screen at the end ("" when only the text view is left)
	notes   []string      // replay notes (gates that never opened)
	grants  []string      // automatic grants of cmcp-0.2 (js)
	revoked bool          // /cmcp off left none (js)
}

// parityWait is a replay deadline: four times longer under -race, where QuickJS runs several times
// slower. Only the test waits longer; the clients' own limits are untouched.
func parityWait(d time.Duration) time.Duration {
	if raceEnabled {
		return 4 * d
	}
	return d
}

// replayDialer hands the client one end of a TCP pair; the replay runs on the other.
type replayDialer struct {
	srv chan net.Conn
	c   *Client
}

func (d *replayDialer) Dial(ctx context.Context, w World, tr *DialTrace) (*gnet.Conn, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	defer ln.Close()
	a, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		return nil, err
	}
	b, err := ln.Accept()
	if err != nil {
		return nil, err
	}
	d.srv <- b
	return gnet.NewConn(a, gnet.Options{Env: d.c.cmcpEnv()}), nil
}

// gmcpReader collects the GMCP messages a client sends.
type gmcpReader struct {
	mu   sync.Mutex
	msgs []RecordEntry
	cond *sync.Cond
}

func newGMCPReader(conn net.Conn) *gmcpReader {
	r := &gmcpReader{}
	r.cond = sync.NewCond(&r.mu)
	go func() {
		br := bufio.NewReader(conn)
		for {
			b, err := br.ReadByte()
			if err != nil {
				r.mu.Lock()
				r.cond.Broadcast()
				r.mu.Unlock()
				return
			}
			if b != telnet.IAC {
				continue
			}
			cmd, err := br.ReadByte()
			if err != nil {
				return
			}
			if cmd != telnet.SB {
				if cmd >= telnet.WILL {
					_, _ = br.ReadByte()
				}
				continue
			}
			opt, _ := br.ReadByte()
			var body []byte
			for {
				x, err := br.ReadByte()
				if err != nil {
					return
				}
				if x == telnet.IAC {
					y, _ := br.ReadByte()
					if y == telnet.SE {
						break
					}
					body = append(body, y)
					continue
				}
				body = append(body, x)
			}
			if opt != telnet.OptGMCP {
				continue
			}
			pkg, data, _ := strings.Cut(string(body), " ")
			r.mu.Lock()
			r.msgs = append(r.msgs, RecordEntry{Dir: "out", Kind: "gmcp", Pkg: pkg, Data: data})
			r.cond.Broadcast()
			r.mu.Unlock()
		}
	}()
	return r
}

// waitFor waits until the client sent a message matching ok (searching from the start).
func (r *gmcpReader) waitFor(d time.Duration, ok func(RecordEntry) bool) bool {
	d = parityWait(d)
	deadline := time.Now().Add(d)
	t := time.AfterFunc(d, func() { r.mu.Lock(); r.cond.Broadcast(); r.mu.Unlock() })
	defer t.Stop()
	r.mu.Lock()
	defer r.mu.Unlock()
	for {
		for _, m := range r.msgs {
			if ok(m) {
				return true
			}
		}
		if time.Now().After(deadline) {
			return false
		}
		r.cond.Wait()
	}
}

func (r *gmcpReader) all() []RecordEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]RecordEntry(nil), r.msgs...)
}

func sbGMCP(pkg, data string) []byte {
	p := pkg
	if data != "" {
		p += " " + data
	}
	b := []byte{telnet.IAC, telnet.SB, telnet.OptGMCP}
	b = append(b, bytes.ReplaceAll([]byte(p), []byte{telnet.IAC}, []byte{telnet.IAC, telnet.IAC})...)
	return append(b, telnet.IAC, telnet.SE)
}

func readRecording(t *testing.T, name string) []RecordEntry {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "testdata", "cmcp", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []RecordEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<22)
	for sc.Scan() {
		var e RecordEntry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

// surfText is the drawn screen's text (the text view's box left blank), or "".
func surfText(c *Client) string {
	var s string
	c.Do(func(*gtfparser.Interp) {
		c.checkLayoutDeps()
		c.Render()
		if c.ui.Surf != nil && c.ui.Surf.Grid != nil {
			s = c.ui.Surf.Grid.Text()
		}
	})
	return s
}

// settledScreen is the drawn screen once it stops changing (a pack applied, data drawn), so a slow
// run (-race) captures what a fast one does.
func settledScreen(c *Client, drawn bool) string {
	last, same := surfText(c), 0
	for end := time.Now().Add(parityWait(20 * time.Second)); time.Now().Before(end) && (same < 4 || drawn && last == ""); {
		time.Sleep(parityWait(150 * time.Millisecond))
		if s := surfText(c); s == last {
			same++
		} else {
			last, same = s, 0
		}
	}
	return last
}

// pressTeamAssigner gives the damage-team order as a player of the extension does: the operations
// console's damage-control screen is shown (/cmcp screen) and its team-assigner is pressed with
// team 3 to Port_Nacelle (the pack's assign action sends dmg.assign). It returns a note when the
// press could not be made.
func pressTeamAssigner(c *Client) []string {
	c.Do(func(in *gtfparser.Interp) { in.Exec("/cmcp screen fspace-federation/damage") })
	var err error
	for end := time.Now().Add(parityWait(10 * time.Second)); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if err = c.JSPress("alice", "teams", "assign", map[string]any{"team": 3, "system": "Port_Nacelle"}); err == nil {
			return nil
		}
	}
	return []string{"the team-assigner was not pressed: " + err.Error()}
}

func replayParity(t *testing.T, mode string, rec []RecordEntry) parityResult {
	t.Helper()
	res := parityResult{mode: mode}
	blobs := filepath.Join("..", "..", "testdata", "cmcp", "blobs")
	var hmu sync.Mutex
	lastHTTP, inflight := time.Time{}, 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hmu.Lock()
		inflight++
		hmu.Unlock()
		http.ServeFile(w, r, filepath.Join(blobs, filepath.Base(r.URL.Path)))
		hmu.Lock()
		inflight--
		lastHTTP = time.Now()
		hmu.Unlock()
	}))
	// downloadsSettled waits until the client has fetched what it asked for (no request in flight,
	// none for a moment), so a slow run (-race) sees the same order of events as a fast one.
	downloadsSettled := func() {
		for end := time.Now().Add(parityWait(10 * time.Second)); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			hmu.Lock()
			quiet := inflight == 0 && time.Since(lastHTTP) > parityWait(300*time.Millisecond)
			hmu.Unlock()
			if quiet {
				return
			}
		}
	}
	defer ts.Close()
	if mode == "js" {
		libs, _ := filepath.Abs(filepath.Join("..", "..", "testdata", "libs"))
		t.Setenv("WPMU_SCRIPTLIBS", libs)
	}
	d := &replayDialer{srv: make(chan net.Conn, 1)}
	scr := vt.New(160, 50) // an output area of 160x48 (status line and input line below)
	c, err := New(Config{Term: scr, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Dialer: d, Interactive: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	d.c = c
	c.Do(func(in *gtfparser.Interp) {
		if raceEnabled {
			// -race slows QuickJS several times over: parsing and checking the 365 KB layout pack
			// takes longer than the default 1 s handler limit there. This client only (the player's
			// own setting, as anyone may set it) gets four times the limits; the defaults stay.
			in.Exec("/set script_deadline=4000")
			in.Exec("/set script_soft_deadline=400")
			in.Exec("/set script_load_deadline=20000")
		}
		in.Exec("/set cmcp_dev_loopback_http=on")
		in.Exec("/set enable_builtin_cmcp2=" + strconv.FormatBool(mode == "native"))
		in.Exec("/addworld -Ttiny alice alice ember-tide-91 127.0.0.1 4101")
		in.Exec("/connect alice")
	})
	conn := <-d.srv
	defer conn.Close()
	rd := newGMCPReader(conn)
	send := func(b []byte) { _ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second)); _, _ = conn.Write(b) }
	send([]byte{telnet.IAC, telnet.WILL, telnet.OptGMCP})
	has := func(pkg, sub string) func(RecordEntry) bool {
		return func(m RecordEntry) bool { return m.Pkg == pkg && strings.Contains(m.Data, sub) }
	}
	for _, e := range rec {
		if e.Dir == "out" {
			if e.Pkg == "Cobra.Cmd" { // the player clicked a verb: capture the manned screen, then click
				res.screen = settledScreen(c, true)
				if mode == "native" {
					c.Do(func(in *gtfparser.Interp) { in.Exec("/cmcp send dmg.assign team=3 system=Port_Nacelle") })
				} else {
					res.notes = append(res.notes, pressTeamAssigner(c)...)
				}
			}
			continue
		}
		data := strings.ReplaceAll(e.Data, recordedOrigin, ts.URL)
		if e.Kind == "text" {
			send([]byte(data + "\r\n"))
			continue
		}
		switch e.Pkg {
		case "Cobra.Server":
			if !rd.waitFor(5*time.Second, func(m RecordEntry) bool {
				return strings.HasPrefix(m.Pkg, "Core.Supports") && strings.Contains(m.Data, "Cobra 2")
			}) {
				res.notes = append(res.notes, "no Cobra 2 gate before Cobra.Server")
			}
		case "Cobra.Welcome":
			if !rd.waitFor(5*time.Second, has("Cobra.Hello", "")) {
				res.notes = append(res.notes, "no Cobra.Hello before Cobra.Welcome")
			}
		case "Cobra.Defs.Ref":
			if !rd.waitFor(2*time.Second, has("Cobra.Defs.Get", "")) {
				res.notes = append(res.notes, "no Cobra.Defs.Get: Defs.Ref not sent")
				continue
			}
		case "Cobra.Reply":
			if !rd.waitFor(2*time.Second, has("Cobra.Cmd", "dmg.assign")) {
				res.notes = append(res.notes, "no Cobra.Cmd: Cobra.Reply not sent")
				continue
			}
		case "Cobra.Scope":
			// the native client had the definition already; give a client that downloads it time
			rd.waitFor(10*time.Second, has("Cobra.Defs.Have", ""))
			if mode == "js" { // and the extension time to claim the definition's data packages
				for end := time.Now().Add(parityWait(10 * time.Second)); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
					if slices.Contains(c.CmcpAutoGrants("alice"), "gmcp:Space.Ship.Status") {
						break
					}
				}
			}
		}
		if strings.HasPrefix(e.Pkg, "Cobra.") {
			downloadsSettled()
		}
		send(sbGMCP(e.Pkg, data))
		time.Sleep(5 * time.Millisecond)
	}
	res.final = settledScreen(c, false)
	if os.Getenv("WPMU_PARITY_DEBUG") != "" {
		var txt string
		c.Do(func(*gtfparser.Interp) { c.Render(); txt = scr.Text() })
		t.Logf("%s screen:\n%s", mode, txt)
	}
	res.sent = rd.all()
	res.grants = c.CmcpAutoGrants("alice")
	if mode == "js" { // turning CMCP off revokes what was granted automatically
		c.Do(func(in *gtfparser.Interp) { in.Exec("/cmcp off") })
		time.Sleep(parityWait(200 * time.Millisecond))
		res.revoked = len(c.CmcpAutoGrants("alice")) == 0
	}
	return res
}

func (r parityResult) sentText() string {
	var b strings.Builder
	for _, m := range r.sent {
		fmt.Fprintf(&b, "%s %s\n", m.Pkg, m.Data)
	}
	return b.String()
}

func parityGolden(t *testing.T, name, got string) {
	t.Helper()
	p := filepath.Join("..", "..", "testdata", "cmcp", name)
	if *updateGolden {
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%v (go test -run TestCmcpParity -update)", err)
	}
	if string(want) != got {
		t.Errorf("%s changed (go test -run TestCmcpParity -update after checking it)", name)
	}
}

// screenTolerance is the explicit, narrow tolerance of the drawn-screen comparison
// (docs/CMCP.md). Decoration glyphs (block elements, box drawing, the pill ends, list markers)
// and where on the screen a phrase stands are not compared. Besides that, only these phrases may
// differ, each for the reason given:
var screenTolerance = struct {
	nativeOnly map[string]string // drawn by the native client only
	jsOnly     map[string]string // drawn by the extension only
}{
	nativeOnly: map[string]string{
		// the screen menu: the native column lists the core's catalogue screens the console's data
		// allows (titled from the pack, cut to the column); the extension lists the pack's screens
		// for this console (OPERATIONS and DAMAGE CO… are in both)
		"NAVIGATION": "screen menu", "TACTICAL": "screen menu", "ENGINEERI": "screen menu", "SCIENCE": "screen menu",
		"COMMAND": "screen menu", "COMMUNICA": "screen menu", "SICKBAY": "screen menu", "SECURITY": "screen menu",
		// the native keyboard model (F2 menu focus, F3 log view, F4 screen off, F5 alert, F6 close)
		// and its hint row; the extension's screen keys are front/tui's (Tab, Esc, Alt-;)
		"16 HIDDEN: F3 LOG, F4 OFF":      "native keys",
		"INPUT - Tab or F2: screen menu": "native keys", "Shift+Tab: last panel": "native keys",
		"F3 log": "native keys", "F4 screen off": "native keys", "F5 alert": "native keys", "F6 close": "native keys",
		"/cmcp keys": "native keys",
	},
	jsOnly: map[string]string{
		// the screen menu (see above): the pack's other operations screens
		"POWER AND": "screen menu", "TRANSPORT": "screen menu", "CARGO BAY": "screen menu",
	},
}

// decoration reports whether a rune is drawing, not text: block elements, box drawing, geometric
// shapes and arrows the widgets use as ends, markers and bars.
func decoration(r rune) bool {
	switch {
	case r >= 0x2500 && r <= 0x259F: // box drawing, block elements
		return true
	case r >= 0x25A0 && r <= 0x25FF: // geometric shapes (◖ ◗ ● ▲ ▼ ...)
		return true
	case r >= 0x2190 && r <= 0x21FF: // arrows
		return true
	case r >= 0x2800 && r <= 0x28FF: // braille (radar dish)
		return true
	case r == '·' || r == '✛' || r == '…':
		return true
	}
	return false
}

// screenPhrases is a drawn screen's text by phrase: decoration blanked, each line split where two
// or more spaces separate its parts.
func screenPhrases(s string) []string {
	var out []string
	for _, ln := range strings.Split(s, "\n") {
		ln = strings.Map(func(r rune) rune {
			if decoration(r) {
				return ' '
			}
			return r
		}, ln)
		for _, p := range strings.Split(ln, "  ") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

// screenDiff lists the phrases one screen shows and the other does not (a phrase counts as shown
// when it is one of the other's phrases or part of one), less the tolerated ones.
func screenDiff(native, js string) (nativeOnly, jsOnly []string) {
	np, jp := screenPhrases(native), screenPhrases(js)
	in := func(p string, set []string) bool {
		for _, q := range set {
			if strings.Contains(q, p) {
				return true
			}
		}
		return false
	}
	for _, p := range np {
		if _, ok := screenTolerance.nativeOnly[p]; !ok && !in(p, jp) && !slices.Contains(nativeOnly, p) {
			nativeOnly = append(nativeOnly, p)
		}
	}
	for _, p := range jp {
		if _, ok := screenTolerance.jsOnly[p]; !ok && !in(p, np) && !slices.Contains(jsOnly, p) {
			jsOnly = append(jsOnly, p)
		}
	}
	return nativeOnly, jsOnly
}

func TestCmcpParity(t *testing.T) {
	if testing.Short() {
		t.Skip("replays a recorded session through both CMCP clients")
	}
	rec := readRecording(t, "session-ops-native.ndjson")
	native := replayParity(t, "native", rec)
	js := replayParity(t, "js", rec)

	for _, r := range []parityResult{native, js} {
		pkgs := map[string]bool{}
		for _, m := range r.sent {
			pkgs[m.Pkg] = true
		}
		for _, want := range []string{"Cobra.Hello", "Cobra.Defs.Have", "Cobra.Cmd"} {
			if !pkgs[want] {
				t.Errorf("%s: never sent %s; sent:\n%s", r.mode, want, r.sentText())
			}
		}
		if !strings.Contains(strings.ToUpper(r.screen), "OPERATIONS") {
			t.Errorf("%s: the manned screen does not show the operations console:\n%s", r.mode, r.screen)
		}
		for _, n := range r.notes {
			t.Errorf("%s: %s", r.mode, n)
		}
	}
	// The bytes sent: the same messages with the same bodies in the same order.
	if n, j := native.sentText(), js.sentText(); n != j {
		t.Errorf("the clients sent different GMCP:\nnative:\n%s\njs:\n%s", n, j)
	}
	if !js.revoked {
		t.Errorf("js: /cmcp off left automatic grants")
	}
	if len(js.grants) == 0 {
		t.Errorf("js: cmcp-0.2 holds no automatic grants")
	}
	for _, g := range []string{"gmcp:Space.Damage", "gmcp:Space.Power"} {
		found := false
		for _, have := range js.grants {
			found = found || have == g || strings.HasPrefix(have, g+".")
		}
		if !found {
			t.Errorf("js: %s was not granted automatically (grants %v)", g, js.grants)
		}
	}
	// The drawn screen, by content within the tolerance.
	if no, jo := screenDiff(native.screen, js.screen); len(no) > 0 || len(jo) > 0 {
		t.Errorf("the manned screens differ beyond the tolerance:\nnative only: %q\njs only: %q\nnative:\n%s\njs:\n%s", no, jo, native.screen, js.screen)
	}
	parityGolden(t, "parity-native-screen.txt", native.screen)
	parityGolden(t, "parity-js-screen.txt", js.screen)
	parityGolden(t, "parity-sent.txt", native.sentText())
	parityGolden(t, "parity-js-grants.txt", strings.Join(js.grants, "\n")+"\n")
}
