package client

import (
	"strings"
	"testing"
)

// A bare /help shows the contents page (gtfparser asks for "summary").
func TestHelpBareShowsContents(t *testing.T) {
	c, scr, _ := newTestClient(t)
	exec(c, "/help")
	c.Flush()
	if txt := scr.Text(); !strings.Contains(txt, "WaypointMU help") || strings.Contains(txt, "Substitution is how") {
		t.Fatalf("bare /help:\n%s", txt)
	}
}
