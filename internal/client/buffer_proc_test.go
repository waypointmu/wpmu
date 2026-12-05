// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package client

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/itsnotyoutoday/waypointmu/bufstore"
	"github.com/itsnotyoutoday/waypointmu/display"
	"github.com/itsnotyoutoday/waypointmu/front/remote"
	"github.com/itsnotyoutoday/waypointmu/head"
	"github.com/itsnotyoutoday/waypointmu/line"
	"github.com/itsnotyoutoday/waypointmu/swp/auth"
	"github.com/itsnotyoutoday/waypointmu/swp/proto"
	"github.com/itsnotyoutoday/waypointmu/swp/wire"
)

// The history a world shows, as the game sent it: plain text, 24-bit colour, an MXP send link, a
// gagged line and a hilited one.
func sendHistory(t *testing.T, g net.Conn) {
	t.Helper()
	g.Write([]byte{255, 251, 91}) // IAC WILL MXP
	buf := make([]byte, 3)
	g.SetReadDeadline(time.Now().Add(8 * time.Second))
	if _, err := g.Read(buf); err != nil || buf[1] != 253 {
		t.Fatalf("MXP not accepted: %v %v", buf, err)
	}
	g.SetReadDeadline(time.Time{})
	g.Write([]byte("plain line\r\n" +
		"\x1b[38;2;255;100;0mORANGE24\x1b[0m and \x1b[1;4;35mboldmagenta\x1b[0m\r\n" +
		"\x1b[1zA <send href=\"look door\" hint=\"Look\">door</send> here.\r\n" +
		"buy spam now\r\n" +
		"important news\r\n"))
}

// history cmds: the squatter on, a gag and a hilite.
func historyCmds(port string) string {
	return "/set squatter_port=0\n/set squatter_bind=127.0.0.1\n/squatter on\n" +
		"/def -ag -t'*spam*' nospam\n/def -aBCred -t'important*' hi\n" +
		"/addworld w 127.0.0.1 " + port + "\n/connect w"
}

func openBuffer(t *testing.T, home string) *bufstore.Store {
	t.Helper()
	st, err := bufstore.Open(filepath.Join(home, "buffer", "wpmu.sqlite"), bufstore.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func findRec(recs []bufstore.Record, text string) *bufstore.Record {
	for i := range recs {
		if strings.Contains(recs[i].Text(), text) {
			return &recs[i]
		}
	}
	return nil
}

// /restart round trip: every line keeps its span model byte for byte (24-bit colour, the MXP link
// whole, the gag, the hilite with its raw line) in the buffer, the restored screen's link still
// sends its command, a display that attaches after the restart gets the link whole, and the
// unread position of a background world is written as a mark when wpmu quits.
func TestBufferSurvivesRestart(t *testing.T) {
	ln, port := game(t)
	ln2, port2 := game(t)
	home := t.TempDir()
	p := startProc(t, "GTF_TEST_CMDS="+historyCmds(port), "GTF_TEST_BUFFER=1", "GTF_TEST_HOME="+home, "WPMU_HOME="+filepath.Join(home, ".wpmu"))
	g := acceptConn(t, ln)
	sendHistory(t, g)
	p.waitFor("important news")
	// a second world in the foreground: w's next lines are unseen
	p.keys("/addworld v localhost " + port2 + "\r/connect v\r")
	g2 := acceptConn(t, ln2)
	g2.Write([]byte("v is here\r\n"))
	p.waitFor("v is here")
	g.Write([]byte("unseen one\r\nunseen two\r\n"))
	time.Sleep(300 * time.Millisecond)
	// the stored form before the restart, exported by wpmu itself (the file is its alone while it runs)
	beforeFile := filepath.Join(home, "before.ndjson")
	p.keys("/scrollback export w " + beforeFile + " ndjson\r")
	p.waitFor("lines of w written to")
	beforeND, err := os.ReadFile(beforeFile)
	if err != nil || bytes.Count(beforeND, []byte("\n")) < 7 {
		t.Fatalf("export before the restart: %v\n%s", err, beforeND)
	}

	p.keys("/restart\r")
	p.waitGeneration(1)
	// the restored screen's link still sends its command
	p.keys("/fg w\r")
	time.Sleep(200 * time.Millisecond)
	p.keys("\x1b;")
	time.Sleep(100 * time.Millisecond)
	p.keys("\r")
	readLine(t, g, "look door\r\n")
	// a display that attaches now gets the link whole
	code, fp, url := p.pairingInfo()
	key, _ := auth.GenerateKey()
	pc, err := wire.Dial(bg(t), url, wire.ClientOptions{Key: key, PairCode: code, DeviceName: "phone", PinnedFingerprint: fp, ExpectKind: proto.KindTFSquatterd})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	var id string
	for _, s := range pc.Sessions() {
		if s.Name == "w" {
			id = s.ID
		}
	}
	var mu sync.Mutex
	var got []proto.Line
	go func() {
		for {
			select {
			case ev := <-pc.Events():
				mu.Lock()
				switch e := ev.(type) {
				case wire.Backlog:
					for _, en := range e.Entries {
						if en.Line != nil {
							got = append(got, *en.Line)
						}
					}
				case wire.Line:
					got = append(got, e.Line)
				}
				mu.Unlock()
			case <-pc.Done():
				return
			}
		}
	}()
	if err := pc.Attach(bg(t), id, nil, 0); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the MXP link whole on the wire", func() bool {
		mu.Lock()
		defer mu.Unlock()
		for _, l := range got {
			for _, sp := range l.Spans {
				if sp.Lk != nil && sp.Lk.Kind == "send" && len(sp.Lk.Hrefs) > 0 && sp.Lk.Hrefs[0] == "look door" && sp.Link == "look door" {
					return true
				}
			}
		}
		return false
	})
	// w in the background again, and a line it has not shown: the unread position at quit
	p.keys("/fg v\r")
	time.Sleep(200 * time.Millisecond)
	g.Write([]byte("later one\r\n"))
	time.Sleep(300 * time.Millisecond)
	p.keys("/quit\r")
	select {
	case <-p.done:
	case <-time.After(10 * time.Second):
		t.Fatal("wpmu did not quit")
	}

	st := openBuffer(t, filepath.Join(home, ".wpmu"))
	var afterND bytes.Buffer
	if _, err := st.Export(&afterND, "w", bufstore.FormatNDJSON); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(afterND.Bytes(), beforeND) {
		t.Fatalf("the stored lines changed across /restart:\nbefore %s\nafter  %s", beforeND, afterND.Bytes())
	}
	after, err := st.Tail("w", 100)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(after); i++ {
		if after[i].Seq != after[i-1].Seq+1 {
			t.Fatalf("numbering did not continue across the restart: %d then %d", after[i-1].Seq, after[i].Seq)
		}
	}
	marks, _ := st.Marks("w")
	unseen := findRec(after, "later one")
	if unseen == nil || marks["unread:local"] != unseen.Seq {
		t.Fatalf("unread mark %v, first unseen line %+v", marks, unseen)
	}
	orange := findRec(after, "ORANGE24")
	if orange == nil || orange.Spans[0].Fg != line.RGBColor(0xff6400) || orange.Kind != bufstore.Game {
		t.Fatalf("24-bit line: %+v", orange)
	}
	door := findRec(after, "A door here")
	var link *line.Link
	if door != nil {
		for _, sp := range door.Spans {
			if sp.Link != nil {
				link = sp.Link
			}
		}
	}
	if link == nil || link.Kind != line.LinkSend || link.Action != "look door" || link.Hint != "Look" {
		t.Fatalf("MXP link line: %+v", door)
	}
	if r := findRec(after, "spam"); r == nil || !r.Gagged {
		t.Fatalf("gagged line: %+v", r)
	}
	if r := findRec(after, "important news"); r == nil || r.Raw == nil || reflect.DeepEqual(r.Raw, r.Spans) || r.Spans[0].Attr&line.Bold == 0 {
		t.Fatalf("hilited line: %+v", r)
	}

}

// A normal quit and start with %scrollback_restore: the world's screen comes back with its lines
// (the gagged one still hidden, the link working), and a display attaching to the new squatter
// session gets the history.
func TestBufferRestoresAtStart(t *testing.T) {
	ln, port := game(t)
	home := t.TempDir()
	wh := filepath.Join(home, ".wpmu")
	p := startProc(t, "GTF_TEST_CMDS="+historyCmds(port), "GTF_TEST_BUFFER=1", "GTF_TEST_HOME="+home, "WPMU_HOME="+wh)
	g := acceptConn(t, ln)
	sendHistory(t, g)
	p.waitFor("important news")
	p.keys("/speech\r") // a note about this terminal: not kept for a restore, never sent to a display
	p.waitFor("Speech to text")
	p.keys("/quit\r")
	<-p.done

	ln2, port2 := game(t)
	cmds := "/set scrollback_restore=on\n" + historyCmds(port2)
	p2 := startProc(t, "GTF_TEST_CMDS="+cmds, "GTF_TEST_BUFFER=1", "GTF_TEST_HOME="+home, "WPMU_HOME="+wh)
	g2 := acceptConn(t, ln2)
	p2.waitFor("--- restored 7 lines from") // the four game lines and the three connection notices
	txt := p2.text()
	for _, want := range []string{"plain line", "ORANGE24 and boldmagenta", "A door here.", "important news"} {
		if !strings.Contains(txt, want) {
			t.Fatalf("restored screen lacks %q:\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "spam") {
		t.Fatalf("a gagged line was drawn:\n%s", txt)
	}
	p2.keys("\x1b;")
	time.Sleep(100 * time.Millisecond)
	p2.keys("\r")
	readLine(t, g2, "look door\r\n")

	// a remote head attached over ext.head sees the restored history with the link whole, and
	// after a detach and re-attach it is replayed what it missed without gap or duplicate
	code, fp, url := p2.pairingInfo()
	key, _ := auth.GenerateKey()
	sink := &lineSink{}
	caps := display.GUICaps(100, 30, false)
	l := remote.NewLink(remote.LinkConfig{URL: url, Key: key, PairCode: code, DeviceName: "gui", Fingerprint: fp, Display: &caps, Sink: sink})
	if err := l.Connect(bg(t)); err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	eventually(t, "the restored link line on the remote head", func() bool { return sink.linkTo("look door") })
	// relay-local output stays local: the display gets the game's lines as sent (the gagged one too,
	// the hilited one without the hilite), none of this wpmu's own notices
	eventually(t, "the gagged line on the remote head", func() bool { return sink.has("buy spam now") })
	if sink.anyWith("% ") || sink.anyWith("Speech to text") {
		t.Fatalf("the relay's own text reached the display: %q", sink.texts())
	}
	if c := sink.colorOf("important news"); !sink.has("important news") || c != (line.Color{}) {
		t.Fatalf("the relay's hilite reached the display: %+v", c)
	}
	l.Suspend(bg(t))
	g2.Write([]byte("while away \x1b[38;2;1;2;3mrgb\x1b[0m\r\n"))
	time.Sleep(300 * time.Millisecond)
	if err := l.Resume(bg(t)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the missed line replayed", func() bool { return sink.has("while away rgb") })
	seqs := sink.seqs()
	for i := 1; i < len(seqs); i++ {
		if seqs[i] != seqs[i-1]+1 {
			t.Fatalf("seqs not consecutive across the re-attach: %v", seqs)
		}
	}
	if c := sink.colorOf("rgb"); c != line.RGBColor(0x010203) {
		t.Fatalf("24-bit colour after the replay: %+v", c)
	}
}

type lineSink struct {
	mu    sync.Mutex
	lines []line.Line
}

func (s *lineSink) ID() head.ID     { return "sink" }
func (s *lineSink) Kind() head.Kind { return head.GUI }
func (s *lineSink) Close(string)    {}
func (s *lineSink) Deliver(b []head.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range b {
		if l, ok := m.Payload.(line.Line); ok {
			s.lines = append(s.lines, l)
		}
	}
	return nil
}

func (s *lineSink) has(text string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.lines {
		if l.Text() == text {
			return true
		}
	}
	return false
}

func (s *lineSink) anyWith(sub string) bool {
	return slices.ContainsFunc(s.texts(), func(t string) bool { return strings.Contains(t, sub) })
}

func (s *lineSink) texts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, l := range s.lines {
		out = append(out, l.Text())
	}
	return out
}

func (s *lineSink) linkTo(action string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.lines {
		for _, sp := range l.Spans {
			if sp.Link != nil && sp.Link.Kind == line.LinkSend && sp.Link.Action == action && sp.Link.Hint == "Look" {
				return true
			}
		}
	}
	return false
}

func (s *lineSink) colorOf(text string) line.Color {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.lines {
		for _, sp := range l.Spans {
			if sp.Text == text {
				return sp.Fg
			}
		}
	}
	return line.Color{}
}

func (s *lineSink) seqs() []uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []uint64
	for _, l := range s.lines {
		out = append(out, l.Seq)
	}
	return out
}
