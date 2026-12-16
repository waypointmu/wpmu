package relay

import (
	"net/http"
	"net/url"
	"testing"
)

func TestServicePortsAreNotDialed(t *testing.T) {
	req := func(host, port string) *http.Request {
		return &http.Request{URL: &url.URL{RawQuery: url.Values{"host": {host}, "port": {port}}.Encode()}}
	}
	b := &Bridge{cfg: Config{AllowAny: true}, allowed: map[string]bool{"mud.example.org:587": true}}
	for _, port := range []string{"25", "465", "587", "2525", "22", "5432", "6379"} {
		if _, err := b.target(req("example.org", port)); err == nil {
			t.Errorf("port %s was allowed", port)
		}
	}
	for _, port := range []string{"23", "4201", "4000", "6250", "7777", "443"} {
		if _, err := b.target(req("example.org", port)); err != nil {
			t.Errorf("game port %s was refused: %v", port, err)
		}
	}
	if _, err := b.target(req("mud.example.org", "587")); err != nil {
		t.Errorf("an exact host:port from relay_allow was refused: %v", err)
	}
	b.cfg.AllowLocal = true
	if _, err := b.target(req("127.0.0.1", "25")); err != nil {
		t.Errorf("a local dev relay was refused: %v", err)
	}
}
