package client

import "testing"

// A game's GMCP message raises wpmu.gmcp.on's events, for a namespace of its own too.
func TestGMCPMessagesReachJavaScriptSubscribers(t *testing.T) {
	bus := &hostBus{subs: map[string]map[int]func(args ...any){}}
	c := &Client{js: &jsStage{bus: bus}}
	got := 0
	bus.Subscribe("w", "gmcp.Ship.Status", func(...any) { got++ })
	if _, err := c.newGMCP().Feed("w", []byte(`Ship.Status {"alert":"red"}`)); err != nil {
		t.Fatal(err)
	}
	if got != 1 {
		t.Fatalf("handler ran %d times, want 1", got)
	}
}
