// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"encoding/binary"
	"testing"
)

func keyDown(vk, ch uint16, ctrl uint32) conRecord {
	return conRecord{Kind: conKeyEvent, Down: true, Repeat: 1, VK: vk, Char: ch, Control: ctrl}
}

func chars(s string) []conRecord {
	var out []conRecord
	for _, u := range []rune(s) {
		out = append(out, keyDown(0, uint16(u), 0), conRecord{Kind: conKeyEvent, Char: uint16(u)})
	}
	return out
}

// With VT input the console already sends the sequences: the decoder passes the characters on,
// skips key releases and modifier-only events, and joins surrogate pairs.
func TestConsoleVTInput(t *testing.T) {
	d := conDecoder{VT: true}
	recs := append(chars("\x1b[A\x1bx"), keyDown(0x10, 0, conShift))  // Up, Alt+x, Shift alone
	recs = append(recs, keyDown(0, 0xd83d, 0), keyDown(0, 0xde00, 0)) // U+1F600
	recs = append(recs, chars("\x1b[200~pasted\x1b[201~")...)         // bracketed paste, as sent
	out, resized := d.decode(recs, 0, nil)
	if want := "\x1b[A\x1bx\U0001F600\x1b[200~pasted\x1b[201~"; string(out) != want || resized {
		t.Fatalf("got %q resized %v, want %q", out, resized, want)
	}
}

// Without VT input (an old console) the decoder encodes the keys as xterm does.
func TestConsoleLegacyKeys(t *testing.T) {
	for _, c := range []struct {
		name string
		rec  conRecord
		want string
	}{
		{"up", keyDown(vkUp, 0, conEnhanced), "\x1b[A"},
		{"ctrl+left", keyDown(vkLeft, 0, conLeftCtrl|conEnhanced), "\x1b[1;5D"},
		{"shift+alt+right", keyDown(vkRight, 0, conShift|conLeftAlt), "\x1b[1;4C"},
		{"home", keyDown(vkHome, 0, 0), "\x1b[H"},
		{"end", keyDown(vkEnd, 0, 0), "\x1b[F"},
		{"insert", keyDown(vkInsert, 0, 0), "\x1b[2~"},
		{"delete", keyDown(vkDelete, 0, 0), "\x1b[3~"},
		{"ctrl+pgup", keyDown(vkPrior, 0, conRightCtrl), "\x1b[5;5~"},
		{"pgdn", keyDown(vkNext, 0, 0), "\x1b[6~"},
		{"F1", keyDown(vkF1, 0, 0), "\x1bOP"},
		{"shift+F4", keyDown(vkF1+3, 0, conShift), "\x1b[1;2S"},
		{"F5", keyDown(vkF1+4, 0, 0), "\x1b[15~"},
		{"F12", keyDown(vkF12, 0, 0), "\x1b[24~"},
		{"ctrl+F10", keyDown(vkF1+9, 0, conLeftCtrl), "\x1b[21;5~"},
		{"shift+tab", keyDown(vkTab, 9, conShift), "\x1b[Z"},
		{"tab", keyDown(vkTab, 9, 0), "\t"},
		{"enter", keyDown(vkReturn, 13, 0), "\r"},
		{"ctrl+c", keyDown('C', 3, conLeftCtrl), "\x03"},
		{"alt+x", keyDown('X', 'x', conLeftAlt), "\x1bx"},
		{"altgr+q is @, no ESC", keyDown('Q', '@', conRightAlt|conLeftCtrl), "@"},
		{"letter", keyDown('A', 'a', 0), "a"},
		{"modifier alone", keyDown(0x11, 0, conLeftCtrl), ""},
		{"release", conRecord{Kind: conKeyEvent, VK: 'A', Char: 'a'}, ""},
		{"alt+numpad: the character comes with Alt's release", conRecord{Kind: conKeyEvent, VK: vkMenu, Char: 0xe9}, "é"},
		{"repeat", conRecord{Kind: conKeyEvent, Down: true, Repeat: 3, VK: 'A', Char: 'a'}, "aaa"},
	} {
		d := conDecoder{}
		if out, _ := d.decode([]conRecord{c.rec}, 0, nil); string(out) != c.want {
			t.Errorf("%s: %q, want %q", c.name, out, c.want)
		}
	}
}

// Console mouse records become SGR (1006) reports in window coordinates, as mode 1000 sends them.
func TestConsoleMouse(t *testing.T) {
	d := conDecoder{}
	m := func(x, y int16, buttons, ctrl, flags uint32) conRecord {
		return conRecord{Kind: conMouseEvent, X: x, Y: y, Buttons: buttons, Control: ctrl, Flags: flags}
	}
	recs := []conRecord{
		m(4, 102, conButtonLeft, 0, 0),             // press at column 5, row 3 of a window whose top is buffer row 100
		m(5, 102, conButtonLeft, 0, conMouseMoved), // motion: not reported
		m(5, 102, 0, 0, 0),                         // release
		m(0, 100, 0x00780000, 0, conMouseWheeled),  // wheel up (+120)
		m(0, 100, 0xff880000, 0, conMouseWheeled),  // wheel down (-120)
		m(9, 109, conButtonRight, conLeftCtrl, 0),  // ctrl+right press
		m(9, 109, 0, 0, 0),
		m(1, 50, conButtonLeft, 0, 0), // above the window: dropped
	}
	out, _ := d.decode(recs, 100, nil)
	want := "\x1b[<0;5;3M\x1b[<0;6;3m\x1b[<64;1;1M\x1b[<65;1;1M\x1b[<18;10;10M\x1b[<2;10;10m"
	if string(out) != want {
		t.Fatalf("got %q\nwant %q", out, want)
	}
	// once the terminal reports the mouse itself (VT input), console mouse records are not added
	v := conDecoder{VT: true}
	out, _ = v.decode(append(chars("\x1b[<0;1;1M"), m(0, 0, conButtonLeft, 0, 0)), 0, nil)
	if string(out) != "\x1b[<0;1;1M" {
		t.Fatalf("doubled mouse: %q", out)
	}
}

// INPUT_RECORDs as ReadConsoleInputW fills them; a window buffer size event reports a resize.
func TestParseConsoleRecords(t *testing.T) {
	b := make([]byte, 3*conRecordSize)
	le := binary.LittleEndian
	le.PutUint16(b[0:], conKeyEvent)
	le.PutUint32(b[4:], 1) // down
	le.PutUint16(b[8:], 1) // repeat
	le.PutUint16(b[10:], 'A')
	le.PutUint16(b[14:], 'a')
	le.PutUint32(b[16:], conShift)
	r := b[conRecordSize:]
	le.PutUint16(r[0:], conMouseEvent)
	le.PutUint16(r[4:], 7)
	le.PutUint16(r[6:], 3)
	le.PutUint32(r[8:], conButtonLeft)
	r = b[2*conRecordSize:]
	le.PutUint16(r[0:], conBufferEvent)
	le.PutUint16(r[4:], 120)
	le.PutUint16(r[6:], 40)
	recs := parseConRecords(b)
	if len(recs) != 3 || !recs[0].Down || recs[0].Char != 'a' || recs[0].Control != conShift ||
		recs[1].X != 7 || recs[1].Y != 3 || recs[1].Buttons != conButtonLeft || recs[2].W != 120 || recs[2].H != 40 {
		t.Fatalf("%+v", recs)
	}
	d := conDecoder{VT: true}
	out, resized := d.decode(recs, 0, nil)
	if string(out) != "a\x1b[<0;8;4M" || !resized {
		t.Fatalf("%q %v", out, resized)
	}
}
