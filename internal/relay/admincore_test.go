// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAdminKickAndCapByHash(t *testing.T) {
	hash, err := HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}
	auth := filepath.Join(t.TempDir(), "auth.json")
	if err := os.WriteFile(auth, []byte(`{"users":[{"name":"ops","role":"admin","passwordHash":"`+hash+`"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.Enabled, cfg.AuthFile = true, auth
	b := NewBridge(cfg, nil)
	const dev1, dev2 = "device-bearer-secret-one", "device-bearer-secret-two"
	add := func(device, user, host string) {
		game, far := net.Pipe()
		t.Cleanup(func() { far.Close() })
		key := device + "|" + host + ":4000:false"
		s := &bridgeSession{b: b, key: key, id: key, device: device, user: user, target: target{host: host, port: 4000}, game: game, created: time.Now(), last: time.Now()}
		b.mu.Lock()
		b.sessions[key] = s
		b.mu.Unlock()
	}
	add(dev1, "", "one.test")
	add(dev1, "", "two.test")
	add(dev2, "alice", "three.test")
	add(dev2, "alice", "four.test")

	a := NewAdmin(cfg, nil)
	a.SetBridge(b)
	a.SetPlayers(nil, NewTokens(time.Hour))
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	call := func(method, path, body string) (int, string) {
		req, _ := http.NewRequest(method, srv.URL+"/admin"+path, strings.NewReader(body))
		req.SetBasicAuth("ops", "secret")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(out)
	}

	code, body := call("GET", "/sessions", "")
	if code != 200 {
		t.Fatalf("sessions: %d %s", code, body)
	}
	if strings.Contains(body, "bearer-secret") {
		t.Fatalf("the listing contains a raw device id: %s", body)
	}
	if !strings.Contains(body, DeviceHash(dev1)) || !strings.Contains(body, DeviceHash(dev2)) {
		t.Fatalf("the listing has no device hashes: %s", body)
	}
	if code, body := call("PUT", "/caps", `{"identity":"d:`+DeviceHash(dev1)+`","maxSessions":7}`); code != 200 {
		t.Fatalf("cap by hash: %d %s", code, body)
	}
	if got := b.capFor(dev1, ""); got != 7 {
		t.Fatalf("cap = %d", got)
	}
	if code, _ := call("PUT", "/caps", `{"identity":"d:0000000000000000","maxSessions":7}`); code != 400 {
		t.Fatalf("cap for an unknown device: %d", code)
	}
	ss, _ := a.SessionList()
	var one string
	for _, s := range ss {
		if s.Host == "one.test" {
			one = s.ID
		}
	}
	if _, body := call("POST", "/kick?id="+one, ""); !strings.Contains(body, `"closed":1`) {
		t.Fatalf("kick by session hash: %s", body)
	}
	if n := len(b.Sessions()); n != 3 {
		t.Fatalf("%d sessions after kicking one", n)
	}
	if _, body := call("POST", "/kick?device="+DeviceHash(dev2), ""); !strings.Contains(body, `"closed":2`) {
		t.Fatalf("kick by device hash: %s", body)
	}
	if ss := b.Sessions(); len(ss) != 1 || ss[0].Device != dev1 {
		t.Fatalf("left: %+v", ss)
	}
	if code, _ := call("PUT", "/limits", `{"maxClients":0,"maxSessions":10}`); code != 400 {
		t.Fatalf("bad limits accepted: %d", code)
	}
}
