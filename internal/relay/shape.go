// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// Shapes: how a map's answer, whatever it looks like, fills the relay's own fields. A response
// template is a JSON document shaped like the answer, with "%{name}" where a value sits:
//
//	{"data":{"items":[{"member_id":"%{sub}","limits":{"sessions":"%{max_sessions}"}}]}}
//
// A name that is one of the role's fields fills it; any other name is a temporary for the map's
// -x expressions. What the template does not mention is ignored, and a literal value must match.
// An array holding one element matches the answer's elements one by one.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// FieldType is how a role field's value is converted and checked.
type FieldType int

const (
	TText FieldType = iota
	TInt
	TBool
	TTime
	TList
	TJSON
)

func (t FieldType) String() string {
	return [...]string{"text", "int", "bool", "time", "list", "json"}[t]
}

// FieldDef is one of a role's own fields.
type FieldDef struct {
	Name     string
	Type     FieldType
	Required bool
}

// Role is a kind of data the relay asks maps for: its fields, and which field a json: file is
// searched by.
type Role struct {
	Name   string
	Fields []FieldDef
	Key    string
}

func f(name string, t FieldType) FieldDef   { return FieldDef{Name: name, Type: t} }
func req(name string, t FieldType) FieldDef { return FieldDef{Name: name, Type: t, Required: true} }

// Roles are the map roles the relay knows.
var Roles = map[string]Role{
	"accounts": {Name: "accounts", Key: "sub", Fields: []FieldDef{
		req("sub", TText), f("name", TText), req("may_connect", TBool), f("reason", TText), f("enabled", TBool),
		f("expires", TTime), f("group", TText), f("max_sessions", TInt), f("per_device", TInt), f("hold", TInt), f("idle", TInt), f("worlds", TList), f("admin_view", TBool), f("admin_control", TBool), f("admin_labels", TBool), f("play_any", TBool)}},
	"policy": {Name: "policy", Key: "name", Fields: []FieldDef{req("name", TText), req("value", TText)}},
	"worlds": {Name: "worlds", Key: "addr", Fields: []FieldDef{
		req("id", TText), f("name", TText), req("host", TText), req("port", TInt), f("tls", TBool),
		f("forward", TText), f("forward_ws_path", TText), f("admin_control_allowed", TBool)}},
	"groups": {Name: "groups", Key: "name", Fields: []FieldDef{
		req("name", TText), f("max_sessions", TInt), f("per_device", TInt), f("hold", TInt), f("idle", TInt)}},
	"limits": {Name: "limits", Key: "name", Fields: []FieldDef{
		req("name", TText), req("configured", TBool), f("guests", TBool), f("user_access", TText), f("user_groups", TList), f("blocked", TList),
		f("guest_players", TInt), f("guest_games", TText), f("guest_sessions", TInt), f("guest_per_ip", TInt), f("guest_idle", TInt), f("guest_hold", TInt),
		f("user_players", TInt), f("user_games", TText), f("user_sessions", TInt), f("user_per_ip", TInt), f("user_idle", TInt), f("user_hold", TInt)}},
	"moderation": {Name: "moderation", Key: "name", Fields: []FieldDef{
		req("name", TText), f("kicks", TList), f("bans", TList)}},
	"commands": {Name: "commands", Key: "name", Fields: []FieldDef{
		req("name", TText), f("commands", TList)}},
	"results": {Name: "results", Fields: []FieldDef{
		f("id", TText), f("state", TText), f("detail", TText), f("relay_id", TText)}},
	"heartbeat": {Name: "heartbeat", Fields: []FieldDef{
		f("relay_id", TText), f("at", TTime), f("live", TInt), f("held", TInt), f("mem_bytes", TInt),
		f("fds", TInt), f("cpu_pct", TInt), f("draining", TBool), f("guest_players", TInt), f("user_players", TInt), f("version", TText)}},
	// history is the data layer's copy of sealed history (historyup.go). One map takes three calls, told
	// apart by call: put (a sealed chunk), close, event. The URL may hold %{fn}, the platform's function
	// for the call; -b is optional: without it the relay sends the functions' own named parameters.
	"history": {Name: "history", Fields: []FieldDef{
		f("call", TText), f("fn", TText), f("session", TText), f("seq_start", TInt), f("seq_end", TInt), f("sealed", TText),
		f("sealed_b64", TText), f("key_id", TText), f("holder", TText), f("lost", TBool),
		f("id", TText), f("relay_id", TText), f("at", TTime), f("source", TText), f("kind", TText), f("account", TText),
		f("device_hash", TText), f("world", TText), f("detail", TJSON)}},
	// audit is called, not only sent to: the platform writes the audit row for one admin step and
	// answers with its id, and the relay acts only on an answer that has one (adminview.go). The
	// request is the body template's names (admin, session, owner, step, reason, world, relay_id,
	// token: the admin's own sign-in, for the header); the answer fills these fields.
	"audit": {Name: "audit", Fields: []FieldDef{
		req("ok", TBool), f("audit_id", TText), f("reason", TText), f("message", TText)}},
	// notices tells the platform a change in who sees or drives a player's session, for the
	// "while you were away" summary: session, change (viewing, control_started, control_ended,
	// released, left), label, note, at.
	"notices": {Name: "notices", Fields: []FieldDef{
		f("session", TText), f("change", TText), f("label", TText), f("note", TText), f("at", TTime)}},
	// suggest is called, not only sent to: an anonymous visitor's suggestion for the World Catalog, after
	// the relay has checked the CAPTCHA. The request is the body template's names (entry: the world as
	// JSON, client: a hash of the visitor's address); the answer says whether the platform took it.
	"suggest": {Name: "suggest", Fields: []FieldDef{
		req("ok", TBool), f("id", TText), f("error", TText)}},
	// claim and games: several relays serving the same players (spread.go). claim is called: may this
	// player open one more game, counted over every relay.
	"claim": {Name: "claim", Fields: []FieldDef{
		req("ok", TBool), f("reason", TText)}},
	"games": {Name: "games", Fields: []FieldDef{
		f("relay_id", TText), f("seq", TInt), f("games", TJSON)}},
	"events": {Name: "events", Fields: []FieldDef{
		f("id", TText), f("relay_id", TText), f("at", TTime), f("source", TText), f("kind", TText), f("account", TText),
		f("device_hash", TText), f("world", TText), f("detail", TJSON)}},
}

// RoleNames lists the roles, sorted.
func RoleNames() []string {
	out := make([]string, 0, len(Roles))
	for n := range Roles {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

func (r Role) field(name string) (FieldDef, bool) {
	for _, d := range r.Fields {
		if d.Name == name {
			return d, true
		}
	}
	return FieldDef{}, false
}

// Record is one validated answer: field name to string, int64, bool, time.Time, []string or
// json.RawMessage, by the field's type. A field the source did not give is absent.
type Record map[string]any

func (r Record) Text(k string) string { s, _ := r[k].(string); return s }
func (r Record) Int(k string) int     { n, _ := r[k].(int64); return int(n) }
func (r Record) Bool(k string) bool   { b, _ := r[k].(bool); return b }
func (r Record) Time(k string) time.Time {
	t, _ := r[k].(time.Time)
	return t
}
func (r Record) List(k string) []string { l, _ := r[k].([]string); return l }
func (r Record) Has(k string) bool      { _, ok := r[k]; return ok }

var placeholderRE = regexp.MustCompile(`^%\{([A-Za-z_][A-Za-z0-9_]*)\}$`)
var substRE = regexp.MustCompile(`%\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// ParseTemplate checks a response template and returns it decoded.
func ParseTemplate(src string) (any, error) {
	v, err := decodeJSON([]byte(src))
	if err != nil {
		return nil, fmt.Errorf("the template is not JSON: %w", err)
	}
	if err := checkTemplate(v); err != nil {
		return nil, err
	}
	return v, nil
}

func checkTemplate(v any) error {
	switch t := v.(type) {
	case string:
		if strings.Contains(t, "%{") && !placeholderRE.MatchString(t) {
			return fmt.Errorf("%q: a %%{name} must be the whole value", t)
		}
	case []any:
		if len(t) != 1 {
			return errors.New("an array in a template holds exactly one element, the shape of each record")
		}
		return checkTemplate(t[0])
	case map[string]any:
		for _, e := range t {
			if err := checkTemplate(e); err != nil {
				return err
			}
		}
	}
	return nil
}

func decodeJSON(b []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	if d.More() {
		return nil, errors.New("more than one JSON value")
	}
	return v, nil
}

// errShape is an answer whose structure the template cannot match at all (as opposed to records a
// literal in the template skipped).
type errShape struct{ at string }

func (e errShape) Error() string { return "the answer has no " + e.at }

// Match applies tpl to an answer and returns the bindings of each record that matched. An empty
// result with no error means the answer was understood and holds no matching record.
func Match(tpl, answer any) ([]map[string]any, error) {
	return match(tpl, answer, "value")
}

func match(tpl, v any, at string) ([]map[string]any, error) {
	switch t := tpl.(type) {
	case string:
		if m := placeholderRE.FindStringSubmatch(t); m != nil {
			if v == nil {
				return []map[string]any{{}}, nil
			}
			return []map[string]any{{m[1]: v}}, nil
		}
		if s, ok := v.(string); ok && s == t {
			return []map[string]any{{}}, nil
		}
		return nil, nil
	case []any:
		list, ok := v.([]any)
		if !ok {
			return nil, errShape{at + " list"}
		}
		var out []map[string]any
		for _, e := range list {
			got, err := match(t[0], e, at+"[]")
			if err != nil {
				return nil, err
			}
			out = append(out, got...)
		}
		return out, nil
	case map[string]any:
		obj, ok := v.(map[string]any)
		if !ok {
			return nil, errShape{at + " object"}
		}
		out := []map[string]any{{}}
		for k, sub := range t {
			val, present := obj[k]
			if !present {
				if s, isStr := sub.(string); isStr && placeholderRE.MatchString(s) {
					continue // an optional value the answer left out
				}
				return nil, errShape{at + "." + k}
			}
			got, err := match(sub, val, at+"."+k)
			if err != nil {
				return nil, err
			}
			var next []map[string]any
			for _, a := range out {
				for _, b := range got {
					m := make(map[string]any, len(a)+len(b))
					for x, y := range a {
						m[x] = y
					}
					for x, y := range b {
						m[x] = y
					}
					next = append(next, m)
				}
			}
			out = next
			if len(out) == 0 {
				return nil, nil
			}
		}
		return out, nil
	default: // number, bool, null literals
		if fmt.Sprint(tpl) == fmt.Sprint(v) {
			return []map[string]any{{}}, nil
		}
		return nil, nil
	}
}

// Build converts bound values to the role's typed record. Names that are not fields are dropped.
func (r Role) Build(bound map[string]any) (Record, error) {
	rec := Record{}
	for _, d := range r.Fields {
		raw, ok := bound[d.Name]
		if !ok || raw == nil {
			if d.Required {
				return nil, fmt.Errorf("required field %s was not filled", d.Name)
			}
			continue
		}
		v, err := convert(d.Type, raw)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", d.Name, err)
		}
		if d.Required && d.Type == TText && v == "" {
			return nil, fmt.Errorf("required field %s is empty", d.Name)
		}
		rec[d.Name] = v
	}
	return rec, nil
}

func textOf(raw any) string {
	switch t := raw.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	case json.Number:
		return t.String()
	case map[string]any, []any:
		b, _ := json.Marshal(t)
		return string(b)
	case time.Time:
		return t.UTC().Format(time.RFC3339)
	default:
		return fmt.Sprint(t)
	}
}

func convert(t FieldType, raw any) (any, error) {
	s := strings.TrimSpace(textOf(raw))
	switch t {
	case TText:
		return textOf(raw), nil
	case TInt:
		if b, ok := raw.(bool); ok {
			return nil, fmt.Errorf("%v is not a number", b)
		}
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n, nil
		}
		x, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(x) || math.Abs(x) > 1<<53 {
			return nil, fmt.Errorf("%q is not a number", s)
		}
		return int64(x), nil
	case TBool:
		switch strings.ToLower(s) {
		case "true", "t", "yes", "y", "1", "on":
			return true, nil
		case "false", "f", "no", "n", "0", "off":
			return false, nil
		}
		return nil, fmt.Errorf("%q is not yes or no", s)
	case TTime:
		if tt, ok := raw.(time.Time); ok {
			return tt, nil
		}
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			if n > 1e11 { // milliseconds
				return time.UnixMilli(n).UTC(), nil
			}
			return time.Unix(n, 0).UTC(), nil
		}
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05Z07:00", "2006-01-02T15:04:05"} {
			if tt, err := time.Parse(layout, s); err == nil {
				return tt, nil
			}
		}
		return nil, fmt.Errorf("%q is not a time", s)
	case TList:
		if l, ok := raw.([]any); ok {
			out := make([]string, 0, len(l))
			for _, e := range l {
				out = append(out, textOf(e))
			}
			return out, nil
		}
		return splitList(s), nil
	case TJSON:
		if str, ok := raw.(string); ok && json.Valid([]byte(str)) {
			return json.RawMessage(str), nil
		}
		if rm, ok := raw.(json.RawMessage); ok {
			return rm, nil
		}
		b, err := json.Marshal(raw)
		return json.RawMessage(b), err
	}
	return nil, errors.New("unknown field type")
}

// ExpandURL fills %{name} in a URL. Values are escaped for where they land (path or query), so a
// key can never add path segments, parameters or a different host.
func ExpandURL(tpl string, vars map[string]string) (string, error) {
	query := strings.IndexByte(tpl, '?')
	var b strings.Builder
	last := 0
	for _, m := range substRE.FindAllStringSubmatchIndex(tpl, -1) {
		name := tpl[m[2]:m[3]]
		v, ok := vars[name]
		if !ok {
			return "", fmt.Errorf("%%{%s} has no value (name the variable with -k %s)", name, name)
		}
		b.WriteString(tpl[last:m[0]])
		if query >= 0 && m[0] > query {
			b.WriteString(url.QueryEscape(v))
		} else {
			if v == "" || v == "." || v == ".." {
				return "", fmt.Errorf("%%{%s} cannot be empty or a dot segment in a path", name)
			}
			b.WriteString(url.PathEscape(v))
		}
		last = m[1]
	}
	b.WriteString(tpl[last:])
	return b.String(), nil
}

// ExpandHeader fills %{name} in a header value.
func ExpandHeader(tpl string, vars map[string]string) (string, error) {
	var missing string
	out := substRE.ReplaceAllStringFunc(tpl, func(m string) string {
		name := m[2 : len(m)-1]
		v, ok := vars[name]
		if !ok {
			missing = name
		}
		return v
	})
	if missing != "" {
		return "", fmt.Errorf("%%{%s} has no value (name the variable with -k %s)", missing, missing)
	}
	if strings.ContainsAny(out, "\r\n\x00") {
		return "", errors.New("a header value may not contain a line break")
	}
	return out, nil
}

// RenderBody fills a body template for a write. Inside a JSON string %{name} is the value's text,
// escaped; on its own it is the value as JSON (a number, true, an object).
func RenderBody(tpl string, rec Record) ([]byte, error) {
	var b bytes.Buffer
	inString := false
	for i := 0; i < len(tpl); i++ {
		c := tpl[i]
		if c == '%' && i+1 < len(tpl) && tpl[i+1] == '{' {
			if m := substRE.FindStringSubmatchIndex(tpl[i:]); m != nil && m[0] == 0 {
				v := rec[tpl[i+m[2]:i+m[3]]]
				if t, ok := v.(time.Time); ok {
					v = t.UTC().Format(time.RFC3339Nano)
				}
				if inString {
					s := ""
					if v != nil {
						s = textOf(v)
					}
					enc, _ := json.Marshal(s)
					b.Write(enc[1 : len(enc)-1])
				} else {
					enc, err := json.Marshal(v)
					if err != nil {
						return nil, err
					}
					b.Write(enc)
				}
				i += m[1] - 1
				continue
			}
		}
		switch {
		case inString && c == '\\' && i+1 < len(tpl):
			b.WriteByte(c)
			i++
			c = tpl[i]
		case c == '"':
			inString = !inString
		}
		b.WriteByte(c)
	}
	if !json.Valid(b.Bytes()) {
		return nil, errors.New("the body template does not render to JSON")
	}
	return b.Bytes(), nil
}
