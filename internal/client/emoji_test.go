package client

import (
	"strings"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
)

func inputText(c *Client) string {
	var s string
	c.Do(func(in *gtfparser.Interp) { s = in.Input().Text() })
	return s
}

// Tab after a shortcode word completes it; anything else is TinyFugue's Tab as before.
func TestEmojiTab(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) { in.Input().Set("say hi :tad", -1) })
	c.Do(func(*gtfparser.Interp) { c.onKeys("\t") })
	if got := inputText(c); got != "say hi 🎉" {
		t.Fatalf("unique match: %q", got)
	}
	c.Do(func(in *gtfparser.Interp) { in.Input().Set("hi :smi", -1) })
	c.Do(func(*gtfparser.Interp) { c.onKeys("\t") })
	if got := inputText(c); got != "hi :smi" {
		t.Fatalf("ambiguous word changed: %q", got)
	}
	waitScreen(t, c, scr, ":smile:")
	c.Do(func(in *gtfparser.Interp) { in.Input().Set("x :+1:", -1) })
	c.Do(func(*gtfparser.Interp) { c.onKeys("\t") })
	if got := inputText(c); got != "x 👍" {
		t.Fatalf("closed shortcode: %q", got)
	}
	// off: the shortcode stays literal
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/set emoji=off")
		in.Input().Set("x :tada", -1)
	})
	c.Do(func(*gtfparser.Interp) { c.onKeys("\t") })
	if got := inputText(c); strings.Contains(got, "🎉") {
		t.Fatalf("emoji=off still converted: %q", got)
	}
}

// A world whose charset is not UTF-8 gets no emoji.
func TestEmojiLatin1World(t *testing.T) {
	c, _, _ := newTestClient(t)
	var ok bool
	var why string
	c.Do(func(*gtfparser.Interp) {
		// a foreground world that is not connected: its charset setting decides
		c.fg = &Session{World: World{Name: "old", Charset: "ISO-8859-1"}}
		ok, why = c.emojiWorld()
		c.fg = nil
	})
	if ok || !strings.Contains(why, "not UTF-8") {
		t.Fatalf("latin1 world: %v %q", ok, why)
	}
}

func TestEmojiCommand(t *testing.T) {
	c, scr, _ := newTestClient(t)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/emoji party popper") })
	waitScreen(t, c, scr, "🎉 :tada:")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/emoji") })
	waitScreen(t, c, scr, "Smileys & Emotion")
	c.Do(func(in *gtfparser.Interp) { in.Exec("/speech") })
	waitScreen(t, c, scr, "not available")
}
