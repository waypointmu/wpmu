// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// restTimeout bounds one fetch (the engine never waits on it; a refresh runs on a worker).
const restTimeout = 5 * time.Second

// restMaxBody caps a response; a bigger one is an error, never a truncated list.
const restMaxBody = 8 << 20

// restClient is the HTTP client for rest maps. Every dial goes through CheckHost with the strict
// policy (no loopback, private or link-local hosts), and the address that was checked is the one
// dialed, so a name cannot resolve to something else between the check and the connection. Tests
// replace it.
var restClient = &http.Client{
	Timeout: restTimeout,
	Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ip, err := CheckHost(ctx, host, Policy{})
			if err != nil {
				return nil, err
			}
			d := &net.Dialer{Timeout: restTimeout}
			return d.DialContext(ctx, network, net.JoinHostPort(ip, port))
		},
	},
}

// restRow is one record as the API returns it. The columns are the source's columns (name,
// group, enabled, hold, expires), the same as the json map's, so a REST table and a JSON file
// mean the same thing.
type restRow struct {
	Name    string     `json:"name"`
	Group   string     `json:"group"`
	Enabled bool       `json:"enabled"`
	Hold    int        `json:"hold"`
	Expires *time.Time `json:"expires"`
}

// fetchREST reads the records at base (an https URL of a table or view). apiKey, if set, is sent
// as an apikey header and a Bearer token (the form Supabase and PostgREST accept). The key is
// never put in the URL or in an error.
func fetchREST(base, apiKey string) ([]Player, error) {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("rest map: %q must be an https URL", base)
	}
	q := u.Query()
	if q.Get("select") == "" {
		q.Set("select", "name,group,enabled,hold,expires")
	}
	u.RawQuery = q.Encode()
	ctx, cancel := context.WithTimeout(context.Background(), restTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if apiKey != "" {
		req.Header.Set("apikey", apiKey)
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := restClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("rest map %s: %s", u.Host, errorText(err, apiKey))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("rest map %s: HTTP %d", u.Host, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, restMaxBody+1))
	if err != nil {
		return nil, fmt.Errorf("rest map %s: %s", u.Host, errorText(err, apiKey))
	}
	if len(body) > restMaxBody {
		return nil, fmt.Errorf("rest map %s: response over %d bytes", u.Host, restMaxBody)
	}
	var rows []restRow
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("rest map %s: not a JSON array of records", u.Host)
	}
	out := make([]Player, 0, len(rows))
	for _, r := range rows {
		if r.Name == "" {
			continue
		}
		out = append(out, Player{Name: r.Name, Group: r.Group, Enabled: r.Enabled, HoldTime: r.Hold, Expires: r.Expires})
	}
	return out, nil
}

// errorText removes the key from an error before it can be shown or logged.
func errorText(err error, key string) string {
	s := err.Error()
	if key != "" {
		s = strings.ReplaceAll(s, key, "[key]")
	}
	return s
}
