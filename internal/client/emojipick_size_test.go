package client

import (
	"fmt"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/emoji"
	"github.com/itsnotyoutoday/wpmu/internal/ui"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

func sizedClient(t *testing.T, w, h int) *Client {
	t.Helper()
	c, err := New(Config{Term: vt.New(w, h), HomeDir: t.TempDir(), NoRC: true, Quiet: true, Dialer: &fakeDialer{t: t}, Interactive: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	c.Do(func(in *gtfparser.Interp) { in.Exec("/visual on") })
	return c
}

// The picker is a centred modal box: about 60% x 50% of the screen, 48 x 14 to 100 x 30, the full
// width under 50 columns. The goldens are the box at 80 x 24 and 200 x 60
// (testdata/golden/emojipick-*.txt: the box and its place; go test -run EmojiPickerSize -update
// rewrites them).
func TestEmojiPickerSize(t *testing.T) {
	for _, tc := range []struct{ w, h, pw, ph int }{
		{80, 24, 48, 14},
		{200, 60, 100, 28},
		{40, 20, 40, 14},
	} {
		t.Run(fmt.Sprintf("%dx%d", tc.w, tc.h), func(t *testing.T) {
			c := sizedClient(t, tc.w, tc.h)
			c.Do(func(in *gtfparser.Interp) { in.Exec("/emoji pick") })
			c.Do(func(*gtfparser.Interp) {
				o := c.ui.Overlay
				if o == nil {
					t.Fatal("no picker drawn")
				}
				g, _ := c.pickerGeom()
				if o.Grid.W != tc.pw || o.Grid.H != tc.ph {
					t.Fatalf("size %dx%d, want %dx%d", o.Grid.W, o.Grid.H, tc.pw, tc.ph)
				}
				if o.X != (tc.w-o.Grid.W)/2 || o.Y != (c.ui.OutRows()-o.Grid.H)/2 {
					t.Fatalf("not centred: at %d,%d", o.X, o.Y)
				}
				// every row is clipped to the box: nothing is drawn in its border columns but the border
				for y := 0; y < o.Grid.H; y++ {
					for _, x := range []int{0, o.Grid.W - 1} {
						if r := o.Grid.At(x, y).R; !strings.ContainsRune("│╭╮╰╯├┤", r) {
							t.Fatalf("row %d: %q in the border", y, r)
						}
					}
				}
				// the grid holds only what a terminal draws in one two-column cell
				p := c.emo.picker
				for _, e := range p.list {
					if !emoji.GridSafe(e, emoji.DefaultMaxVersion) {
						t.Fatalf("%s (%s) is not grid-safe", e.Char, e.Name)
					}
				}
				if tc.w == 40 {
					return
				}
				page := g.cols * g.rows
				c.onKeys("\x1b[6~")
				if want := min(page, len(p.list)-1); p.sel != want {
					t.Errorf("PgDn: selection %d, want %d", p.sel, want)
				}
				c.onKeys("\x1b[5~")
				if p.sel != 0 {
					t.Errorf("PgUp: selection %d", p.sel)
				}
				// the golden is the box and where it sits, not the screen around it (which shows
				// this checkout's paths)
				dump := fmt.Sprintf("screen %dx%d, output %d rows; box %dx%d at %d,%d\n%s", tc.w, tc.h, c.ui.OutRows(),
					o.Grid.W, o.Grid.H, o.X, o.Y, ui.GridText(o.Grid))
				golden(t, fmt.Sprintf("emojipick-%dx%d", tc.w, tc.h), dump)
			})
		})
	}
}

// The Auto tab lists every emojitype conversion; the header says whether emojitype is on.
func TestEmojiPickerAutoTab(t *testing.T) {
	c := sizedClient(t, 100, 30)
	c.Do(func(in *gtfparser.Interp) {
		in.Exec("/set emojitype=on")
		in.Exec("/emoji pick")
		p := c.emo.picker
		for p.cat != catAuto {
			c.onKeys("\t")
		}
		if len(p.list) != len(emoji.Emoticons) || p.auto[0] != ":)" {
			t.Fatalf("auto tab: %d rows", len(p.list))
		}
		text := c.ui.ScreenText()
		c.onKeys("\x1b[F") // End: the last rows
		text += c.ui.ScreenText()
		c.onKeys("\x1b[H")
		for _, want := range []string{"emojitype: on", ":)", "🙂", "slightly smiling face", "<3", ":name:"} {
			if !strings.Contains(text, want) {
				t.Errorf("missing %q:\n%s", want, text)
			}
		}
		c.onKeys("\x1b[B")
		c.onKeys("\r")
		if got := c.in.Input().Text(); got != "🙂" {
			t.Errorf("Enter on the second row inserted %q", got)
		}
	})
}
