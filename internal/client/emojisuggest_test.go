package client

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser"
)

// typed sends keys one by one, as a person types them.
func typed(c *Client, keys ...string) {
	for _, k := range keys {
		for _, r := range k {
			c.onKeys(string(r))
		}
	}
}

func TestEmojiSuggestions(t *testing.T) {
	c := sizedClient(t, 100, 30)
	c.Do(func(in *gtfparser.Interp) {
		// switched off: nothing appears
		in.Exec("/set emojitype=off")
		typed(c, "say :gri")
		if c.emo.sug != nil {
			t.Fatal("a list with emojitype off")
		}
		in.Input().Clear()
		in.Exec("/set emojitype=on")

		typed(c, "say :gri")
		sg := c.emo.sug
		if sg == nil || sg.list[0].Code != "grimacing" && sg.list[0].Code != "grin" && sg.list[0].Code != "grinning" {
			t.Fatalf("list %+v", sg)
		}
		if o := c.ui.Overlay; o == nil || !o.AtInput || o.CurX >= 0 {
			t.Fatal("the list must sit above the input and leave it the cursor")
		}
		if !strings.Contains(c.ui.ScreenText(), "↑↓ choose · Tab insert · Esc keep text") {
			t.Error("no hint line")
		}
		// typing filters it
		typed(c, "nn")
		if sg := c.emo.sug; sg == nil || sg.list[0].Code != "grinning" {
			t.Fatalf("filtered list %+v", c.emo.sug)
		}
		// Enter inserts and does not send
		c.onKeys("\r")
		if got := in.Input().Text(); got != "say 😀" {
			t.Fatalf("Enter inserted %q", got)
		}
		if c.emo.sug != nil || c.ui.Overlay != nil {
			t.Fatal("the list stayed open")
		}

		// Escape keeps the text and the list stays closed for that word
		in.Input().Clear()
		typed(c, "hi :smi")
		c.onKeys("\x1b")
		typed(c, "l")
		if c.emo.sug != nil || in.Input().Text() != "hi :smil" {
			t.Fatalf("after Escape: %q %v", in.Input().Text(), c.emo.sug != nil)
		}
		// a space closes it
		in.Input().Clear()
		typed(c, "hi :smi ")
		if c.emo.sug != nil {
			t.Fatal("a space did not close the list")
		}

		// never at the start of a line (a pose) or in a /command
		for _, line := range []string{":gri", "/echo :gri", "x:gri"} {
			in.Input().Clear()
			typed(c, line)
			if c.emo.sug != nil {
				t.Errorf("%q opened a list", line)
			}
		}
	})
}

// Enter with no list sends the line; a complete :name: converts on its closing colon.
func TestEmojiClosingColonAndEnter(t *testing.T) {
	c := sizedClient(t, 100, 30)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/set emojitype=on")
		typed(c, "/set sent_test=1")
		c.onKeys("\r")
		if in.Var("sent_test") != "1" || in.Input().Text() != "" {
			t.Fatalf("Enter did not send the line (%q)", in.Input().Text())
		}
		typed(c, "say :grinning:")
		if got := in.Input().Text(); got != "say 😀" {
			t.Fatalf("closing colon: %q", got)
		}
		c.onKeys("\x7f")
		if got := in.Input().Text(); got != "say :grinning:" {
			t.Fatalf("Backspace did not undo: %q", got)
		}
		for _, line := range []string{":grinning:", "/echo :grinning:"} {
			in.Input().Clear()
			typed(c, line)
			if got := in.Input().Text(); got != line {
				t.Errorf("%q converted to %q", line, got)
			}
		}
	})
}
