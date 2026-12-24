// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// suggestRig is a platformRig with a fake platform behind the "suggest" map.
type suggestRig struct {
	*platformRig
	mu     sync.Mutex
	got    []map[string]any
	status int
	answer string
}

func newSuggestRig(t *testing.T, declare bool) *suggestRig {
	t.Helper()
	s := &suggestRig{status: 200, answer: `{"ok":true,"id":"abc"}`}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.got = append(s.got, m)
		w.WriteHeader(s.status)
		_, _ = w.Write([]byte(s.answer))
	}))
	t.Cleanup(srv.Close)
	allow := strings.TrimPrefix(srv.URL, "http://")
	s.platformRig = newRig(t, func(c *Config) { c.MapAllow = append(c.MapAllow, allow) })
	if declare {
		m, err := NewRoleMap(MapDecl{Name: "suggest", Kind: "rest", Method: "POST", Target: srv.URL + "/rpc/relay_suggest", Write: true, Allow: []string{allow},
			Body: `{"p_entry":%{entry},"p_client":"%{client}"}`}, nil)
		if err != nil {
			t.Fatal(err)
		}
		s.b.maps.Set(m)
	}
	return s
}

// suggest sends one message to ?suggest=1 and returns the answer, or the close code.
func (s *suggestRig) suggest(origin, msg string) (map[string]any, websocket.StatusCode) {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h := http.Header{}
	if origin != "" {
		h.Set("Origin", origin)
	}
	c, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(s.relay.URL, "http")+"/telnet?suggest=1", &websocket.DialOptions{Subprotocols: []string{"telnet"}, HTTPHeader: h})
	if err != nil {
		if resp != nil {
			return nil, websocket.StatusCode(resp.StatusCode)
		}
		s.t.Fatal(err)
	}
	defer c.CloseNow()
	if err := c.Write(ctx, websocket.MessageText, []byte(msg)); err != nil {
		s.t.Fatal(err)
	}
	_, p, err := c.Read(ctx)
	if err != nil {
		return nil, websocket.CloseStatus(err)
	}
	var out map[string]any
	if err := json.Unmarshal(p, &out); err != nil {
		s.t.Fatalf("answer %q", p)
	}
	return out, 0
}

const goodEntry = `{"name":"Alpha","host":"alpha.mud.org","port":4000}`

func TestSuggestAccepted(t *testing.T) {
	s := newSuggestRig(t, true)
	out, code := s.suggest(site, `{"type":"catalog_suggest","captcha":"human","entry":`+goodEntry+`}`)
	if code != 0 || out["ok"] != true {
		t.Fatalf("%v %d", out, code)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.got) != 1 {
		t.Fatalf("%d calls", len(s.got))
	}
	e, _ := s.got[0]["p_entry"].(map[string]any)
	if e["host"] != "alpha.mud.org" || e["port"] != float64(4000) {
		t.Fatalf("entry: %v", s.got[0])
	}
	sum := sha256.Sum256([]byte("127.0.0.1"))
	if s.got[0]["p_client"] != hex.EncodeToString(sum[:]) {
		t.Fatalf("client key %v is not the hash of the address", s.got[0]["p_client"])
	}
}

func TestSuggestRefusals(t *testing.T) {
	s := newSuggestRig(t, true)
	for name, msg := range map[string]string{
		"no captcha":    `{"type":"catalog_suggest","entry":` + goodEntry + `}`,
		"wrong captcha": `{"type":"catalog_suggest","captcha":"robot","entry":` + goodEntry + `}`,
		"no entry":      `{"type":"catalog_suggest","captcha":"human"}`,
		"empty entry":   `{"type":"catalog_suggest","captcha":"human","entry":{}}`,
		"entry a list":  `{"type":"catalog_suggest","captcha":"human","entry":[1]}`,
	} {
		out, code := s.suggest(site, msg)
		if code != 0 || out["ok"] != false || out["error"] == "" {
			t.Errorf("%s: %v %d", name, out, code)
		}
	}
	if _, code := s.suggest(site, `{"type":"auth","guest":true}`); code != StatusSignIn {
		t.Errorf("wrong message type: %d", code)
	}
	if _, code := s.suggest("https://evil.example", `{"type":"catalog_suggest","captcha":"human","entry":`+goodEntry+`}`); code != http.StatusForbidden {
		t.Errorf("foreign origin: %d", code)
	}
	if _, code := s.suggest("", `{"type":"catalog_suggest","captcha":"human","entry":`+goodEntry+`}`); code != http.StatusForbidden {
		t.Errorf("no origin: %d", code)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.got) != 0 {
		t.Fatalf("the platform was called %d times for refused suggestions", len(s.got))
	}
}

func TestSuggestPlatformSays(t *testing.T) {
	s := newSuggestRig(t, true)
	s.mu.Lock()
	s.answer = `{"ok":false,"error":"that world is already waiting for review"}`
	s.mu.Unlock()
	out, _ := s.suggest(site, `{"type":"catalog_suggest","captcha":"human","entry":`+goodEntry+`}`)
	if out["ok"] != false || out["error"] != "that world is already waiting for review" {
		t.Fatalf("%v", out)
	}
	s.mu.Lock()
	s.status, s.answer = 403, `{"message":"suggestions without an account are not accepted right now"}`
	s.mu.Unlock()
	out, _ = s.suggest(site, `{"type":"catalog_suggest","captcha":"human","entry":`+goodEntry+`}`)
	if out["ok"] != false || !strings.Contains(out["error"].(string), "not accepted right now") {
		t.Fatalf("an HTTP refusal: %v", out)
	}
	s.mu.Lock()
	s.status, s.answer = 503, `down`
	s.mu.Unlock()
	out, _ = s.suggest(site, `{"type":"catalog_suggest","captcha":"human","entry":`+goodEntry+`}`)
	if out["ok"] != false || out["error"] == "" {
		t.Fatalf("platform down: %v", out)
	}
}

func TestSuggestNoMapFailsCleanly(t *testing.T) {
	s := newSuggestRig(t, false)
	out, code := s.suggest(site, `{"type":"catalog_suggest","captcha":"human","entry":`+goodEntry+`}`)
	if code != 0 || out["ok"] != false || out["error"] == "" {
		t.Fatalf("%v %d", out, code)
	}
}
