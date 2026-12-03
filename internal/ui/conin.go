// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package ui

// conin.go turns Windows console input records into the bytes a POSIX terminal sends, so the key
// bindings, the probe reader and the mouse code see the same input on every system. It has no
// build constraint: term_windows.go feeds it the records ReadConsoleInputW returns, and the tests
// feed it records made by hand on any system.
//
// With ENABLE_VIRTUAL_TERMINAL_INPUT on (Windows 10 1709 and later, Windows Terminal, conhost and
// ConPTY), the console already encodes keys as VT sequences (arrows as ESC [ A, Alt+x as ESC x,
// mouse as SGR reports when the program asked for them) and delivers them one character per key
// event: the decoder passes those characters through. On an older console (no VT input) it
// encodes the keys itself, the way xterm does.

import (
	"encoding/binary"
	"fmt"
	"unicode/utf16"
	"unicode/utf8"
)

// Console input record kinds (wincon.h EventType).
const (
	conKeyEvent    = 0x0001
	conMouseEvent  = 0x0002
	conBufferEvent = 0x0004
	conMenuEvent   = 0x0008
	conFocusEvent  = 0x0010
)

// Control key state bits (wincon.h dwControlKeyState).
const (
	conRightAlt  = 0x0001
	conLeftAlt   = 0x0002
	conRightCtrl = 0x0004
	conLeftCtrl  = 0x0008
	conShift     = 0x0010
	conEnhanced  = 0x0100
)

// Mouse button and event flag bits (wincon.h).
const (
	conButtonLeft   = 0x0001 // FROM_LEFT_1ST_BUTTON_PRESSED
	conButtonRight  = 0x0002 // RIGHTMOST_BUTTON_PRESSED
	conButtonMiddle = 0x0004 // FROM_LEFT_2ND_BUTTON_PRESSED
	conMouseMoved   = 0x0001
	conDoubleClick  = 0x0002
	conMouseWheeled = 0x0004
	conMouseHWheel  = 0x0008
)

// conRecord is one console input record, reduced to what the decoder reads.
type conRecord struct {
	Kind uint16
	// key events
	Down    bool
	Repeat  uint16
	VK      uint16
	Char    uint16 // UTF-16 code unit
	Control uint32 // control key state (keys and mouse)
	// mouse events (buffer coordinates)
	X, Y    int16
	Buttons uint32
	Flags   uint32
	// window buffer size events
	W, H int16
}

// conRecordSize is the size of a Windows INPUT_RECORD: a WORD kind, two bytes of padding and a
// 16-byte union.
const conRecordSize = 20

// parseConRecords reads INPUT_RECORDs (little-endian, as ReadConsoleInputW fills them).
func parseConRecords(b []byte) []conRecord {
	u16 := func(o int) uint16 { return binary.LittleEndian.Uint16(b[o:]) }
	u32 := func(o int) uint32 { return binary.LittleEndian.Uint32(b[o:]) }
	var out []conRecord
	for ; len(b) >= conRecordSize; b = b[conRecordSize:] {
		r := conRecord{Kind: u16(0)}
		switch r.Kind {
		case conKeyEvent: // BOOL down, WORD repeat, WORD vk, WORD scan, WCHAR char, DWORD control
			r.Down, r.Repeat, r.VK, r.Char, r.Control = u32(4) != 0, u16(8), u16(10), u16(14), u32(16)
		case conMouseEvent: // COORD position, DWORD buttons, DWORD control, DWORD flags
			r.X, r.Y, r.Buttons, r.Control, r.Flags = int16(u16(4)), int16(u16(6)), u32(8), u32(12), u32(16)
		case conBufferEvent: // COORD size
			r.W, r.H = int16(u16(4)), int16(u16(6))
		}
		out = append(out, r)
	}
	return out
}

// conDecoder keeps the state that spans records: half a surrogate pair and the mouse buttons held.
type conDecoder struct {
	VT      bool // the console encodes keys as VT sequences (ENABLE_VIRTUAL_TERMINAL_INPUT is on)
	hi      uint16
	buttons uint32
	// vtMouse: the terminal sent an SGR mouse report itself (VT input), so console mouse records,
	// should any come too, are not encoded a second time
	vtMouse bool
	last2   [2]uint16 // the last two characters of VT input, to spot ESC [ <
}

// decode appends the bytes the records stand for to out. resized reports a window buffer size
// event among them. winTop is the buffer row shown at the top of the window (mouse rows are
// buffer rows).
func (d *conDecoder) decode(recs []conRecord, winTop int, out []byte) (_ []byte, resized bool) {
	for _, r := range recs {
		switch r.Kind {
		case conKeyEvent:
			out = d.key(r, out)
		case conMouseEvent:
			out = d.mouse(r, winTop, out)
		case conBufferEvent:
			resized = true
		}
	}
	return out, resized
}

func (d *conDecoder) key(r conRecord, out []byte) []byte {
	if !r.Down {
		// Alt+numpad entry delivers its character on the Alt key's release
		if r.VK == vkMenu && r.Char != 0 {
			return d.char(r.Char, 1, false, out)
		}
		return out
	}
	n := int(max(r.Repeat, 1))
	if d.VT {
		if r.Char == 0 {
			return out // a modifier alone, or a key the console has no sequence for
		}
		if r.Char == '<' && d.last2 == [2]uint16{0x1b, '['} {
			d.vtMouse = true
		}
		d.last2 = [2]uint16{d.last2[1], r.Char}
		return d.char(r.Char, n, false, out)
	}
	mods := r.Control
	alt := mods&(conLeftAlt|conRightAlt) != 0
	ctrl := mods&(conLeftCtrl|conRightCtrl) != 0
	if seq := vkSequence(r.VK, mods); seq != "" {
		for range n {
			out = append(out, seq...)
		}
		return out
	}
	if r.Char == 0 {
		return out
	}
	// AltGr arrives as Ctrl+Alt with the character it makes: no ESC prefix for it
	return d.char(r.Char, n, alt && !ctrl, out)
}

// char appends one UTF-16 code unit as UTF-8, n times, with an ESC before each for Alt.
func (d *conDecoder) char(u uint16, n int, alt bool, out []byte) []byte {
	var rn rune
	switch {
	case utf16.IsSurrogate(rune(u)) && u < 0xdc00:
		d.hi = u
		return out
	case utf16.IsSurrogate(rune(u)):
		if d.hi == 0 {
			return out
		}
		rn = utf16.DecodeRune(rune(d.hi), rune(u))
		d.hi = 0
	default:
		d.hi = 0
		rn = rune(u)
	}
	var b [utf8.UTFMax]byte
	k := utf8.EncodeRune(b[:], rn)
	for range n {
		if alt {
			out = append(out, 0x1b)
		}
		out = append(out, b[:k]...)
	}
	return out
}

// Virtual-key codes (winuser.h) the decoder encodes itself.
const (
	vkBack   = 0x08
	vkTab    = 0x09
	vkReturn = 0x0d
	vkMenu   = 0x12
	vkEscape = 0x1b
	vkPrior  = 0x21
	vkNext   = 0x22
	vkEnd    = 0x23
	vkHome   = 0x24
	vkLeft   = 0x25
	vkUp     = 0x26
	vkRight  = 0x27
	vkDown   = 0x28
	vkInsert = 0x2d
	vkDelete = 0x2e
	vkF1     = 0x70
	vkF12    = 0x7b
)

// xtermMod is xterm's modifier parameter: 1 + shift(1) + alt(2) + ctrl(4); 1 is none.
func xtermMod(mods uint32) int {
	m := 1
	if mods&conShift != 0 {
		m++
	}
	if mods&(conLeftAlt|conRightAlt) != 0 {
		m += 2
	}
	if mods&(conLeftCtrl|conRightCtrl) != 0 {
		m += 4
	}
	return m
}

// vkSequence is the xterm sequence for a key that has no character of its own (cursor and editing
// keys, F1-F12), with the modifiers in xterm's form; "" for other keys.
func vkSequence(vk uint16, mods uint32) string {
	m := xtermMod(mods)
	csi := func(final byte) string { // ESC [ A, or ESC [ 1 ; m A
		if m == 1 {
			return "\x1b[" + string(final)
		}
		return fmt.Sprintf("\x1b[1;%d%c", m, final)
	}
	tilde := func(n int) string { // ESC [ n ~, or ESC [ n ; m ~
		if m == 1 {
			return fmt.Sprintf("\x1b[%d~", n)
		}
		return fmt.Sprintf("\x1b[%d;%d~", n, m)
	}
	switch vk {
	case vkTab:
		if mods&conShift != 0 {
			return "\x1b[Z"
		}
		return ""
	case vkUp:
		return csi('A')
	case vkDown:
		return csi('B')
	case vkRight:
		return csi('C')
	case vkLeft:
		return csi('D')
	case vkHome:
		return csi('H')
	case vkEnd:
		return csi('F')
	case vkInsert:
		return tilde(2)
	case vkDelete:
		return tilde(3)
	case vkPrior:
		return tilde(5)
	case vkNext:
		return tilde(6)
	}
	if vk >= vkF1 && vk <= vkF12 {
		f := int(vk - vkF1 + 1)
		if f <= 4 { // F1-F4: SS3 P..S, or CSI 1 ; m P..S
			if m == 1 {
				return "\x1bO" + string(rune('P'+f-1))
			}
			return csi(byte('P' + f - 1))
		}
		return tilde([]int{15, 17, 18, 19, 20, 21, 23, 24}[f-5])
	}
	return ""
}

// mouse encodes a console mouse record as an SGR (1006) report, as a terminal in mode 1000 sends:
// presses, releases and the wheel; motion is not reported.
func (d *conDecoder) mouse(r conRecord, winTop int, out []byte) []byte {
	if d.vtMouse {
		return out
	}
	col, row := int(r.X)+1, int(r.Y)-winTop+1
	if row < 1 {
		return out
	}
	mod := 0
	if r.Control&conShift != 0 {
		mod += 4
	}
	if r.Control&(conLeftAlt|conRightAlt) != 0 {
		mod += 8
	}
	if r.Control&(conLeftCtrl|conRightCtrl) != 0 {
		mod += 16
	}
	report := func(b int, final byte) {
		out = fmt.Appendf(out, "\x1b[<%d;%d;%d%c", b+mod, col, row, final)
	}
	switch {
	case r.Flags&conMouseWheeled != 0:
		if int16(r.Buttons>>16) > 0 {
			report(64, 'M')
		} else {
			report(65, 'M')
		}
		return out
	case r.Flags&conMouseHWheel != 0:
		if int16(r.Buttons>>16) > 0 {
			report(67, 'M')
		} else {
			report(66, 'M')
		}
		return out
	}
	now := r.Buttons & (conButtonLeft | conButtonRight | conButtonMiddle)
	for _, b := range []struct {
		bit  uint32
		code int
	}{{conButtonLeft, 0}, {conButtonMiddle, 1}, {conButtonRight, 2}} {
		was, is := d.buttons&b.bit != 0, now&b.bit != 0
		switch {
		case is && !was:
			report(b.code, 'M')
		case was && !is:
			report(b.code, 'm')
		}
	}
	d.buttons = now
	return out
}
