// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"fmt"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Answer is what a lookup says, as in Postfix: found, not found, or a temporary failure. A
// failure is not "not found": the caller refuses for now and does not decide the account is
// unknown.
type Answer int

const (
	AnswerFound Answer = iota
	AnswerNotFound
	AnswerTempFail
)

func (a Answer) String() string {
	switch a {
	case AnswerFound:
		return "found"
	case AnswerNotFound:
		return "not found"
	default:
		return "temporary failure"
	}
}

// Map is one lookup table of a source: the spec it was declared with and the store that answers
// it. The spec never carries a secret: a key or a connection string is named by a TF variable and
// resolved once, at declaration, into Key (or Query for SQL).
type Map struct {
	Spec  string // as declared, e.g. json:/path, rest:https://host/rest/v1/users, postgres:VAR
	Kind  string // json, rest, postgres, sqlite
	Path  string // json: the file
	URL   string // rest: the https URL of the table or view
	Key   string // rest: the API key; postgres and sqlite: the connection string or file
	Query string // postgres and sqlite: the SELECT that yields name, group, enabled, hold, expires
	Store UserStore
}

// DeclOpts carries the values TF resolved for a declaration (the key and the query).
type DeclOpts struct {
	Key   string
	Query string
}

// Fetch reads the map's current records from its backend. It does not touch the store that
// answers lookups, so it is safe to run off the engine loop: json reads the file afresh.
func (m Map) Fetch() ([]Player, error) {
	switch m.Kind {
	case "json":
		// A missing file is a failure of the backend, not an empty store: Load would read it as no
		// users at all, which would look like a verdict. Refresh keeps the last good rows instead.
		if _, err := os.Stat(m.Path); err != nil {
			return nil, fmt.Errorf("json map: %w", err)
		}
		u := NewUsers(m.Path)
		if err := u.Load(); err != nil {
			return nil, err
		}
		rows := u.List()
		sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
		return rows, nil
	case "rest":
		rows, err := fetchREST(m.URL, m.Key)
		if err != nil {
			return nil, err
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
		return rows, nil
	case "postgres":
		return fetchPostgres(m.Key, m.Query)
	case "sqlite":
		return fetchSQLite(m.Key, m.Query)
	}
	return nil, fmt.Errorf("map %s: no fetch for kind %q", m.Spec, m.Kind)
}

// DeclareMap opens a map from its declaration. home expands a leading ~/ in a file name. Only
// json opens a store here; rest, postgres and sqlite are checked and fetched by Fetch.
func DeclareMap(spec, home string, opt DeclOpts) (Map, error) {
	kind, table, ok := strings.Cut(spec, ":")
	if !ok || table == "" {
		return Map{}, fmt.Errorf("%q is not type:table", spec)
	}
	switch kind {
	case "json":
		path := expandHome(home, table)
		u := NewUsers(path)
		if err := u.Load(); err != nil {
			return Map{}, err
		}
		return Map{Spec: spec, Kind: kind, Path: path, Store: u}, nil
	case "rest":
		if _, err := url.Parse(table); err != nil || !strings.HasPrefix(table, "https://") {
			return Map{}, fmt.Errorf("rest: %q must be an https URL", table)
		}
		return Map{Spec: spec, Kind: kind, URL: table, Key: opt.Key}, nil
	case "postgres", "sqlite":
		if opt.Query == "" {
			return Map{}, fmt.Errorf("%s: needs a query (-s VARNAME, the variable holds a SELECT giving name, group, enabled, hold, expires)", kind)
		}
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(opt.Query)), "select") {
			return Map{}, fmt.Errorf("%s: the query must be a SELECT", kind)
		}
		return Map{Spec: spec, Kind: kind, Key: opt.Key, Query: opt.Query}, nil
	default:
		return Map{}, fmt.Errorf("map type %q is not known (json, rest, postgres, sqlite)", kind)
	}
}

// MapSet is the ordered list of maps for one source. The first map that answers found or not
// found decides; a temporary failure in one map is passed on to the next only where the source
// allows it (users: no, a failing map stops the search with a temporary failure).
type MapSet struct {
	mu     sync.Mutex
	source string
	maps   []Map
}

// NewMapSet is an empty set for a source (users, groups).
func NewMapSet(source string) *MapSet { return &MapSet{source: source} }

// Source is the name of the source the set answers for.
func (s *MapSet) Source() string { return s.source }

// Add appends a map (search order is declaration order).
func (s *MapSet) Add(m Map) {
	s.mu.Lock()
	s.maps = append(s.maps, m)
	s.mu.Unlock()
}

// Clear removes every map (a re-declaration starts again).
func (s *MapSet) Clear() {
	s.mu.Lock()
	s.maps = nil
	s.mu.Unlock()
}

// Maps lists the declared maps in search order.
func (s *MapSet) Maps() []Map {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Map(nil), s.maps...)
}

// Lookup asks the maps in order for name. It returns the record, the answer, and the spec of the
// map that answered (empty for not found with no maps).
func (s *MapSet) Lookup(name string) (Player, Answer, string) {
	for _, m := range s.Maps() {
		if m.Store == nil {
			return Player{}, AnswerTempFail, m.Spec
		}
		if p, ok := m.Store.Get(name); ok {
			return p, AnswerFound, m.Spec
		}
	}
	return Player{}, AnswerNotFound, ""
}

// Rows is every record of the first map, sorted by name. The source reads one map; the rest are
// for lookups (plan).
func (s *MapSet) Rows() []Player {
	ms := s.Maps()
	if len(ms) == 0 || ms[0].Store == nil {
		return nil
	}
	rows := ms[0].Store.List()
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	return rows
}

// Columns are the fields a source exposes, in order. Secrets (the password hash, tokens) are not
// among them, and a script can read only these.
var Columns = []string{"name", "group", "enabled", "hold", "expires"}

// Field is one column of one record, as text. ok is false for an unknown column.
func Field(p Player, column string, now time.Time) (string, bool) {
	switch column {
	case "name":
		return p.Name, true
	case "group":
		return p.Group, true
	case "enabled":
		return strconv.FormatBool(p.Enabled), true
	case "hold":
		return strconv.Itoa(p.HoldTime), true
	case "expires":
		if p.Expires == nil {
			return "", true
		}
		return p.Expires.Format(time.RFC3339), true
	}
	return "", false
}
