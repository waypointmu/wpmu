// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// relayshapes.go: /relaymap for the relay's map roles, with the source's shape in the declaration:
//
//	/relaymap -k members_key -c 60 accounts rest:GET https://members.example.org/v2?id=%{key} \
//	  -H 'Authorization: Bearer %{members_key}' \
//	  -r '{"data":{"id":"%{sub}","status":"%{status}"}}' \
//	  -x 'may_connect=$[status=~"active"]'
//
// The template and fetching live in internal/relay (shape.go, rolemap.go). This file parses the
// line, reads the -k variables, and evaluates -x expressions on the engine.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu/internal/relay"
)

const roleMapUsage = "% usage: /relaymap [-k VAR] [-c SECS] [-w] [-H 'Header: value'] ROLE KIND:METHOD URL [-r 'TEMPLATE'] [-b 'BODY'] [-x 'field=$[expr]']  |  /relaymap -t ROLE KEY"

// splitMapArgs splits a command line into words. '...' and "..." group, and may hold spaces; inside
// single quotes nothing is special.
func splitMapArgs(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	in := false
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote, in = c, true
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			if in {
				out = append(out, cur.String())
				cur.Reset()
				in = false
			}
		default:
			cur.WriteByte(c)
			in = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("a %c is not closed", quote)
	}
	if in {
		out = append(out, cur.String())
	}
	return out, nil
}

// parseComputed reads "a=$[expr] b=$[expr]".
func parseComputed(s string) ([]relay.ComputedField, error) {
	var out []relay.ComputedField
	i := 0
	for {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			return out, nil
		}
		eq := strings.Index(s[i:], "=$[")
		if eq <= 0 || strings.ContainsAny(s[i:i+eq], " \t") {
			return nil, fmt.Errorf("-x: expected field=$[expression] at %q", s[i:])
		}
		name := s[i : i+eq]
		j, depth := i+eq+3, 1
		var quote byte
		for ; j < len(s) && depth > 0; j++ {
			switch c := s[j]; {
			case quote != 0 && c == '\\':
				j++
			case quote != 0:
				if c == quote {
					quote = 0
				}
			case c == '"':
				quote = c
			case c == '[':
				depth++
			case c == ']':
				depth--
			}
		}
		if depth != 0 {
			return nil, fmt.Errorf("-x: the $[ of %s is not closed", name)
		}
		out = append(out, relay.ComputedField{Name: name, Expr: s[i+eq+3 : j-1]})
		i = j
	}
}

// cmdRoleMap handles /relaymap when the line is about a map role, and reports whether it was.
func (c *Client) cmdRoleMap(args string) bool {
	words, err := splitMapArgs(args)
	if err != nil {
		if strings.Contains(args, ":") {
			c.out("% relaymap: " + err.Error())
			return true
		}
		return false
	}
	rm := c.relayMaps
	switch {
	case len(words) == 1 && words[0] == "-l":
		all := rm.roles.All()
		for _, m := range all {
			c.out("% " + m.Describe())
		}
		return len(all) > 0 && len(rm.set.Maps()) == 0
	case len(words) == 1 && words[0] == "-c":
		rm.roles.Clear()
		return false // the users source is cleared by the caller
	case len(words) > 0 && words[0] == "-t":
		if len(words) != 3 {
			c.out(roleMapUsage)
			return true
		}
		c.testRoleMap(words[1], words[2])
		return true
	}

	d := relay.MapDecl{Vars: map[string]string{}, Home: c.cfg.HomeDir, Allow: strings.FieldsFunc(c.in.Var("relay_map_allow"), func(r rune) bool { return r == ',' || r == ' ' })}
	var pos []string
	var queryVar, computed string
	for i := 0; i < len(words); i++ {
		w := words[i]
		val := func() (string, bool) {
			if i+1 >= len(words) {
				return "", false
			}
			i++
			return words[i], true
		}
		ok := true
		var v string
		switch w {
		case "-k":
			if v, ok = val(); ok {
				d.Vars[v] = c.in.Var(v)
			}
		case "-s":
			queryVar, ok = val()
		case "-c":
			if v, ok = val(); ok {
				secs, err := strconv.Atoi(v)
				if err != nil || secs < 1 {
					c.out("% relaymap: -c takes a number of seconds")
					return true
				}
				d.TTL = time.Duration(secs) * time.Second
			}
		case "-w":
			d.Write = true
		case "-H":
			if v, ok = val(); ok {
				d.Headers = append(d.Headers, v)
			}
		case "-r":
			d.Response, ok = val()
		case "-b":
			d.Body, ok = val()
		case "-x":
			computed, ok = val()
		default:
			pos = append(pos, w)
		}
		if !ok {
			c.out("% relaymap: " + w + " needs a value")
			return true
		}
	}
	if len(pos) == 0 {
		return false
	}
	if _, isRole := relay.Roles[pos[0]]; !isRole {
		return false
	}
	if len(pos) < 2 || len(pos) > 3 {
		c.out(roleMapUsage)
		return true
	}
	d.Name = pos[0]
	kind, rest, found := strings.Cut(pos[1], ":")
	if !found {
		c.out(roleMapUsage)
		return true
	}
	d.Kind = kind
	switch {
	case kind == "rest" && len(pos) == 3:
		d.Method, d.Target = strings.ToUpper(rest), pos[2]
	case kind == "rest":
		d.Method, d.Target = http.MethodGet, rest
		if d.Write {
			d.Method = http.MethodPost
		}
	case len(pos) == 2:
		d.Target = rest
	default:
		c.out(roleMapUsage)
		return true
	}
	if kind == "rest" {
		switch d.Method {
		case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch:
		default:
			c.out("% relaymap: the method is GET, POST, PUT or PATCH")
			return true
		}
	}
	if queryVar != "" {
		d.Query = c.in.Var(queryVar)
	}
	if computed != "" {
		if d.Computed, err = parseComputed(computed); err != nil {
			c.out("% relaymap: " + err.Error())
			return true
		}
	}
	m, err := relay.NewRoleMap(d, c.relayEval)
	if err != nil {
		c.out("% relaymap: " + d.Name + ": " + err.Error())
		return true
	}
	rm.roles.Set(m)
	c.keepRelayDecl(d.Name, args)
	c.out("% relaymap: " + m.Describe())
	return true
}

// testRoleMap runs one uncached lookup off the engine and prints each step when it is done.
func (c *Client) testRoleMap(role, key string) {
	m := c.relayMaps.roles.Get(role)
	if m == nil {
		c.out("% relaymap: no " + role + " map is declared")
		return
	}
	c.out("% relaymap: asking the " + role + " map about " + key + " ...")
	go func() {
		tr := m.Test(context.Background(), key)
		c.Post(func(*gtfparser.Interp) {
			if tr.Raw != "" {
				raw := tr.Raw
				if len(raw) > 2000 {
					raw = raw[:2000] + " ..."
				}
				c.out("% answer:   " + strings.Join(strings.Fields(raw), " "))
			}
			show := func(label string, vals map[string]string) {
				names := make([]string, 0, len(vals))
				for n := range vals {
					names = append(names, n)
				}
				sort.Strings(names)
				for _, n := range names {
					c.out(fmt.Sprintf("%% %-9s %s = %s", label, n, vals[n]))
				}
			}
			show("bound:", tr.Bound)
			show("computed:", tr.Computed)
			if tr.Answer == relay.AnswerFound {
				rec := map[string]string{}
				for k, v := range tr.Record {
					if t, ok := v.(time.Time); ok {
						rec[k] = t.Format(time.RFC3339)
					} else {
						rec[k] = fmt.Sprint(v)
					}
				}
				show("record:", rec)
			}
			line := "% result:   " + tr.Answer.String()
			if tr.Err != nil {
				line += " (" + tr.Err.Error() + ")"
			}
			c.out(line)
			c.afterTask()
		})
	}()
}

// relayEval evaluates a map's -x expressions. It is called from a lookup's goroutine and runs on
// the engine. The source's values are given to the expression as variables under a private prefix,
// so they can neither be read as code nor collide with TF's own variables (%sub among them).
func (c *Client) relayEval(ctx context.Context, bound map[string]string, fields []relay.ComputedField) (map[string]string, error) {
	type result struct {
		out map[string]string
		err error
	}
	done := make(chan result, 1)
	c.Post(func(in *gtfparser.Interp) {
		known := map[string]bool{}
		for n, v := range bound {
			known[n] = true
			in.SetVar(mapVarPrefix+n, v)
		}
		for _, f := range fields {
			known[f.Name] = true
		}
		out := map[string]string{}
		var err error
		for _, f := range fields {
			var v gtfparser.Value
			if v, err = in.EvalExpr(prefixNames(f.Expr, known)); err != nil {
				err = fmt.Errorf("%s: %w", f.Name, err)
				break
			}
			out[f.Name] = v.String()
			in.SetVar(mapVarPrefix+f.Name, out[f.Name])
		}
		for n := range known {
			in.Exec("/unset " + mapVarPrefix + n)
		}
		done <- result{out, err}
	})
	select {
	case r := <-done:
		return r.out, r.err
	case <-ctx.Done():
		return nil, errors.New("the engine did not answer in time")
	}
}

const mapVarPrefix = "_relaymap_"

// prefixNames puts mapVarPrefix on every identifier of expr that names a bound or computed value,
// leaving string literals and function names alone.
func prefixNames(expr string, known map[string]bool) string {
	isStart := func(c byte) bool { return c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') }
	isPart := func(c byte) bool { return isStart(c) || (c >= '0' && c <= '9') }
	var b strings.Builder
	for i := 0; i < len(expr); {
		c := expr[i]
		switch {
		case c == '"' || c == '\'' || c == '`':
			j := i + 1
			for j < len(expr) && expr[j] != c {
				if expr[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j+1, len(expr))
			b.WriteString(expr[i:j])
			i = j
		case isStart(c):
			j := i
			for j < len(expr) && isPart(expr[j]) {
				j++
			}
			word := expr[i:j]
			k := j
			for k < len(expr) && expr[k] == ' ' {
				k++
			}
			if known[word] && (k >= len(expr) || expr[k] != '(') {
				b.WriteString(mapVarPrefix)
			}
			b.WriteString(word)
			i = j
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}
