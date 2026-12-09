package client

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
)

// emojitype: a lone emoticon becomes an emoji when a space follows; Backspace at once undoes it.
func TestEmojitype(t *testing.T) {
	c, _, _ := newTestClient(t)
	typeKeys := func(keys ...string) {
		for _, k := range keys {
			c.Do(func(*gtfparser.Interp) { c.onKeys(k) })
		}
	}
	c.Do(func(in *gtfparser.Interp) { in.Input().Set("hi :)", -1) })
	typeKeys(" ")
	if got := inputText(c); got != "hi 🙂 " {
		t.Fatalf("emojitype is on by default, got %q", got)
	}
	// MUSH building code and /commands stay as typed
	for _, line := range []string{"@desc me=hi :)", "&greet me=hi :)", "/echo hi :)"} {
		c.Do(func(in *gtfparser.Interp) { in.Input().Set(line, -1) })
		typeKeys(" ")
		if got := inputText(c); got != line+" " {
			t.Fatalf("%q was changed to %q", line, got)
		}
	}
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/set emojitype=off")
		in.Input().Set("hi :)", -1)
	})
	typeKeys(" ")
	if got := inputText(c); got != "hi :) " {
		t.Fatalf("emojitype off, got %q", got)
	}
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/set emojitype=on")
		in.Input().Set("hi :)", -1)
	})
	typeKeys(" ")
	if got := inputText(c); got != "hi 🙂 " {
		t.Fatalf("not converted: %q", got)
	}
	typeKeys("\x7f")
	if got := inputText(c); got != "hi :) " {
		t.Fatalf("Backspace did not restore: %q", got)
	}
	for _, line := range []string{":)", ";)", "/echo :)", "x:)"} {
		c.Do(func(in *gtfparser.Interp) { in.Input().Set(line, -1) })
		typeKeys(" ")
		if got := inputText(c); got != line+" " {
			t.Errorf("%q converted: %q", line, got)
		}
	}
}

func TestEmojiPicker(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/visual on")
		in.Input().Set("say ", -1)
	})
	c.Do(func(in *gtfparser.Interp) { in.Exec("/emoji pick") }) // the library binds ^X e to this
	var open bool
	c.Do(func(*gtfparser.Interp) { open = c.emo.picker != nil })
	if !open {
		t.Fatal("/emoji pick did not open the picker")
	}
	waitScreen(t, c, scr, "Emoji")
	for _, k := range []string{"t", "a", "d", "a"} {
		c.Do(func(*gtfparser.Interp) { c.onKeys(k) })
	}
	waitScreen(t, c, scr, ":tada:")
	c.Do(func(*gtfparser.Interp) { c.onKeys("\r") })
	if got := inputText(c); got != "say 🎉" {
		t.Fatalf("inserted %q", got)
	}
	c.Do(func(*gtfparser.Interp) { open = c.emo.picker != nil || c.ui.Overlay != nil })
	if open {
		t.Fatal("picker still open after Enter")
	}
	// Escape closes without inserting; the recent row remembers the last pick
	c.Do(func(in *gtfparser.Interp) { in.Exec("/emoji pick") })
	c.Do(func(*gtfparser.Interp) {
		if c.emo.picker == nil || c.emo.picker.cat != 0 || len(c.emo.picker.list) != 1 {
			t.Errorf("recent row: %+v", c.emo.picker)
		}
		c.onKeys("\x1b")
	})
	if got := inputText(c); got != "say 🎉" || strings.Contains(scr.Text(), "Esc close") && c.ui.Overlay != nil {
		t.Fatalf("after Esc: %q", got)
	}
}
