// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const membersAnswer = `{"data":{"items":[{"member_id":"u-77","status":"active","tier":"gold",
	"limits":{"sessions":3,"hold_minutes":15},"paid_until":1767225600}]}}`
const membersTemplate = `{"data":{"items":[{"member_id":"%{sub}","status":"%{status}","tier":"%{tier}",
	"limits":{"sessions":"%{max_sessions}","hold_minutes":"%{hold_min}"},"paid_until":"%{expires}"}]}}`

func mustMatch(t *testing.T, tpl, answer string) []map[string]any {
	t.Helper()
	tv, err := ParseTemplate(tpl)
	if err != nil {
		t.Fatal(err)
	}
	av, err := decodeJSON([]byte(answer))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Match(tv, av)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestTemplateBindsNestedValues(t *testing.T) {
	got := mustMatch(t, membersTemplate, membersAnswer)
	if len(got) != 1 {
		t.Fatalf("records: %d", len(got))
	}
	b := got[0]
	for k, want := range map[string]string{"sub": "u-77", "status": "active", "tier": "gold", "max_sessions": "3", "hold_min": "15", "expires": "1767225600"} {
		if textOf(b[k]) != want {
			t.Errorf("%s = %v, want %s", k, b[k], want)
		}
	}
}

func TestTemplateLiteralsSelectRecords(t *testing.T) {
	ans := `[{"type":"bot","id":"a"},{"type":"member","id":"b"}]`
	got := mustMatch(t, `[{"type":"member","id":"%{sub}"}]`, ans)
	if len(got) != 1 || got[0]["sub"] != "b" {
		t.Fatalf("%v", got)
	}
	if got := mustMatch(t, `[{"type":"admin","id":"%{sub}"}]`, ans); len(got) != 0 {
		t.Fatalf("a literal that matches nothing bound %v", got)
	}
}

func TestTemplateStructureMismatchIsAnError(t *testing.T) {
	tv, _ := ParseTemplate(membersTemplate)
	av, _ := decodeJSON([]byte(`{"error":"maintenance"}`))
	_, err := Match(tv, av)
	var se errShape
	if !errors.As(err, &se) {
		t.Fatalf("err = %v", err)
	}
}

func TestTemplateRejectsMistakes(t *testing.T) {
	for _, src := range []string{`{"a":`, `[{"a":"%{x}"},{"b":"%{y}"}]`, `{"a":"id-%{x}"}`} {
		if _, err := ParseTemplate(src); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
}

func TestBuildConvertsAndRequires(t *testing.T) {
	r := Roles["accounts"]
	rec, err := r.Build(map[string]any{"sub": "u", "may_connect": "yes", "max_sessions": "3", "expires": "1767225600", "worlds": "a, b", "stray": "x"})
	if err != nil {
		t.Fatal(err)
	}
	if !rec.Bool("may_connect") || rec.Int("max_sessions") != 3 || rec.Time("expires").Unix() != 1767225600 || len(rec.List("worlds")) != 2 || rec.Has("stray") {
		t.Fatalf("%#v", rec)
	}
	if _, err := r.Build(map[string]any{"sub": "u"}); err == nil {
		t.Fatal("a record without may_connect was accepted")
	}
	if _, err := r.Build(map[string]any{"sub": "u", "may_connect": "maybe"}); err == nil {
		t.Fatal("may_connect=maybe was accepted")
	}
}

func TestExpandURLEscapesTheKey(t *testing.T) {
	u, err := ExpandURL("https://h/p/%{key}/x?sub=%{key}", map[string]string{"key": "a/b&admin=1"})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := url.Parse(u)
	if p.EscapedPath() != "/p/a%2Fb&admin=1/x" || p.Query().Get("sub") != "a/b&admin=1" || len(p.Query()) != 1 {
		t.Fatalf("%s", u)
	}
	if _, err := ExpandURL("https://h/p/%{key}", map[string]string{"key": ".."}); err == nil {
		t.Fatal("a dot segment was accepted")
	}
	if _, err := ExpandURL("https://h/?k=%{secret}", map[string]string{"key": "x"}); err == nil {
		t.Fatal("an undeclared variable was substituted")
	}
}

func TestExpandHeaderRefusesLineBreaks(t *testing.T) {
	if _, err := ExpandHeader("Bearer %{t}", map[string]string{"t": "x\r\nX-Evil: 1"}); err == nil {
		t.Fatal("header injection accepted")
	}
}

func TestRenderBody(t *testing.T) {
	got, err := RenderBody(`{"p_kind":"%{kind}","p_live":%{live},"p_detail":%{detail},"p_world":"%{world}"}`,
		Record{"kind": "a\"b", "live": int64(4), "detail": []byte(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"p_kind":"a\"b","p_live":4,"p_detail":null,"p_world":""}` {
		t.Fatalf("%s", got)
	}
}

func restMap(t *testing.T, h http.HandlerFunc, mod func(*MapDecl), eval Evaluator) *RoleMap {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	d := MapDecl{Name: "accounts", Kind: "rest", Method: "GET", Target: srv.URL + "/a?sub=%{key}",
		Allow: []string{strings.TrimPrefix(srv.URL, "http://")}}
	if mod != nil {
		mod(&d)
	}
	m, err := NewRoleMap(d, eval)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRoleMapAnswers(t *testing.T) {
	m := restMap(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("sub") {
		case "ok":
			w.Write([]byte(`[{"sub":"ok","may_connect":true,"max_sessions":2}]`))
		case "gone":
			w.Write([]byte(`[]`))
		case "404":
			http.NotFound(w, r)
		case "broken":
			w.Write([]byte(`<html>`))
		case "partial":
			w.Write([]byte(`[{"sub":"partial"}]`))
		default:
			http.Error(w, "boom", 500)
		}
	}, nil, nil)
	for key, want := range map[string]Answer{"ok": AnswerFound, "gone": AnswerNotFound, "404": AnswerNotFound,
		"broken": AnswerTempFail, "partial": AnswerTempFail, "500": AnswerTempFail} {
		if _, got, err := m.Lookup(context.Background(), key); got != want {
			t.Errorf("%s: %v (%v), want %v", key, got, err, want)
		}
	}
}

func TestRoleMapCachesPerKeyAndNotFailures(t *testing.T) {
	var calls atomic.Int64
	var fail atomic.Bool
	m := restMap(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if fail.Load() {
			http.Error(w, "down", 503)
			return
		}
		w.Write([]byte(`[{"sub":"` + r.URL.Query().Get("sub") + `","may_connect":true}]`))
	}, nil, nil)
	now := time.Now()
	m.now = func() time.Time { return now }
	ctx := context.Background()
	m.Lookup(ctx, "a")
	m.Lookup(ctx, "a")
	if calls.Load() != 1 {
		t.Fatalf("same key asked %d times", calls.Load())
	}
	m.Lookup(ctx, "b")
	if calls.Load() != 2 {
		t.Fatal("another key was answered from the first one's cache")
	}
	now = now.Add(2 * time.Minute)
	fail.Store(true)
	if _, ans, _ := m.Lookup(ctx, "a"); ans != AnswerTempFail {
		t.Fatalf("an expired entry and a failing backend gave %v", ans)
	}
	fail.Store(false)
	if _, ans, _ := m.Lookup(ctx, "a"); ans != AnswerFound {
		t.Fatal("a failure was cached")
	}
}

func TestRoleMapSharesInflightLookups(t *testing.T) {
	var calls atomic.Int64
	release := make(chan struct{})
	m := restMap(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		<-release
		w.Write([]byte(`[{"sub":"a","may_connect":true}]`))
	}, nil, nil)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, ans, err := m.Lookup(context.Background(), "a"); ans != AnswerFound {
				t.Errorf("%v %v", ans, err)
			}
		}()
	}
	time.Sleep(150 * time.Millisecond)
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("%d requests for one key", calls.Load())
	}
}

func TestRoleMapTemplateAndComputedFields(t *testing.T) {
	eval := func(_ context.Context, bound map[string]string, fields []ComputedField) (map[string]string, error) {
		if bound["status"] != "active" || bound["hold_min"] != "15" {
			t.Errorf("bound = %v", bound)
		}
		return map[string]string{"may_connect": "1", "hold": "900"}, nil
	}
	m := restMap(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer s3cret" {
			http.Error(w, "no", 401)
			return
		}
		w.Write([]byte(membersAnswer))
	}, func(d *MapDecl) {
		d.Headers = []string{"Authorization: Bearer %{k}"}
		d.Vars = map[string]string{"k": "s3cret"}
		d.Response = membersTemplate
		d.Computed = []ComputedField{{"may_connect", "x"}, {"hold", "y"}}
	}, eval)
	rec, ans, err := m.Lookup(context.Background(), "123")
	if ans != AnswerFound || err != nil {
		t.Fatalf("%v %v", ans, err)
	}
	if rec.Text("sub") != "u-77" || rec.Int("max_sessions") != 3 || rec.Int("hold") != 900 || !rec.Bool("may_connect") {
		t.Fatalf("%#v", rec)
	}
	if strings.Contains(m.Describe(), "s3cret") {
		t.Fatal("Describe shows the secret")
	}
}

func TestRoleMapDoesNotFollowRedirects(t *testing.T) {
	var reached atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }))
	defer other.Close()
	m := restMap(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}, nil, nil)
	if _, ans, _ := m.Lookup(context.Background(), "a"); ans != AnswerTempFail || reached.Load() {
		t.Fatalf("redirect: %v, reached=%v", ans, reached.Load())
	}
}

func TestRoleMapAddressRules(t *testing.T) {
	bad := []MapDecl{
		{Name: "accounts", Kind: "rest", Method: "GET", Target: "http://acct.example.org/x"},
		{Name: "accounts", Kind: "rest", Method: "GET", Target: "https://user:pw@acct.example.org/x"},
		{Name: "accounts", Kind: "rest", Method: "GET", Target: "file:///etc/passwd"},
		{Name: "heartbeat", Kind: "rest", Method: "POST", Target: "https://a.example/x"},
		{Name: "accounts", Kind: "rest", Method: "GET", Target: "https://a.example/x", Write: true},
		{Name: "nonsense", Kind: "rest", Method: "GET", Target: "https://a.example/x"},
		{Name: "heartbeat", Kind: "rest", Method: "POST", Target: "https://a.example/x", Write: true},
	}
	for _, d := range bad {
		if _, err := NewRoleMap(d, nil); err == nil {
			t.Errorf("accepted %+v", d)
		}
	}
	m, err := NewRoleMap(MapDecl{Name: "accounts", Kind: "rest", Method: "GET", Target: "https://127.0.0.1:1/x"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ans, _ := m.Lookup(context.Background(), "a"); ans != AnswerTempFail {
		t.Fatal("a loopback address not in relay_map_allow was reached")
	}
}

func TestRoleMapJSONFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "worlds.json")
	os.WriteFile(path, []byte(`[{"id":"w1","host":"Game.Example.org","port":4201,"forward":"proxy1"}]`), 0o600)
	m, err := NewRoleMap(MapDecl{Name: "worlds", Kind: "json", Target: path}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec, ans, _ := m.Lookup(context.Background(), "game.example.org:4201")
	if ans != AnswerFound || rec.Text("forward") != "proxy1" {
		t.Fatalf("%v %#v", ans, rec)
	}
	if _, ans, _ := m.Lookup(context.Background(), "other.example.org:4201"); ans != AnswerNotFound {
		t.Fatalf("%v", ans)
	}
}

func TestWriteMapSend(t *testing.T) {
	var body atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 512)
		n, _ := r.Body.Read(b)
		body.Store(r.Method + " " + string(b[:n]))
		w.WriteHeader(204)
	}))
	defer srv.Close()
	m, err := NewRoleMap(MapDecl{Name: "heartbeat", Kind: "rest", Method: "POST", Target: srv.URL, Write: true,
		Body: `{"p_relay":"%{relay_id}","p_live":%{live}}`, Allow: []string{strings.TrimPrefix(srv.URL, "http://")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Send(context.Background(), Record{"relay_id": "eu-1", "live": int64(7)}); err != nil {
		t.Fatal(err)
	}
	if body.Load() != `POST {"p_relay":"eu-1","p_live":7}` {
		t.Fatalf("%v", body.Load())
	}
}
