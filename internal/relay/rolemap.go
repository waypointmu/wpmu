// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// Role maps: a declared source of one role's data (accounts, policy, worlds, groups, limits) or a sink for
// one (heartbeat, events, results, history). A lookup asks for one key and answers found, not found or temporary
// failure, as a Postfix map does, and is cached per key. Nothing here runs on the engine loop
// except a map's -x expressions, which go through the Evaluator the client supplies.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	mapTimeout     = 5 * time.Second
	mapMaxBody     = 1 << 20
	defaultKeyTTL  = 60 * time.Second
	maxNegativeTTL = 10 * time.Second
	maxCachedKeys  = 20000
)

// ComputedField is one -x rule: a field (or temporary) and the TF expression that gives it.
type ComputedField struct {
	Name string
	Expr string
}

// Evaluator evaluates -x expressions over the values a template bound, and returns the results by
// field name. The client implements it on the engine goroutine.
type Evaluator func(ctx context.Context, bound map[string]string, fields []ComputedField) (map[string]string, error)

// MapDecl is a map as declared.
type MapDecl struct {
	Name     string
	Kind     string            // json, rest, postgres, sqlite
	Method   string            // rest: GET, POST, PATCH, PUT
	Target   string            // rest: the URL template; json: the file; sqlite: the file; postgres: the variable's name
	Headers  []string          // rest: "Name: value" templates
	Response string            // -r: the response template
	Body     string            // -b: the body template of a write
	Computed []ComputedField   // -x
	Query    string            // postgres, sqlite: the SELECT
	TTL      time.Duration     // -c
	Write    bool              // -w
	Vars     map[string]string // the values of the variables named with -k
	Home     string
	Allow    []string // host:port targets that may be plain http or on a private address
}

// RoleMap is an opened map.
type RoleMap struct {
	decl   MapDecl
	role   Role
	tpl    any
	eval   Evaluator
	client *http.Client
	now    func() time.Time

	mu       sync.Mutex
	cache    map[string]cached
	inflight map[string]*flight
	lastErr  string
}

type cached struct {
	rec   Record
	ans   Answer
	until time.Time
}

type flight struct {
	done chan struct{}
	rec  Record
	ans  Answer
	err  error
}

// NewRoleMap checks a declaration and opens it. Mistakes are reported here, not at the first login.
func NewRoleMap(d MapDecl, eval Evaluator) (*RoleMap, error) {
	role, ok := Roles[d.Name]
	if !ok {
		return nil, fmt.Errorf("no map role %q (roles: %s)", d.Name, strings.Join(RoleNames(), ", "))
	}
	sink := isSinkRole(d.Name)
	if sink != d.Write {
		if sink {
			return nil, fmt.Errorf("%s is something the relay sends: declare it with -w", d.Name)
		}
		return nil, fmt.Errorf("%s is something the relay looks up: it cannot be a -w map", d.Name)
	}
	if d.TTL <= 0 {
		d.TTL = defaultKeyTTL
	}
	if d.Write && d.Name == "history" && d.Kind != "rest" {
		return nil, errors.New("the history map must be a rest: write map")
	}
	m := &RoleMap{decl: d, role: role, eval: eval, now: time.Now, cache: map[string]cached{}, inflight: map[string]*flight{}}
	if d.Response != "" {
		src := d.Response
		if path, isFile := strings.CutPrefix(src, "@"); isFile {
			b, err := os.ReadFile(expandHome(d.Home, path))
			if err != nil {
				return nil, err
			}
			src = string(b)
		}
		tpl, err := ParseTemplate(src)
		if err != nil {
			return nil, fmt.Errorf("-r: %w", err)
		}
		m.tpl = tpl
	}
	if len(d.Computed) > 0 && eval == nil {
		return nil, errors.New("-x needs a TF engine to evaluate in")
	}
	switch d.Kind {
	case "rest":
		probe := m.vars("probe")
		u, err := ExpandURL(d.Target, probe)
		if err != nil {
			return nil, err
		}
		if err := checkMapURL(u, d.Allow); err != nil {
			return nil, err
		}
		for _, h := range d.Headers {
			name, val, ok := strings.Cut(h, ":")
			if !ok || strings.TrimSpace(name) == "" {
				return nil, fmt.Errorf("-H %q is not \"Name: value\"", h)
			}
			if _, err := ExpandHeader(val, probe); err != nil {
				return nil, err
			}
		}
		if d.Write && d.Body == "" && d.Name != "history" {
			return nil, errors.New("a rest write map needs -b, the JSON to send")
		}
		m.client = newMapClient(d.Allow)
	case "json":
		if d.Write {
			return nil, errors.New("json: maps are read only")
		}
		m.decl.Target = expandHome(d.Home, d.Target)
	case "postgres", "sqlite":
		if d.Write {
			return nil, fmt.Errorf("%s: write maps are not supported yet; use rest:", d.Kind)
		}
		q := strings.ToLower(strings.TrimSpace(d.Query))
		if !strings.HasPrefix(q, "select") {
			return nil, fmt.Errorf("%s: needs -s VAR, a variable holding a SELECT with $1 for the key", d.Kind)
		}
		if !sqlKindBuilt(d.Kind) {
			return nil, fmt.Errorf("%s maps are not in this build (rebuild with -tags wpmu_%s)", d.Kind, d.Kind)
		}
	default:
		return nil, fmt.Errorf("map type %q is not known (json, rest, postgres, sqlite)", d.Kind)
	}
	return m, nil
}

// isSinkRole is a role the relay sends to (a -w map), not one it looks up.
func isSinkRole(name string) bool {
	switch name {
	case "heartbeat", "events", "results", "history", "audit", "notices", "suggest", "claim", "games":
		return true
	}
	return false
}

func (m *RoleMap) vars(key string) map[string]string {
	v := make(map[string]string, len(m.decl.Vars)+1)
	for k, x := range m.decl.Vars {
		v[k] = x
	}
	v["key"] = key
	if m.decl.Name == "history" {
		v["call"], v["fn"] = "put", historyFns["put"]
	}
	if m.decl.Name == "audit" {
		v["token"] = "" // the admin's own sign-in, filled per call (Call); named here so -H "Authorization: Bearer %{token}" declares
	}
	return v
}

// Name is the role the map serves.
func (m *RoleMap) Name() string { return m.decl.Name }

// Describe is the map as an operator sees it in /relaymap -l. It shows no variable values.
func (m *RoleMap) Describe() string {
	s := m.decl.Name + "  " + m.decl.Kind + ":"
	if m.decl.Kind == "rest" {
		s += m.decl.Method + " "
	}
	s += m.decl.Target
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.decl.Write {
		s += "  (write)"
	} else {
		s += fmt.Sprintf("  (%d cached, %s)", len(m.cache), m.decl.TTL)
	}
	if m.lastErr != "" {
		s += "  failing: " + m.lastErr
	}
	return s
}

// Lookup answers for one key, from the cache when it can. Lookups for the same key at the same
// time share one request. A temporary failure is never cached and never reads as not found.
func (m *RoleMap) Lookup(ctx context.Context, key string) (Record, Answer, error) {
	m.mu.Lock()
	if c, ok := m.cache[key]; ok && m.now().Before(c.until) {
		m.mu.Unlock()
		return c.rec, c.ans, nil
	}
	if fl, ok := m.inflight[key]; ok {
		m.mu.Unlock()
		select {
		case <-fl.done:
			return fl.rec, fl.ans, fl.err
		case <-ctx.Done():
			return nil, AnswerTempFail, ctx.Err()
		}
	}
	fl := &flight{done: make(chan struct{})}
	m.inflight[key] = fl
	m.mu.Unlock()

	// The request has its own deadline: the caller that started it going away does not fail the
	// others waiting on it.
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mapTimeout)
	tr := m.run(fctx, key)
	cancel()
	fl.rec, fl.ans, fl.err = tr.Record, tr.Answer, tr.Err

	m.mu.Lock()
	delete(m.inflight, key)
	switch fl.ans {
	case AnswerFound:
		m.store(key, cached{rec: fl.rec, ans: fl.ans, until: m.now().Add(m.decl.TTL)})
		m.lastErr = ""
	case AnswerNotFound:
		m.store(key, cached{ans: fl.ans, until: m.now().Add(min(m.decl.TTL, maxNegativeTTL))})
		m.lastErr = ""
	default:
		delete(m.cache, key)
		if fl.err != nil {
			m.lastErr = fl.err.Error()
		}
	}
	m.mu.Unlock()
	close(fl.done)
	return fl.rec, fl.ans, fl.err
}

func (m *RoleMap) store(key string, c cached) {
	if len(m.cache) >= maxCachedKeys {
		now := m.now()
		for k, e := range m.cache {
			if now.After(e.until) || len(m.cache) >= maxCachedKeys {
				delete(m.cache, k)
			}
		}
	}
	m.cache[key] = c
}

// Trace is one uncached lookup with everything that happened, for /relaymap -t.
type Trace struct {
	Raw      string
	Bound    map[string]string
	Computed map[string]string
	Record   Record
	Answer   Answer
	Err      error
}

// Test performs one lookup without the cache and reports each step.
func (m *RoleMap) Test(ctx context.Context, key string) Trace {
	ctx, cancel := context.WithTimeout(ctx, mapTimeout)
	defer cancel()
	return m.run(ctx, key)
}

func (m *RoleMap) run(ctx context.Context, key string) (tr Trace) {
	tr.Answer = AnswerTempFail
	var bindings []map[string]any
	switch m.decl.Kind {
	case "rest":
		status, body, err := m.do(ctx, key, nil)
		if err != nil {
			tr.Err = err
			return
		}
		tr.Raw = string(body)
		switch {
		case status == http.StatusNotFound:
			tr.Answer = AnswerNotFound
			return
		case status == http.StatusNoContent:
			tr.Answer = AnswerNotFound
			return
		case status < 200 || status > 299:
			tr.Err = fmt.Errorf("HTTP %d", status)
			return
		}
		if len(strings.TrimSpace(tr.Raw)) == 0 {
			tr.Answer = AnswerNotFound
			return
		}
		v, err := decodeJSON(body)
		if err != nil {
			tr.Err = errors.New("the answer is not JSON")
			return
		}
		if list, ok := v.([]any); ok && len(list) == 0 {
			tr.Answer = AnswerNotFound
			return
		}
		if m.tpl != nil {
			if bindings, err = Match(m.tpl, v); err != nil {
				tr.Err = err
				return
			}
		} else {
			// No template: the answer's own keys are the field names.
			if list, ok := v.([]any); ok {
				v = list[0]
			}
			obj, ok := v.(map[string]any)
			if !ok {
				tr.Err = errors.New("the answer is not an object; describe it with -r")
				return
			}
			bindings = []map[string]any{obj}
		}
	case "json":
		rows, err := m.readJSONFile()
		if err != nil {
			tr.Err = err
			return
		}
		for _, row := range rows {
			got := []map[string]any{row}
			if m.tpl != nil {
				if got, err = Match(m.tpl, row); err != nil {
					continue
				}
			}
			for _, b := range got {
				if m.keyOf(b) == m.normKey(key) {
					bindings = append(bindings, b)
				}
			}
		}
	default:
		var err error
		if bindings, err = m.query(ctx, key); err != nil {
			tr.Err = err
			return
		}
	}
	if len(bindings) == 0 {
		tr.Answer = AnswerNotFound
		return
	}
	bound := bindings[0]
	tr.Bound = map[string]string{}
	for k, v := range bound {
		if v != nil {
			tr.Bound[k] = textOf(v)
		}
	}
	if len(m.decl.Computed) > 0 {
		out, err := m.eval(ctx, tr.Bound, m.decl.Computed)
		if err != nil {
			tr.Err = fmt.Errorf("-x: %w", err)
			return
		}
		tr.Computed = out
		merged := make(map[string]any, len(bound)+len(out))
		for k, v := range bound {
			merged[k] = v
		}
		for k, v := range out {
			merged[k] = v
		}
		bound = merged
	}
	rec, err := m.role.Build(bound)
	if err != nil {
		tr.Err = err
		return
	}
	tr.Record, tr.Answer = rec, AnswerFound
	return
}

func (m *RoleMap) normKey(k string) string {
	if m.role.Name == "worlds" {
		return strings.ToLower(k)
	}
	return k
}

func (m *RoleMap) keyOf(b map[string]any) string {
	if m.role.Name == "worlds" {
		if b["host"] == nil || b["port"] == nil {
			return ""
		}
		return strings.ToLower(net.JoinHostPort(textOf(b["host"]), textOf(b["port"])))
	}
	if v := b[m.role.Key]; v != nil {
		return textOf(v)
	}
	return ""
}

func (m *RoleMap) readJSONFile() ([]map[string]any, error) {
	b, err := os.ReadFile(m.decl.Target)
	if err != nil {
		return nil, err
	}
	v, err := decodeJSON(b)
	if err != nil {
		return nil, errors.New("the file is not JSON")
	}
	list, ok := v.([]any)
	if !ok {
		return nil, errors.New("the file is not a JSON array of records")
	}
	rows := make([]map[string]any, 0, len(list))
	for _, e := range list {
		if o, ok := e.(map[string]any); ok {
			rows = append(rows, o)
		}
	}
	return rows, nil
}

func (m *RoleMap) query(ctx context.Context, key string) ([]map[string]any, error) {
	dsn := m.decl.Target
	if m.decl.Kind == "postgres" {
		dsn = m.decl.Vars[m.decl.Target]
		if dsn == "" {
			return nil, fmt.Errorf("the variable %s holds no connection string (name it with -k)", m.decl.Target)
		}
	} else {
		dsn = expandHome(m.decl.Home, dsn)
	}
	db, err := openSQL(m.decl.Kind, dsn)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return queryKey(ctx, db, m.decl.Query, key)
}

func queryKey(ctx context.Context, db *sql.DB, query, key string) ([]map[string]any, error) {
	rows, err := db.QueryContext(ctx, query, key)
	if err != nil {
		return nil, fmt.Errorf("sql: %w", err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	if rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		rec := make(map[string]any, len(cols))
		for i, c := range cols {
			rec[c] = vals[i]
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// Send writes one record to a -w map.
func (m *RoleMap) Send(ctx context.Context, rec Record) error {
	if !m.decl.Write {
		return fmt.Errorf("%s is not a write map", m.decl.Name)
	}
	body, err := RenderBody(m.decl.Body, rec)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, mapTimeout)
	defer cancel()
	status, _, err := m.do(ctx, "", body)
	if err == nil && (status < 200 || status > 299) {
		err = &HTTPStatusError{Status: status}
	}
	m.mu.Lock()
	m.lastErr = ""
	if err != nil {
		m.lastErr = err.Error()
	}
	m.mu.Unlock()
	return err
}

// Call sends one request to a -w map and reads its answer into the role's fields: a write that
// is answered (the audit map). extra are call-time template variables (the admin's own token for
// a header), which never reach the cache or a log. Nothing is cached. A non-2xx answer is an
// *HTTPStatusError whose Body holds the first bytes of what the backend said.
func (m *RoleMap) Call(ctx context.Context, rec Record, extra map[string]string) (Record, error) {
	if !m.decl.Write {
		return nil, fmt.Errorf("%s is not a write map", m.decl.Name)
	}
	body, err := RenderBody(m.decl.Body, rec)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, mapTimeout)
	defer cancel()
	vars := m.vars("")
	for k, v := range extra {
		vars[k] = v
	}
	status, data, err := m.doWith(ctx, vars, body)
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		return nil, &HTTPStatusError{Status: status, Body: clip(strings.TrimSpace(string(data)), 300)}
	}
	v, err := decodeJSON(data)
	if err != nil {
		return nil, errors.New("the answer is not JSON")
	}
	var bound map[string]any
	if m.tpl != nil {
		got, err := Match(m.tpl, v)
		if err != nil || len(got) == 0 {
			return nil, errors.New("the answer does not fit the -r template")
		}
		bound = got[0]
	} else {
		if list, ok := v.([]any); ok && len(list) > 0 {
			v = list[0]
		}
		obj, ok := v.(map[string]any)
		if !ok {
			return nil, errors.New("the answer is not an object; describe it with -r")
		}
		bound = obj
	}
	return m.role.Build(bound)
}

// HTTPStatusError is a write the backend answered but did not accept.
type HTTPStatusError struct {
	Status int
	Body   string // what the backend said, clipped (Call only)
}

func (e *HTTPStatusError) Error() string { return fmt.Sprintf("HTTP %d", e.Status) }

func (m *RoleMap) do(ctx context.Context, key string, body []byte) (int, []byte, error) {
	return m.doWith(ctx, m.vars(key), body)
}

func (m *RoleMap) doWith(ctx context.Context, vars map[string]string, body []byte) (int, []byte, error) {
	u, err := ExpandURL(m.decl.Target, vars)
	if err != nil {
		return 0, nil, err
	}
	var rd io.Reader
	if body != nil {
		rd = strings.NewReader(string(body))
	}
	req, err := http.NewRequestWithContext(ctx, m.decl.Method, u, rd)
	if err != nil {
		return 0, nil, errors.New("the request could not be built")
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, h := range m.decl.Headers {
		name, tpl, _ := strings.Cut(h, ":")
		val, err := ExpandHeader(strings.TrimSpace(tpl), vars)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set(strings.TrimSpace(name), val)
	}
	resp, err := m.client.Do(req)
	if err != nil {
		// The error text of net/http carries the URL, which may carry a variable: say only where.
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return 0, nil, fmt.Errorf("%s: timed out", req.URL.Host)
		}
		var op *net.OpError
		if errors.As(err, &op) {
			return 0, nil, fmt.Errorf("%s: %v", req.URL.Host, op.Err)
		}
		return 0, nil, fmt.Errorf("%s: the request failed", req.URL.Host)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, mapMaxBody+1))
	if err != nil {
		return 0, nil, fmt.Errorf("%s: the answer was cut off", req.URL.Host)
	}
	if len(data) > mapMaxBody {
		return 0, nil, fmt.Errorf("%s: the answer is over %d bytes", req.URL.Host, mapMaxBody)
	}
	return resp.StatusCode, data, nil
}

func checkMapURL(raw string, allow []string) error {
	req, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil || req.URL.Host == "" {
		return errors.New("the address is not a URL")
	}
	if req.URL.User != nil {
		return errors.New("put credentials in a header, not in the URL")
	}
	switch req.URL.Scheme {
	case "https":
		return nil
	case "http":
		if slices.Contains(allow, hostPortOf(req.URL.Hostname(), req.URL.Port(), "80")) {
			return nil
		}
		return fmt.Errorf("%s must be https (or list %s in relay_map_allow)", req.URL.Host, hostPortOf(req.URL.Hostname(), req.URL.Port(), "80"))
	}
	return fmt.Errorf("%q is not http or https", req.URL.Scheme)
}

func hostPortOf(host, port, def string) string {
	if port == "" {
		port = def
	}
	return net.JoinHostPort(strings.ToLower(host), port)
}

// newMapClient dials public addresses only, except the host:port targets the operator listed in
// relay_map_allow, and follows no redirects (a redirect would carry the headers elsewhere).
func newMapClient(allow []string) *http.Client {
	allow = slices.Clone(allow)
	d := &net.Dialer{Timeout: mapTimeout}
	return &http.Client{
		Timeout:       mapTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				if slices.Contains(allow, hostPortOf(host, port, "")) {
					return d.DialContext(ctx, network, addr)
				}
				ip, err := CheckHost(ctx, host, Policy{})
				if err != nil {
					return nil, &net.OpError{Op: "dial", Err: err}
				}
				return d.DialContext(ctx, network, net.JoinHostPort(ip, port))
			},
		},
	}
}

// MapRegistry holds the role maps a client has declared. The relay reads it; /relaymap writes it.
type MapRegistry struct {
	mu   sync.RWMutex
	maps map[string]*RoleMap
}

// NewMapRegistry is an empty registry.
func NewMapRegistry() *MapRegistry { return &MapRegistry{maps: map[string]*RoleMap{}} }

// Set installs m for its role, replacing any earlier map of that role.
func (r *MapRegistry) Set(m *RoleMap) {
	r.mu.Lock()
	r.maps[m.Name()] = m
	r.mu.Unlock()
}

// Get is the map for a role, or nil. A nil registry has no maps.
func (r *MapRegistry) Get(role string) *RoleMap {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.maps[role]
}

// All lists the declared maps by role name.
func (r *MapRegistry) All() []*RoleMap {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*RoleMap, 0, len(r.maps))
	for _, n := range RoleNames() {
		if m := r.maps[n]; m != nil {
			out = append(out, m)
		}
	}
	return out
}

// Clear removes every map.
func (r *MapRegistry) Clear() {
	r.mu.Lock()
	r.maps = map[string]*RoleMap{}
	r.mu.Unlock()
}

// historyFns are the platform functions of the history map's calls, for %{fn} in its URL.
var historyFns = map[string]string{"put": "relay_put_history", "close": "relay_close_history", "event": "relay_event"}

// Post makes one call (put, close or event) of the history map and returns the backend's answer as it
// is, status and body, whatever the status: the caller decides what a refusal means (a 409 and a 413
// are not the same). An error is only a failure to get an answer. With no -b the body is the
// function's own named parameters as PostgREST takes them; with -b it is the template filled from rec,
// which also holds call and fn.
func (m *RoleMap) Post(ctx context.Context, call string, rec Record) (int, []byte, error) {
	fn, ok := historyFns[call]
	if m.decl.Name != "history" || !ok {
		return 0, nil, fmt.Errorf("%s is not a call of the history map", call)
	}
	rec2 := make(Record, len(rec)+2)
	for k, v := range rec {
		rec2[k] = v
	}
	rec2["call"], rec2["fn"] = call, fn
	var body []byte
	if m.decl.Body != "" {
		var err error
		if body, err = RenderBody(m.decl.Body, rec2); err != nil {
			return 0, nil, err
		}
	} else {
		var err error
		if body, err = historyBody(call, rec2); err != nil {
			return 0, nil, err
		}
	}
	vars := m.vars("")
	vars["call"], vars["fn"] = call, fn
	ctx, cancel := context.WithTimeout(ctx, mapTimeout)
	defer cancel()
	status, data, err := m.doWith(ctx, vars, body)
	m.mu.Lock()
	m.lastErr = ""
	if err != nil {
		m.lastErr = err.Error()
	}
	m.mu.Unlock()
	return status, data, err
}

// historyBody is the canonical body of a history call: the named parameters of the platform function.
func historyBody(call string, rec Record) ([]byte, error) {
	switch call {
	case "put":
		return json.Marshal(map[string]any{"p_session": rec.Text("session"), "p_seq_start": rec["seq_start"], "p_seq_end": rec["seq_end"],
			"p_sealed": rec.Text("sealed"), "p_key_id": rec.Text("key_id"), "p_holder": rec.Text("holder")})
	case "close":
		return json.Marshal(map[string]any{"p_session": rec.Text("session"), "p_lost": rec.Bool("lost")})
	}
	at := rec.Time("at")
	return json.Marshal(map[string]any{"p_id": rec.Text("id"), "p_relay": rec.Text("relay_id"), "p_at": at.UTC().Format(time.RFC3339Nano), "p_kind": rec.Text("kind"),
		"p_account": rec.Text("account"), "p_device_hash": rec.Text("device_hash"), "p_world": rec.Text("world"), "p_detail": rec["detail"]})
}
