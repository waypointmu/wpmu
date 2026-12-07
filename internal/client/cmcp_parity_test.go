// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// The CMCP parity check (waypointmu decisions R4, C19, C26): a real CMCP 0.2 session recorded against
// the reference game (testdata/cmcp/session-ops-native.ndjson: board the Resolute, man ops, live
// data, a dmg.assign order and its reply, unman; recorded with $WPMU_GMCP_RECORD) is replayed with
// both presentations over the engine's one CMCP core (waypointmu/cmcp): native (wpmu's built-in Go
// screens, enable_builtin_cmcp2=true) and js (the cmcp-0.2 extension, the default). Strict, with no
// tolerance (docs/CMCP.md):
//
//   - the interpreted state (cmcpModel: what the client made of the JSON, the screen chosen, the
//     bound tree with every node's widget, layout, order and bound props, the frame's menu, title,
//     status strip, theme and notice, the keyboard state) is identical at every step;
//   - the drawn screen is identical cell for cell, colours and attributes included, at every step;
//   - every GMCP message both clients send is identical, in order;
//   - the extension's automatic grant (gmcp:Cobra, for its pack actions' commands) is there and
//     /cmcp off revokes it;
//   - both match the goldens recorded at every step from the two clients before the protocol moved
//     into the engine (testdata/cmcp/parity-steps.txt.gz: the model dump and the cells with colours
//     of all 86 steps; parity-sent.txt: the bytes sent).
//
// A step is each recorded message from the game, and each key of the interactive part that runs
// where the player gave the damage-team order: the screen keys walk the operations screen to its
// contact list and scroll it, then show the damage-control screen and give the order with its
// team-assigner (team 3 to Port_Nacelle), the same keys in both clients. The clock is the test's:
// it advances 100 ms a step, so notices linger and expire at the same step in both runs.
//
// go test -run TestCmcpParity -update rewrites the goldens. Under -race the replay waits longer
// (parityWait) and every check runs. WPMU_PARITY_DUMP=<dir> writes every step's model and cells.

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser"
	gnet "github.com/waypointmu/waypointmu/net"
	"github.com/waypointmu/waypointmu/net/telnet"

	"github.com/waypointmu/wpmu/internal/layout"
	"github.com/waypointmu/wpmu/internal/ui/vt"
)

const recordedOrigin = "http://127.0.0.1:4102"

// parityStep is the state after one step of the replay.
type parityStep struct {
	label string
	model string // cmcpModel of the last draw ("" when no CMCP client runs)
	cells string // the drawn screen, cell by cell with colours ("" when none)
}

type parityResult struct {
	mode    string
	sent    []RecordEntry // GMCP the client sent, in order
	steps   []parityStep
	screen  string   // the text of the manned operations screen (golden)
	notes   []string // replay problems (gates that never opened, keys that found nothing)
	grants  []string // automatic grants of cmcp-0.2 (js)
	revoked bool     // /cmcp off left none (js)
}

// parityWait is a replay deadline: four times longer under -race, where QuickJS runs several times
// slower. Only the test waits longer; the clients' own limits are untouched.
func parityWait(d time.Duration) time.Duration {
	if raceEnabled {
		return 4 * d
	}
	return d
}

// countConn counts the bytes the client has read.
type countConn struct {
	net.Conn
	n atomic.Int64
}

func (c *countConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.n.Add(int64(n))
	return n, err
}

// replayDialer hands the client one end of a TCP pair; the replay runs on the other.
type replayDialer struct {
	srv  chan net.Conn
	c    *Client
	conn *countConn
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
	d.conn = &countConn{Conn: a}
	d.srv <- b
	return gnet.NewConn(d.conn, gnet.Options{Env: d.c.cmcpEnv()}), nil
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

// colorText is a colour as text: "-" for the terminal's own, "#rrggbb", "a<n>" or "i<n>".
func colorText(c layout.Color) string {
	switch c.Kind {
	case layout.RGB:
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	case layout.ANSI:
		return fmt.Sprintf("a%d", c.N)
	case layout.Indexed:
		return fmt.Sprintf("i%d", c.N)
	}
	return "-"
}

func attrText(a layout.Attr) string {
	s := colorText(a.FG) + "/" + colorText(a.BG)
	for _, f := range []struct {
		on bool
		c  string
	}{{a.Bold, "b"}, {a.Dim, "d"}, {a.Italic, "i"}, {a.Underline, "u"}, {a.Reverse, "r"}} {
		if f.on {
			s += f.c
		}
	}
	return s
}

// gridCells is a drawn grid cell by cell: per row its text, then its attribute runs.
func gridCells(g *layout.Grid) string {
	var b strings.Builder
	for y := 0; y < g.H; y++ {
		fmt.Fprintf(&b, "%02d|%s\n", y, g.Row(y))
		prev, from := "", 0
		var runs []string
		for x := 0; x <= g.W; x++ {
			cur := ""
			if x < g.W {
				cur = attrText(g.At(x, y).A)
			}
			if x == g.W || (x > 0 && cur != prev) {
				runs = append(runs, fmt.Sprintf("%d-%d:%s", from, x-1, prev))
				from = x
			}
			prev = cur
		}
		fmt.Fprintf(&b, "  |%s\n", strings.Join(runs, " "))
	}
	return b.String()
}

// capture is the step's state: the interpreted model and the drawn screen.
func capture(c *Client, label string) parityStep {
	st := parityStep{label: label}
	c.Do(func(*gtfparser.Interp) {
		c.checkLayoutDeps()
		c.Render()
		if s := c.fg; s != nil && s.cs != nil {
			st.model = s.cs.model
		}
		if c.ui.Surf != nil && c.ui.Surf.Grid != nil {
			st.cells = gridCells(c.ui.Surf.Grid)
		}
	})
	return st
}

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

// parityClock is the replay's clock: it moves only when the test moves it.
type parityClock struct{ ns atomic.Int64 }

func (k *parityClock) now() time.Time          { return time.Unix(0, k.ns.Load()) }
func (k *parityClock) advance(d time.Duration) { k.ns.Add(int64(d)) }

// focusedWidget is the widget kind of the focused panel in a model ("" when none), and that
// panel's props.
func focusedWidget(model string) (string, map[string]any) {
	var d struct {
		Tree  *dumpNode
		Focus dumpFocus
	}
	if json.Unmarshal([]byte(model), &d) != nil || d.Tree == nil || !d.Focus.Active {
		return "", nil
	}
	var find func(n *dumpNode) *dumpNode
	find = func(n *dumpNode) *dumpNode {
		if n.Path == d.Focus.Focus {
			return n
		}
		for _, k := range n.Children {
			if f := find(k); f != nil {
				return f
			}
		}
		return nil
	}
	if f := find(d.Tree); f != nil {
		return f.Widget, f.Props
	}
	return "", nil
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
	defer ts.Close()
	if mode == "js" {
		libs, _ := filepath.Abs(filepath.Join("..", "..", "testdata", "libs"))
		t.Setenv("WPMU_SCRIPTLIBS", libs)
	} else {
		cmcpTestPackage(t) // CMCP runs only with cmcp-0.2 installed and active (25 4.5); the built-in screens draw
	}
	clock := &parityClock{}
	clock.ns.Store(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC).UnixNano())
	d := &replayDialer{srv: make(chan net.Conn, 1)}
	scr := vt.New(160, 50) // an output area of 160x48 (status line and input line below)
	c, err := New(Config{Term: scr, HomeDir: t.TempDir(), NoRC: true, Quiet: true, Dialer: d, Interactive: true, NoUpdateCheck: true, Now: clock.now})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	d.c = c
	c.Do(func(in *gtfparser.Interp) {
		// The handler limits are wall-clock: parsing and checking the 365 KB layout pack is one
		// handler (Cobra.Context mounting the operations screen), and -race slows QuickJS several
		// times over while a loaded machine stretches it further. Cut off at the limit, the pack is
		// never mounted and every later step differs. The replay is about parity, not limits, so
		// this client only (the player's own setting, as anyone may set it) gets limits no
		// legitimate run reaches; the defaults stay.
		in.Exec("/set script_deadline=60000")
		in.Exec("/set script_soft_deadline=6000")
		in.Exec("/set script_load_deadline=120000")
		in.Exec("/set cmcp_dev_loopback_http=on")
		in.Exec("/set enable_builtin_cmcp2=" + strconv.FormatBool(mode == "native"))
		in.Exec("/set gmcpplus=off") // the goldens are of CMCP alone
		in.Exec("/addworld -Ttiny alice alice ember-tide-91 127.0.0.1 4101")
		in.Exec("/connect alice")
	})
	conn := <-d.srv
	defer conn.Close()
	rd := newGMCPReader(conn)
	var sentBytes int64
	send := func(b []byte) {
		_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		n, _ := conn.Write(b)
		sentBytes += int64(n)
	}
	// settle waits until the client has read and handled everything sent (and, for js, the extension
	// is loaded with nothing held back), and nothing is being downloaded.
	settle := func() {
		end := time.Now().Add(parityWait(20 * time.Second))
		for time.Now().Before(end) && d.conn.n.Load() < sentBytes {
			time.Sleep(time.Millisecond)
		}
		for time.Now().Before(end) {
			time.Sleep(2 * time.Millisecond)
			ready := true
			c.Do(func(*gtfparser.Interp) {
				if mode == "js" && c.js != nil && c.js.loading["alice"] {
					ready = false
				}
			})
			hmu.Lock()
			quiet := inflight == 0 && (lastHTTP.IsZero() || time.Since(lastHTTP) > parityWait(100*time.Millisecond))
			hmu.Unlock()
			if ready && quiet {
				break
			}
		}
		// and the client is done with it: what it draws stops changing (a slow run, -race, may
		// still be applying a large message or a download's result)
		last := capture(c, "")
		for time.Now().Before(end) {
			time.Sleep(parityWait(15 * time.Millisecond))
			cur := capture(c, "")
			if cur == last {
				break
			}
			last = cur
		}
	}
	step := func(label string) {
		clock.advance(100 * time.Millisecond)
		res.steps = append(res.steps, capture(c, label))
	}
	key := func(raw, label string) {
		if raw != "" {
			c.Do(func(*gtfparser.Interp) { c.onKeys(raw) })
		}
		settle()
		step(label)
	}
	send([]byte{telnet.IAC, telnet.WILL, telnet.OptGMCP})
	has := func(pkg, sub string) func(RecordEntry) bool {
		return func(m RecordEntry) bool { return m.Pkg == pkg && strings.Contains(m.Data, sub) }
	}
	for i, e := range rec {
		if e.Dir == "out" {
			if e.Pkg == "Cobra.Cmd" { // the player gave the order: the interactive part
				res.screen = surfText(c)
				res.notes = append(res.notes, interact(c, key, func() string { return capture(c, "").model })...)
			}
			continue
		}
		data := strings.ReplaceAll(e.Data, recordedOrigin, ts.URL)
		if e.Kind == "text" {
			send([]byte(data + "\r\n"))
			settle()
			step(fmt.Sprintf("%d text", i))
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
		}
		send(sbGMCP(e.Pkg, data))
		settle()
		step(fmt.Sprintf("%d %s", i, e.Pkg))
	}
	res.sent = rd.all()
	res.grants = c.CmcpAutoGrants("alice")
	if mode == "js" { // turning CMCP off revokes what was granted automatically
		c.Do(func(in *gtfparser.Interp) { in.Exec("/cmcp off") })
		for end := time.Now().Add(parityWait(5 * time.Second)); ; time.Sleep(10 * time.Millisecond) {
			if res.revoked = len(c.CmcpAutoGrants("alice")) == 0; res.revoked || time.Now().After(end) {
				break
			}
		}
	}
	return res
}

// interact is the player's part: the screen keys walk the operations screen to its contact list and
// scroll it, then the damage-control screen is shown and its team-assigner gives team 3 to
// Port_Nacelle. key presses a key and records the step; model is the current interpreted state.
func interact(c *Client, key func(raw, label string), model func() string) []string {
	var notes []string
	tabTo := func(want string) bool {
		for i := 0; i < 24; i++ {
			if w, _ := focusedWidget(model()); w == want {
				return true
			}
			key("\t", "tab to "+want)
		}
		return false
	}
	if !tabTo("contact-picker") {
		notes = append(notes, "the operations screen has no contact list in the focus order")
	} else {
		for i := 0; i < 6; i++ {
			key("\x1b[B", "contacts down")
		}
		key("\x1b[A", "contacts up")
	}
	key("\x1b", "leave the screen keys")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/cmcp screen fspace-federation/damage") })
	key("", "damage-control screen")
	if !tabTo("team-assigner") {
		return append(notes, "the damage-control screen has no team-assigner in the focus order")
	}
	_, props := focusedWidget(model())
	key("\x1b[B", "team 2")
	key("\x1b[B", "team 3")
	key("\r", "team 3 chosen")
	systems, _ := props["systems"].([]any)
	at := slices.IndexFunc(systems, func(v any) bool { return v == "Port_Nacelle" })
	if at < 0 {
		return append(notes, fmt.Sprintf("the team-assigner offers no Port_Nacelle: %v", systems))
	}
	for i := 0; i < at; i++ {
		key("\x1b[B", "system down")
	}
	key("\r", "assign")
	key("\x1b", "leave the screen keys")
	return notes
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
	// the client's version is announced in the hellos: the goldens hold a placeholder
	got = strings.ReplaceAll(got, `"version":"`+Version+`"`, `"version":"VERSION"`)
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

// lineDiff is the first differing lines of two texts, side by side.
func lineDiff(a, b string, max int) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	var out []string
	for i := 0; i < len(al) || i < len(bl); i++ {
		var x, y string
		if i < len(al) {
			x = al[i]
		}
		if i < len(bl) {
			y = bl[i]
		}
		if x != y {
			out = append(out, fmt.Sprintf("line %d:\n  native: %s\n  js:     %s", i+1, x, y))
			if len(out) >= max {
				break
			}
		}
	}
	return strings.Join(out, "\n")
}

// paritySteps reads the recorded steps (testdata/cmcp/parity-steps.txt.gz): per step its label, the
// model dump and the cells, as the two clients drew them before the protocol moved into the engine.
func paritySteps(t *testing.T) []parityStep {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "testdata", "cmcp", "parity-steps.txt.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	var out []parityStep
	for _, part := range strings.Split(string(b), "=== step ")[1:] {
		head, rest, _ := strings.Cut(part, "\n--- model\n")
		model, cells, _ := strings.Cut(rest, "\n--- cells\n")
		_, label, _ := strings.Cut(head, " ")
		out = append(out, parityStep{label: label, model: model, cells: cells})
	}
	return out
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
	if dir := os.Getenv("WPMU_PARITY_DUMP"); dir != "" {
		for _, r := range []parityResult{native, js} {
			for i, s := range r.steps {
				_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s-%03d.model.json", r.mode, i)), []byte(s.label+"\n"+s.model), 0o644)
				_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s-%03d.cells.txt", r.mode, i)), []byte(s.label+"\n"+s.cells), 0o644)
			}
		}
	}
	// the interpreted state and the drawn screen, at every step
	if len(native.steps) != len(js.steps) {
		t.Errorf("the replays took %d (native) and %d (js) steps", len(native.steps), len(js.steps))
	}
	modelDiffs, cellDiffs := 0, 0
	for i := 0; i < len(native.steps) && i < len(js.steps); i++ {
		n, j := native.steps[i], js.steps[i]
		if n.model != j.model {
			modelDiffs++
			if modelDiffs <= 3 {
				t.Errorf("step %d (%s): the interpreted state differs:\n%s", i, n.label, lineDiff(n.model, j.model, 12))
			}
		}
		if n.cells != j.cells {
			cellDiffs++
			if cellDiffs <= 3 {
				t.Errorf("step %d (%s): the drawn screen differs:\n%s", i, n.label, lineDiff(n.cells, j.cells, 12))
			}
		}
	}
	if modelDiffs+cellDiffs > 0 {
		t.Errorf("%d of %d steps differ in the interpreted state, %d in the drawn screen", modelDiffs, len(native.steps), cellDiffs)
	}
	// the bytes sent: the same messages with the same bodies in the same order
	if n, j := native.sentText(), js.sentText(); n != j {
		t.Errorf("the clients sent different GMCP:\nnative:\n%s\njs:\n%s", n, j)
	}
	if !js.revoked {
		t.Errorf("js: /cmcp off left automatic grants")
	}
	if !slices.Equal(js.grants, []string{"gmcp:Cobra"}) {
		t.Errorf("js: cmcp-0.2's automatic grants are %v, want [gmcp:Cobra]", js.grants)
	}
	// both presentations against the steps recorded before the protocol moved into the engine
	want := paritySteps(t)
	for _, r := range []parityResult{native, js} {
		if len(r.steps) != len(want) {
			t.Errorf("%s: %d steps, the goldens have %d", r.mode, len(r.steps), len(want))
		}
		md, cd := 0, 0
		for i := 0; i < len(r.steps) && i < len(want); i++ {
			g, w := r.steps[i], want[i]
			if g.label != w.label {
				t.Errorf("%s step %d: label %q, golden %q", r.mode, i, g.label, w.label)
			}
			if g.model != w.model {
				if md++; md <= 3 {
					t.Errorf("%s step %d (%s): the interpreted state differs from the golden:\n%s", r.mode, i, g.label, lineDiff(w.model, g.model, 12))
				}
			}
			if g.cells != w.cells {
				if cd++; cd <= 3 {
					t.Errorf("%s step %d (%s): the drawn screen differs from the golden:\n%s", r.mode, i, g.label, lineDiff(w.cells, g.cells, 12))
				}
			}
		}
		if md+cd > 0 {
			t.Errorf("%s: %d of %d steps differ from the goldens in the interpreted state, %d in the drawn screen", r.mode, md, len(want), cd)
		}
	}
	parityGolden(t, "parity-screen.txt", native.screen)
	parityGolden(t, "parity-sent.txt", native.sentText())
	parityGolden(t, "parity-js-grants.txt", strings.Join(js.grants, "\n")+"\n")
}
